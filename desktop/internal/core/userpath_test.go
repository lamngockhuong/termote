package core

import (
	"context"
	"errors"
	"os/exec"
	"runtime"
	"slices"
	"strings"
	"testing"
)

func TestParsePathProbe(t *testing.T) {
	for _, c := range []struct {
		out, want string
		ok        bool
	}{
		{"motd\n" + pathMark + "\n/usr/bin:/bin\n" + pathMark + "\nbye\n", "/usr/bin:/bin", true},
		{pathMark + "\r\n/home/u/.nvm/bin:/usr/bin\r\n" + pathMark + "\r\n", "/home/u/.nvm/bin:/usr/bin", true},
		{pathMark + "\n\n" + pathMark + "\n", "", false},
		{pathMark + "\nrelative:dirs\n" + pathMark + "\n", "", false},
		{pathMark + "\n/bin\x1b[0m\n" + pathMark + "\n", "", false},
		{pathMark + "\n/" + strings.Repeat("a", userPathMax) + "\n" + pathMark + "\n", "", false},
		{"/usr/bin\n", "", false},
		{pathMark + "\n/usr/bin\n", "", false},
	} {
		got, ok := parsePathProbe(c.out, pathMark)
		if got != c.want || ok != c.ok {
			t.Errorf("%q: %q %v", c.out, got, ok)
		}
	}
}

func TestShellArgv(t *testing.T) {
	for _, s := range []string{"/bin/bash", "/usr/bin/zsh", "/usr/local/bin/fish", "/bin/sh", "/bin/dash", "/bin/ksh"} {
		if a := shellArgv(s); len(a) != 3 || a[0] != s || a[1] != "-ilc" || a[2] != pathProbe(pathMark) {
			t.Errorf("%s: %q", s, a)
		}
	}
	for _, s := range []string{"", "bash", "/bin/../bin/bash", "/usr/bin/nu", "/bin/tcsh", "/tmp/bash/"} {
		if a := shellArgv(s); a != nil {
			t.Errorf("%q taken: %q", s, a)
		}
	}
}

// fakeShells answers the probes: by argv[0] (or the WSL script), what the
// shell prints, or an error.
type fakeShells struct {
	out   map[string]string
	calls [][]string
}

func (f *fakeShells) run(_ context.Context, argv, env []string) ([]byte, error) {
	f.calls = append(f.calls, argv)
	key := argv[0]
	if key == "wsl.exe" {
		key = "wsl " + argv[5]
	}
	if o, ok := f.out[key]; ok {
		return []byte(o), nil
	}
	return nil, errors.New("no such shell")
}

func probeOut(mark, p string) string { return "hello\n" + mark + "\n" + p + "\n" + mark + "\n" }

func TestPathReaderNative(t *testing.T) {
	f := &fakeShells{out: map[string]string{
		"/bin/zsh": probeOut(pathMark, "/home/u/.nvm/bin:/usr/bin"),
		"/bin/sh":  probeOut(shPathMark, "/usr/bin:/bin"),
	}}
	env := map[string]string{"SHELL": "/bin/zsh"}
	r := &PathReader{Run: f.run, Getenv: func(k string) string { return env[k] }, GOOS: "linux"}
	tg := NativeTarget("termote")
	if got := r.Read(context.Background(), tg); got != (UserPath{Path: "/home/u/.nvm/bin:/usr/bin", Full: true}) {
		t.Fatalf("zsh: %+v", got)
	}
	// A shell the app does not take, or one that prints nothing: /bin/sh.
	for _, sh := range []string{"/usr/bin/nu", "/bin/bash"} {
		env["SHELL"] = sh
		if got := r.Read(context.Background(), tg); got != (UserPath{Path: "/usr/bin:/bin"}) {
			t.Fatalf("%s: %+v", sh, got)
		}
	}
	delete(f.out, "/bin/sh")
	if got := r.Read(context.Background(), tg); got != (UserPath{}) {
		t.Fatalf("nothing answers: %+v", got)
	}
	// Windows reads nothing.
	r.GOOS = "windows"
	f.calls = nil
	if got := r.Read(context.Background(), tg); got != (UserPath{}) || len(f.calls) != 0 {
		t.Fatalf("windows: %+v %v", got, f.calls)
	}
}

