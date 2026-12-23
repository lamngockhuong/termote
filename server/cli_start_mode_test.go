package main

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func useCLIStartMode(t *testing.T, a *agentAPI) *cliStartModeStore {
	t.Helper()
	s, err := newCLIStartModeStore(filepath.Join(t.TempDir(), "cli-start-mode"))
	if err != nil {
		t.Fatal(err)
	}
	a.cliStartMode = s
	return s
}

func overBasicAuth(r *http.Request) *http.Request {
	return r.WithContext(withAuth(r.Context(), authInfo{Kind: authBasic, Role: roleFull}))
}

// machineAs is a request another Termote forwards over the bridge.
func machineAs(origin string) func(*http.Request) *http.Request {
	return func(r *http.Request) *http.Request {
		r = onBridge(r)
		return r.WithContext(withAuth(r.Context(), authInfo{Kind: authMachine, Role: roleFull, OriginAuth: origin}))
	}
}

// A CLI start that names no mode takes the setting, auto until the user
// changes it; one that names a mode, any other client's and one of an agent
// without the setting do not.
func TestCLIStartTakesSavedMode(t *testing.T) {
	const manual, auto = "claude '--permission-mode' 'manual'", "claude '--permission-mode' 'auto'"
	for _, c := range []struct {
		name, saved, body string
		wrap              func(*http.Request) *http.Request
		want, mode        string
	}{
		{"nothing saved", "", `{"kind":"claude"}`, onLocalSocket, auto, "auto"},
		{"basic auth", "", `{"kind":"claude"}`, overBasicAuth, auto, "auto"},
		{"another Termote's CLI", "", `{"kind":"claude"}`, machineAs("socket"), auto, "auto"},
		{"ask first saved", "default", `{"kind":"claude"}`, onLocalSocket, manual, "default"},
		{"accept edits saved", "acceptEdits", `{"kind":"claude"}`, onLocalSocket, "claude '--permission-mode' 'acceptEdits'", "acceptEdits"},
		{"default named", "", `{"kind":"claude","mode":"default"}`, onLocalSocket, manual, "default"},
		{"plan named", "", `{"kind":"claude","mode":"plan"}`, onLocalSocket, "claude '--permission-mode' 'plan'", "plan"},
		{"browser", "", `{"kind":"claude"}`, asBrowser, manual, "default"},
		{"another Termote's browser", "", `{"kind":"claude"}`, machineAs("device"), manual, "default"},
	} {
		t.Run(c.name, func(t *testing.T) {
			h, a, f := shellStartAPI(t)
			s := useCLIStartMode(t, a)
			if c.saved != "" {
				if err := s.put("claude", c.saved); err != nil {
					t.Fatal(err)
				}
			}
			rec := serve(h, c.wrap(apiRequest(http.MethodPost, shellStartPath, c.body)))
			if out := decodeBody(t, rec); rec.Code != http.StatusOK || out["mode"] != c.mode {
				t.Fatalf("POST = %d %v", rec.Code, out)
			}
			if typed := f.typedLines(); len(typed) != 1 || typed[0] != shellStartPane+" "+c.want {
				t.Errorf("typed %q, want %q", typed, c.want)
			}
			// The start keeps its mode, whatever the setting becomes.
			if err := s.put("claude", "acceptEdits"); err != nil {
				t.Fatal(err)
			}
			if p, ok := a.starts.get(shellStartPane, time.Now()); !ok || p.mode != c.mode {
				t.Errorf("recorded mode %q, want %q", p.mode, c.mode)
			}
			rec = serve(h, c.wrap(apiRequest(http.MethodGet, shellStartPath, "")))
			if out := decodeBody(t, rec); rec.Code != http.StatusOK || out["mode"] != c.mode {
				t.Errorf("GET = %d %v", rec.Code, out)
			}
		})
	}
	// The setting never lets the CLI name a mode that loosens.
	h, a, f := shellStartAPI(t)
	useCLIStartMode(t, a)
	rec := serve(h, onLocalSocket(apiRequest(http.MethodPost, shellStartPath, `{"kind":"claude","mode":"auto"}`)))
	if out := decodeBody(t, rec); rec.Code != http.StatusForbidden || out["code"] != "mode_refused" || len(f.typedLines()) != 0 {
		t.Errorf("auto named = %d %v, typed %q", rec.Code, out, f.typedLines())
	}
}

// A setting that cannot be read never loosens an agent, and is never written
// over.
func TestCLIStartModeFailsToAskFirst(t *testing.T) {
	if got := (*cliStartModeStore)(nil).forStart("claude"); got != "default" {
		t.Errorf("no store: %q", got)
	}
	_, a, _ := shellStartAPI(t)
	s := useCLIStartMode(t, a)
	if got := s.forStart("codex"); got != "default" {
		t.Errorf("codex: %q", got)
	}
	for name, file := range map[string]string{
		"corrupt":    `{`,
		"no version": `{"modes":{"claude":"auto"}}`,
		"newer":      `{"v":9,"modes":{"claude":"auto"}}`,
		"bypass":     `{"v":1,"modes":{"claude":"bypass"}}`,
		"other kind": `{"v":1,"modes":{"codex":"bypass"}}`,
		"too large":  `{"v":1,"modes":{}}` + strings.Repeat(" ", maxCLIStartModeFile),
	} {
		if err := os.WriteFile(s.path(), []byte(file), 0o600); err != nil {
			t.Fatal(err)
		}
		if got := s.forStart("claude"); got != "default" {
			t.Errorf("%s: forStart = %q", name, got)
		}
		if err := s.put("claude", "auto"); err != errCLIStartModeUnreadable {
			t.Errorf("%s: put = %v", name, err)
		}
		if b, _ := os.ReadFile(s.path()); string(b) != file {
			t.Errorf("%s: file written over", name)
		}
		rec := httptest.NewRecorder()
		a.handleCLIStartMode(rec, asBrowser(apiRequest(http.MethodGet, cliStartModeRoute, "")))
		if out := decodeBody(t, rec); rec.Code != http.StatusConflict || out["code"] != "start_mode_unreadable" {
			t.Errorf("%s: GET = %d %v", name, rec.Code, out)
		}
	}
	// Removed, it is the initial mode again.
	if err := os.Remove(s.path()); err != nil {
		t.Fatal(err)
	}
	if got := s.forStart("claude"); got != "auto" {
		t.Errorf("removed: %q", got)
	}
}

