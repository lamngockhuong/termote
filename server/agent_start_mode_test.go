package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// asBrowser makes req come from a browser signed in with the password, a
// request canGrant lets through.
func asBrowser(req *http.Request) *http.Request {
	return req.WithContext(withAuth(req.Context(), authInfo{Kind: authSession, Role: roleFull}))
}

func TestAgentModeArgs(t *testing.T) {
	for _, c := range []struct {
		kind, mode, want, name string
	}{
		{"claude", "", "--permission-mode manual", "default"},
		{"claude", "default", "--permission-mode manual", "default"},
		{"codex", "", "", "default"},
		{"codex", "default", "", "default"},
		{"opencode", "default", "", "default"},
		{"claude", "acceptEdits", "--permission-mode acceptEdits", "acceptEdits"},
		{"claude", "plan", "--permission-mode plan", "plan"},
		{"claude", "auto", "--permission-mode auto", "auto"},
		{"claude", "bypass", "--dangerously-skip-permissions", "bypass"},
		{"codex", "read-only", "-s read-only", "read-only"},
		{"codex", "workspace-write", "-s workspace-write -a on-request", "workspace-write"},
		{"codex", "bypass", "--dangerously-bypass-approvals-and-sandbox", "bypass"},
		{"opencode", "auto", "--auto", "auto"},
	} {
		args, name, err := agentModeArgs(c.kind, c.mode)
		if err != nil || strings.Join(args, " ") != c.want || name != c.name {
			t.Errorf("%s %q = %q %q %v", c.kind, c.mode, args, name, err)
		}
	}
	for _, c := range [][2]string{{"claude", "--foo"}, {"claude", "bypassPermissions"}, {"opencode", "bypass"}, {"codex", "plan"}, {"bash", "default"}} {
		if _, _, err := agentModeArgs(c[0], c[1]); err != errInvalidAgentMode {
			t.Errorf("%s %q: %v", c[0], c[1], err)
		}
	}
	// The table's flags are a copy: changing them changes no later start.
	args, _, _ := agentModeArgs("claude", "plan")
	args[1] = "bypassPermissions"
	if again, _, _ := agentModeArgs("claude", "plan"); again[1] != "plan" {
		t.Errorf("the table changed: %q", again)
	}
	for kind, modes := range agentModeFlags {
		for mode := range modes {
			loosens := modeLoosens(kind, mode)
			if want := mode != "default" && mode != "plan" && mode != "read-only"; loosens != want {
				t.Errorf("%s %s loosens = %v", kind, mode, loosens)
			}
		}
	}
}

// A mode's flags come after the server's arguments and before the prompt's
// words, each quoted for the shell; the answer names the mode.
func TestShellAgentStartMode(t *testing.T) {
	for _, c := range []struct {
		kind, shell, body, want string
	}{
		{"claude", "bash", `{"kind":"claude","mode":"bypass"}`, "claude '--dangerously-skip-permissions'"},
		{"claude", "fish", `{"kind":"claude","mode":"plan","prompt":"go"}`, "claude '--permission-mode' 'plan' -- (command cat -- "},
		{"claude", "pwsh", `{"kind":"claude","mode":"acceptEdits"}`, "claude '--permission-mode' 'acceptEdits'"},
		{"codex", "zsh", `{"kind":"codex","mode":"workspace-write"}`, "codex '--no-daemon' '-s' 'workspace-write' '-a' 'on-request'"},
		{"opencode", "bash", `{"kind":"opencode","mode":"auto"}`, "opencode '--session' 'ses_"},
	} {
		t.Run(c.kind+" "+c.shell, func(t *testing.T) {
			if c.kind == "codex" && !codexProcSupported {
				t.Skip("no Codex start on this OS")
			}
			useStartPromptDir(t, "start-prompts")
			h, _, f := shellStartAPI(t)
			f.shell = c.shell
			rec := serve(h, asBrowser(apiRequest(http.MethodPost, shellStartPath, c.body)))
			out := decodeBody(t, rec)
			if rec.Code != http.StatusOK || out["mode"] == "default" || out["mode"] == nil {
				t.Fatalf("POST = %d %v", rec.Code, out)
			}
			typed := f.typedLines()
			if len(typed) != 1 || !strings.HasPrefix(typed[0], shellStartPane+" "+c.want) {
				t.Fatalf("typed %q, want %q", typed, c.want)
			}
			if c.kind == "opencode" && !strings.HasSuffix(typed[0], "'--auto'") {
				t.Errorf("typed %q", typed[0])
			}
		})
	}
}

