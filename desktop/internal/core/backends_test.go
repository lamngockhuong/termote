package core

import (
	"context"
	"errors"
	"io"
	"net/http"
	"os"
	"os/exec"
	"reflect"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"
)

const (
	noBackendJSON = `{"configured":false,"backends":[
{"id":"hc","name":"herdr-core","installed":false,"usable":false,"recommended":true,"install":{"action":"button","command":"termote backend install hc"}},
{"id":"herdr","name":"Herdr","installed":false,"usable":false,"install":{"action":"button","command":"termote backend install herdr"}},
{"id":"tmux","name":"tmux","installed":false,"usable":false,"install":{"action":"command","command":"sudo apt install tmux"}},
{"id":"zellij","name":"Zellij","installed":false,"usable":false,"install":{"action":"none","reason":"no package manager Termote knows has it here","url":"https://zellij.dev"}}]}`
	freshStatus = `{"running":false,"status":"not running"}`
)

// newBackendControl is a control whose target's status is status and whose
// `backend list` answers list; it keeps the argv of each list.
func newBackendControl(status, list string, listErr error) (*ServerControl, *[][]string) {
	var lists [][]string
	return &ServerControl{
		Run: func(context.Context, []string) ([]byte, error) { return []byte(status), nil },
		RunEnv: func(_ context.Context, argv, _ []string) ([]byte, error) {
			lists = append(lists, argv)
			return []byte(list), listErr
		},
		Path: func(context.Context, Target) UserPath { return UserPath{Path: "/home/u/bin:/usr/bin", Full: true} },
	}, &lists
}

