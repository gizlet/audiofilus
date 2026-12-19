package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// findRuntime1 locates the active Gizlet OS Runtime 1 root using the same
// precedence order as Gizlet OS's launcher/start.sh and launcher/src/apps.rs.
func findRuntime1() string {
	var candidates []string
	if env := strings.TrimSpace(os.Getenv("GIZLET_RUNTIME_1")); env != "" {
		candidates = append(candidates, env)
	}
	candidates = append(candidates,
		"/run/gizlet-ota-runtime",
		"/var/lib/gizlet/device/runtime/1-current",
		"/var/lib/gizlet/device/runtime/1",
		"/data/device/runtime/1-current",
		"/data/device/runtime/1",
	)
	for _, root := range candidates {
		loader := filepath.Join(root, "lib", "ld-linux-aarch64.so.1")
		if isFile(loader) {
			if real, err := filepath.EvalSymlinks(root); err == nil {
				return real
			}
			return root
		}
	}
	return ""
}

// runtime1Command returns the executable and argv for launching an upstream
// dynamically linked Audiofilus ELF binary against Gizlet OS Runtime 1 while
// keeping bundled decoder libraries in <appDir>/lib searchable.
//
// On Gizlet OS v0.24.2+ (detected via an executable bin/gizlet-run paired with
// lib/locale, where gizlet-run appends caller LD_LIBRARY_PATH after
// <runtime1>/lib), it delegates directly to bin/gizlet-run so future Runtime 1
// environment changes take effect automatically. On older Runtime 1 images (or
// when bin/gizlet-run is unavailable), it invokes lib/ld-linux-aarch64.so.1
// directly with --library-path <runtime1>/lib[:<appDir>/lib] while
// buildChildEnv provides the full Runtime 1 environment.
//
// When runtime1 is empty (for local tests or desktop runs), binary is run
// directly.
func runtime1Command(runtime1, appDir, binary string, args ...string) (string, []string) {
	if runtime1 == "" {
		return binary, args
	}
	appLib := ""
	if appDir != "" {
		cand := filepath.Join(appDir, "lib")
		if isDir(cand) {
			appLib = cand
		}
	}
	gizletRun := filepath.Join(runtime1, "bin", "gizlet-run")
	if isExecutableFile(gizletRun) && (appLib == "" || isDir(filepath.Join(runtime1, "lib", "locale"))) {
		argv := make([]string, 0, 1+len(args))
		argv = append(argv, binary)
		argv = append(argv, args...)
		return gizletRun, argv
	}

	loader := filepath.Join(runtime1, "lib", "ld-linux-aarch64.so.1")
	libDirs := []string{filepath.Join(runtime1, "lib")}
	if appLib != "" {
		libDirs = append(libDirs, appLib)
	}
	argv := make([]string, 0, 3+len(args))
	argv = append(argv, "--library-path", strings.Join(libDirs, ":"), binary)
	argv = append(argv, args...)
	return loader, argv
}