// A mode a kind does not have is refused before anything is typed.
func TestShellAgentStartInvalidMode(t *testing.T) {
	h, _, f := shellStartAPI(t)
	for _, body := range []string{
		`{"kind":"claude","mode":"--foo"}`, `{"kind":"opencode","mode":"bypass"}`,
		`{"kind":"codex","mode":"plan"}`, `{"kind":"claude","mode":"bypassPermissions"}`,
	} {
		rec := serve(h, asBrowser(apiRequest(http.MethodPost, shellStartPath, body)))
		if code, _ := decodeBody(t, rec)["code"].(string); rec.Code != http.StatusBadRequest || code != "invalid_mode" {
			t.Errorf("%s: %d %q", body, rec.Code, code)
		}
	}
	if typed := f.typedLines(); len(typed) != 0 || len(f.interrupts) != 0 {
		t.Errorf("typed %q, interrupts %q", typed, f.interrupts)
	}
}

// A mode that loosens is the user's: the CLI's socket, Basic auth, another
// Termote's CLI over the bridge and a server without sign-in are refused;
// a mode that does not loosen goes through from the CLI.
func TestShellAgentStartModeRefusedToCLI(t *testing.T) {
	body := `{"kind":"claude","mode":"bypass"}`
	for name, req := range map[string]*http.Request{
		"local socket": onLocalSocket(apiRequest(http.MethodPost, shellStartPath, body)),
		"basic": func() *http.Request {
			r := apiRequest(http.MethodPost, shellStartPath, body)
			return r.WithContext(withAuth(r.Context(), authInfo{Kind: authBasic, Role: roleFull}))
		}(),
		"bridge cli": func() *http.Request {
			r := onBridge(apiRequest(http.MethodPost, shellStartPath, body))
			return r.WithContext(withAuth(r.Context(), authInfo{Kind: authMachine, Role: roleFull, OriginAuth: "socket"}))
		}(),
		"no sign-in": apiRequest(http.MethodPost, shellStartPath, body),
		"view-only device": func() *http.Request {
			r := apiRequest(http.MethodPost, shellStartPath, body)
			return r.WithContext(withAuth(r.Context(), authInfo{Kind: authDevice, Role: roleView, DeviceID: "d"}))
		}(),
	} {
		t.Run(name, func(t *testing.T) {
			h, _, f := shellStartAPI(t)
			rec := serve(h, req)
			code, _ := decodeBody(t, rec)["code"].(string)
			want := "mode_refused"
			if name == "view-only device" {
				want = "view_only"
			}
			if rec.Code != http.StatusForbidden || code != want {
				t.Errorf("POST = %d %q", rec.Code, code)
			}
			if typed := f.typedLines(); len(typed) != 0 || len(f.interrupts) != 0 {
				t.Errorf("typed %q", typed)
			}
		})
	}
	h, _, f := shellStartAPI(t)
	rec := serve(h, onLocalSocket(apiRequest(http.MethodPost, shellStartPath, `{"kind":"claude","mode":"plan"}`)))
	if out := decodeBody(t, rec); rec.Code != http.StatusOK || out["mode"] != "plan" {
		t.Fatalf("plan from the CLI = %d %v", rec.Code, out)
	}
	if typed := f.typedLines(); len(typed) != 1 || !strings.Contains(typed[0], "'--permission-mode' 'plan'") {
		t.Errorf("typed %q", typed)
	}
}