func TestBackends(t *testing.T) {
	tg := WSLTarget("Ubuntu")
	s, lists := newBackendControl(freshStatus, noBackendJSON, nil)
	l := s.Backends(context.Background(), tg)
	if l == nil || l.Pick != "" || len(l.Backends) != 4 {
		t.Fatalf("%+v", l)
	}
	if b, ok := l.Find("hc"); !ok || !b.CanInstall() || !b.Recommended {
		t.Fatalf("hc %+v", b)
	}
	if b, _ := l.Find("tmux"); b.CanInstall() || b.Install.Command != "sudo apt install tmux" {
		t.Fatalf("tmux %+v", b)
	}
	// Inside WSL the user's PATH is an argument, never code.
	want := []string{"wsl.exe", "-d", "Ubuntu", "--exec", "/bin/sh", "-lc", wslStartScript, "termote", "/home/u/bin:/usr/bin", "backend", "list", "--json"}
	if !reflect.DeepEqual((*lists)[0], want) {
		t.Fatalf("argv %q", (*lists)[0])
	}

	// Only the ids the app knows are kept, each once; a pick that is not
	// usable is none; a long text is cut.
	s, _ = newBackendControl(freshStatus, `{"pick":"hc","backends":[{"id":"hc","installed":true,"problem":"`+strings.Repeat("x", 900)+`"},
{"id":"--yes","usable":true},{"id":"hc","usable":true},{"id":"screen","usable":true}]}`, nil)
	l = s.Backends(context.Background(), tg)
	if l == nil || len(l.Backends) != 1 || l.Pick != "" || len([]rune(l.Backends[0].Problem)) > backendTextMax {
		t.Fatalf("%+v", l)
	}

	// Started before: its backend is saved, and nothing is even read.
	for _, status := range []string{`{"running":true,"status":"ok"}`, `{"status":"not running","configured":true}`, `{"status":"not running","supervisor":"systemd"}`, ``} {
		s, lists = newBackendControl(status, noBackendJSON, nil)
		if l := s.Backends(context.Background(), tg); l != nil || len(*lists) != 0 {
			t.Fatalf("%s: %+v, ran %q", status, l, *lists)
		}
	}
	// An older Termote, one that is configured after all, and nonsense.
	for _, c := range []struct {
		out string
		err error
	}{
		{"", &CommandError{Message: "unknown command: backend"}},
		{strings.Replace(noBackendJSON, "false", "true", 1), nil},
		{"Termote help", nil},
		{`{"backends":[]}`, nil},
	} {
		s, _ = newBackendControl(freshStatus, c.out, c.err)
		if l := s.Backends(context.Background(), tg); l != nil {
			t.Fatalf("%q: %+v", c.out, l)
		}
	}
	// A CLI that hangs ends with the read's time.
	s, _ = newBackendControl(freshStatus, "", nil)
	s.RunEnv = func(ctx context.Context, _, _ []string) ([]byte, error) {
		<-ctx.Done()
		return nil, ctx.Err()
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	if l := s.Backends(ctx, tg); l != nil {
		t.Fatalf("%+v", l)
	}
}

func TestBackendInstallCommand(t *testing.T) {
	s, _ := newBackendControl(freshStatus, noBackendJSON, nil)
	argv, _, err := s.BackendInstallCommand(context.Background(), WSLTarget("Ubuntu"), "hc")
	if want := []string{"termote", "/home/u/bin:/usr/bin", "backend", "install", "hc", "--yes"}; err != nil || !slices.Equal(argv[len(argv)-6:], want) {
		t.Fatalf("%q %v", argv, err)
	}
	for _, bad := range []string{"", "--yes", "screen", "hc; rm"} {
		if argv, _, err := s.BackendInstallCommand(context.Background(), WSLTarget("Ubuntu"), bad); err == nil {
			t.Fatalf("%q: %q", bad, argv)
		}
	}
}

func usable(id string) BackendState { return BackendState{ID: id, Installed: true, Usable: true} }

func button(id string, recommended bool) BackendState {
	return BackendState{ID: id, Recommended: recommended, Install: &BackendWay{Action: "button"}}
}

// Each state of the offline page has one main button, the other backends
// links or lines behind it.
func TestOfflineOffers(t *testing.T) {
	type offer = offlineOffer
	list := func(pick string, b ...BackendState) *BackendList { return &BackendList{Pick: pick, Backends: b} }
	tmuxByHand := BackendState{ID: "tmux", Install: &BackendWay{Action: "command", Command: "sudo apt install tmux"}}
	for _, c := range []struct {
		name string
		info OfflineInfo
		want []offer
		hand int
	}{
		{"no Termote", OfflineInfo{Missing: true, GOOS: "linux", Default: "hc"}, []offer{
			{OfflineChoice{Termote: true}, "Install Termote"},
			{OfflineChoice{Termote: true, Mux: "herdr"}, "Install Termote with Herdr"},
		}, 0},
		{"no Termote, Windows on ARM", OfflineInfo{Missing: true, GOOS: "windows", Default: "herdr"}, []offer{
			{OfflineChoice{Termote: true}, "Install Termote"},
		}, 0},
		{"no backend", OfflineInfo{GOOS: "linux", Backends: list("", button("hc", true), button("herdr", false), tmuxByHand)}, []offer{
			{OfflineChoice{Mux: "hc", Install: true}, "Install herdr-core and start"},
			{OfflineChoice{Mux: "herdr", Install: true}, "Install Herdr and start"},
		}, 1},
		{"no backend, Windows on ARM", OfflineInfo{GOOS: "windows", Backends: list("", button("herdr", true),
			BackendState{ID: "hc", Install: &BackendWay{Action: "none", Reason: "no build"}}, button("tmux", false))}, []offer{
			{OfflineChoice{Mux: "herdr", Install: true}, "Install Herdr and start"},
			{OfflineChoice{Mux: "tmux", Install: true}, "Install psmux and start"},
		}, 1},
		{"one backend", OfflineInfo{GOOS: "linux", Backends: list("tmux", button("hc", true), usable("tmux"))}, []offer{
			{OfflineChoice{Mux: "tmux"}, "Start Termote"},
			{OfflineChoice{Mux: "hc", Install: true}, "Install herdr-core and start"},
		}, 0},
		{"two backends", OfflineInfo{GOOS: "linux", Backends: list("herdr", usable("hc"), usable("herdr"))}, []offer{
			{OfflineChoice{Mux: "herdr"}, "Start Termote"},
			{OfflineChoice{Mux: "hc"}, "Start with herdr-core"},
		}, 0},
		{"root: nothing the app can install", OfflineInfo{GOOS: "linux", Backends: list("",
			BackendState{ID: "hc", Recommended: true, Install: &BackendWay{Action: "none", Reason: "it is installed for one user, never as root"}}, tmuxByHand)}, nil, 2},
		{"not known", OfflineInfo{GOOS: "linux"}, []offer{{OfflineChoice{}, "Start Termote"}}, 0},
		{"too old", OfflineInfo{Old: true}, nil, 0},
		{"reached", OfflineInfo{Reached: true}, nil, 0},
	} {
		c.info.Target = "Ubuntu"
		if got := offlineOffers("en", c.info, true, true); !slices.Equal(got, c.want) {
			t.Errorf("%s: %+v", c.name, got)
		}
		if got := offlineByHand("en", c.info); len(got) != c.hand {
			t.Errorf("%s: by hand %q", c.name, got)
		}
		if got := offlineOffers("en", c.info, false, false); len(got) != 0 {
			t.Errorf("%s without the app: %+v", c.name, got)
		}
	}
}

var choiceRe = regexp.MustCompile(`<a( class="button")? href="(/desktop/(?:server|install))\?start=1&amp;key=([0-9a-f]{32})">([^<]*)</a>`)

// The page's button and links each have a key of their own that Go knows
// the meaning of; one press uses up all of them, and a key never works on
// the other route.
func TestOfflineChoiceKeys(t *testing.T) {
	p, h := newTestProxy(t, nil)
	s, _ := newBackendControl(freshStatus, noBackendJSON, nil)
	info := OfflineInfo{Target: "WSL: Ubuntu", GOOS: "linux", Distro: "Ubuntu", WSLUp: true, Backends: s.Backends(context.Background(), WSLTarget("Ubuntu"))}
	info.Backends.Backends[2] = usable("tmux")
	info.Backends.Pick = "tmux"
	info.Backends.Backends[3].Install.Reason = "<b>no</b>"
	p.Offline = func() OfflineInfo { return info }
	var installs, starts []OfflineChoice
	p.StartInstall = func(_ context.Context, c OfflineChoice) bool { installs = append(installs, c); return true }
	p.StartServer = func(_ context.Context, c OfflineChoice) bool { starts = append(starts, c); return true }
	page := func() [][]string {
		t.Helper()
		body := do(h, http.MethodGet, "/desktop/offline", nil, nil).Body.String()
		m := choiceRe.FindAllStringSubmatch(body, -1)
		if len(m) != 3 || m[0][1] == "" || m[1][1] != "" || m[2][1] != "" || strings.Contains(body, "<b>no") || !strings.Contains(body, "&lt;b&gt;no") {
			t.Fatalf("%q in %s", m, body)
		}
		return m
	}
	press := func(path, key string) string {
		p.lastInstall.Store(0)
		p.lastServerStart.Store(0)
		return do(h, http.MethodGet, path+"?start=1&mux=zellij&key="+key, nil, nil).Body.String()
	}
	m := page()
	press("/desktop/install", m[0][3]) // Start's key
	press("/desktop/server", m[1][3])  // Install herdr-core's key
	if len(installs)+len(starts) != 0 {
		t.Fatalf("a key on the other route: %v %v", installs, starts)
	}
	if body := press(m[0][2], m[0][3]); !strings.Contains(body, "url=/desktop/server") || !slices.Equal(starts, []OfflineChoice{{Mux: "tmux"}}) {
		t.Fatalf("%v %s", starts, body)
	}
	press(m[1][2], m[1][3])
	press(m[2][2], m[2][3])
	if len(installs) != 0 {
		t.Fatalf("a key of a page already used: %v", installs)
	}
	m = page()
	if body := press(m[2][2], m[2][3]); !strings.Contains(body, "url=/desktop/install") || !slices.Equal(installs, []OfflineChoice{{Mux: "herdr", Install: true}}) {
		t.Fatalf("%v %s", installs, body)
	}
	// Termote went away meanwhile: a key to install a backend alone fits no
	// more.
	m = page()
	info.Missing = true
	if press(m[1][2], m[1][3]); len(installs) != 1 {
		t.Fatalf("%v", installs)
	}
}

// inOrder fails unless page holds each of want after the one before.
func inOrder(t *testing.T, page string, want ...string) {
	t.Helper()
	at := 0
	for _, w := range want {
		i := strings.Index(page[at:], w)
		if i < 0 {
			t.Fatalf("no %s, in this order, in %s", w, page)
		}
		at += i
	}
}

// The offline page has the startup page's rows: WSL, the server, the
// backend.
func TestOfflineBackendRow(t *testing.T) {
	info := OfflineInfo{Target: "WSL: Ubuntu", GOOS: "linux", Distro: "Ubuntu", WSLUp: true, Backends: &BackendList{Backends: []BackendState{button("hc", true)}}}
	inOrder(t, offlinePage("en", info, false), `class="done"`, ">WSL<", ">Ubuntu<", ">Ready<", ">Termote server<", ">Not running<", `class="failed"`, ">Terminals<", ">Not installed<")
	info.Backends = &BackendList{Pick: "hc", Backends: []BackendState{usable("hc")}}
	inOrder(t, offlinePage("en", info, false), ">Termote server<", `class="done"`, ">Terminals<", ">herdr-core<", ">Installed<")
	info.WSLUp, info.Backends = false, nil
	inOrder(t, offlinePage("en", info, false), `class="failed"`, ">WSL<", ">Failed<", ">Termote server<", `class="waiting"`, ">Terminals<")
	info.Distro = ""
	if page := offlinePage("en", info, false); strings.Contains(page, ">WSL<") {
		t.Fatal(page)
	}
}

// A failed install or start offers a retry and the other choices, on the
// page that tells what went wrong.
func TestFailedPageOffersTheChoices(t *testing.T) {
	p, h := newTestProxy(t, nil)
	info := OfflineInfo{Target: "Ubuntu", GOOS: "linux", Backends: &BackendList{Backends: []BackendState{button("hc", true), button("herdr", false)}}}
	p.Offline = func() OfflineInfo { return info }
	p.StartInstall = func(context.Context, OfflineChoice) bool { return true }
	p.StartServer = func(context.Context, OfflineChoice) bool { return true }
	st := InstallStatus{State: InstallFailed, Target: "Ubuntu", Only: true, Mux: "herdr", Backend: "Herdr", BackendFailed: true, Message: "It said:", Lines: []string{"curl: (6) no host"}}
	p.InstallStatus = func() InstallStatus { return st }
	op := ServerOpStatus{State: OpFailed, Action: ActionStart, Target: "Ubuntu", Mux: "hc", Message: "port in use"}
	p.ServerOp = func() ServerOpStatus { return op }
	labels := func(path string, contains ...string) []string {
		t.Helper()
		body := do(h, http.MethodGet, path, nil, nil).Body.String()
		for _, w := range contains {
			if !strings.Contains(body, w) {
				t.Fatalf("no %q in %s", w, body)
			}
		}
		var l []string
		for _, m := range choiceRe.FindAllStringSubmatch(body, -1) {
			l = append(l, m[1]+m[4])
		}
		return l
	}
	if got := labels("/desktop/install", "Herdr was not installed on Ubuntu", "curl: (6) no host"); !slices.Equal(got, []string{` class="button"Try again: Install Herdr and start`, "Install herdr-core and start"}) {
		t.Fatalf("%q", got)
	}
	info.Backends = &BackendList{Pick: "hc", Backends: []BackendState{usable("hc"), button("herdr", false)}}
	if got := labels("/desktop/server", "port in use"); !slices.Equal(got, []string{` class="button"Try again: Start Termote`, "Install Herdr and start"}) {
		t.Fatalf("%q", got)
	}
	// Termote's own install failed: it is still missing.
	info = OfflineInfo{Target: "Ubuntu", Missing: true}
	st = InstallStatus{State: InstallFailed, Target: "Ubuntu", Mux: "herdr", Backend: "Herdr"}
	if got := labels("/desktop/install"); !slices.Equal(got, []string{` class="button"Try again: Install Termote with Herdr`, "Install Termote"}) {
		t.Fatalf("%q", got)
	}
	// A stop that failed offers nothing to start.
	info, op.Action = OfflineInfo{Target: "Ubuntu"}, ActionStop
	if got := labels("/desktop/server"); len(got) != 0 {
		t.Fatalf("%q", got)
	}
}

// A backend's install runs the CLI with a clean environment, tells its
// steps, and why it failed.
func TestRunBackend(t *testing.T) {
	tg := WSLTarget("Ubuntu")
	argv := []string{"termote", "backend", "install", "hc", "--yes"}
	var gotArgv, gotEnviron []string
	var end func() error
	in := NewInstalls()
	in.Environ = func() []string { return []string{"PATH=/bin", "TERMOTE_VERSION=1", "GITHUB_TOKEN=x"} }
	in.Spawn = func(a, e []string, stdin *os.File, out io.Writer) (func() error, error) {
		if stdin != nil {
			t.Error("stdin")
		}
		gotArgv, gotEnviron = a, e
		out.Write([]byte("Installing herdr-core 0.1.23...\n"))
		return end, nil
	}
	end = func() error { return nil }
	if err := in.RunBackend(tg, "hc", argv, nil); !errors.Is(err, errNoInstall) {
		t.Fatalf("without a yes: %v", err)
	}
	// With Termote: never before its own installer ended.
	in.Begin(tg, "")
	if err := in.RunBackend(tg, "hc", argv, nil); !errors.Is(err, errNoInstall) {
		t.Fatalf("before Termote's: %v", err)
	}
	in.Cancel(tg)
	if !in.BeginBackend(tg, "hc") || in.Begin(tg, "") {
		t.Fatal("begin")
	}
	if st := in.Status(tg); !st.Only || st.Backend != "herdr-core" || st.State != InstallConfirming {
		t.Fatalf("%+v", st)
	}
	if err := in.RunBackend(tg, "hc", argv, nil); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(gotArgv, argv) || !slices.Equal(gotEnviron, []string{"PATH=/bin"}) {
		t.Fatalf("%q %q", gotArgv, gotEnviron)
	}
	if st := in.Status(tg); st.State != InstallStarting || !st.BackendReady || st.Lines[0] != "Installing herdr-core 0.1.23..." {
		t.Fatalf("%+v", st)
	}
	in.Finish(tg, "", errors.New("port in use"))
	if st := in.Status(tg); st.State != InstallFailed || st.Message != "port in use" || st.BackendFailed {
		t.Fatalf("%+v", st)
	}

	// Failed: the page shows it once FailBackend said so.
	end = func() error { return errors.New("exit status 6") }
	in.BeginBackend(tg, "hc")
	if err := in.RunBackend(tg, "hc", argv, []string{"A=1"}); err == nil || !slices.Equal(gotEnviron, []string{"A=1"}) {
		t.Fatalf("%v %q", err, gotEnviron)
	}
	if st := in.Status(tg); st.State != InstallBackend || in.BeginBackend(tg, "hc") {
		t.Fatalf("%+v", st)
	}
	in.FailBackend(tg)
	if st := in.Status(tg); st.State != InstallFailed || !st.BackendFailed || !strings.HasPrefix(st.Message, "herdr-core was not installed") {
		t.Fatalf("%+v", st)
	}
	if runtime.GOOS == "windows" {
		return
	}
	// No network has words of its own.
	end = exec.Command("/bin/sh", "-c", "exit 5").Run
	in.BeginBackend(tg, "hc")
	_ = in.RunBackend(tg, "hc", argv, nil)
	in.FailBackend(tg)
	if st := in.Status(tg); !strings.Contains(st.Message, "could not be downloaded") {
		t.Fatalf("%+v", st)
	}
}

// The pages of an install show each step in its row.
func TestInstallPageBackendRows(t *testing.T) {
	for _, c := range []struct {
		st   InstallStatus
		want []string
		not  string
	}{
		{InstallStatus{State: InstallConfirming, Only: true, Backend: "Herdr"}, []string{"Install Herdr on X?", "Waiting for your answer"}, ">Install<"},
		{InstallStatus{State: InstallBackend, Installed: true, Backend: "herdr-core"}, []string{"Installing herdr-core on X", `class="done"`, ">Install<", `class="running"`, ">Terminals<", `class="waiting"`, ">Termote server<"}, ""},
		{InstallStatus{State: InstallStarting, Only: true, Backend: "herdr-core", BackendReady: true}, []string{"Starting Termote on X", ">Terminals<", ">Installed<", ">Termote server<", ">Starting…<"}, ">Install<"},
		{InstallStatus{State: InstallFailed, Installed: true, Backend: "herdr-core", BackendFailed: true}, []string{"herdr-core was not installed on X", ">Install<", ">Installed<", ">Terminals<", ">Failed<", ">Waiting<"}, "http-equiv"},
		{InstallStatus{State: InstallFailed, Only: true, Backend: "herdr-core", BackendReady: true, Message: "m"}, []string{"Termote on X did not start", ">Terminals<", ">Installed<", ">Termote server<", ">Failed<"}, "http-equiv"},
	} {
		c.st.Target = "X"
		page := installPage("en", c.st, "")
		inOrder(t, page, c.want...)
		if c.not != "" && strings.Contains(page, c.not) {
			t.Errorf("%+v: %q in %s", c.st, c.not, page)
		}
	}
}

// The questions name what is installed, where, and what to know of
// herdr-core first.
func TestBackendQuestions(t *testing.T) {
	has := func(s string, want ...string) {
		t.Helper()
		for _, w := range want {
			if !strings.Contains(s, w) {
				t.Fatalf("no %q in %s", w, s)
			}
		}
		if strings.Contains(s, "%!") || strings.Contains(strings.ToLower(s), "multiplexer") {
			t.Fatal(s)
		}
	}
	for _, lang := range []string{"en", "vi"} {
		linger, early := "systemd linger", map[string]string{"en": "early version", "vi": "giai đoạn đầu phát triển"}[lang]
		unsigned := map[string]string{"en": "not signed", "vi": "không có chữ ký"}[lang]
		wsl := installConfirmText(lang, WSLTarget("U"), "windows", "arm64", "")
		has(wsl, "install.sh", "herdr-core", early, unsigned, linger, "~/.local/bin")
		mac := installConfirmText(lang, NativeTarget(""), "darwin", "arm64", "")
		has(mac, "herdr-core", early)
		win := installConfirmText(lang, NativeTarget(""), "windows", "amd64", "")
		has(win, "herdr-core", early, unsigned, `%LOCALAPPDATA%\Programs\herdr-core`)
		if strings.Contains(mac, unsigned) || strings.Contains(mac+win, linger) {
			t.Fatal(mac, win)
		}
		for _, s := range []string{installConfirmText(lang, NativeTarget(""), "windows", "arm64", ""), installConfirmText(lang, NativeTarget(""), "windows", "amd64", "herdr")} {
			has(s, "Herdr", `%USERPROFILE%\.herdr`)
			if strings.Contains(s, "herdr-core") {
				t.Fatal(s)
			}
		}
		has(BackendConfirmText(lang, WSLTarget("U"), button("hc", true)), "herdr-core", "WSL: U", early, linger)
		has(BackendConfirmText(lang, WSLTarget("U"), BackendState{ID: "tmux", Install: &BackendWay{Action: "button", Command: "/opt/brew install tmux"}}), "tmux", "/opt/brew install tmux")
		has(StartWithText(lang, WSLTarget("U"), "herdr"), "Herdr", "WSL: U")
	}
}

// Never started there, but a container's server, or one of the user's own,
// answers `termote status`: the target still has no Termote to join.
func TestNeverStartedBesideAnotherServer(t *testing.T) {
	tg := WSLTarget("Ubuntu")
	for _, via := range []string{"exec", "tcp"} {
		status := `{"running":true,"status":"ok","via":"` + via + `","supervisor":"","configured":false}`
		s, _ := newBackendControl(status, noBackendJSON, nil)
		if s.Backends(context.Background(), tg) == nil {
			t.Errorf("%s: no backends", via)
		}
		s, ran := newBackendControl(status, "", nil)
		s.Wait, s.Poll = time.Millisecond, time.Millisecond
		_, _ = s.DoStart(context.Background(), tg, "hc")
		if len(*ran) != 1 || !strings.HasSuffix(strings.Join((*ran)[0], " "), "start --web=false --mux=hc") {
			t.Errorf("%s: start ran %q", via, *ran)
		}
	}
	// Its own server answers over its socket.
	s, ran := newBackendControl(`{"running":true,"status":"ok","via":"socket"}`, noBackendJSON, nil)
	if _, err := s.DoStart(context.Background(), tg, ""); err != nil || len(*ran) != 0 || s.Backends(context.Background(), tg) != nil {
		t.Errorf("its own server: %v %q", err, *ran)
	}
}

// The page does not send the user to a terminal beside the button that
// spares them one.
func TestOfflinePageNeverStarted(t *testing.T) {
	const said = "[ERROR] no native Termote here: run 'termote start' on this machine first"
	page := offlinePage("en", OfflineInfo{Target: "box", GOOS: "linux", Message: said}, false)
	if strings.Contains(page, "no native Termote") {
		t.Errorf("%s", page)
	}
	page = offlinePage("en", OfflineInfo{Target: "box", GOOS: "linux", Message: "another user holds it"}, false)
	if !strings.Contains(page, "another user holds it") {
		t.Errorf("%s", page)
	}
}