// Without $SHELL on macOS the account's shell comes from dscl.
func TestPathReaderMacAccountShell(t *testing.T) {
	f := &fakeShells{out: map[string]string{
		"/usr/bin/dscl": "UserShell: /bin/zsh\n",
		"/bin/zsh":      probeOut(pathMark, "/opt/homebrew/bin:/usr/bin"),
	}}
	r := &PathReader{Run: f.run, Getenv: func(string) string { return "" }, GOOS: "darwin", User: "alice"}
	if got := r.Read(context.Background(), NativeTarget("")); !got.Full || got.Path != "/opt/homebrew/bin:/usr/bin" {
		t.Fatalf("mac: %+v", got)
	}
	if !slices.Equal(f.calls[0], []string{"/usr/bin/dscl", ".", "-read", "/Users/alice", "UserShell"}) {
		t.Fatalf("dscl argv %q", f.calls[0])
	}
	// A user name that would leave /Users: never asked.
	r.User = "../x"
	if s := r.loginShell(context.Background()); s != "" {
		t.Fatalf("odd user: %q", s)
	}
	r.User = "alice"
	delete(f.out, "/usr/bin/dscl")
	if s := r.loginShell(context.Background()); s != "" {
		t.Fatalf("dscl failed: %q", s)
	}
}

func TestPathReaderWSL(t *testing.T) {
	f := &fakeShells{out: map[string]string{"wsl -c": probeOut(pathMark, "/home/u/bin:/usr/bin")}}
	r := &PathReader{Run: f.run, Getenv: func(string) string { return "" }, GOOS: "windows"}
	tg := WSLTarget("Ubuntu")
	if got := r.Read(context.Background(), tg); got != (UserPath{Path: "/home/u/bin:/usr/bin", Full: true}) {
		t.Fatalf("wsl: %+v", got)
	}
	want := []string{"wsl.exe", "-d", "Ubuntu", "--exec", "/bin/sh", "-c", wslPathScript, pathProbe(pathMark), pathProbe(shPathMark)}
	if !slices.Equal(f.calls[0], want) {
		t.Fatalf("argv %q", f.calls[0])
	}
	// The script fell back to /bin/sh -lc: not the user's shell.
	f.out["wsl -c"] = probeOut(shPathMark, "/usr/bin")
	if got := r.Read(context.Background(), tg); got != (UserPath{Path: "/usr/bin"}) {
		t.Fatalf("wsl sh: %+v", got)
	}
	// The script printed nothing: /bin/sh -lc directly.
	delete(f.out, "wsl -c")
	f.out["wsl -lc"] = probeOut(shPathMark, "/bin")
	if got := r.Read(context.Background(), tg); got != (UserPath{Path: "/bin"}) {
		t.Fatalf("wsl fallback: %+v", got)
	}
}