// A start with a mode takes Termote's own line on Herdr too, never
// agent.start, whose quoting is not safe in every shell.
func TestAgentStartModeOnHerdr(t *testing.T) {
	f := newFakeHerdr(t)
	f.mu.Lock()
	f.procs = map[string]any{startPane: fakeProcessInfo(startPane, 100, 100, fakeProc(100, "fish", "fish"))}
	f.mu.Unlock()
	h, _ := startHandler(t, f)
	setShellStartProc(t, "")
	status, code, body := postStart(t, h, `{"kind":"claude","mode":"plan"}`)
	if status != http.StatusOK || body["mode"] != "plan" {
		t.Fatalf("POST = %d %q %v", status, code, body)
	}
	calls := startCalls(f)
	if slices.Contains(calls, "agent.start") ||
		!slices.ContainsFunc(calls, func(s string) bool { return strings.HasPrefix(s, "pane.send_text claude '--permission-mode' 'plan'") }) {
		t.Errorf("calls = %q", calls)
	}
	// Claude Code without a mode: default, its manual mode named on
	// Termote's own line, so the account's own default (auto for some) never
	// applies.
	f2 := newFakeHerdr(t)
	f2.mu.Lock()
	f2.procs = map[string]any{startPane: fakeProcessInfo(startPane, 100, 100, fakeProc(100, "fish", "fish"))}
	f2.mu.Unlock()
	h2, _ := startHandler(t, f2)
	if status, _, body := postStart(t, h2, `{"kind":"claude"}`); status != http.StatusOK || body["mode"] != "default" || body["extraFlags"] != 0.0 {
		t.Fatalf("POST = %d %v", status, body)
	}
	if calls := startCalls(f2); slices.Contains(calls, "agent.start") ||
		!slices.ContainsFunc(calls, func(s string) bool { return strings.HasPrefix(s, "pane.send_text claude '--permission-mode' 'manual'") }) {
		t.Errorf("calls = %q", calls)
	}
	// OpenCode's default adds no flag: Herdr's agent.start as before.
	f3 := newFakeHerdr(t)
	h3, _ := startHandler(t, f3)
	if status, _, body := postStart(t, h3, `{"kind":"opencode"}`); status != http.StatusOK || body["mode"] != "default" {
		t.Fatalf("POST = %d %v", status, body)
	}
	if !slices.Contains(startCalls(f3), "agent.start") {
		t.Errorf("calls = %q", startCalls(f3))
	}
}

// useStartFlags gives a a store in a temporary dir holding flags.
func useStartFlags(t *testing.T, a *agentAPI, flags map[string][]string) *agentStartFlagsStore {
	t.Helper()
	s, err := newAgentStartFlagsStore(filepath.Join(t.TempDir(), "agent-start-flags"))
	if err != nil {
		t.Fatal(err)
	}
	for kind, f := range flags {
		if _, err := s.put(kind, f, 0); err != nil {
			t.Fatal(err)
		}
	}
	a.startFlags = s
	return s
}

