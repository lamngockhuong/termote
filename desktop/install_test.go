package main

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/lamngockhuong/termote/desktop/internal/core"
)

// termoteChoice is the offline page's Install Termote.
var termoteChoice = core.OfflineChoice{Termote: true}

// newInstallDesktop is a desktop whose installer writes lines and ends with
// failed's error, and whose CLI reads a running server.
func newInstallDesktop(t *testing.T, failed error) (*testDesktop, *[][]string) {
	td := newServerDesktop(t)
	var mu sync.Mutex
	var ran [][]string
	td.servers.Run = func(_ context.Context, argv []string) ([]byte, error) {
		mu.Lock()
		ran = append(ran, argv)
		mu.Unlock()
		return []byte(`{"running":true,"status":"ok","version":"2.40.0"}`), nil
	}
	td.installs = core.NewInstalls()
	td.installs.Environ = func() []string { return []string{"TERMOTE_VERSION=1.0.0"} }
	td.installs.Spawn = func(argv, env []string, _ *os.File, out io.Writer) (func() error, error) {
		if slices.ContainsFunc(env, func(kv string) bool { return strings.HasPrefix(kv, "TERMOTE_") }) {
			t.Errorf("env %q", env)
		}
		out.Write([]byte("Termote 2.40.0 is installed\n"))
		return func() error { return failed }, nil
	}
	return td, &ran
}

// After the installer, the app starts the new install (here it already
// answers, so nothing more runs) and the page reads it as done.
func TestInstall(t *testing.T) {
	td, ran := newInstallDesktop(t, nil)
	tg := core.WSLTarget("Other") // not the current target: no check, no refresh
	if !td.installs.Begin(tg, "") {
		t.Fatal("Begin")
	}
	td.install(tg, termoteChoice)
	st := td.installs.Status(tg)
	if st.State != core.InstallDone || st.Lines[0] != "Termote 2.40.0 is installed" {
		t.Fatalf("%+v", st)
	}
	if len(*ran) == 0 || !slices.Contains((*ran)[0], "status") {
		t.Fatalf("the start read no status: %q", *ran)
	}
	if op := td.servers.Op(tg); op.State != core.OpIdle {
		t.Fatalf("the server page keeps the start: %+v", op)
	}
}

// An installer that fails starts nothing.
func TestInstallFails(t *testing.T) {
	td, ran := newInstallDesktop(t, io.ErrUnexpectedEOF)
	tg := core.WSLTarget("Other")
	td.installs.Begin(tg, "")
	td.install(tg, termoteChoice)
	if st := td.installs.Status(tg); st.State != core.InstallFailed || st.Installed {
		t.Fatalf("%+v", st)
	}
	if len(*ran) != 0 {
		t.Fatalf("ran %q", *ran)
	}
}

// The page reads the current target's install; without a target, nothing.
// The offline page's Install is refused without a target, while another
// kind of operation holds the target, and while an install is asked.
func TestInstallFromPageRefused(t *testing.T) {
	td, _ := newInstallDesktop(t, nil)
	cur := td.current().Target
	if !td.isCurrent(cur) || td.isCurrent(core.WSLTarget("Other")) {
		t.Fatal("isCurrent")
	}
	td.installs.Begin(cur, "")
	if st := td.installStatus(); st.State != core.InstallConfirming {
		t.Fatalf("%+v", st)
	}
	if td.startInstallFromPage(context.Background(), termoteChoice) {
		t.Fatal("a second install while one is asked")
	}
	td.installs.Cancel(cur)
	hold, _ := td.gate.Hold(cur.ID, core.OpServer, 0)
	if td.startInstallFromPage(context.Background(), termoteChoice) {
		t.Fatal("install while the server starts")
	}
	hold.Release()
	if td.gate.Busy(cur.ID) != "" {
		t.Fatal("a refused install holds the target")
	}
	td.backend = nil
	if td.startInstallFromPage(context.Background(), termoteChoice) || td.isCurrent(cur) {
		t.Fatal("install without a target")
	}
	if st := td.installStatus(); st.State != core.InstallIdle || st.Target != "" {
		t.Fatalf("%+v", st)
	}
}

// After the install, a target with more than one backend asks which; Cancel
// starts nothing, and the install's page says it did not start.
func TestInstallMuxChoice(t *testing.T) {
	dry := `{"command":"start","port":7680,"mux":"tmux","availableMuxes":["tmux","hc"]}`
	for _, c := range []struct {
		answer int
		want   []string
		state  string
	}{
		// The server never answers here: the start that ran ends failed.
		{0, []string{"start --web=false --mux=hc"}, core.InstallFailed},
		{2, nil, core.InstallFailed},
	} {
		td, starts, asked := newFirstStartDesktop(t, dry, c.answer)
		td.installs = core.NewInstalls()
		td.installs.Spawn = func(_, _ []string, _ *os.File, _ io.Writer) (func() error, error) {
			return func() error { return nil }, nil
		}
		tg := core.WSLTarget("Other")
		td.installs.Begin(tg, "")
		td.install(tg, termoteChoice)
		if len(*asked) != 1 || len((*asked)[0].buttons) != 3 || !slices.Equal(*starts, c.want) {
			t.Fatalf("answer %d: asked %+v, starts %q", c.answer, *asked, *starts)
		}
		if st := td.installs.Status(tg); st.State != c.state || !st.Installed {
			t.Fatalf("answer %d: %+v", c.answer, st)
		}
	}
}

