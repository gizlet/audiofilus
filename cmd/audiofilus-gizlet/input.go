package main

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// xbox360Positions maps gizlet/device-input physical positions to Gizlet OS's
// canonical Xbox 360 virtual gamepad (`Microsoft X-Box 360 pad`, 045e:028e
// v0x0110) real Linux xpad SDL2 tokens (west=b2 [BTN_NORTH/BTN_X], north=b3 [BTN_WEST/BTN_Y]).
var xbox360Positions = map[string]string{
	"south":          "b0",
	"east":           "b1",
	"west":           "b2",
	"north":          "b3",
	"left_shoulder":  "b4",
	"right_shoulder": "b5",
	"left_trigger":   "a2",
	"right_trigger":  "a5",
	"back":           "b6",
	"start":          "b7",
	"guide":          "b8",
	"left_stick":     "b9",
	"right_stick":    "b10",
	"dpad_up":        "h0.1",
	"dpad_down":      "h0.4",
	"dpad_left":      "h0.8",
	"dpad_right":     "h0.2",
}

type sdlBindingSpec struct {
	sdl    string
	gizKey string
	defPos string
}

var sdlBindingOrder = []sdlBindingSpec{
	{"a", "GIZLET_GAMEPAD_A", "east"},
	{"b", "GIZLET_GAMEPAD_B", "south"},
	{"x", "GIZLET_GAMEPAD_X", "north"},
	{"y", "GIZLET_GAMEPAD_Y", "west"},
	{"leftshoulder", "GIZLET_GAMEPAD_L1", "left_shoulder"},
	{"rightshoulder", "GIZLET_GAMEPAD_R1", "right_shoulder"},
	{"lefttrigger", "GIZLET_GAMEPAD_L2", "left_trigger"},
	{"righttrigger", "GIZLET_GAMEPAD_R2", "right_trigger"},
	{"back", "GIZLET_GAMEPAD_SELECT", "back"},
	{"start", "GIZLET_GAMEPAD_START", "start"},
	{"leftstick", "GIZLET_GAMEPAD_L3", "left_stick"},
	{"rightstick", "GIZLET_GAMEPAD_R3", "right_stick"},
	{"dpup", "GIZLET_GAMEPAD_UP", "dpad_up"},
	{"dpdown", "GIZLET_GAMEPAD_DOWN", "dpad_down"},
	{"dpleft", "GIZLET_GAMEPAD_LEFT", "dpad_left"},
	{"dpright", "GIZLET_GAMEPAD_RIGHT", "dpad_right"},
}

// resolveSDLControllerConfig queries `gizlet input resolve --sh` when available
// and translates the resolved bindings into an SDL_GAMECONTROLLERCONFIG line.
// Falls back to GIZLET_SWAP_AB if the gizlet CLI is unavailable.
func resolveSDLControllerConfig(swapABEnv, existing string) string {
	var shOut string
	for _, bin := range []string{"/usr/bin/gizlet", "gizlet"} {
		path, err := exec.LookPath(bin)
		if err != nil {
			continue
		}
		if out, err := exec.Command(path, "input", "resolve", "--sh").Output(); err == nil {
			text := string(out)
			if strings.Contains(text, "GIZLET_INPUT_VERSION=1") {
				shOut = text
				break
			}
		}
	}
	line := buildSDLControllerConfig(shOut, swapABEnv == "1")
	if strings.TrimSpace(existing) != "" {
		return existing + "\n" + line
	}
	return line
}

// buildSDLControllerConfig parses `gizlet input resolve --sh` output into
// SDL_GAMECONTROLLERCONFIG entries for Gizlet OS's canonical Xbox 360 virtual
// gamepad (`Microsoft X-Box 360 pad`, 045e:028e v0x0110) covering both SDL2
// 2.24+ CRC16 and zero-CRC GUIDs.
func buildSDLControllerConfig(resolvedSh string, fallbackSwapAB bool) string {
	cfg := map[string]string{}
	for _, rawLine := range strings.Split(resolvedSh, "\n") {
		line := strings.TrimSuffix(rawLine, "\r")
		if k, v, ok := strings.Cut(line, "="); ok && k != "" {
			cfg[k] = v
		}
	}

	var body strings.Builder
	emitted := map[string]bool{}
	for _, spec := range sdlBindingOrder {
		raw, has := cfg[spec.gizKey]
		if !has {
			raw = spec.defPos
			if fallbackSwapAB {
				switch spec.sdl {
				case "a":
					raw = "south"
				case "b":
					raw = "east"
				}
			}
		}
		if raw == "" {
			continue
		}
		for _, pos := range strings.Split(raw, ",") {
			if btn, ok := xbox360Positions[pos]; ok {
				entry := spec.sdl + ":" + btn
				if !emitted[entry] {
					emitted[entry] = true
					body.WriteString(entry)
					body.WriteByte(',')
				}
				break
			}
		}
	}
	body.WriteString("guide:b8,leftx:a0,lefty:a1,rightx:a3,righty:a4,platform:Linux,")
	tail := body.String()
	return "030081b85e0400008e02000010010000,Microsoft X-Box 360 pad," + tail + "\n" +
		"030000005e0400008e02000010010000,Microsoft X-Box 360 pad," + tail
}

