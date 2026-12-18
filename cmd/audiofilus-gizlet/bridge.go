package main

import (
	"bufio"
	"context"
	"fmt"
	"log"
	"math"
	"net"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

const (
	defaultAppSocket = "/run/gizlet/app.sock"
	gizletLineMax    = 1024
	gizletTextMax    = 200
	gizletListMax    = 200
)

// lifecycleHooks connects the Gizlet OS app.sock bridge to the process
// supervisor that manages the Audiofilus UI and daemon processes.
type lifecycleHooks struct {
	enterBackground func() bool
	enterForeground func() bool
	requestExit     func()
	isBackground    func() bool
}

// appBridge speaks Gizlet OS's /run/gizlet/app.sock line protocol on behalf of
// the Audiofilus process group, syncing playback state from the Audiofilus
// daemon and handling background/foreground/media commands.
type appBridge struct {
	socketPath string
	daemon     *daemonClient
	hooks      lifecycleHooks
	pollNow    chan struct{}

	mu           sync.Mutex
	conn         net.Conn
	sessionOpen  bool
	lastTitle    string
	lastArtist   string
	lastAlbum    string
	lastArt      string
	lastDuration string
	lastCurrent  int
	lastState    string
	lastPosSent  float64
	lastPosAt    time.Time
	lastQueueVer int
	queueLoaded  bool
	queueItems   []string
	systemVolume float64 // last music volume from Gizlet OS (0..1); <0 until received
}

func newAppBridge(socketPath string, daemon *daemonClient, hooks lifecycleHooks) *appBridge {
	if socketPath == "" {
		socketPath = defaultAppSocket
	}
	return &appBridge{
		socketPath:   socketPath,
		daemon:       daemon,
		hooks:        hooks,
		pollNow:      make(chan struct{}, 1),
		lastCurrent:  -2,
		lastQueueVer: -1,
		systemVolume: -1,
	}
}

func (b *appBridge) triggerPoll() {
	select {
	case b.pollNow <- struct{}{}:
	default:
	}
}

func (b *appBridge) run(ctx context.Context) {
	go b.connectLoop(ctx)
	b.pollLoop(ctx)
}

func (b *appBridge) closeSession() {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.sessionOpen && b.conn != nil {
		b.writeLineLocked("end")
	}
	b.sessionOpen = false
	if b.conn != nil {
		_ = b.conn.Close()
		b.conn = nil
	}
}

func (b *appBridge) connectLoop(ctx context.Context) {
	for {
		if ctx.Err() != nil {
			return
		}
		conn, err := net.DialTimeout("unix", b.socketPath, 1*time.Second)
		if err != nil {
			select {
			case <-ctx.Done():
				return
			case <-time.After(1 * time.Second):
			}
			continue
		}

		b.mu.Lock()
		b.conn = conn
		b.resendSessionLocked()
		b.mu.Unlock()

		b.readLoop(ctx, conn)

		b.mu.Lock()
		if b.conn == conn {
			b.conn = nil
		}
		b.mu.Unlock()
		_ = conn.Close()

		select {
		case <-ctx.Done():
			return
		case <-time.After(1 * time.Second):
		}
	}
}

func (b *appBridge) readLoop(ctx context.Context, conn net.Conn) {
	done := make(chan struct{})
	go func() {
		select {
		case <-ctx.Done():
			_ = conn.Close()
		case <-done:
		}
	}()
	defer close(done)

	scanner := bufio.NewScanner(conn)
	scanner.Buffer(make([]byte, 4096), 64*1024)
	for scanner.Scan() {
		line := strings.TrimRight(scanner.Text(), "\r")
		if line == "" {
			continue
		}
		b.handleLine(line)
	}
}

func (b *appBridge) handleLine(line string) {
	word, arg, hasArg := strings.Cut(line, " ")
	switch word {
	case "focus":
		// FN system menu grabs evdev directly; nothing extra needed for SDL2.
	case "background":
		if !hasArg && b.hooks.enterBackground != nil && b.hooks.enterBackground() {
			b.sendLine("background ok")
		}
	case "foreground":
		if !hasArg && b.hooks.enterForeground != nil && b.hooks.enterForeground() {
			b.sendLine("foreground ok")
			b.triggerPoll()
		}
	case "play":
		if _, err := b.daemon.call("resume"); err != nil {
			log.Printf("bridge: resume: %v", err)
		}
		b.triggerPoll()
	case "pause":
		if _, err := b.daemon.call("pause"); err != nil {
			log.Printf("bridge: pause: %v", err)
		}
		b.triggerPoll()
	case "next":
		if _, err := b.daemon.call("next"); err != nil {
			log.Printf("bridge: next: %v", err)
		}
		b.triggerPoll()
	case "previous":
		if _, err := b.daemon.call("prev"); err != nil {
			log.Printf("bridge: prev: %v", err)
		}
		b.triggerPoll()
	case "seek":
		if hasArg {
			if sec, err := strconv.ParseFloat(strings.TrimSpace(arg), 64); err == nil && !math.IsNaN(sec) && !math.IsInf(sec, 0) {
				if sec < 0 {
					sec = 0
				}
				if _, err := b.daemon.call("seek", fmt.Sprintf("%.3f", sec)); err != nil {
					log.Printf("bridge: seek: %v", err)
				}
				b.triggerPoll()
			}
		}
	case "skipto":
		if hasArg {
			if idx, err := strconv.Atoi(strings.TrimSpace(arg)); err == nil && idx >= 0 {
				if _, err := b.daemon.call("jump", strconv.Itoa(idx)); err != nil {
					log.Printf("bridge: jump %d: %v", idx, err)
				}
				b.triggerPoll()
			}
		}
	case "stop":
		_, _ = b.daemon.call("pause")
		b.mu.Lock()
		if b.sessionOpen {
			b.writeLineLocked("state stopped")
			b.writeLineLocked("end")
			b.sessionOpen = false
			b.lastState = "stopped"
		}
		b.mu.Unlock()
		if b.hooks.isBackground != nil && b.hooks.isBackground() && b.hooks.requestExit != nil {
			b.hooks.requestExit()
		}
	case "volume":
		if hasArg {
			if v, err := strconv.ParseFloat(strings.TrimSpace(arg), 64); err == nil && !math.IsNaN(v) && !math.IsInf(v, 0) {
				if v < 0 {
					v = 0
				} else if v > 1 {
					v = 1
				}
				b.mu.Lock()
				prev := b.systemVolume
				b.systemVolume = v
				b.mu.Unlock()
				// Ignore an initial default 1.0 announcement so the user's
				// saved Audiofilus volume (including >1.0 preamp boost) stays
				// intact until the system music volume actually changes.
				if prev >= 0 || v < 0.999 {
					if _, err := b.daemon.call("volume", fmt.Sprintf("%.3f", v)); err != nil {
						log.Printf("bridge: volume: %v", err)
					}
				}
			}
		}
	case "output":
		// Ask Audiofilus daemon to restart cleanly (saving state + resume flag)
		// so oto reopens ALSA "default" on Gizlet OS's new audio route.
		if _, err := b.daemon.call("restart"); err != nil {
			log.Printf("bridge: output restart: %v", err)
		}
	case "other-audio":
		// Audiofilus is the music player; another player starting sends pause.
	}
}

func (b *appBridge) pollLoop(ctx context.Context) {
	ticker := time.NewTicker(500 * time.Millisecond)
	defer ticker.Stop()

	for {
		b.syncOnce()
		select {
		case <-ctx.Done():
			return
		case <-b.pollNow:
		case <-ticker.C:
		}
	}
}

func (b *appBridge) syncOnce() {
	st, err := b.daemon.status()
	if err != nil {
		return
	}

	var newQueue []string
	queueChanged := false
	if st.Count > 0 && (!b.queueLoaded || st.QueueVersion != b.lastQueueVer) {
		if q, err := b.daemon.queue(); err == nil {
			if len(q) > gizletListMax {
				q = q[:gizletListMax]
			}
			newQueue = q
			queueChanged = true
		}
	} else if st.Count == 0 && len(b.queueItems) > 0 {
		newQueue = nil
		queueChanged = true
	}

	b.mu.Lock()
	defer b.mu.Unlock()

	if queueChanged {
		b.queueItems = newQueue
		b.lastQueueVer = st.QueueVersion
		b.queueLoaded = true
	}

	state := st.State
	if state != "playing" && state != "paused" {
		state = "stopped"
	}

	// Open the media session on the first non-stopped state so idle launches
	// without a track don't advertise an empty Now Playing entry.
	if !b.sessionOpen {
		if state == "stopped" {
			return
		}
		b.updateMetadataLocked(st)
		b.lastState = state
		b.lastPosSent = st.Position
		b.lastPosAt = time.Now()
		b.sessionOpen = true
		b.resendSessionLocked()
		return
	}

	prevTitle, prevArtist, prevAlbum, prevArt, prevDur, prevCur :=
		b.lastTitle, b.lastArtist, b.lastAlbum, b.lastArt, b.lastDuration, b.lastCurrent
	b.updateMetadataLocked(st)

	if b.lastTitle != prevTitle {
		b.writeWordLocked("title", b.lastTitle)
	}
	if b.lastArtist != prevArtist {
		b.writeWordLocked("artist", b.lastArtist)
	}
	if b.lastAlbum != prevAlbum {
		b.writeWordLocked("album", b.lastAlbum)
	}
	if b.lastArt != prevArt {
		b.writeWordLocked("art", b.lastArt)
	}
	if b.lastDuration != prevDur {
		b.writeWordLocked("duration", b.lastDuration)
	}
	if queueChanged {
		b.writeQueueLocked()
	}
	if b.lastCurrent != prevCur {
		b.writeWordLocked("current", strconv.Itoa(b.lastCurrent))
	}

	// Report state on transitions or significant position jumps (seek/drift).
	now := time.Now()
	expectedPos := b.lastPosSent
	if b.lastState == "playing" {
		expectedPos += now.Sub(b.lastPosAt).Seconds()
	}
	posJumped := math.Abs(st.Position-expectedPos) > 1.5
	if state != b.lastState || posJumped || b.lastTitle != prevTitle {
		b.lastState = state
		b.lastPosSent = st.Position
		b.lastPosAt = now
		b.writeStateLocked()
	}
}

func (b *appBridge) updateMetadataLocked(st daemonStatus) {
	title := st.Track.Title
	if title == "" {
		title = formatTrackLabel(st.Track.Path)
	}
	b.lastTitle = clipUTF8(title, gizletTextMax)
	b.lastArtist = clipUTF8(st.Track.Artist, gizletTextMax)
	b.lastAlbum = clipUTF8(st.Track.Album, gizletTextMax)
	b.lastArt = clipUTF8(resolveCoverArt(st), gizletLineMax-16)
	switch {
	case st.Duration > 0:
		b.lastDuration = fmt.Sprintf("%.3f", st.Duration)
	case strings.Contains(st.Track.Path, "://"):
		// Live radio/stream: 0 hides the progress bar in Gizlet OS Now Playing.
		b.lastDuration = "0.000"
	default:
		b.lastDuration = ""
	}
	if st.Count > 0 && st.Index >= 0 && st.Index < gizletListMax {
		b.lastCurrent = st.Index
	} else {
		b.lastCurrent = -1
	}
}

func (b *appBridge) resendSessionLocked() {
	if !b.sessionOpen || b.conn == nil {
		return
	}
	b.writeLineLocked("commands play pause next previous seek skipto stop")
	b.writeWordLocked("title", b.lastTitle)
	b.writeWordLocked("artist", b.lastArtist)
	b.writeWordLocked("album", b.lastAlbum)
	b.writeWordLocked("art", b.lastArt)
	b.writeWordLocked("duration", b.lastDuration)
	b.writeQueueLocked()
	b.writeWordLocked("current", strconv.Itoa(b.lastCurrent))
	b.writeStateLocked()
}

func (b *appBridge) writeQueueLocked() {
	if len(b.queueItems) == 0 {
		b.writeLineLocked("list-begin Queue")
		b.writeLineLocked("list-end")
		return
	}
	b.writeLineLocked("list-begin Queue")
	for _, p := range b.queueItems {
		label := clipUTF8(formatTrackLabel(p), gizletTextMax)
		if label == "" {
			label = "Track"
		}
		b.writeWordLocked("list-item", label)
	}
	b.writeLineLocked("list-end")
}

func (b *appBridge) writeStateLocked() {
	if b.lastState == "stopped" {
		b.writeLineLocked("state stopped")
		return
	}
	if b.lastDuration != "" && b.lastDuration != "0.000" && b.lastPosSent >= 0 {
		b.writeLineLocked(fmt.Sprintf("state %s %.3f", b.lastState, b.lastPosSent))
		return
	}
	b.writeLineLocked("state " + b.lastState)
}

func (b *appBridge) sendLine(line string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.writeLineLocked(line)
}

func (b *appBridge) writeWordLocked(word, value string) {
	if value == "" {
		b.writeLineLocked(word)
		return
	}
	b.writeLineLocked(word + " " + value)
}

func (b *appBridge) writeLineLocked(line string) {
	if b.conn == nil {
		return
	}
	if len(line)+1 > gizletLineMax {
		line = clipUTF8(line, gizletLineMax-1)
	}
	_ = b.conn.SetWriteDeadline(time.Now().Add(500 * time.Millisecond))
	if _, err := b.conn.Write([]byte(line + "\n")); err != nil {
		_ = b.conn.Close()
		b.conn = nil
	}
}

// clipUTF8 removes ASCII control characters (replacing with spaces) and clips
// s to at most maxBytes on a valid UTF-8 rune boundary.
func clipUTF8(s string, maxBytes int) string {
	if maxBytes <= 0 || s == "" {
		return ""
	}
	var out strings.Builder
	out.Grow(min(len(s), maxBytes))
	for _, r := range s {
		if r < 0x20 || r == 0x7f {
			r = ' '
		}
		n := utf8.RuneLen(r)
		if n < 0 {
			continue
		}
		if out.Len()+n > maxBytes {
			break
		}
		out.WriteRune(r)
	}
	return strings.TrimSpace(out.String())
}