const noBackends = `{"backends":[{"id":"hc","recommended":true,"install":{"action":"button"}},
{"id":"herdr","install":{"action":"button"}},{"id":"zellij","install":{"action":"command","command":"brew install zellij"}}]}`

// newBackendDesktop is newFirstStartDesktop whose target lists its backends
// as list; its backend installers end with failed. It keeps what they ran.
func newBackendDesktop(t *testing.T, list string, failed error, answer int) (td *testDesktop, starts, ran *[]string, asked *[]question) {
	td, starts, asked = newFirstStartDesktop(t, `{}`, answer)
	run := td.servers.RunEnv
	td.servers.RunEnv = func(ctx context.Context, argv, environ []string) ([]byte, error) {
		if i := slices.Index(argv, "backend"); i >= 0 {
			if !slices.Equal(argv[i:], []string{"backend", "list", "--json"}) {
				t.Errorf("ran %q", argv)
			}
			return []byte(list), nil
		}
		return run(ctx, argv, environ)
	}
	var mu sync.Mutex
	ran = &[]string{}
	td.installs = core.NewInstalls()
	td.installs.Spawn = func(argv, _ []string, _ *os.File, _ io.Writer) (func() error, error) {
		what, end := "termote", error(nil)
		if i := slices.Index(argv, "backend"); i >= 0 {
			what, end = strings.Join(argv[i:], " "), failed
		}
		mu.Lock()
		defer mu.Unlock()
		*ran = append(*ran, what)
		return func() error { return end }, nil
	}
	return td, starts, ran, asked
}

// Install Termote brings a backend along only when none is there, the one
// its question named, and starts with it; nothing else is asked.
func TestInstallWithBackend(t *testing.T) {
	const tmuxThere = `{"pick":"tmux","backends":[{"id":"hc","install":{"action":"button"}},{"id":"tmux","installed":true,"usable":true}]}`
	const noWay = `{"backends":[{"id":"hc","install":{"action":"none","reason":"root"}},{"id":"herdr","install":{"action":"button"}}]}`
	for _, c := range []struct {
		name, list, mux string
		failed          error
		ran, starts     []string
	}{
		{"none there", noBackends, "", nil, []string{"termote", "backend install hc --yes"}, []string{"start --web=false --mux=hc"}},
		{"one there", tmuxThere, "", nil, []string{"termote"}, []string{"start --web=false --mux=tmux"}},
		{"Herdr chosen", noBackends, "herdr", nil, []string{"termote", "backend install herdr --yes"}, []string{"start --web=false --mux=herdr"}},
		{"its install fails", noBackends, "", io.ErrUnexpectedEOF, []string{"termote", "backend install hc --yes"}, nil},
		// The question named herdr-core: Herdr is not installed in its place.
		{"no way", noWay, "", nil, []string{"termote"}, nil},
		// Herdr was asked for: start runs with it, or says why not.
		{"Herdr chosen, no list", "", "herdr", nil, []string{"termote"}, []string{"start --web=false --mux=herdr"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			td, starts, ran, asked := newBackendDesktop(t, c.list, c.failed, 0)
			tg := core.WSLTarget("Other")
			td.installs.Begin(tg, c.mux)
			td.install(tg, core.OfflineChoice{Termote: true, Mux: c.mux})
			if !slices.Equal(*ran, c.ran) || !slices.Equal(*starts, c.starts) || len(*asked) != 0 {
				t.Fatalf("ran %q, starts %q, asked %+v", *ran, *starts, *asked)
			}
			// The server never answers here.
			if st := td.installs.Status(tg); st.State != core.InstallFailed || !st.Installed || st.BackendFailed != (c.failed != nil) {
				t.Fatalf("%+v", st)
			}
		})
	}
}

