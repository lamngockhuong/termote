//go:build windows

package main

import (
	"path/filepath"
	"strings"
	"syscall"
	"unicode"

	"golang.org/x/sys/windows"
)

// hcConnectSysProcAttr starts hc connect without a console window.
func hcConnectSysProcAttr() *syscall.SysProcAttr {
	return &syscall.SysProcAttr{HideWindow: true, CreationFlags: windows.CREATE_NO_WINDOW}
}

// hcDefaultStateHome is herdr-core's state home without XDG_STATE_HOME:
// %LOCALAPPDATA%, else %USERPROFILE%\AppData\Local (platform/windows.rs
// data_dirs).
func hcDefaultStateHome(env []string) string {
	if local := hcEnvValue(env, "LOCALAPPDATA"); local != "" {
		return local
	}
	profile := hcEnvValue(env, "USERPROFILE")
	if profile == "" {
		profile = `C:\`
	}
	return filepath.Join(profile, "AppData", "Local")
}

// hcDefaultConfigHome is herdr-core's config home without XDG_CONFIG_HOME:
// %APPDATA%, else %USERPROFILE%\AppData\Roaming (platform/windows.rs
// data_dirs).
func hcDefaultConfigHome(env []string) string {
	if roaming := hcEnvValue(env, "APPDATA"); roaming != "" {
		return roaming
	}
	profile := hcEnvValue(env, "USERPROFILE")
	if profile == "" {
		profile = `C:\`
	}
	return filepath.Join(profile, "AppData", "Roaming")
}

// hcDefaultEndpoint is the pipe hc dials without HC_SOCKET (herdr-core
// paths.rs, platform/windows.rs endpoints): \\.\pipe\herdr-core-<USERNAME's
// ASCII letters and digits>-<session>.sock. A running core holds byte 0 of
// core.lock (platform/windows.rs try_lock), a mandatory lock on Windows, so
// that file cannot be read while the core runs.
func hcDefaultEndpoint(env []string) string {
	var user strings.Builder
	for _, r := range hcEnvValue(env, "USERNAME") {
		if r < 0x80 && (unicode.IsLetter(r) || unicode.IsDigit(r)) {
			user.WriteRune(r)
		}
	}
	return `\\.\pipe\herdr-core-` + user.String() + "-" + hcSession(env) + ".sock"
}

// hcLongPath is p with every 8.3 short name in it long (GetLongPathName),
// else p: a folder may be named either way by OpenCode and by the core.
func hcLongPath(p string) string {
	in, err := windows.UTF16PtrFromString(p)
	if err != nil {
		return p
	}
	buf := make([]uint16, 32768)
	n, err := windows.GetLongPathName(in, &buf[0], uint32(len(buf)))
	if err != nil || n == 0 || int(n) > len(buf) {
		return p
	}
	return windows.UTF16ToString(buf[:n])
}