// The extra flags come after the mode's, for a start from a browser; the
// CLI's start never takes them, and noExtraFlags leaves them out.
func TestShellAgentStartExtraFlags(t *testing.T) {
	for _, c := range []struct {
		name string
		req  func(string) *http.Request
		body string
		want string
		n    float64
	}{
		{"browser", func(b string) *http.Request { return asBrowser(apiRequest(http.MethodPost, shellStartPath, b)) },
			`{"kind":"claude","mode":"plan"}`, "claude '--permission-mode' 'plan' '--model=opus' '--effort=high'", 2},
		{"browser without extra flags", func(b string) *http.Request { return asBrowser(apiRequest(http.MethodPost, shellStartPath, b)) },
			`{"kind":"claude","noExtraFlags":true}`, "claude '--permission-mode' 'manual'", 0},
		{"cli", func(b string) *http.Request { return onLocalSocket(apiRequest(http.MethodPost, shellStartPath, b)) },
			`{"kind":"claude"}`, "claude '--permission-mode' 'manual'", 0},
		{"browser in default", func(b string) *http.Request { return asBrowser(apiRequest(http.MethodPost, shellStartPath, b)) },
			`{"kind":"claude"}`, "claude '--permission-mode' 'manual' '--model=opus' '--effort=high'", 2},
	} {
		t.Run(c.name, func(t *testing.T) {
			h, a, f := shellStartAPI(t)
			useStartFlags(t, a, map[string][]string{"claude": {"--model=opus", "--effort=high"}})
			rec := serve(h, c.req(c.body))
			out := decodeBody(t, rec)
			if rec.Code != http.StatusOK || out["extraFlags"] != c.n {
				t.Fatalf("POST = %d %v", rec.Code, out)
			}
			if typed := f.typedLines(); len(typed) != 1 || typed[0] != shellStartPane+" "+c.want {
				t.Errorf("typed %q, want %q", typed, c.want)
			}
		})
	}
}

// A list edited by hand to hold a refused flag is dropped whole at the
// start; a file a newer Termote wrote gives no flag either.
func TestShellAgentStartExtraFlagsEditedByHand(t *testing.T) {
	for name, file := range map[string]string{
		"refused flag": `{"v":1,"kinds":{"claude":{"flags":["--model=opus","--dangerously-skip-permissions"],"version":3}}}`,
		"bad token":    `{"v":1,"kinds":{"claude":{"flags":["--model","$(x)"],"version":3}}}`,
		"newer format": `{"v":2,"kinds":{"claude":{"flags":["--model=opus"],"version":3}}}`,
		"corrupt":      `{"v":1,`,
	} {
		t.Run(name, func(t *testing.T) {
			h, a, f := shellStartAPI(t)
			s := useStartFlags(t, a, nil)
			if err := os.WriteFile(s.path(), []byte(file), 0o600); err != nil {
				t.Fatal(err)
			}
			rec := serve(h, asBrowser(apiRequest(http.MethodPost, shellStartPath, `{"kind":"claude"}`)))
			if rec.Code != http.StatusOK {
				t.Fatalf("POST = %d", rec.Code)
			}
			if typed := f.typedLines(); len(typed) != 1 || typed[0] != shellStartPane+" claude '--permission-mode' 'manual'" {
				t.Errorf("typed %q", typed)
			}
		})
	}
}

func TestCheckStartFlags(t *testing.T) {
	for _, c := range []struct {
		kind  string
		flags []string
	}{
		{"claude", nil},
		{"claude", []string{"--model=opus", "--effort=high", "--append-system-prompt=be/brief:ok,yes@home+1", "--verbose"}},
		{"codex", []string{"--model=gpt-5"}},
		{"opencode", []string{"--log-level=warn"}},
	} {
		if bad := checkStartFlags(c.kind, c.flags); bad != nil {
			t.Errorf("%s %q refused: %v %d", c.kind, c.flags, bad.msg, bad.index)
		}
	}
	many := make([]string, maxStartFlags+1)
	for i := range many {
		many[i] = "--verbose"
	}
	for _, c := range []struct {
		kind  string
		flags []string
		index int
	}{
		{"claude", []string{"a b"}, 0},
		{"claude", []string{"--x", "x&y"}, 1},
		{"claude", []string{"--x=%PATH%"}, 0},
		{"claude", []string{"--"}, 0},
		{"claude", []string{"--x", "@x"}, 1},
		{"claude", []string{"--x", "~/x"}, 1},
		{"codex", []string{"exec"}, 0},
		// A word after a flag picks a subcommand, a prompt or a directory
		{"claude", []string{"--model", "sonnet"}, 1},
		{"claude", []string{"--verbose", "mcp", "add", "x", "/tmp/x.sh"}, 1},
		{"codex", []string{"--model=gpt-5", "sandbox"}, 1},
		{"opencode", []string{"--log-level=warn", "serve"}, 1},
		{"opencode", []string{"--log-level=warn", "/tmp"}, 1},
		{"claude", []string{"--agents=/tmp/a.json"}, 0},
		{"claude", []string{"--agent=x"}, 0},
		{"claude", []string{"--chrome"}, 0},
		{"claude", []string{"--debug-file=/tmp/x"}, 0},
		{"codex", []string{"--search"}, 0},
		{"claude", []string{"--dangerously-skip-permissions"}, 0},
		{"claude", []string{"--permission-mode=plan"}, 0},
		{"claude", []string{"--permission"}, 0}, // abbreviates --permission-mode
		{"claude", []string{"--settings=x"}, 0},
		{"claude", []string{"--verbose", "-pc"}, 1},
		{"codex", []string{"-c", "x=y"}, 0},
		{"codex", []string{"-sread-only"}, 0},
		{"codex", []string{"--full-auto"}, 0},
		{"codex", []string{"--no-daemon"}, 0},
		{"opencode", []string{"--auto"}, 0},
		{"opencode", []string{"--yolo"}, 0},
		{"opencode", []string{"--dangerously-skip-permissions=true"}, 0},
		{"codex", []string{"--not-so-yolo"}, 0},
		{"opencode", []string{"--session=ses_x"}, 0},
		{"claude", many, maxStartFlags},
		{"gemini", []string{"--x"}, -1},
	} {
		bad := checkStartFlags(c.kind, c.flags)
		if bad == nil || bad.code != "invalid_flag" || bad.index != c.index {
			t.Errorf("%s %q: %+v", c.kind, c.flags, bad)
		}
	}
}

