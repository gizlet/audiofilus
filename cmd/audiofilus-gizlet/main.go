// Command audiofilus-gizlet is a thin Gizlet OS launcher and background-audio
// bridge for upstream Audiofilus (https://github.com/juanvillacortac/audiofilus).
//
// It keeps upstream Audiofilus unmodified while:
//   - Running upstream `bin/audiofilus` against Gizlet OS Runtime 1 + bundled decoders
//   - Directing Audiofilus config/data to $GIZLET_SAVE_DIR with Gizlet-friendly defaults
//   - Resolving controller bindings via `gizlet input resolve --sh`
//   - Bridging Audiofilus's control socket to Gizlet OS's `/run/gizlet/app.sock`
//     so FN -> Go Home and Keep Playing, Now Playing, Bluetooth AVRCP, headphone
//     unplug pause, and audio route switching work natively.
package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"
)

type supervisor struct {
	runtime1   string
	appDir     string
	saveDir    string
	audioBin   string
	socketPath string
	childEnv   []string
	daemon     *daemonClient

	mu            sync.Mutex
	inBackground  bool
	shuttingDown  bool
	uiCmd         *exec.Cmd
	uiDone        chan struct{}
	daemonCmd     *exec.Cmd
	daemonDone    chan struct{}
	daemonExitErr error
	exitReq       chan int
	exitOnce      sync.Once
}

func main() {
	log.SetFlags(log.LstdFlags | log.Lmicroseconds)
	log.SetPrefix("audiofilus-gizlet: ")

	appDir := os.Getenv("GIZLET_APP_DIR")
	if appDir == "" {
		exe, err := os.Executable()
		if err != nil {
			log.Fatalf("resolve executable: %v", err)
		}
		if real, err := filepath.EvalSymlinks(exe); err == nil {
			exe = real
		}
		appDir = filepath.Dir(filepath.Dir(exe))
	}

	saveDir := os.Getenv("GIZLET_SAVE_DIR")
	if saveDir == "" {
		home, _ := os.UserHomeDir()
		if home == "" {
			home = os.TempDir()
		}
		saveDir = filepath.Join(home, ".local", "share", "io.gizlet.audiofilus")
	}

	if err := seedConfig(saveDir, os.Getenv("GIZLET_LANG")); err != nil {
		log.Fatalf("prepare config in %s: %v", saveDir, err)
	}

	socketPath := os.Getenv("AUDIOFILUS_SOCKET")
	if socketPath == "" {
		sum := sha256.Sum256([]byte(saveDir))
		socketPath = filepath.Join(os.TempDir(), fmt.Sprintf("audiofilus-gizlet-%d-%s.sock", os.Getuid(), hex.EncodeToString(sum[:4])))
	}

	audioBin := os.Getenv("AUDIOFILUS_BIN")
	if audioBin == "" {
		audioBin = filepath.Join(appDir, "bin", "audiofilus")
	}

	var runtime1 string
	if os.Getenv("AUDIOFILUS_DIRECT") == "" {
		runtime1 = findRuntime1()
	}

	sdlCfg := resolveSDLControllerConfig(os.Getenv("GIZLET_SWAP_AB"), os.Getenv("SDL_GAMECONTROLLERCONFIG"))
	childEnv := buildChildEnv(os.Environ(), runtime1, appDir, saveDir, socketPath, sdlCfg)

	sup := &supervisor{
		runtime1:   runtime1,
		appDir:     appDir,
		saveDir:    saveDir,
		audioBin:   audioBin,
		socketPath: socketPath,
		childEnv:   childEnv,
		daemon:     &daemonClient{socket: socketPath},
		exitReq:    make(chan int, 1),
	}

	code := sup.run(os.Args[1:])
	os.Exit(code)
}

func (s *supervisor) requestExit(code int) {
	s.exitOnce.Do(func() {
		s.mu.Lock()
		s.shuttingDown = true
		s.mu.Unlock()
		s.exitReq <- code
	})
}