// The WSL script and the probe run in a real /bin/sh.
func TestPathScriptsInRealShell(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("no /bin/sh")
	}
	out, err := runProbe(context.Background(), []string{"/bin/sh", "-c", pathProbe(pathMark)}, []string{"PATH=/usr/bin:/bin"})
	if p, ok := parsePathProbe(string(out), pathMark); err != nil || !ok || p != "/usr/bin:/bin" {
		t.Fatalf("probe: %q %v", out, err)
	}
	// The script parses, and its shell list matches shellNames.
	if out, err := exec.Command("/bin/sh", "-n", "-c", wslPathScript).CombinedOutput(); err != nil {
		t.Fatalf("wsl script: %v %s", err, out)
	}
	for name := range shellNames {
		if !strings.Contains(wslPathScript, name+"|") && !strings.Contains(wslPathScript, "|"+name+")") {
			t.Errorf("%s missing from the WSL script", name)
		}
	}
	// The start script finds $0, sets PATH from $1 and passes the rest.
	out, err = exec.Command("/bin/sh", "-c", wslStartScript, "printenv", "/only/this", "PATH").Output()
	if err != nil || strings.TrimSpace(string(out)) != "/only/this" {
		t.Fatalf("start script: %q %v", out, err)
	}
	if err := exec.Command("/bin/sh", "-c", wslStartScript, "no-such-termote-cmd", "/bin").Run(); err == nil {
		t.Fatal("start script ran a missing command")
	} else if ee, ok := err.(*exec.ExitError); !ok || ee.ExitCode() != 127 {
		t.Fatalf("missing command: %v", err)
	}
}

func TestStartCommand(t *testing.T) {
	argv, env := WSLTarget("Ubuntu").StartCommand("/home/u/bin:/usr/bin", "start", "--web=false")
	want := []string{"wsl.exe", "-d", "Ubuntu", "--exec", "/bin/sh", "-lc", wslStartScript, "termote", "/home/u/bin:/usr/bin", "start", "--web=false"}
	if !slices.Equal(argv, want) || env != nil {
		t.Fatalf("wsl: %q %q", argv, env)
	}
	if argv, _ := WSLTarget("Ubuntu").StartCommand("", "start"); !slices.Equal(argv, WSLTarget("Ubuntu").Command("start")) {
		t.Fatalf("wsl without path: %q", argv)
	}
	argv, _ = NativeTarget("/opt/termote").StartCommand("/usr/bin", "start")
	if !slices.Equal(argv, []string{"/opt/termote", "start"}) {
		t.Fatalf("native: %q", argv)
	}
	got := startEnv([]string{"HOME=/h", "PATH=/short", "TERMOTE_PASS=x", "termote_desktop_termote=y", "LANG=C"}, "/long:/bin")
	if !slices.Equal(got, []string{"HOME=/h", "LANG=C", "PATH=/long:/bin"}) {
		t.Fatalf("env: %q", got)
	}
	if got := startEnv([]string{"Path=C:\\x", "TERMOTE_X=1"}, ""); !slices.Equal(got, []string{"Path=C:\\x"}) {
		t.Fatalf("env without path: %q", got)
	}
}

func TestNewPathReader(t *testing.T) {
	r := NewPathReader()
	if r.Run == nil || r.Getenv == nil || r.GOOS != runtime.GOOS {
		t.Fatalf("%+v", r)
	}
}

// RunCommandEnv gives the command exactly env; runProbe takes the output of
// a shell whose child keeps the pipe open after it ended.
func TestRunCommandEnvAndProbe(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("no /bin/sh")
	}
	out, err := RunCommandEnv(context.Background(), []string{"/bin/sh", "-c", "printenv ONLY"}, []string{"ONLY=this"})
	if err != nil || strings.TrimSpace(string(out)) != "this" {
		t.Fatalf("env: %q %v", out, err)
	}
	out, err = RunCommandInput(context.Background(), []string{"/bin/sh", "-c", "read -r line; printf '%s|%s' \"$line\" \"$ONLY\""}, []string{"ONLY=this"}, []byte("from stdin\n"))
	if err != nil || string(out) != "from stdin|this" {
		t.Fatalf("stdin: %q %v", out, err)
	}
	out, err = runProbe(context.Background(), []string{"/bin/sh", "-c", "echo " + pathMark + "; echo /bin; echo " + pathMark + "; sleep 5 &"}, nil)
	if p, ok := parsePathProbe(string(out), pathMark); err != nil || !ok || p != "/bin" {
		t.Fatalf("probe with a child: %q %v", out, err)
	}
}
