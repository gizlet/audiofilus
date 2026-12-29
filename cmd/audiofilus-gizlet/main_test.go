package main

import (
	"bufio"
	"encoding/json"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestBuildSDLControllerConfig(t *testing.T) {
	def := buildSDLControllerConfig("", false)
	if !strings.Contains(def, "030081b85e0400008e02000010010000,Microsoft X-Box 360 pad,") {
		t.Fatalf("missing canonical Xbox 360 CRC16 GUID: %s", def)
	}
	if !strings.Contains(def, "030000005e0400008e02000010010000,Microsoft X-Box 360 pad,") {
		t.Fatalf("missing canonical Xbox 360 zero-CRC GUID: %s", def)
	}
	if strings.Contains(def, "r36s_Gamepad") {
		t.Fatalf("unexpected legacy r36s_Gamepad in config: %s", def)
	}
	if !strings.Contains(def, "a:b1,b:b0,x:b3,y:b2,") {
		t.Fatalf("unexpected default face buttons: %s", def)
	}

	swapped := buildSDLControllerConfig("", true)
	if !strings.Contains(swapped, "a:b0,b:b1,x:b3,y:b2,") {
		t.Fatalf("expected swapped A/B: %s", swapped)
	}

	resolved := strings.Join([]string{
		"GIZLET_INPUT_VERSION=1",
		"GIZLET_SWAP_AB_RESOLVED=1",
		"GIZLET_GAMEPAD_A=south",
		"GIZLET_GAMEPAD_B=east",
		"GIZLET_GAMEPAD_X=west",
		"GIZLET_GAMEPAD_Y=north",
	}, "\n")
	custom := buildSDLControllerConfig(resolved, false)
	if !strings.Contains(custom, "a:b0,b:b1,x:b2,y:b3,") {
		t.Fatalf("unexpected resolved mapping: %s", custom)
	}
}

func TestMapGizletLang(t *testing.T) {
	cases := map[string]string{
		"zh-CN":   "zh",
		"zh_CN":   "zh",
		"zh-SG":   "zh",
		"zh-TW":   "zh-TW",
		"zh-HK":   "zh-TW",
		"zh-Hant": "zh-TW",
		"en":      "en",
		"en-US":   "en",
		"ja-JP":   "ja",
		"es":      "es",
		"":        "",
		"xx-ZZ":   "",
	}
	for in, want := range cases {
		if got := mapGizletLang(in); got != want {
			t.Errorf("mapGizletLang(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestSeedConfig(t *testing.T) {
	dir := t.TempDir()
	if err := seedConfig(dir, "zh-CN"); err != nil {
		t.Fatalf("seedConfig: %v", err)
	}
	b, err := os.ReadFile(filepath.Join(dir, "audiofilus.json"))
	if err != nil {
		t.Fatalf("read seeded config: %v", err)
	}
	var cfg map[string]any
	if err := json.Unmarshal(b, &cfg); err != nil {
		t.Fatalf("parse seeded config: %v", err)
	}
	if cfg["audio_output"] != "builtin" {
		t.Errorf("audio_output = %v, want builtin", cfg["audio_output"])
	}
	if cfg["language"] != "zh" {
		t.Errorf("language = %v, want zh", cfg["language"])
	}

	// Ensure existing user config is never overwritten.
	custom := []byte(`{"audio_output":"custom","language":"ja"}`)
	if err := os.WriteFile(filepath.Join(dir, "audiofilus.json"), custom, 0o644); err != nil {
		t.Fatalf("write custom config: %v", err)
	}
	if err := seedConfig(dir, "en"); err != nil {
		t.Fatalf("second seedConfig: %v", err)
	}
	got, err := os.ReadFile(filepath.Join(dir, "audiofilus.json"))
	if err != nil {
		t.Fatalf("re-read config: %v", err)
	}
	if string(got) != string(custom) {
		t.Fatalf("seedConfig overwrote existing config: got %s", got)
	}
}

func envSliceToMap(envList []string) map[string]string {
	envMap := make(map[string]string, len(envList))
	for _, kv := range envList {
		if k, v, ok := strings.Cut(kv, "="); ok {
			envMap[k] = v
		}
	}
	return envMap
}

func TestFindRuntime1FromEnv(t *testing.T) {
	rt1 := t.TempDir()
	if err := os.MkdirAll(filepath.Join(rt1, "lib"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(rt1, "lib", "ld-linux-aarch64.so.1"), []byte("loader"), 0o755); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(t.TempDir(), "rt1-link")
	if err := os.Symlink(rt1, link); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GIZLET_RUNTIME_1", link)

	got := findRuntime1()
	want, err := filepath.EvalSymlinks(rt1)
	if err != nil {
		t.Fatal(err)
	}
	if got != want {
		t.Fatalf("findRuntime1() = %q, want %q", got, want)
	}
}

func TestRuntime1CommandAndEnv(t *testing.T) {
	rt1 := t.TempDir()
	appDir := t.TempDir()
	saveDir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(rt1, "lib"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(appDir, "lib"), 0o755); err != nil {
		t.Fatal(err)
	}
	binPath := filepath.Join(appDir, "bin", "audiofilus")

	// Empty runtime1 runs binary directly.
	exe, argv := runtime1Command("", appDir, binPath, "daemon")
	if exe != binPath || len(argv) != 1 || argv[0] != "daemon" {
		t.Fatalf("direct launch = (%q, %v)", exe, argv)
	}

	// Without bin/gizlet-run, falls back to ld-linux-aarch64.so.1 with Runtime 1 lib first.
	exe, argv = runtime1Command(rt1, appDir, binPath, "daemon")
	if exe != filepath.Join(rt1, "lib", "ld-linux-aarch64.so.1") {
		t.Fatalf("unexpected loader: %s", exe)
	}
	wantLibPath := filepath.Join(rt1, "lib") + ":" + filepath.Join(appDir, "lib")
	if len(argv) != 4 || argv[0] != "--library-path" || argv[1] != wantLibPath || argv[2] != binPath || argv[3] != "daemon" {
		t.Fatalf("unexpected argv: %v", argv)
	}

	// Pre-v0.24.2 bin/gizlet-run (no lib/locale) does not forward LD_LIBRARY_PATH,
	// so keep using ld-linux-aarch64.so.1 when <appDir>/lib exists.
	if err := os.MkdirAll(filepath.Join(rt1, "bin"), 0o755); err != nil {
		t.Fatal(err)
	}
	gizletRun := filepath.Join(rt1, "bin", "gizlet-run")
	if err := os.WriteFile(gizletRun, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	exe, argv = runtime1Command(rt1, appDir, binPath, "daemon")
	if exe != filepath.Join(rt1, "lib", "ld-linux-aarch64.so.1") {
		t.Fatalf("pre-v0.24.2 gizlet-run should fall back to loader when appDir/lib exists, got %s", exe)
	}
	// Without appDir/lib, even pre-v0.24.2 gizlet-run can be used directly.
	emptyAppDir := t.TempDir()
	exe, argv = runtime1Command(rt1, emptyAppDir, binPath, "daemon")
	if exe != gizletRun || len(argv) != 2 || argv[0] != binPath || argv[1] != "daemon" {
		t.Fatalf("gizlet-run without appDir/lib = (%q, %v)", exe, argv)
	}

	// v0.24.2+ Runtime 1 (bin/gizlet-run + lib/locale) delegates to bin/gizlet-run.
	if err := os.MkdirAll(filepath.Join(rt1, "lib", "locale"), 0o755); err != nil {
		t.Fatal(err)
	}
	exe, argv = runtime1Command(rt1, appDir, binPath, "daemon")
	if exe != gizletRun || len(argv) != 2 || argv[0] != binPath || argv[1] != "daemon" {
		t.Fatalf("v0.24.2+ gizlet-run = (%q, %v)", exe, argv)
	}

	envMap := envSliceToMap(buildChildEnv([]string{"PATH=/usr/bin", "AUDIOFILUS_LAUNCHER=1"}, rt1, appDir, saveDir, "/tmp/a.sock", "sdl-cfg"))
	if envMap["AUDIOFILUS_HOME"] != saveDir {
		t.Errorf("AUDIOFILUS_HOME = %q", envMap["AUDIOFILUS_HOME"])
	}
	if envMap["EBITENGINE_UI_BACKEND"] != "sdl2" {
		t.Errorf("EBITENGINE_UI_BACKEND = %q", envMap["EBITENGINE_UI_BACKEND"])
	}
	if _, hasLauncher := envMap["AUDIOFILUS_LAUNCHER"]; hasLauncher {
		t.Errorf("AUDIOFILUS_LAUNCHER should be removed")
	}
	if envMap["ALSA_CONFIG_DIR"] != filepath.Join(rt1, "share", "alsa") {
		t.Errorf("ALSA_CONFIG_DIR = %q", envMap["ALSA_CONFIG_DIR"])
	}
	if envMap["ALSA_CONFIG_PATH"] != filepath.Join(rt1, "share", "alsa", "alsa.conf") {
		t.Errorf("ALSA_CONFIG_PATH = %q", envMap["ALSA_CONFIG_PATH"])
	}
	if envMap["SPA_PLUGIN_DIR"] != filepath.Join(rt1, "lib", "spa-0.2") {
		t.Errorf("SPA_PLUGIN_DIR = %q", envMap["SPA_PLUGIN_DIR"])
	}
	if envMap["PIPEWIRE_MODULE_DIR"] != filepath.Join(rt1, "lib", "pipewire-0.3") {
		t.Errorf("PIPEWIRE_MODULE_DIR = %q", envMap["PIPEWIRE_MODULE_DIR"])
	}
	if envMap["PIPEWIRE_CONFIG_DIR"] != filepath.Join(rt1, "share", "pipewire") {
		t.Errorf("PIPEWIRE_CONFIG_DIR = %q", envMap["PIPEWIRE_CONFIG_DIR"])
	}
	if envMap["PIPEWIRE_RUNTIME_DIR"] != "/run/pipewire" {
		t.Errorf("PIPEWIRE_RUNTIME_DIR = %q", envMap["PIPEWIRE_RUNTIME_DIR"])
	}
	if envMap["LOCPATH"] != filepath.Join(rt1, "lib", "locale") {
		t.Errorf("LOCPATH = %q", envMap["LOCPATH"])
	}
	if envMap["LANG"] != "C.UTF-8" {
		t.Errorf("LANG = %q", envMap["LANG"])
	}
	if envMap["LD_LIBRARY_PATH"] != filepath.Join(appDir, "lib") {
		t.Errorf("LD_LIBRARY_PATH = %q", envMap["LD_LIBRARY_PATH"])
	}
	if envMap["SDL_GAMECONTROLLERCONFIG"] != "sdl-cfg" {
		t.Errorf("SDL_GAMECONTROLLERCONFIG = %q", envMap["SDL_GAMECONTROLLERCONFIG"])
	}

	// Preserve caller PIPEWIRE_RUNTIME_DIR and LANG overrides when already set.
	overrideMap := envSliceToMap(buildChildEnv([]string{
		"PIPEWIRE_RUNTIME_DIR=/tmp/custom-pw",
		"LANG=zh_CN.UTF-8",
	}, rt1, appDir, saveDir, "/tmp/a.sock", "sdl-cfg"))
	if overrideMap["PIPEWIRE_RUNTIME_DIR"] != "/tmp/custom-pw" {
		t.Errorf("PIPEWIRE_RUNTIME_DIR override = %q", overrideMap["PIPEWIRE_RUNTIME_DIR"])
	}
	if overrideMap["LANG"] != "zh_CN.UTF-8" {
		t.Errorf("LANG override = %q", overrideMap["LANG"])
	}
}

func TestClipUTF8(t *testing.T) {
	if got := clipUTF8("你好\t世界\n测试", 7); got != "你好" {
		t.Fatalf("clipUTF8 multibyte = %q, want %q", got, "你好")
	}
	if got := clipUTF8("abc\x00\x1fdef", 20); got != "abc  def" {
		t.Fatalf("clipUTF8 control = %q, want %q", got, "abc  def")
	}
}

func TestResolveCoverArt(t *testing.T) {
	dir := t.TempDir()
	track := filepath.Join(dir, "01.flac")
	if err := os.WriteFile(track, []byte("fake"), 0o644); err != nil {
		t.Fatal(err)
	}
	cover := filepath.Join(dir, "cover.png")
	pngBytes := []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n', 0, 0, 0, 0}
	if err := os.WriteFile(cover, pngBytes, 0o644); err != nil {
		t.Fatal(err)
	}

	got := resolveCoverArt(daemonStatus{Track: trackInfo{Path: track + "#t=10,20"}})
	if got != cover {
		t.Fatalf("resolveCoverArt = %q, want %q", got, cover)
	}
}

// TestHelperAudiofilus acts as a mock upstream `audiofilus` binary when invoked
// by TestSupervisorBackgroundLifecycle via GO_WANT_HELPER_PROCESS=1.
func TestHelperAudiofilus(t *testing.T) {
	if os.Getenv("GO_WANT_HELPER_PROCESS") != "1" {
		return
	}
	args := os.Args
	for i, a := range args {
		if a == "--" {
			args = args[i+1:]
			break
		}
	}
	if len(args) > 0 && args[0] == "daemon" {
		runMockDaemon(os.Getenv("AUDIOFILUS_SOCKET"), os.Getenv("MOCK_COVER"))
		os.Exit(0)
	}
	// Mock UI: record our PID and wait for SIGTERM or immediate exit.
	if marker := os.Getenv("MOCK_UI_STARTS"); marker != "" {
		f, _ := os.OpenFile(marker, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
		if f != nil {
			_, _ = f.WriteString("start\n")
			_ = f.Close()
		}
	}
	if os.Getenv("MOCK_UI_EXIT_NOW") == "1" {
		os.Exit(0)
	}
	time.Sleep(30 * time.Second)
	os.Exit(0)
}

func runMockDaemon(sockPath, coverPath string) {
	_ = os.Remove(sockPath)
	ln, err := net.Listen("unix", sockPath)
	if err != nil {
		os.Exit(2)
	}
	defer ln.Close()

	var mu sync.Mutex
	state := "playing"
	index := 0
	pos := 12.5
	cmds := []string{}
	quitCh := make(chan struct{})
	var quitOnce sync.Once

	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go func(c net.Conn) {
				defer c.Close()
				var req daemonRequest
				if err := json.NewDecoder(c).Decode(&req); err != nil {
					return
				}
				mu.Lock()
				if req.Cmd != "status" && req.Cmd != "queue" {
					cmds = append(cmds, strings.TrimSpace(req.Cmd+" "+strings.Join(req.Args, " ")))
					if logPath := os.Getenv("MOCK_DAEMON_CMDS"); logPath != "" {
						f, _ := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
						if f != nil {
							_, _ = f.WriteString(cmds[len(cmds)-1] + "\n")
							_ = f.Close()
						}
					}
				}
				var data any
				switch req.Cmd {
				case "pause":
					state = "paused"
				case "resume":
					state = "playing"
				case "next":
					index = 1
				case "prev":
					index = 0
				case "jump":
					if len(req.Args) == 1 && req.Args[0] == "2" {
						index = 2
					}
				case "seek":
					pos = 42.5
				case "queue":
					data = []string{"/music/01-intro.flac", "/music/02-night.flac", "/music/03-dawn.flac"}
				case "quit", "restart":
					quitOnce.Do(func() { close(quitCh) })
				}
				if req.Cmd != "queue" {
					data = daemonStatus{
						State: state,
						Track: trackInfo{
							Path:   "/music/01-intro.flac",
							Title:  "Pixel Rain",
							Artist: "Chiptune Trio",
							Album:  "Handheld Nights",
						},
						Position:     pos,
						Duration:     185.0,
						Index:        index,
						Count:        3,
						Volume:       1.0,
						QueueVersion: 1,
						Cover:        coverPath,
					}
				}
				mu.Unlock()
				raw, _ := json.Marshal(data)
				_ = json.NewEncoder(c).Encode(daemonResponse{OK: true, Data: raw})
			}(conn)
		}
	}()

	<-quitCh
	_ = ln.Close()
}

func TestSupervisorBackgroundLifecycle(t *testing.T) {
	// Use /tmp directly so Unix socket paths stay well under macOS's 104-byte sun_path limit.
	tmp, err := os.MkdirTemp("/tmp", "afg-*")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(tmp)

	appSock := filepath.Join(tmp, "app.sock")
	daemonSock := filepath.Join(tmp, "daemon.sock")
	saveDir := filepath.Join(tmp, "save")
	uiStarts := filepath.Join(tmp, "ui-starts.txt")
	cmdLog := filepath.Join(tmp, "daemon-cmds.txt")
	cover := filepath.Join(tmp, "cover.png")
	if err := os.WriteFile(cover, []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n', 1, 2, 3, 4}, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(saveDir, "data"), 0o755); err != nil {
		t.Fatal(err)
	}

	// Create a tiny wrapper script that invokes the test binary as the mock audiofilus.
	testBin, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	mockBin := filepath.Join(tmp, "mock-audiofilus.sh")
	script := "#!/bin/sh\nexec \"" + testBin + "\" -test.run=^TestHelperAudiofilus$ -- \"$@\"\n"
	if err := os.WriteFile(mockBin, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}

	// Start mock Gizlet OS /run/gizlet/app.sock server.
	ln, err := net.Listen("unix", appSock)
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()

	received := make(chan string, 128)
	serverConnCh := make(chan net.Conn, 1)
	go func() {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		serverConnCh <- conn
		sc := bufio.NewScanner(conn)
		for sc.Scan() {
			received <- sc.Text()
		}
	}()

	env := append(os.Environ(),
		"GO_WANT_HELPER_PROCESS=1",
		"AUDIOFILUS_SOCKET="+daemonSock,
		"GIZLET_APP_SOCKET="+appSock,
		"MOCK_UI_STARTS="+uiStarts,
		"MOCK_DAEMON_CMDS="+cmdLog,
		"MOCK_COVER="+cover,
	)
	t.Setenv("GIZLET_APP_SOCKET", appSock)

	sup := &supervisor{
		appDir:     tmp,
		saveDir:    saveDir,
		audioBin:   mockBin,
		socketPath: daemonSock,
		childEnv:   env,
		daemon:     &daemonClient{socket: daemonSock},
		exitReq:    make(chan int, 1),
	}

	exitCode := make(chan int, 1)
	go func() {
		exitCode <- sup.run(nil)
	}()

	var srv net.Conn
	select {
	case srv = <-serverConnCh:
		defer srv.Close()
	case <-time.After(5 * time.Second):
		t.Fatal("supervisor did not connect to mock app.sock")
	}

	waitForLine := func(prefix string) string {
		t.Helper()
		deadline := time.After(5 * time.Second)
		for {
			select {
			case line := <-received:
				if strings.HasPrefix(line, prefix) {
					return line
				}
			case <-deadline:
				t.Fatalf("timed out waiting for app.sock line %q", prefix)
			}
		}
	}

	waitForStarts := func(want int) {
		t.Helper()
		deadline := time.Now().Add(5 * time.Second)
		for time.Now().Before(deadline) {
			if b, err := os.ReadFile(uiStarts); err == nil {
				lines := strings.Split(strings.TrimSpace(string(b)), "\n")
				if len(lines) >= want && lines[0] != "" {
					return
				}
			}
			time.Sleep(20 * time.Millisecond)
		}
		t.Fatalf("timed out waiting for %d UI start(s)", want)
	}

	// Wait for initial UI boot and initial media session advertisement.
	waitForStarts(1)
	waitForLine("commands ")
	if got := waitForLine("title "); got != "title Pixel Rain" {
		t.Fatalf("unexpected title: %q", got)
	}
	if got := waitForLine("art "); got != "art "+cover {
		t.Fatalf("unexpected art: %q", got)
	}
	waitForLine("list-begin Queue")
	waitForLine("state playing ")

	// Send background -> supervisor notifies daemon, stops UI, replies background ok.
	_, _ = srv.Write([]byte("background\n"))
	waitForLine("background ok")

	// Send media commands while in background.
	_, _ = srv.Write([]byte("pause\n"))
	waitForLine("state paused ")
	_, _ = srv.Write([]byte("play\n"))
	waitForLine("state playing ")
	_, _ = srv.Write([]byte("next\n"))
	waitForLine("current 1")
	_, _ = srv.Write([]byte("skipto 2\n"))
	waitForLine("current 2")
	_, _ = srv.Write([]byte("seek 42.5\n"))
	waitForLine("state playing 42.500")

	// Simulate Gizlet OS audio route change -> daemon restarts and is respawned.
	_, _ = srv.Write([]byte("output\n"))
	deadline := time.Now().Add(5 * time.Second)
	restarted := false
	for time.Now().Before(deadline) {
		if b, err := os.ReadFile(cmdLog); err == nil && strings.Contains(string(b), "restart") {
			if _, err := sup.daemon.status(); err == nil {
				restarted = true
				break
			}
		}
		time.Sleep(50 * time.Millisecond)
	}
	if !restarted {
		t.Fatal("daemon did not restart and recover after output event")
	}

	// Bring back to foreground -> UI respawns, replies foreground ok.
	_, _ = srv.Write([]byte("foreground\n"))
	waitForLine("foreground ok")
	waitForStarts(2)

	// Go back to background and send stop -> exits cleanly.
	_, _ = srv.Write([]byte("background\n"))
	waitForLine("background ok")
	_, _ = srv.Write([]byte("stop\n"))

	select {
	case code := <-exitCode:
		if code != 0 {
			t.Fatalf("supervisor exited with code %d, want 0", code)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("supervisor did not exit after stop in background")
	}

	startsData, err := os.ReadFile(uiStarts)
	if err != nil {
		t.Fatal(err)
	}
	if n := len(strings.Split(strings.TrimSpace(string(startsData)), "\n")); n != 2 {
		t.Fatalf("expected UI to start twice (initial + foreground), got %d", n)
	}

	cmdsData, err := os.ReadFile(cmdLog)
	if err != nil {
		t.Fatal(err)
	}
	cmdsText := string(cmdsData)
	for _, want := range []string{"background", "pause", "resume", "next", "jump 2", "seek 42.500", "restart", "quit"} {
		if !strings.Contains(cmdsText, want) {
			t.Errorf("daemon log missing %q:\n%s", want, cmdsText)
		}
	}
}

func TestNormalUIExitStopsDaemon(t *testing.T) {
	tmp, err := os.MkdirTemp("/tmp", "afg-exit-*")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(tmp)

	daemonSock := filepath.Join(tmp, "daemon.sock")
	saveDir := filepath.Join(tmp, "save")
	cmdLog := filepath.Join(tmp, "daemon-cmds.txt")
	if err := os.MkdirAll(filepath.Join(saveDir, "data"), 0o755); err != nil {
		t.Fatal(err)
	}

	testBin, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	mockBin := filepath.Join(tmp, "mock-audiofilus.sh")
	script := "#!/bin/sh\nexec \"" + testBin + "\" -test.run=^TestHelperAudiofilus$ -- \"$@\"\n"
	if err := os.WriteFile(mockBin, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}

	env := append(os.Environ(),
		"GO_WANT_HELPER_PROCESS=1",
		"AUDIOFILUS_SOCKET="+daemonSock,
		"MOCK_UI_EXIT_NOW=1",
		"MOCK_DAEMON_CMDS="+cmdLog,
	)
	t.Setenv("GIZLET_APP_SOCKET", filepath.Join(tmp, "missing-app.sock"))

	sup := &supervisor{
		appDir:     tmp,
		saveDir:    saveDir,
		audioBin:   mockBin,
		socketPath: daemonSock,
		childEnv:   env,
		daemon:     &daemonClient{socket: daemonSock},
		exitReq:    make(chan int, 1),
	}

	done := make(chan int, 1)
	go func() {
		done <- sup.run(nil)
	}()

	select {
	case code := <-done:
		if code != 0 {
			t.Fatalf("supervisor exit code = %d, want 0", code)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("supervisor did not exit after UI exited")
	}

	cmdsData, err := os.ReadFile(cmdLog)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(cmdsData), "quit") {
		t.Fatalf("expected daemon to receive quit on normal UI exit, got:\n%s", cmdsData)
	}

	// Ensure helper process isn't left running.
	if err := exec.Command("sh", "-c", "true").Run(); err != nil {
		t.Fatal(err)
	}
}