func (s *supervisor) run(uiArgs []string) int {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	sigCh := make(chan os.Signal, 2)
	signal.Notify(sigCh, syscall.SIGTERM, syscall.SIGINT)
	defer signal.Stop(sigCh)

	go func() {
		select {
		case sig := <-sigCh:
			log.Printf("received %s, shutting down", sig)
			s.requestExit(0)
		case <-ctx.Done():
		}
	}()

	// Start upstream Audiofilus daemon first so the UI connects immediately
	// without spawning a second daemon via /proc/self/exe.
	if err := s.startDaemon(); err != nil {
		log.Printf("start daemon: %v", err)
		return 1
	}
	if err := s.waitForDaemon(10 * time.Second); err != nil {
		log.Printf("daemon not ready: %v", err)
		s.logDaemonTail()
		s.shutdownAll()
		return 1
	}

	go s.superviseDaemon(ctx)

	if err := s.startUI(uiArgs); err != nil {
		log.Printf("start ui: %v", err)
		s.shutdownAll()
		return 1
	}

	bridge := newAppBridge(os.Getenv("GIZLET_APP_SOCKET"), s.daemon, lifecycleHooks{
		enterBackground: s.enterBackground,
		enterForeground: func() bool { return s.enterForeground(uiArgs) },
		requestExit:     func() { s.requestExit(0) },
		isBackground: func() bool {
			s.mu.Lock()
			defer s.mu.Unlock()
			return s.inBackground
		},
	})
	go bridge.run(ctx)

	code := <-s.exitReq
	cancel()
	bridge.closeSession()
	s.shutdownAll()
	return code
}

func (s *supervisor) startDaemon() error {
	logPath := filepath.Join(s.saveDir, "data", "audiofilus.log")
	logFile, err := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return err
	}

	exe, argv := runtime1Command(s.runtime1, s.appDir, s.audioBin, "daemon")
	cmd := exec.Command(exe, argv...)
	cmd.Dir = s.saveDir
	cmd.Env = s.childEnv
	cmd.Stdout = logFile
	cmd.Stderr = logFile
	if err := cmd.Start(); err != nil {
		_ = logFile.Close()
		return err
	}
	_ = logFile.Close()

	done := make(chan struct{})
	s.mu.Lock()
	s.daemonCmd = cmd
	s.daemonDone = done
	s.daemonExitErr = nil
	s.mu.Unlock()

	go func() {
		err := cmd.Wait()
		s.mu.Lock()
		s.daemonExitErr = err
		s.mu.Unlock()
		close(done)
	}()
	return nil
}

func (s *supervisor) waitForDaemon(timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if _, err := s.daemon.status(); err == nil {
			return nil
		}
		s.mu.Lock()
		done := s.daemonDone
		s.mu.Unlock()
		select {
		case <-done:
			s.mu.Lock()
			err := s.daemonExitErr
			s.mu.Unlock()
			return fmt.Errorf("daemon exited early: %w", err)
		case <-time.After(100 * time.Millisecond):
		}
	}
	return errors.New("timed out waiting for audiofilus daemon socket")
}

func (s *supervisor) logDaemonTail() {
	logPath := filepath.Join(s.saveDir, "data", "audiofilus.log")
	f, err := os.Open(logPath)
	if err != nil {
		return
	}
	defer f.Close()
	const maxBytes = 2048
	if info, err := f.Stat(); err == nil && info.Size() > maxBytes {
		_, _ = f.Seek(-maxBytes, io.SeekEnd)
	}
	data, err := io.ReadAll(io.LimitReader(f, maxBytes))
	if err != nil {
		return
	}
	tail := strings.TrimSpace(string(data))
	if tail != "" {
		log.Printf("daemon log (%s):\n%s", logPath, tail)
	}
}

// superviseDaemon respawns the Audiofilus daemon when it restarts itself (for
// example after an audio output route switch or sample-rate change in Settings).
func (s *supervisor) superviseDaemon(ctx context.Context) {
	var recent []time.Time
	for {
		s.mu.Lock()
		done := s.daemonDone
		s.mu.Unlock()
		if done == nil {
			return
		}
		select {
		case <-ctx.Done():
			return
		case <-done:
		}

		s.mu.Lock()
		err := s.daemonExitErr
		shuttingDown := s.shuttingDown
		s.daemonCmd = nil
		s.daemonDone = nil
		s.mu.Unlock()
		if shuttingDown || ctx.Err() != nil {
			return
		}

		// If the UI exited concurrently (user selected Quit inside Audiofilus),
		// let the normal exit path finish instead of respawning the daemon.
		time.Sleep(250 * time.Millisecond)
		s.mu.Lock()
		shuttingDown = s.shuttingDown
		inBG := s.inBackground
		hasUI := s.uiCmd != nil
		s.mu.Unlock()
		if shuttingDown || (!inBG && !hasUI) {
			return
		}

		now := time.Now()
		cutoff := now.Add(-15 * time.Second)
		kept := recent[:0]
		for _, t := range recent {
			if t.After(cutoff) {
				kept = append(kept, t)
			}
		}
		recent = append(kept, now)
		if len(recent) > 5 {
			log.Printf("daemon restarted too often (%v); exiting", err)
			s.requestExit(1)
			return
		}

		log.Printf("daemon exited (%v), respawning", err)
		if err := s.startDaemon(); err != nil {
			log.Printf("respawn daemon failed: %v", err)
			s.requestExit(1)
			return
		}
		_ = s.waitForDaemon(5 * time.Second)
	}
}