// Install and start asks once, in a native dialog, and installs nothing
// after no; what is there is read again before a failure shows.
func TestInstallBackendFromPage(t *testing.T) {
	offer := func(td *testDesktop) {
		td.offline = core.OfflineInfo{Target: "WSL: Ubuntu", Backends: td.servers.Backends(context.Background(), td.current().Target)}
	}
	hc := core.OfflineChoice{Mux: "hc", Install: true}
	td, _, ran, asked := newBackendDesktop(t, noBackends, nil, 1)
	offer(td)
	if td.startInstallFromPage(context.Background(), hc) || len(*ran) != 0 || td.gate.Busy(td.current().Target.ID) != "" {
		t.Fatalf("no: ran %q", *ran)
	}
	if len(*asked) != 1 || !strings.Contains((*asked)[0].message, "herdr-core") || (*asked)[0].def != 1 {
		t.Fatalf("asked %+v", *asked)
	}
	// One the page did not offer to install is not even asked.
	for _, mux := range []string{"tmux", "zellij"} {
		if td.startInstallFromPage(context.Background(), core.OfflineChoice{Mux: mux, Install: true}) || len(*asked) != 1 {
			t.Fatalf("%s: asked %+v", mux, *asked)
		}
	}

	td, starts, ran, asked := newBackendDesktop(t, noBackends, io.ErrUnexpectedEOF, 0)
	offer(td)
	checks := 0
	origProbe, orig := probeWSL, linkCheck
	t.Cleanup(func() { probeWSL, linkCheck = origProbe, orig })
	probeWSL = func(context.Context, string) error { return io.EOF }
	linkCheck = func(context.Context, *core.Backend) (string, error) {
		checks++
		if st := td.installStatus(); st.State != core.InstallBackend {
			t.Errorf("read again after the failure shows: %+v", st)
		}
		return "", &core.LinkError{NotRunning: true}
	}
	if !td.startInstallFromPage(context.Background(), hc) {
		t.Fatal("not started")
	}
	waitStarts(t, td, starts)
	if len(*asked) != 1 || !slices.Equal(*ran, []string{"backend install hc --yes"}) || len(*starts) != 0 || checks != 1 {
		t.Fatalf("asked %+v, ran %q, starts %q, checks %d", *asked, *ran, *starts, checks)
	}
	if st := td.installStatus(); st.State != core.InstallFailed || !st.BackendFailed || !st.Only {
		t.Fatalf("%+v", st)
	}
	if td.offlineInfo().Backends == nil {
		t.Fatal("the choices were lost")
	}
}

// A target that was never started tells its backends when it cannot be
// reached; a link that failed for another reason, or found no Termote, asks
// nothing.
func TestCheckReadsBackends(t *testing.T) {
	td, _, _, _ := newBackendDesktop(t, noBackends, nil, 0)
	origProbe, orig := probeWSL, linkCheck
	t.Cleanup(func() { probeWSL, linkCheck = origProbe, orig })
	probeWSL = func(context.Context, string) error { return io.EOF }
	for _, c := range []struct {
		err   *core.LinkError
		reads bool
		up    bool
	}{
		{&core.LinkError{NotRunning: true}, true, true},
		{&core.LinkError{Missing: true}, false, true},
		{&core.LinkError{Timeout: true}, false, false},
	} {
		linkCheck = func(context.Context, *core.Backend) (string, error) { return "", c.err }
		b, seq := td.beginConnect()
		_ = td.check(context.Background(), b, seq)
		if info := td.offlineInfo(); (info.Backends != nil) != c.reads || info.WSLUp != c.up || info.Distro != "Ubuntu" {
			t.Fatalf("%+v: %+v", c.err, info)
		}
	}
	td.bg.Wait()
}

// The same from what the CLI writes on a machine where Termote was never
// started, through the link the app runs, for this computer and for WSL.
func TestCheckNeverStarted(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("needs /bin/sh")
	}
	msgs, err := os.ReadFile("internal/core/cli_messages.txt")
	if err != nil {
		t.Fatal(err)
	}
	_, said, _ := strings.Cut(string(msgs), "\ndesktop-link-never-started: ")
	said, _, ok := strings.Cut(said, "\n")
	if !ok || said == "" {
		t.Fatal("cli_messages.txt lacks the text")
	}
	origProbe := probeWSL
	t.Cleanup(func() { probeWSL = origProbe })
	probeWSL = func(context.Context, string) error { return io.EOF }
	for _, tg := range []core.Target{core.NativeTarget("termote"), core.WSLTarget("Ubuntu")} {
		td, _, _, _ := newBackendDesktop(t, noBackends, nil, 0)
		link := core.NewLink([]string{"/bin/sh", "-c", `echo "[ERROR] $1: run it" >&2; exit 1`, "sh", said}, nil)
		link.Shell = tg.Distro != ""
		b := core.NewBackend(tg, link, core.OpenCookieStore(filepath.Join(t.TempDir(), "cookies.json")))
		t.Cleanup(b.Close)
		td.backend = b
		cur, seq := td.beginConnect()
		if err := td.check(context.Background(), cur, seq); core.FailKind(err) != core.FailNotRunning {
			t.Errorf("%s: %v is %s", tg.ID, err, core.FailKind(err))
		}
		if info := td.offlineInfo(); info.Backends == nil || info.Missing || tg.Distro != "" && !info.WSLUp {
			t.Errorf("%s: %+v", tg.ID, info)
		}
		td.bg.Wait()
	}
}