// mapGizletLang converts a Gizlet OS BCP-47 language tag (GIZLET_LANG) into
// the corresponding Audiofilus UI language code.
func mapGizletLang(gizletLang string) string {
	raw := strings.TrimSpace(gizletLang)
	if raw == "" {
		return ""
	}
	lower := strings.ToLower(strings.ReplaceAll(raw, "_", "-"))
	switch {
	case strings.HasPrefix(lower, "zh-tw"), strings.HasPrefix(lower, "zh-hk"),
		strings.HasPrefix(lower, "zh-mo"), strings.HasPrefix(lower, "zh-hant"):
		return "zh-TW"
	case strings.HasPrefix(lower, "zh"):
		return "zh"
	}
	base, _, _ := strings.Cut(lower, "-")
	switch base {
	case "es", "en", "pt", "fr", "it", "de", "nl", "sv", "pl", "tr", "ru", "uk", "id", "vi", "ja", "ko", "th", "hi", "ar":
		return base
	default:
		return ""
	}
}

// seedConfig writes Gizlet OS-friendly defaults to <saveDir>/audiofilus.json on
// first launch without modifying an existing user configuration.
//
// Key defaults for Gizlet OS:
//   - audio_output = "builtin": keeps Audiofilus on ALSA "default", which routes
//     through Gizlet OS's system-wide PipeWire (or legacy dmix) for headphones,
//     Bluetooth A2DP, USB DAC, and Cast.
//   - sleep.governor = "keep": unprivileged apps cannot write sysfs governors.
//   - ui.sleep_after_seconds = 0: Gizlet OS handles screen-off playback via its
//     system playing lease instead of duplicate pseudo-sleep.
//   - hotkeys.enabled = false: avoids daemon background evdev polling conflicts
//     with Gizlet OS's FN system menu and media session controls.
//   - ui.swap_ab = false: A/B swap is already applied in SDL_GAMECONTROLLERCONFIG
//     via `gizlet input resolve`.
func seedConfig(saveDir, gizletLang string) error {
	if err := os.MkdirAll(filepath.Join(saveDir, "data"), 0o755); err != nil {
		return err
	}
	cfgPath := filepath.Join(saveDir, "audiofilus.json")
	if _, err := os.Stat(cfgPath); err == nil {
		return nil
	} else if !errors.Is(err, fs.ErrNotExist) {
		return err
	}

	type sleepCfg struct {
		DoubleTapMS   int    `json:"double_tap_ms"`
		ChordMS       int    `json:"chord_ms"`
		Governor      string `json:"governor"`
		RumbleMS      int    `json:"rumble_ms"`
		PauseRumbleMS int    `json:"pause_rumble_ms"`
	}
	type uiCfg struct {
		SleepAfter int    `json:"sleep_after_seconds"`
		Clock24    bool   `json:"clock_24h"`
		SwapAB     bool   `json:"swap_ab"`
		SleepMode  string `json:"sleep_mode"`
		Visualizer string `json:"visualizer,omitempty"`
		VisualBG   bool   `json:"visual_bg"`
	}
	type inputCfg struct {
		Device string `json:"device"`
	}
	type hotkeysCfg struct {
		Enabled  bool `json:"enabled"`
		Taps     int  `json:"taps"`
		TapMS    int  `json:"tap_ms"`
		WindowMS int  `json:"window_ms"`
		SeekSec  int  `json:"seek_seconds"`
	}
	type initialConfig struct {
		MusicDirs   []string   `json:"music_dirs"`
		SampleRate  int        `json:"sample_rate"`
		BufferMS    int        `json:"buffer_ms"`
		AudioOutput string     `json:"audio_output,omitempty"`
		Volume      float64    `json:"volume"`
		Language    string     `json:"language"`
		Sleep       sleepCfg   `json:"sleep"`
		UI          uiCfg      `json:"ui"`
		Input       inputCfg   `json:"input"`
		Hotkeys     hotkeysCfg `json:"hotkeys"`
	}

	cfg := initialConfig{
		MusicDirs:   []string{},
		SampleRate:  48000,
		BufferMS:    250,
		AudioOutput: "builtin",
		Volume:      1,
		Language:    mapGizletLang(gizletLang),
		Sleep: sleepCfg{
			DoubleTapMS:   400,
			ChordMS:       600,
			Governor:      "keep",
			RumbleMS:      150,
			PauseRumbleMS: 400,
		},
		UI: uiCfg{
			SleepAfter: 0,
			Clock24:    true,
			SwapAB:     false,
			SleepMode:  "oled",
			Visualizer: "milk",
			VisualBG:   true,
		},
		Hotkeys: hotkeysCfg{
			Enabled:  false,
			Taps:     3,
			TapMS:    400,
			WindowMS: 1500,
			SeekSec:  10,
		},
	}

	b, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	b = append(b, '\n')
	tmp := cfgPath + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, cfgPath)
}
