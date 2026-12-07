package main

import (
	"context"
	"errors"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"runtime"
	"strings"

	"github.com/BurntSushi/toml"
)

// herdr-core 0.1.23's restore_screen: a kept terminal the core brings back
// after a loss shows the screen it lost above its new shell, from the next
// recovery on. It is a top-level key of the core's config.toml, which every
// hc client of this user reads (herdr-app, hc in a shell): Termote writes
// only the choice the user made in Settings, and only that line.
//
//   - GET /api/mux/hc/restore-screen: {supported, readable, on, path}
//   - PUT /api/mux/hc/restore-screen: {on}, from a browser signed in here
//     (canGrant), a full client's only.

const (
	// hcRestoreScreenMin is the first core that reads the key.
	hcRestoreScreenMin = "0.1.23"
	// hcRestoreScreenBody bounds the PUT body.
	hcRestoreScreenBody = 1 << 10
)

var (
	errHcConfigUnsupported = &codedError{"hc_config_unsupported", "restore_screen needs herdr-core " + hcRestoreScreenMin +
		" or later, run with Termote's own settings", http.StatusConflict}
	errHcConfigUnreadable = &codedError{"hc_config_unreadable", "herdr-core's config.toml cannot be read; fix it first",
		http.StatusConflict}
	errHcConfigChanged = &codedError{"hc_config_changed", "herdr-core's config.toml changed meanwhile, or its restore_screen line cannot be changed safely",
		http.StatusConflict}
	errHcConfigBrowserOnly = &codedError{"hc_config_browser_only",
		"herdr-core settings are changed from a browser signed in with the password or a paired device only", http.StatusForbidden}
)

// hcConfigPath is herdr-core's config.toml for env (paths.rs):
// $XDG_CONFIG_HOME (else the OS's config home)/herdr-core/config.toml.
func hcConfigPath(env []string) string {
	base := hcEnvValue(env, "XDG_CONFIG_HOME")
	if base == "" {
		base = hcDefaultConfigHome(env)
	}
	return filepath.Join(base, "herdr-core", "config.toml")
}

// hcConfigTarget is where config.toml is read and written: a symlink is
// followed to its target, as for Claude's settings.json, so the link stays.
func hcConfigTarget(path string) string {
	if target, err := filepath.EvalSymlinks(path); err == nil {
		return target
	}
	return path
}

// readHcConfig reads config.toml (nil text, nil info: none yet) and decodes
// it; errHcConfigUnreadable when it is not a small regular file or does not
// decode.
func readHcConfig(path string) ([]byte, fs.FileInfo, map[string]any, error) {
	b, fi, err := readSmallFile(path, hcConfigMax)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil, map[string]any{}, nil
	}
	if err != nil {
		return nil, nil, nil, errHcConfigUnreadable
	}
	cfg := map[string]any{}
	if _, err := toml.Decode(string(b), &cfg); err != nil {
		return nil, nil, nil, errHcConfigUnreadable
	}
	return b, fi, cfg, nil
}

var (
	hcRestoreKeyLine = regexp.MustCompile(`^(\s*(?:restore_screen|"restore_screen"|'restore_screen')\s*=\s*)(true|false)(\s*(?:#.*)?)$`)
	hcRestoreKeyAny  = regexp.MustCompile(`^\s*(?:restore_screen|"restore_screen"|'restore_screen')\s*=`)
	hcTableLine      = regexp.MustCompile(`^\s*\[`)
)

// withRestoreScreen is text with its top-level restore_screen set to on: the
// value of the key's line replaced where it has one before the first table
// (the comment after it and the line ending kept), else, to turn it on,
// `restore_screen = true` written first; off where it has none is already
// off. The result is decoded and must hold on and every other key as text
// did, else errHcConfigChanged and nothing is written: a key it cannot place
// by its lines (in a multi-line string, twice) stays untouched.
func withRestoreScreen(text string, on bool) (string, error) {
	old := map[string]any{}
	if _, err := toml.Decode(text, &old); err != nil {
		return "", errHcConfigUnreadable
	}
	value := "false"
	if on {
		value = "true"
	}
	lines := strings.SplitAfter(text, "\n")
	found := false
	for i, line := range lines {
		body := strings.TrimRight(line, "\r\n")
		if hcTableLine.MatchString(body) {
			break
		}
		if !hcRestoreKeyAny.MatchString(body) {
			continue
		}
		m := hcRestoreKeyLine.FindStringSubmatch(body)
		if m == nil || found {
			return "", errHcConfigChanged
		}
		found = true
		lines[i] = m[1] + value + m[3] + line[len(body):]
	}
	next := strings.Join(lines, "")
	if !found {
		if !on {
			return text, nil
		}
		eol := "\n"
		if strings.Contains(text, "\r\n") {
			eol = "\r\n"
		}
		next = "restore_screen = true" + eol + text
	}
	cfg := map[string]any{}
	if _, err := toml.Decode(next, &cfg); err != nil || cfg["restore_screen"] != on {
		return "", errHcConfigChanged
	}
	delete(cfg, "restore_screen")
	delete(old, "restore_screen")
	if !reflect.DeepEqual(cfg, old) {
		return "", errHcConfigChanged
	}
	return next, nil
}