// putFlags sends a PUT of the extra flags through req's way in.
func putFlags(t *testing.T, a *agentAPI, wrap func(*http.Request) *http.Request, body string) (int, map[string]any) {
	t.Helper()
	req := wrap(apiRequest(http.MethodPut, agentStartFlagsRoute, body))
	rec := httptest.NewRecorder()
	a.handleStartFlags(rec, req)
	return rec.Code, decodeBody(t, rec)
}

// Only the desktop app, signed in as a full client, changes the flags;
// everywhere else the route does not exist.
func TestAgentStartFlagsPut(t *testing.T) {
	_, a, _ := shellStartAPI(t)
	s := useStartFlags(t, a, nil)
	body := `{"kind":"claude","flags":["--model=opus"],"version":0}`
	desktopAs := func(kind authKind, role role) func(*http.Request) *http.Request {
		return func(r *http.Request) *http.Request {
			r = onDesktop(r)
			return r.WithContext(withAuth(r.Context(), authInfo{Kind: kind, Role: role, DeviceID: "d"}))
		}
	}
	for name, c := range map[string]struct {
		wrap   func(*http.Request) *http.Request
		status int
	}{
		"tcp browser":       {asBrowser, http.StatusNotFound},
		"local socket":      {onLocalSocket, http.StatusNotFound},
		"bridge":            {func(r *http.Request) *http.Request { return onBridge(r) }, http.StatusNotFound},
		"desktop, no auth":  {onDesktop, http.StatusNotFound},
		"desktop, view":     {desktopAs(authDevice, roleView), http.StatusForbidden},
		"desktop, basic":    {desktopAs(authBasic, roleFull), http.StatusNotFound},
		"desktop, full dev": {desktopAs(authDevice, roleFull), http.StatusOK},
	} {
		t.Run(name, func(t *testing.T) {
			status, out := putFlags(t, a, c.wrap, body)
			if status != c.status {
				t.Errorf("PUT = %d %v", status, out)
			}
		})
	}
	// Saved once, by the full device: version 1, the file holds the list.
	if got := s.forStart("claude"); !slices.Equal(got, []string{"--model=opus"}) {
		t.Errorf("saved %q", got)
	}
	full := desktopAs(authSession, roleFull)
	if status, out := putFlags(t, a, full, body); status != http.StatusConflict || out["code"] != "flags_conflict" {
		t.Errorf("stale version: %d %v", status, out)
	}
	if status, out := putFlags(t, a, full, `{"kind":"claude","flags":["--model","--dangerously-skip-permissions"],"version":1}`); status != http.StatusBadRequest ||
		out["code"] != "invalid_flag" || out["index"] != 1.0 {
		t.Errorf("refused flag: %d %v", status, out)
	}
	if status, out := putFlags(t, a, full, `{"kind":"bash","flags":[],"version":0}`); status != http.StatusBadRequest || out["code"] != "invalid_kind" {
		t.Errorf("bad kind: %d %v", status, out)
	}
	if status, out := putFlags(t, a, full, `{"kind":"claude","flags":[],"version":1}`); status != http.StatusOK || out["version"] != 2.0 {
		t.Errorf("clear: %d %v", status, out)
	}
	// A file that cannot be read is never written over.
	if err := os.WriteFile(s.path(), []byte(`{"v":9,"kinds":{}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if status, out := putFlags(t, a, full, `{"kind":"claude","flags":[],"version":2}`); status != http.StatusConflict || out["code"] != "flags_unreadable" {
		t.Errorf("newer file: %d %v", status, out)
	}
	if b, _ := os.ReadFile(s.path()); string(b) != `{"v":9,"kinds":{}}` {
		t.Errorf("file = %s", b)
	}
}

// GET gives the tokens to a request canGrant lets through, only how many
// there are to the CLI; a view-only client gets nothing.
func TestAgentStartFlagsGet(t *testing.T) {
	_, a, _ := shellStartAPI(t)
	useStartFlags(t, a, map[string][]string{"codex": {"--model=gpt-5", "--oss"}})
	get := func(wrap func(*http.Request) *http.Request) (int, map[string]any) {
		rec := httptest.NewRecorder()
		a.handleStartFlags(rec, wrap(apiRequest(http.MethodGet, agentStartFlagsRoute, "")))
		return rec.Code, decodeBody(t, rec)
	}
	status, out := get(asBrowser)
	codex, _ := out["kinds"].(map[string]any)["codex"].(map[string]any)
	if status != http.StatusOK || codex["count"] != 2.0 || codex["version"] != 1.0 || len(codex["flags"].([]any)) != 2 || out["editable"] != false {
		t.Fatalf("browser GET = %d %v", status, out)
	}
	status, out = get(onLocalSocket)
	codex, _ = out["kinds"].(map[string]any)["codex"].(map[string]any)
	if status != http.StatusOK || codex["count"] != 2.0 || codex["flags"] != nil {
		t.Errorf("CLI GET = %d %v", status, out)
	}
	status, _ = get(func(r *http.Request) *http.Request {
		return r.WithContext(withAuth(r.Context(), authInfo{Kind: authDevice, Role: roleView, DeviceID: "d"}))
	})
	if status != http.StatusForbidden {
		t.Errorf("view-only GET = %d", status)
	}
}

// The snapshot offers the modes that loosen only to a client the start and
// resume routes would let pick one.
func TestSnapshotCapsAgentStartLoosen(t *testing.T) {
	h, _, _ := shellStartAPI(t)
	read := func(req *http.Request) Caps {
		t.Helper()
		rec := serve(h, req)
		var snap Snapshot
		if rec.Code != http.StatusOK || json.Unmarshal(rec.Body.Bytes(), &snap) != nil {
			t.Fatalf("snapshot = %d %s", rec.Code, rec.Body.String())
		}
		return snap.Caps
	}
	get := func() *http.Request { return apiRequest(http.MethodGet, "/api/mux/snapshot", "") }
	if c := read(asBrowser(get())); !c.AgentStartModes || !c.AgentStartLoosen {
		t.Errorf("browser: %v %v", c.AgentStartModes, c.AgentStartLoosen)
	}
	if c := read(get()); !c.AgentStartModes || c.AgentStartLoosen {
		t.Errorf("no sign-in: %v %v", c.AgentStartModes, c.AgentStartLoosen)
	}
}