func TestCLIStartModeStoreDir(t *testing.T) {
	if _, err := newCLIStartModeStore(""); err == nil {
		t.Error("empty dir accepted")
	}
	file := filepath.Join(t.TempDir(), "f")
	if err := os.WriteFile(file, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := newCLIStartModeStore(file); err == nil {
		t.Error("a file accepted")
	}
	if runtime.GOOS != "windows" {
		dir := filepath.Join(t.TempDir(), "s")
		s, err := newCLIStartModeStore(dir)
		if err != nil {
			t.Fatal(err)
		}
		if err := s.put("claude", "default"); err != nil {
			t.Fatal(err)
		}
		if fi, err := os.Stat(s.path()); err != nil || fi.Mode().Perm() != 0o600 {
			t.Errorf("file: %v %v", fi, err)
		}
	}
}

// A mode that loosens is saved only from a signed-in browser or full device,
// here or on the Termote that reaches this one; Ask first from any full
// client; nothing from a view-only one.
func TestCLIStartModePut(t *testing.T) {
	view := func(r *http.Request) *http.Request {
		return r.WithContext(withAuth(r.Context(), authInfo{Kind: authDevice, Role: roleView, DeviceID: "d"}))
	}
	plain := func(r *http.Request) *http.Request { return r }
	for _, c := range []struct {
		name          string
		wrap          func(*http.Request) *http.Request
		loosen, tight int
	}{
		{"browser", asBrowser, http.StatusOK, http.StatusOK},
		{"another Termote's browser", machineAs("device"), http.StatusOK, http.StatusOK},
		{"another Termote's CLI", machineAs("socket"), http.StatusForbidden, http.StatusOK},
		{"local socket", onLocalSocket, http.StatusForbidden, http.StatusOK},
		{"basic", overBasicAuth, http.StatusForbidden, http.StatusOK},
		{"no sign-in", plain, http.StatusForbidden, http.StatusOK},
		{"view", view, http.StatusForbidden, http.StatusForbidden},
	} {
		t.Run(c.name, func(t *testing.T) {
			_, a, _ := shellStartAPI(t)
			s := useCLIStartMode(t, a)
			if err := s.put("claude", "default"); err != nil {
				t.Fatal(err)
			}
			put := func(mode string) int {
				rec := httptest.NewRecorder()
				a.handleCLIStartMode(rec, c.wrap(apiRequest(http.MethodPut, cliStartModeRoute, `{"kind":"claude","mode":"`+mode+`"}`)))
				return rec.Code
			}
			for _, m := range []string{"auto", "acceptEdits"} {
				if got := put(m); got != c.loosen {
					t.Errorf("%s = %d, want %d", m, got, c.loosen)
				}
				if saved := s.forStart("claude"); (saved == m) != (c.loosen == http.StatusOK) {
					t.Errorf("after %s: %q", m, saved)
				}
			}
			if got := put("default"); got != c.tight {
				t.Errorf("default = %d, want %d", got, c.tight)
			}
		})
	}
}

func TestCLIStartModeRouteChecks(t *testing.T) {
	_, a, _ := shellStartAPI(t)
	call := func(method, body string) (int, map[string]any) {
		rec := httptest.NewRecorder()
		a.handleCLIStartMode(rec, asBrowser(apiRequest(method, cliStartModeRoute, body)))
		return rec.Code, decodeBody(t, rec)
	}
	if status, out := call(http.MethodGet, ""); status != http.StatusServiceUnavailable || out["code"] != "start_mode_unavailable" {
		t.Errorf("no store: %d %v", status, out)
	}
	useCLIStartMode(t, a)
	if status, out := call(http.MethodGet, ""); status != http.StatusOK || out["modes"].(map[string]any)["claude"] != "auto" {
		t.Errorf("GET: %d %v", status, out)
	}
	for body, code := range map[string]string{
		`{"kind":"codex","mode":"default"}`: "invalid_kind",
		`{"kind":"claude","mode":"bypass"}`: "invalid_mode",
		`{"kind":"claude","mode":"plan"}`:   "invalid_mode",
		`{"kind":"claude"}`:                 "invalid_mode",
		`{`:                                 "invalid_request",
		`{"kind":"` + strings.Repeat("x", cliStartModeBody) + `"}`: "too_large",
	} {
		if status, out := call(http.MethodPut, body); status < 400 || out["code"] != code {
			t.Errorf("%.40s: %d %v", body, status, out)
		}
	}
	if status, _ := call(http.MethodDelete, ""); status != http.StatusMethodNotAllowed {
		t.Errorf("DELETE = %d", status)
	}
	rec := httptest.NewRecorder()
	req := asBrowser(apiRequest(http.MethodGet, cliStartModeRoute, ""))
	req.Header.Set("Sec-Fetch-Site", "cross-site")
	a.handleCLIStartMode(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Errorf("cross-site GET = %d", rec.Code)
	}
}
