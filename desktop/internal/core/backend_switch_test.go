package core

import (
	"context"
	"errors"
	"net/http"
	"os/exec"
	"reflect"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// exitWith is the error of a command that ended with code.
func exitWith(t *testing.T, code int) error {
	t.Helper()
	argv := []string{"/bin/sh", "-c", "exit " + strconv.Itoa(code)}
	if runtime.GOOS == "windows" {
		argv = []string{"cmd", "/c", "exit " + strconv.Itoa(code)}
	}
	return &CommandError{Message: "it said", Err: exec.Command(argv[0], argv[1:]...).Run()}
}

const offeredList = `{"configured":true,"saved":"tmux","backends":[],"switch":{"to":["hc","herdr","evil; rm","tmux"],"back":"zellij"}}`

// switchControl answers `backend list` and `backend switch`, and keeps what
// was run.
func switchControl(list, plan string, planErr error, run string, runErr error) (*ServerControl, *[]string) {
	var ran []string
	return &ServerControl{RunEnv: func(_ context.Context, argv, _ []string) ([]byte, error) {
		cmd := strings.Join(argv, " ")
		cmd = cmd[strings.Index(cmd, "backend "):]
		ran = append(ran, cmd)
		switch {
		case strings.HasPrefix(cmd, "backend list"):
			return []byte(list), nil
		case strings.Contains(cmd, "--dry-run"):
			return []byte(plan), planErr
		}
		return []byte(run), runErr
	}}, &ran
}

func TestBackendOffer(t *testing.T) {
	for list, want := range map[string]BackendOffer{
		offeredList: {Saved: "tmux", SavedName: "tmux", To: []string{"hc", "herdr"}, Back: "zellij", BackName: "Zellij"},
		// A Termote without the command, and one never started.
		`{"configured":true,"saved":"tmux","backends":[]}`:                {To: []string{}},
		`{"configured":false,"backends":[]}`:                              {To: []string{}},
		`usage: termote <command>`:                                        {To: []string{}},
		`{"saved":"hc","switch":{"to":[],"back":"tmux","resume":true}}`:   {Saved: "hc", SavedName: "herdr-core", To: []string{}, Back: "tmux", BackName: "tmux", Resume: true},
		`{"saved":"$(x)","switch":{"to":["hc"],"back":"tmux"}}`:           {To: []string{}},
		`{"saved":"hc","switch":{"to":["herdr","herdr"],"back":"--lan"}}`: {Saved: "hc", SavedName: "herdr-core", To: []string{"herdr"}},
	} {
		s, _ := switchControl(list, "", nil, "", nil)
		if got := s.BackendOffer(context.Background(), WSLTarget("U")); !reflect.DeepEqual(got, want) {
			t.Errorf("%s: %+v", list, got)
		}
	}
}

// Only a backend the CLI offers now is asked for, and its answer and exit
// status tell how it went.
func TestSwitch(t *testing.T) {
	ctx, wsl := context.Background(), WSLTarget("U")
	plan := `{"backend":"hc","from":"tmux","ok":true,"workspaces":2,"tabs":3,"panes":4,"running":[{"workspace":"api","name":"claude","agent":true}]}`
	s, ran := switchControl(offeredList, plan, nil, `{"ok":true}`, nil)
	p, err := s.PlanSwitch(ctx, wsl, "hc")
	if err != nil || p.Panes != 4 || len(p.Running) != 1 {
		t.Fatalf("%+v %v", p, err)
	}
	if a, err := s.Switch(ctx, wsl, "hc", false); err != nil || a.State != SwitchDone {
		t.Fatalf("%+v %v", a, err)
	}
	if want := []string{"backend list --json", "backend switch hc --dry-run --json", "backend switch hc --yes --json"}; !slices.Equal(*ran, want) {
		t.Errorf("ran %q", *ran)
	}
	*ran = nil
	for _, to := range []string{"tmux", "screen", "--lan", ""} {
		if _, err := s.PlanSwitch(ctx, wsl, to); err == nil {
			t.Errorf("planned %q", to)
		}
	}
	if _, err := s.Switch(ctx, wsl, "--lan", false); err == nil || slices.ContainsFunc(*ran, func(c string) bool { return strings.Contains(c, "switch") }) {
		t.Errorf("ran %q", *ran)
	}

	for code, want := range map[int]string{7: SwitchRolledBack, 8: SwitchUnfinished, 3: ""} {
		s, _ = switchControl(offeredList, "", nil, `{"ok":false,"error":"hc did not start: why; last log lines:\nmore","cause":"why"}`, exitWith(t, code))
		a, err := s.Switch(ctx, wsl, "hc", false)
		if a.State != want || (want == "") != (err != nil) || want != "" && a.Message != "why" {
			t.Errorf("exit %d: %+v %v", code, a, err)
		}
	}
	// Without a cause the page's own sentence is enough.
	s, _ = switchControl(offeredList, "", nil, `{"ok":false,"error":"hc did not start"}`, exitWith(t, 7))
	if a, err := s.Switch(ctx, wsl, "hc", false); err != nil || a.State != SwitchRolledBack || a.Message != "" {
		t.Errorf("no cause: %+v %v", a, err)
	}
	s, _ = switchControl(offeredList, `{"ok":false,"error":"sign-in is off"}`, exitWith(t, 3), "", nil)
	if _, err := s.PlanSwitch(ctx, wsl, "hc"); err == nil || err.Error() != "sign-in is off" {
		t.Errorf("refused preview: %v", err)
	}
	s, _ = switchControl(offeredList, `{"backend":"herdr","from":"tmux"}`, nil, "", nil)
	if _, err := s.PlanSwitch(ctx, wsl, "hc"); err == nil {
		t.Error("took a preview of another backend")
	}
}

func TestSwitchConfirmText(t *testing.T) {
	p := SwitchPlan{Backend: "hc", From: "tmux", Workspaces: 2, Tabs: 3, Panes: 4, Install: []string{"x"}}
	for i := range 9 {
		p.Running = append(p.Running, SwitchRunning{Workspace: "a\npi", Name: "claude" + strconv.Itoa(i)})
	}
	wsl := WSLTarget("U")
	for lang, drop := range map[string]string{"en": "every connected device drops for a moment", "vi": "mọi thiết bị đang kết nối sẽ mất kết nối"} {
		got := SwitchConfirmText(lang, wsl, p)
		for _, want := range []string{drop, "herdr-core", "tmux", "• api: claude5", "releases.herdr.dev"} {
			if !strings.Contains(got, want) {
				t.Errorf("%s lacks %q:\n%s", lang, want, got)
			}
		}
		if strings.Contains(got, "claude6") || strings.Contains(got, "%!") {
			t.Errorf("%s:\n%s", lang, got)
		}
		back := SwitchConfirmText(lang, wsl, SwitchPlan{Backend: "tmux", From: "hc", Back: true, Stay: 1})
		resume := SwitchConfirmText(lang, wsl, SwitchPlan{Backend: "hc", From: "tmux", Resume: true, Panes: 1})
		for _, s := range []string{back, resume} {
			if !strings.Contains(s, drop) || strings.Contains(s, "%!") {
				t.Errorf("%s:\n%s", lang, s)
			}
		}
	}
}

// Agents go along only when the user chose it, and the page gets only what it
// has words for.
func TestSwitchAgents(t *testing.T) {
	ctx, wsl := context.Background(), WSLTarget("U")
	plan := `{"backend":"hc","from":"tmux","running":[{"workspace":"api","name":"claude","agent":true,"canMove":true,"tab":"tests"},{"workspace":"api","name":"claude","agent":true,"tab":"tab 2"}],
		"agents":[{"workspace":"a\npi","name":"claude","tab":"te\nsts","state":"moves"},{"workspace":"web","name":"codex","state":"stays","reason":"working"}]}`
	run := `{"ok":true,"agents":[{"workspace":"api","name":"claude","tab":"te\nsts","state":"moved"},{"workspace":"web","name":"codex","state":"stays","reason":"working","command":"codex resume x"},
		{"workspace":"web","name":"x","state":"failed","reason":"<b>"},{"workspace":"web","name":"y","state":"odd"}]}`
	s, ran := switchControl(offeredList, plan, nil, run, nil)
	p, err := s.PlanSwitch(ctx, wsl, "hc")
	if err != nil || p.Movable() != 1 {
		t.Fatalf("%+v %v", p, err)
	}
	for lang, want := range map[string]string{"en": "can come along", "vi": "có thể chuyển theo"} {
		got := SwitchConfirmText(lang, wsl, p)
		if !strings.Contains(got, want) || strings.Count(got, "• api / tests: claude") != 1 || strings.Count(got, "• api / tab 2: claude") != 1 || strings.Contains(got, "codex") || strings.Contains(got, "%!") {
			t.Errorf("%s:\n%s", lang, got)
		}
		p := p
		p.Agents = []SwitchAgent{{Name: "claude", State: "stays", Reason: "windows"}}
		if got := SwitchConfirmText(lang, wsl, p); !strings.Contains(got, "Windows") || strings.Contains(got, want) || strings.Contains(got, "%!") {
			t.Errorf("%s:\n%s", lang, got)
		}
	}
	a, err := s.Switch(ctx, wsl, "hc", true)
	if err != nil || (*ran)[len(*ran)-1] != "backend switch hc --yes --json --agents" || len(a.Agents) != 3 || a.Agents[1].Reason != "working" || a.Agents[2].Reason != "" || a.Agents[0].Tab != "tests" {
		t.Errorf("%+v %v %q", a, err, *ran)
	}
	// One cut short tells what it did too.
	s, _ = switchControl(offeredList, "", nil, `{"ok":false,"error":"e","agents":[{"name":"claude","state":"failed","reason":"no_shell"}]}`, exitWith(t, switchUnfinishedExit))
	if a, err := s.Switch(ctx, wsl, "hc", true); err != nil || a.State != SwitchUnfinished || len(a.Agents) != 1 {
		t.Errorf("unfinished: %+v %v", a, err)
	}
}

func TestProxyBackend(t *testing.T) {
	p, h := newTestProxy(t, nil)
	post := func(body string, hdr map[string]string) (int, string) {
		w := do(h, http.MethodPost, BackendPath, strings.NewReader(body), hdr)
		return w.Code, w.Body.String()
	}
	if c, _ := post(`{"to":"hc"}`, withToken()); c != 503 {
		t.Fatalf("no backend: %d", c)
	}
	p.SetBackend(newFakeBackend(t, "serve"))
	var got []string
	ans, fail := SwitchAnswer{State: SwitchRolledBack, Message: "why"}, error(nil)
	p.BackendOffer = func(context.Context) BackendOffer { return BackendOffer{Saved: "tmux", To: []string{"hc"}} }
	p.SwitchBackend = func(_ context.Context, to string) (SwitchAnswer, error) { got = append(got, to); return ans, fail }
	for _, hdr := range []map[string]string{nil, withToken("Origin", "https://evil.example"), withToken("Sec-Fetch-Site", "cross-site")} {
		if c, _ := post(`{"to":"hc"}`, hdr); c != 403 {
			t.Errorf("%v: %d", hdr, c)
		}
	}
	for _, body := range []string{"", "nope", `{"to":"--lan"}`, `{"to":""}`, `{"to":"hc"}` + strings.Repeat(" ", serverBodyMax)} {
		if c, _ := post(body, withToken()); c != 400 {
			t.Errorf("%.20q: %d", body, c)
		}
	}
	if w := do(h, http.MethodPut, BackendPath, nil, withToken()); w.Code != 405 {
		t.Errorf("PUT: %d", w.Code)
	}
	if len(got) != 0 {
		t.Fatalf("moved on a refusal: %v", got)
	}
	if w := do(h, http.MethodGet, BackendPath, nil, withToken()); w.Code != 200 || !strings.Contains(w.Body.String(), `"to":["hc"]`) {
		t.Errorf("offer: %d %s", w.Code, w.Body)
	}
	if c, b := post(`{"to":"hc"}`, withToken()); c != 200 || !strings.Contains(b, `"state":"rolled_back"`) {
		t.Errorf("%d %s", c, b)
	}
	fail = &ErrBusy{Op: OpUpdate}
	if c, b := post(`{"to":"hc"}`, withToken()); c != 409 || !strings.Contains(b, "busy") {
		t.Errorf("%d %s", c, b)
	}
	fail = errors.New("why\nmore")
	if c, b := post(`{"to":"hc"}`, withToken()); c != 502 || strings.Contains(b, "more") {
		t.Errorf("%d %s", c, b)
	}
}