func (s *supervisor) startUI(uiArgs []string) error {
	exe, argv := runtime1Command(s.runtime1, s.appDir, s.audioBin, uiArgs...)
	cmd := exec.Command(exe, argv...)
	cmd.Dir = s.saveDir
	cmd.Env = s.childEnv
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Start(); err != nil {
		return err
	}

	done := make(chan struct{})
	s.mu.Lock()
	s.uiCmd = cmd
	s.uiDone = done
	s.mu.Unlock()

	go func() {
		err := cmd.Wait()
		s.mu.Lock()
		if s.uiCmd == cmd {
			s.uiCmd = nil
			s.uiDone = nil
		}
		inBG := s.inBackground
		shuttingDown := s.shuttingDown
		s.mu.Unlock()
		close(done)

		// Normal user exit from the UI (not triggered by Gizlet OS `background`).
		if !inBG && !shuttingDown {
			code := 0
			if err != nil {
				log.Printf("ui exited: %v", err)
				var exitErr *exec.ExitError
				if errors.As(err, &exitErr) && exitErr.ExitCode() >= 0 {
					code = exitErr.ExitCode()
				} else {
					code = 1
				}
			}
			s.requestExit(code)
		}
	}()
	return nil
}

// enterBackground tells the Audiofilus daemon to keep playing, closes the UI
// process so DRM/KMS master is released back to Gizlet OS, and returns true
// once the screen is free.
func (s *supervisor) enterBackground() bool {
	s.mu.Lock()
	if s.shuttingDown {
		s.mu.Unlock()
		return false
	}
	s.inBackground = true
	cmd := s.uiCmd
	done := s.uiDone
	s.mu.Unlock()

	// Inform the daemon BEFORE closing the UI so the daemon's `detached` handler
	// keeps playback alive instead of stopping.
	if _, err := s.daemon.call("background"); err != nil {
		log.Printf("enterBackground: daemon background command: %v", err)
	}

	if cmd != nil && cmd.Process != nil {
		_ = cmd.Process.Signal(syscall.SIGTERM)
		select {
		case <-done:
		case <-time.After(1500 * time.Millisecond):
			_ = cmd.Process.Kill()
			select {
			case <-done:
			case <-time.After(300 * time.Millisecond):
			}
		}
	}
	return true
}

// enterForeground respawns the Audiofilus UI process so it takes the screen
// back and reconnects to the running daemon.
func (s *supervisor) enterForeground(uiArgs []string) bool {
	s.mu.Lock()
	if s.shuttingDown {
		s.mu.Unlock()
		return false
	}
	s.inBackground = false
	alreadyRunning := s.uiCmd != nil
	s.mu.Unlock()

	if alreadyRunning {
		return true
	}
	if err := s.startUI(uiArgs); err != nil {
		log.Printf("enterForeground: start UI: %v", err)
		return false
	}
	return true
}

func (s *supervisor) shutdownAll() {
	s.mu.Lock()
	s.shuttingDown = true
	uiCmd, uiDone := s.uiCmd, s.uiDone
	daemonCmd, daemonDone := s.daemonCmd, s.daemonDone
	s.mu.Unlock()

	if uiCmd != nil && uiCmd.Process != nil {
		_ = uiCmd.Process.Signal(syscall.SIGTERM)
		select {
		case <-uiDone:
		case <-time.After(1200 * time.Millisecond):
			_ = uiCmd.Process.Kill()
			select {
			case <-uiDone:
			case <-time.After(300 * time.Millisecond):
			}
		}
	}

	_, _ = s.daemon.call("quit")
	if daemonCmd != nil && daemonCmd.Process != nil {
		select {
		case <-daemonDone:
		case <-time.After(1500 * time.Millisecond):
			_ = daemonCmd.Process.Signal(syscall.SIGTERM)
			select {
			case <-daemonDone:
			case <-time.After(500 * time.Millisecond):
				_ = daemonCmd.Process.Kill()
			}
		}
	}
}