// hcRestoreScreen is what GET answers.
type hcRestoreScreen struct {
	Supported bool   `json:"supported"`
	Readable  bool   `json:"readable"`
	On        bool   `json:"on"`
	Path      string `json:"path,omitempty"`
}

// restoreScreenSupported: the core answering reads the key (0.1.23 or
// later) from the config.toml Termote would write, that of Termote's own
// environment: the core's lock is in the state directory that environment
// names. Not on Windows, until checked there.
func (m *hcMux) restoreScreenSupported(ctx context.Context) bool {
	if runtime.GOOS == "windows" {
		return false
	}
	conn, err := m.conn(ctx)
	if err != nil {
		return false
	}
	v := conn.hello.Version
	if !validHcVersion(v) || compareVersions(v, hcRestoreScreenMin) < 0 {
		return false
	}
	fi, err := os.Stat(filepath.Join(hcStateDir(m.client.env), "core.lock"))
	return err == nil && fi.Mode().IsRegular()
}

// restoreScreen reads the setting.
func (m *hcMux) restoreScreen(ctx context.Context) hcRestoreScreen {
	path := hcConfigPath(m.client.env)
	out := hcRestoreScreen{Supported: m.restoreScreenSupported(ctx), Path: homeTilde(path, m.home)}
	if !out.Supported {
		return out
	}
	_, _, cfg, err := readHcConfig(hcConfigTarget(path))
	out.Readable = err == nil
	out.On, _ = cfg["restore_screen"].(bool)
	return out
}

// setRestoreScreen writes on into config.toml when it says otherwise; a
// file not there yet is made (its folder 0700). It reports whether it wrote.
func (m *hcMux) setRestoreScreen(ctx context.Context, on bool) (bool, error) {
	if !m.restoreScreenSupported(ctx) {
		return false, errHcConfigUnsupported
	}
	path := hcConfigTarget(hcConfigPath(m.client.env))
	before, fi, _, err := readHcConfig(path)
	if err != nil {
		return false, err
	}
	next, err := withRestoreScreen(string(before), on)
	if err != nil || next == string(before) {
		return false, err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return false, err
	}
	mode := fs.FileMode(0o600)
	if fi != nil {
		mode = fi.Mode().Perm()
	}
	ok, err := replaceIfUnchanged(path, before, fi, []byte(next), mode, hcConfigMax)
	if err != nil {
		return false, err
	}
	if !ok {
		return false, errHcConfigChanged
	}
	return true, nil
}

// homeTilde writes path under home with ~ in its place.
func homeTilde(path, home string) string {
	if home == "" {
		return path
	}
	if rel, err := filepath.Rel(home, path); err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return filepath.Join("~", rel)
	}
	return path
}

// registerHcRestoreScreenRoute serves GET and PUT /api/mux/hc/restore-screen;
// on any other backend GET says it is not supported.
func registerHcRestoreScreenRoute(mux *http.ServeMux, m Mux) {
	hc, _ := m.(*hcMux)
	mux.HandleFunc("/api/mux/hc/restore-screen", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), muxTimeout)
		defer cancel()
		switch r.Method {
		case http.MethodGet:
			if hc == nil || isViewOnly(r) {
				jsonOK(w, hcRestoreScreen{})
				return
			}
			jsonOK(w, hc.restoreScreen(ctx))
		case http.MethodPut:
			if !requireWriteRole(w, r) {
				return
			}
			var in struct {
				On *bool `json:"on"`
			}
			if !decodeJSONMax(w, r, &in, hcRestoreScreenBody) {
				return
			}
			if in.On == nil {
				jsonError(w, "on is required", http.StatusBadRequest)
				return
			}
			if !canGrant(r) {
				writeCoded(w, errHcConfigBrowserOnly)
				return
			}
			if hc == nil {
				writeCoded(w, errHcConfigUnsupported)
				return
			}
			wrote, err := hc.setRestoreScreen(ctx, *in.On)
			if err != nil {
				muxError(w, m, "hc restore_screen", err)
				return
			}
			if wrote {
				by, via := auditWho(r)
				auditf("hc_restore_screen", "on", *in.On, "by", by, "via", via)
			}
			jsonOK(w, hc.restoreScreen(ctx))
		default:
			w.Header().Set("Allow", "GET, PUT")
			jsonError(w, "method not allowed", http.StatusMethodNotAllowed)
		}
	})
}