// buildChildEnv produces the environment for both the Audiofilus daemon and UI,
// setting Gizlet OS Runtime 1 graphics/PipeWire/ALSA/locale/TLS/cache variables
// (matching gizlet-run.c) together with Audiofilus handheld variables.
func buildChildEnv(baseEnv []string, runtime1, appDir, saveDir, socketPath, sdlConfig string) []string {
	env := make(map[string]string, len(baseEnv)+32)
	for _, kv := range baseEnv {
		if k, v, ok := strings.Cut(kv, "="); ok {
			env[k] = v
		}
	}

	env["AUDIOFILUS_HOME"] = saveDir
	env["AUDIOFILUS_SOCKET"] = socketPath
	env["AUDIOFILUS_HANDHELD"] = "1"
	env["EBITENGINE_UI_BACKEND"] = "sdl2"
	// Keep Knulli's EmulationStation game launcher disabled on Gizlet OS.
	delete(env, "AUDIOFILUS_LAUNCHER")

	if sdlConfig != "" {
		env["SDL_GAMECONTROLLERCONFIG"] = sdlConfig
	}

	if runtime1 != "" {
		fontsDir := filepath.Join(runtime1, "share", "fonts")
		if isDir(fontsDir) {
			env["GIZLET_FONT_DIR"] = fontsDir
		}
		env["__EGL_VENDOR_LIBRARY_DIRS"] = filepath.Join(runtime1, "share", "glvnd", "egl_vendor.d")
		env["LIBGL_DRIVERS_PATH"] = filepath.Join(runtime1, "lib", "dri")
		env["GBM_BACKENDS_PATH"] = filepath.Join(runtime1, "lib", "gbm")
		if drirc := filepath.Join(runtime1, "share", "drirc.d"); isDir(drirc) {
			env["DRIRC_CONFIGDIR"] = drirc
		}
		if env["VK_DRIVER_FILES"] == "" {
			env["VK_DRIVER_FILES"] = strings.Join([]string{
				filepath.Join(runtime1, "share", "vulkan", "icd.d", "panfrost_icd.json"),
				filepath.Join(runtime1, "share", "vulkan", "icd.d", "powervr_mesa_icd.json"),
				filepath.Join(runtime1, "share", "vulkan", "icd.d", "lvp_icd.json"),
			}, ":")
		}
		if env["PVR_I_WANT_A_BROKEN_VULKAN_DRIVER"] == "" && isDir("/sys/module/powervr") {
			env["PVR_I_WANT_A_BROKEN_VULKAN_DRIVER"] = "1"
		}
		if ossl := filepath.Join(runtime1, "lib", "ossl-modules"); isDir(ossl) {
			env["OPENSSL_MODULES"] = ossl
		}
		if localeDir := filepath.Join(runtime1, "lib", "locale"); isDir(localeDir) {
			env["LOCPATH"] = localeDir
			if env["LANG"] == "" {
				env["LANG"] = "C.UTF-8"
			}
		}
		env["ALSA_CONFIG_DIR"] = filepath.Join(runtime1, "share", "alsa")
		env["ALSA_CONFIG_PATH"] = filepath.Join(runtime1, "share", "alsa", "alsa.conf")
		env["SPA_PLUGIN_DIR"] = filepath.Join(runtime1, "lib", "spa-0.2")
		env["PIPEWIRE_MODULE_DIR"] = filepath.Join(runtime1, "lib", "pipewire-0.3")
		env["PIPEWIRE_CONFIG_DIR"] = filepath.Join(runtime1, "share", "pipewire")
		if env["PIPEWIRE_RUNTIME_DIR"] == "" {
			env["PIPEWIRE_RUNTIME_DIR"] = "/run/pipewire"
		}
		env["GST_PLUGIN_SYSTEM_PATH_1_0"] = filepath.Join(runtime1, "lib", "gstreamer-1.0")
		env["GST_REGISTRY_FORK"] = "no"
		env["GIO_MODULE_DIR"] = filepath.Join(runtime1, "lib", "gio", "modules")

		cacheHome := env["XDG_CACHE_HOME"]
		if cacheHome == "" {
			cacheHome = filepath.Join(saveDir, "cache")
			env["XDG_CACHE_HOME"] = cacheHome
		}
		mesaDir := env["MESA_SHADER_CACHE_DIR"]
		if mesaDir == "" {
			mesaDir = filepath.Join(cacheHome, "mesa")
			env["MESA_SHADER_CACHE_DIR"] = mesaDir
		}
		_ = os.MkdirAll(mesaDir, 0o755)
	}

	if appDir != "" {
		appLib := filepath.Join(appDir, "lib")
		if isDir(appLib) {
			if cur := env["LD_LIBRARY_PATH"]; cur != "" {
				env["LD_LIBRARY_PATH"] = appLib + ":" + cur
			} else {
				env["LD_LIBRARY_PATH"] = appLib
			}
		}
	}

	out := make([]string, 0, len(env))
	for k, v := range env {
		out = append(out, fmt.Sprintf("%s=%s", k, v))
	}
	return out
}

func isDir(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

func isFile(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}

func isExecutableFile(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir() && info.Mode()&0o111 != 0
}
