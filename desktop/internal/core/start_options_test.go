package core

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// fakeOptionsCLI is a target's Termote with saved options: start and
// restart, with --dry-run --json, and status.
type fakeOptionsCLI struct {
	mu      sync.Mutex
	saved   StartOptionsInfo
	running bool
	// old: a Termote without --dry-run.
	old bool
	// refuse: every command with flags refuses, before anything changes.
	refuse string
	// failAfter: the real command saves the options, then fails with it
	// and the server stays down.
	failAfter string
	// neverUp: the server does not come back after a change.
	neverUp bool
	// restoreFails: the rollback (restart with every option) fails too.
	restoreFails string
	calls        []string
	envs         [][]string
	// noStdin: a Termote without --password-stdin.
	noStdin bool
	// stdins are what each command run through runInput read (nil for
	// the others).
	stdins [][]byte
}

func newFakeOptions() *fakeOptionsCLI {
	return &fakeOptionsCLI{running: true, saved: StartOptionsInfo{
		User: "admin", Port: 7680, Web: true, Mux: "tmux", HasSavedConfig: true, HasService: true,
		AllowHosts: []string{"a.lan"}, AllowPaths: []string{}, AllowLocalUsers: []string{},
	}}
}

// apply reads flags onto o, as start's parser and mergeSaved do.
func applyFlags(o StartOptionsInfo, flags []string) StartOptionsInfo {
	o.AllowHosts = slices.Clone(o.AllowHosts)
	o.AllowPaths = slices.Clone(o.AllowPaths)
	o.AllowLocalUsers = slices.Clone(o.AllowLocalUsers)
	for _, f := range flags {
		name, v, _ := strings.Cut(strings.TrimPrefix(f, "--"), "=")
		b := v == "true"
		switch name {
		case "port":
			o.Port, _ = strconv.Atoi(v)
		case "web":
			o.Web = b
		case "lan":
			o.LAN = b
		case "no-auth":
			o.NoAuth = b
		case "mux":
			o.Mux = v
		case "tailscale":
			o.Tailscale = v
		case "no-tailscale":
			o.Tailscale = ""
		case "cloudflare":
			o.Cloudflare = v
		case "no-cloudflare":
			o.Cloudflare = ""
		case "proxy-client-header":
			o.ProxyClientHeader = v
		case "no-proxy-client-header":
			o.ProxyClientHeader = ""
		case "allow-herdr-no-auth":
			o.AllowHerdrNoAuth = b
		case "allow-hc-no-auth":
			o.AllowHcNoAuth = b
		case "user":
			o.User = v
		case "allow-host":
			o.AllowHosts = append(o.AllowHosts, v)
		case "remove-host":
			o.AllowHosts = slices.DeleteFunc(o.AllowHosts, func(h string) bool { return h == v })
		case "allow-path":
			o.AllowPaths = append(o.AllowPaths, v)
		case "remove-path":
			o.AllowPaths = slices.DeleteFunc(o.AllowPaths, func(h string) bool { return h == v })
		case "allow-local-user":
			o.AllowLocalUsers = append(o.AllowLocalUsers, v)
		case "remove-local-user":
			o.AllowLocalUsers = slices.DeleteFunc(o.AllowLocalUsers, func(h string) bool { return h == v })
		}
	}
	return o
}

func (f *fakeOptionsCLI) run(ctx context.Context, argv []string) ([]byte, error) {
	return f.runEnv(ctx, argv, nil)
}

func (f *fakeOptionsCLI) runEnv(_ context.Context, argv, env []string) ([]byte, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	args := argv[1:]
	if strings.Join(args, " ") == "status --json --no-probe" {
		running := f.running
		return []byte(`{"running":` + strconv.FormatBool(running) + `,"status":"` + map[bool]string{true: "ok", false: "down"}[running] +
			`","port":` + strconv.Itoa(f.saved.Port) + `,"web":` + strconv.FormatBool(f.saved.Web) + `}`), nil
	}
	f.calls = append(f.calls, strings.Join(args, " "))
	f.envs = append(f.envs, env)
	cmd, flags := args[0], args[1:]
	dry := len(flags) >= 2 && flags[0] == "--dry-run" && flags[1] == "--json"
	if dry {
		flags = flags[2:]
	}
	fail := func(msg string) error {
		return &CommandError{Message: msg, Stderr: "[ERROR] " + msg + "\n"}
	}
	switch {
	case f.old && dry:
		return nil, fail("flag provided but not defined: -dry-run")
	case f.noStdin && slices.Contains(flags, "--password-stdin"):
		return nil, fail("flag provided but not defined: -password-stdin")
	case cmd == "restart" && !f.saved.HasService:
		return nil, fail("Termote is not set up yet; run: termote start")
	case f.refuse != "" && len(flags) > 0:
		return nil, fail(f.refuse)
	case dry:
		next := applyFlags(f.saved, flags)
		next.Command = cmd
		next.DevicesWillSignOut = slices.Contains(flags, "--fresh") || next.User != f.saved.User
		next.Warnings = []string{}
		return json.Marshal(next)
	case f.restoreFails != "" && len(flags) > 10:
		return nil, fail(f.restoreFails)
	}
	f.saved = applyFlags(f.saved, flags)
	f.saved.HasService = true
	if msg := f.failAfter; msg != "" {
		f.running, f.failAfter = false, ""
		return nil, fail(msg)
	}
	f.running = !f.neverUp
	if len(flags) > 10 {
		// The rollback brings the server back.
		f.running = true
	}
	return nil, nil
}

func (f *fakeOptionsCLI) runInput(ctx context.Context, argv, env []string, stdin []byte) ([]byte, error) {
	f.mu.Lock()
	f.stdins = append(f.stdins, stdin)
	f.mu.Unlock()
	return f.runEnv(ctx, argv, env)
}

func newTestOptions(f *fakeOptionsCLI) *StartOptions {
	return &StartOptions{
		Run: f.run, RunEnv: f.runEnv, RunInput: f.runInput,
		Path: func(context.Context, Target) UserPath { return UserPath{Path: "/home/u/.nvm/bin:/usr/bin", Full: true} },
		Wait: 30 * time.Millisecond, Poll: 5 * time.Millisecond, GOOS: "linux",
	}
}

func ptr[T any](v T) *T { return &v }

var optTarget = NativeTarget("/opt/termote")

func TestStartChangeValidate(t *testing.T) {
	long := strings.Repeat("a", 254)
	many := make([]string, startListMax+1)
	for i := range many {
		many[i] = "h" + strconv.Itoa(i)
	}
	for _, c := range []struct {
		name string
		c    StartChange
		goos string
	}{
		{"port 0", StartChange{Port: ptr(0)}, "linux"},
		{"port high", StartChange{Port: ptr(65536)}, "linux"},
		{"zellij on Windows", StartChange{Mux: ptr("zellij")}, "windows"},
		{"mux flag", StartChange{Mux: ptr("-x")}, "linux"},
		{"host flag", StartChange{AllowHosts: &[]string{"-x"}}, "linux"},
		{"host newline", StartChange{AllowHosts: &[]string{"a\nb"}}, "linux"},
		{"host long", StartChange{AllowHosts: &[]string{long}}, "linux"},
		{"host port", StartChange{AllowHosts: &[]string{"a.lan:99999"}}, "linux"},
		{"hosts many", StartChange{AllowHosts: &many}, "linux"},
		{"tailscale", StartChange{Tailscale: ptr("--lan")}, "linux"},
		{"cloudflare", StartChange{Cloudflare: ptr("https://x.example.com")}, "linux"},
		{"header", StartChange{ProxyClientHeader: ptr("X Forwarded")}, "linux"},
		{"user space", StartChange{User: ptr("a b")}, "linux"},
		{"user flag", StartChange{User: ptr("-x")}, "linux"},
		{"user empty", StartChange{User: ptr("")}, "linux"},
		{"path relative", StartChange{AllowPaths: &[]string{"notes"}}, "linux"},
		{"path newline", StartChange{AllowPaths: &[]string{"/a\nb"}}, "linux"},
		{"path unix on Windows", StartChange{AllowPaths: &[]string{"/notes"}}, "windows"},
		{"path long", StartChange{AllowPaths: &[]string{"/" + strings.Repeat("a", startPathMax)}}, "linux"},
		{"local user flag", StartChange{AllowLocalUsers: &[]string{"-x"}}, "linux"},
		{"local user newline", StartChange{AllowLocalUsers: &[]string{"a\nb"}}, "linux"},
		{"password empty", StartChange{Password: ptr("")}, "linux"},
		{"password short", StartChange{Password: ptr("abc1234")}, "linux"},
		{"password short runes", StartChange{Password: ptr(strings.Repeat("é", 7))}, "linux"},
		{"password long", StartChange{Password: ptr(strings.Repeat("a", startPasswordMax+1))}, "linux"},
		{"password newline", StartChange{Password: ptr("secret-pass\n--lan")}, "linux"},
		{"password tab", StartChange{Password: ptr("secret\tpass")}, "linux"},
		{"password bad utf-8", StartChange{Password: ptr("secret-\xffpass")}, "linux"},
	} {
		if err := c.c.Validate(c.goos); !IsBadChange(err) {
			t.Errorf("%s: %v", c.name, err)
		}
	}
	good := StartChange{
		Port: ptr(7700), Mux: ptr("hc"), Tailscale: ptr("box.ts.net:8443"), Cloudflare: ptr("term.example.com"), ProxyClientHeader: ptr("X-Forwarded-For"),
		User: ptr("bob@x"), AllowHosts: &[]string{"box.local", "10.0.0.5:7680"}, AllowPaths: &[]string{"/home/u/notes"},
		AllowLocalUsers: &[]string{`DOMAIN\caddy`},
	}
	if err := good.Validate("linux"); err != nil {
		t.Fatal(err)
	}
	for _, pw := range []string{"12345678", strings.Repeat("é", 8), "pass with spaces and -- dashes", strings.Repeat("a", startPasswordMax)} {
		if err := (StartChange{Password: ptr(pw)}).Validate("linux"); err != nil {
			t.Errorf("password %q: %v", pw, err)
		}
	}
	// The refusal never names the password.
	if err := (StartChange{Password: ptr("hunter2")}).Validate("linux"); err == nil || strings.Contains(err.Error(), "hunter2") {
		t.Errorf("short password: %v", err)
	}
	if err := (StartChange{AllowPaths: &[]string{`C:\notes`}, Mux: ptr("tmux"), Tailscale: ptr(""), Cloudflare: ptr("")}).Validate("windows"); err != nil {
		t.Fatal(err)
	}
}

// Flags change only what differs, each one argument --flag=value; the
// lists become --allow-x and --remove-x.
func TestStartChangeFlags(t *testing.T) {
	cur := newFakeOptions().saved
	cur.Tailscale = "box.ts.net"
	got := StartChange{
		Port: ptr(7700), Web: ptr(true), LAN: ptr(true), NoAuth: ptr(false), Mux: ptr("herdr"),
		Tailscale: ptr(""), Cloudflare: ptr("term.example.com"), ProxyClientHeader: ptr(""),
		AllowHerdrNoAuth: ptr(true), AllowHcNoAuth: ptr(false), User: ptr("bob"),
		AllowHosts: &[]string{"A.lan", "b.lan"}, AllowPaths: &[]string{"/n"}, AllowLocalUsers: &[]string{}, Fresh: true,
	}.Flags(cur)
	want := []string{"--port=7700", "--lan=true", "--mux=herdr", "--no-tailscale", "--cloudflare=term.example.com",
		"--allow-herdr-no-auth=true", "--user=bob", "--allow-host=b.lan", "--allow-path=/n", "--fresh"}
	if !slices.Equal(got, want) {
		t.Fatalf("flags\n got %q\nwant %q", got, want)
	}
	if f := (StartChange{AllowHosts: &[]string{}, User: ptr("admin")}).Flags(cur); !slices.Equal(f, []string{"--remove-host=a.lan"}) {
		t.Fatalf("remove: %q", f)
	}
	if f := (StartChange{}).Flags(cur); len(f) != 0 {
		t.Fatalf("nothing: %q", f)
	}
	// The user's own password: never a flag's value, only --password-stdin.
	for _, c := range []StartChange{{Password: ptr("secret-pass")}, {Password: ptr("secret-pass"), Fresh: true}} {
		if f := c.Flags(cur); !slices.Equal(f, []string{"--fresh", "--password-stdin"}) {
			t.Fatalf("own password: %q", f)
		}
	}
}

// The rollback sets every value back and undoes the lists' changes, never
// with --fresh.
func TestRestoreFlags(t *testing.T) {
	before := newFakeOptions().saved
	before.Cloudflare = "t.example.com"
	got := restoreFlags(before, []string{"--allow-host=b.lan", "--remove-path=/old", "--fresh", "--port=7700"})
	want := []string{"--port=7680", "--web=true", "--lan=false", "--no-auth=false", "--mux=tmux", "--allow-herdr-no-auth=false",
		"--allow-hc-no-auth=false", "--user=admin", "--no-tailscale", "--cloudflare=t.example.com", "--no-proxy-client-header",
		"--remove-host=b.lan", "--allow-path=/old"}
	if !slices.Equal(got, want) {
		t.Fatalf("restore\n got %q\nwant %q", got, want)
	}
}

// Without --port in the change, the rollback names no port: --port would
// pin one Termote chose itself.
func TestRestoreFlagsWithoutPort(t *testing.T) {
	got := restoreFlags(newFakeOptions().saved, []string{"--lan=true"})
	if slices.ContainsFunc(got, func(f string) bool { return strings.HasPrefix(f, "--port") }) {
		t.Fatalf("restore named the port: %q", got)
	}
}

// Turning LAN access on trusts the network the computer is on, when that
// Termote takes the flag; no other change does.
func TestStartChangeFlagsTrustNetwork(t *testing.T) {
	cur := newFakeOptions().saved
	if f := (StartChange{LAN: ptr(true)}).Flags(cur); !slices.Equal(f, []string{"--lan=true"}) {
		t.Fatalf("an older Termote: %q", f)
	}
	cur.SupportsTrustNetwork = true
	if f := (StartChange{LAN: ptr(true)}).Flags(cur); !slices.Equal(f, []string{"--lan=true", "--trust-network"}) {
		t.Fatalf("on: %q", f)
	}
	if f := (StartChange{Port: ptr(7700)}).Flags(cur); !slices.Equal(f, []string{"--port=7700"}) {
		t.Fatalf("another option: %q", f)
	}
	cur.LAN = true
	if f := (StartChange{LAN: ptr(true), Port: ptr(7700)}).Flags(cur); !slices.Equal(f, []string{"--port=7700"}) {
		t.Fatalf("on already: %q", f)
	}
	if f := (StartChange{LAN: ptr(false)}).Flags(cur); !slices.Equal(f, []string{"--lan=false"}) {
		t.Fatalf("off: %q", f)
	}
}

// Putting the options back after a failed change never trusts a network,
// with LAN access on before it too.
func TestStartOptionsRollbackTrustsNoNetwork(t *testing.T) {
	for _, lan := range []bool{false, true} {
		f := newFakeOptions()
		f.saved.SupportsTrustNetwork, f.saved.LAN = true, lan
		f.failAfter = "the server did not become healthy within 15s"
		_, err, _ := applyChange(t, newTestOptions(f), StartChange{LAN: ptr(!lan)}, true)
		if err == nil {
			t.Fatalf("lan %v: no error", lan)
		}
		// The network the change trusted stays trusted, and the user is told.
		if told := strings.Contains(err.Error(), "may stay trusted for LAN access; see: termote network"); told == lan {
			t.Fatalf("lan %v: %v", lan, err)
		}
		last := f.calls[len(f.calls)-1]
		if !strings.HasPrefix(last, "restart ") || !strings.Contains(last, " --lan="+strconv.FormatBool(lan)+" ") || strings.Contains(last, "trust-network") {
			t.Fatalf("lan %v: rollback %q", lan, last)
		}
		if sent := slices.ContainsFunc(f.calls, func(c string) bool { return strings.Contains(c, "--trust-network") }); sent == lan {
			t.Fatalf("lan %v: %q", lan, f.calls)
		}
	}
}

// WebOnPreview is restart --web's dry run, its moved port included.
func TestStartOptionsWebOnPreview(t *testing.T) {
	var ran []string
	s := &StartOptions{RunEnv: func(_ context.Context, argv, _ []string) ([]byte, error) {
		ran = argv
		return []byte(`{"command":"restart","port":17680,"portMoved":true,"previousPort":7680,"web":true,"mux":"tmux"}`), nil
	}}
	info, err := s.WebOnPreview(context.Background(), optTarget)
	if err != nil || info.Port != 17680 || !info.PortMoved || info.PreviousPort != 7680 {
		t.Fatalf("%+v %v", info, err)
	}
	if got := strings.Join(ran, " "); !strings.HasSuffix(got, "restart --dry-run --json --web") {
		t.Fatalf("ran %q", got)
	}
}

// Read uses restart's dry run, start's without a service; an old Termote
// says it must be updated.
func TestStartOptionsRead(t *testing.T) {
	ctx := context.Background()
	f := newFakeOptions()
	s := newTestOptions(f)
	info, err := s.Read(ctx, optTarget)
	if err != nil || info.Command != "restart" || info.Port != 7680 || !slices.Equal(f.calls, []string{"restart --dry-run --json"}) {
		t.Fatalf("read: %+v %v %q", info, err, f.calls)
	}
	if !slices.Contains(f.envs[0], "PATH=/home/u/.nvm/bin:/usr/bin") {
		t.Fatalf("run without the user's PATH: %q", f.envs[0])
	}
	f.saved.HasService, f.calls = false, nil
	if info, err := s.Read(ctx, optTarget); err != nil || info.Command != "start" ||
		!slices.Equal(f.calls, []string{"restart --dry-run --json", "start --dry-run --json"}) {
		t.Fatalf("no service: %+v %v %q", info, err, f.calls)
	}
	f.old = true
	if _, err := s.Read(ctx, optTarget); !errors.Is(err, ErrStartOptionsOld) {
		t.Fatalf("old: %v", err)
	}
	// An answer that is not the dry run's.
	bad := &StartOptions{RunEnv: func(context.Context, []string, []string) ([]byte, error) { return []byte(`{"port":0}`), nil }}
	if _, err := bad.Read(ctx, optTarget); err == nil || IsCLIRefusal(err) {
		t.Fatalf("bad answer: %v", err)
	}
}

// Preview checks the change with the CLI's dry run; a refusal is its
// [ERROR] line, word for word.
func TestStartOptionsPreview(t *testing.T) {
	ctx := context.Background()
	f := newFakeOptions()
	s := newTestOptions(f)
	p, err := s.Preview(ctx, optTarget, StartChange{Port: ptr(7700), User: ptr("bob")})
	if err != nil || p.Next.Port != 7700 || !p.Next.DevicesWillSignOut || p.Current.Port != 7680 || !slices.Equal(p.Flags, []string{"--port=7700", "--user=bob"}) {
		t.Fatalf("preview: %+v %v", p, err)
	}
	if got := f.calls[len(f.calls)-1]; got != "restart --dry-run --json --port=7700 --user=bob" {
		t.Fatalf("ran %q", got)
	}
	// Nothing changes: no dry run of a change.
	f.calls = nil
	if p, err := s.Preview(ctx, optTarget, StartChange{Port: ptr(7680)}); err != nil || len(p.Flags) != 0 || len(f.calls) != 1 {
		t.Fatalf("no change: %+v %v %q", p, err, f.calls)
	}
	if _, err := s.Preview(ctx, optTarget, StartChange{Port: ptr(0)}); !IsBadChange(err) {
		t.Fatalf("bad value: %v", err)
	}
	msg := "--cloudflare with --no-auth would open the terminal to the Internet without a password; drop one of them (--no-cloudflare, or --no-auth=false for a saved --no-auth)"
	f.refuse = msg
	_, err = s.Preview(ctx, optTarget, StartChange{NoAuth: ptr(true), Cloudflare: ptr("t.example.com")})
	var r *CLIRefusal
	if !errors.As(err, &r) || r.Message != firstLine(msg) {
		t.Fatalf("refusal: %v", err)
	}
}

func applyChange(t *testing.T, s *StartOptions, c StartChange, yes bool) (StartApplied, error, bool) {
	t.Helper()
	p, err := s.Preview(context.Background(), optTarget, c)
	if err != nil {
		t.Fatalf("preview: %v", err)
	}
	asked := false
	done, err := s.Apply(context.Background(), optTarget, p, func(StartPreview) bool { asked = true; return yes })
	return done, err, asked
}

// Apply runs restart with the flags once the user said yes, and waits for
// the server on its new port.
func TestStartOptionsApply(t *testing.T) {
	f := newFakeOptions()
	s := newTestOptions(f)
	done, err, asked := applyChange(t, s, StartChange{Port: ptr(7700), AllowHosts: &[]string{"a.lan", "b.lan"}}, false)
	if err != nil || done.Applied || !asked || slices.Contains(f.calls, "restart --port=7700 --allow-host=b.lan") {
		t.Fatalf("cancel: %+v %v %q", done, err, f.calls)
	}
	done, err, _ = applyChange(t, s, StartChange{Port: ptr(7700), AllowHosts: &[]string{"a.lan", "b.lan"}}, true)
	if err != nil || !done.Applied || done.DevicesSignedOut || f.calls[len(f.calls)-1] != "restart --port=7700 --allow-host=b.lan" || f.saved.Port != 7700 {
		t.Fatalf("apply: %+v %v %q", done, err, f.calls)
	}
	// Without a service: start, with the user's PATH.
	f.saved.HasService = false
	done, err, _ = applyChange(t, s, StartChange{Fresh: true}, true)
	if err != nil || !done.Applied || !done.DevicesSignedOut || f.calls[len(f.calls)-1] != "start --fresh" ||
		!slices.Contains(f.envs[len(f.envs)-1], "PATH=/home/u/.nvm/bin:/usr/bin") {
		t.Fatalf("start: %+v %v %q", done, err, f.calls)
	}
	// Nothing to change: nothing asked.
	done, err, asked = applyChange(t, s, StartChange{Port: ptr(7700)}, true)
	if err != nil || done.Applied || asked {
		t.Fatalf("no change: %+v %v %v", done, err, asked)
	}
}

// A refusal of the real command before anything changed is the CLI's
// line, without a rollback.
func TestStartOptionsApplyRefusedFirst(t *testing.T) {
	f := newFakeOptions()
	s := newTestOptions(f)
	p, err := s.Preview(context.Background(), optTarget, StartChange{Port: ptr(7700)})
	if err != nil {
		t.Fatal(err)
	}
	f.refuse = "port 7700 is in use by another program"
	done, err := s.Apply(context.Background(), optTarget, p, func(StartPreview) bool { return true })
	if !IsCLIRefusal(err) || err.Error() != f.refuse || !done.Applied || done.DevicesSignedOut {
		t.Fatalf("refused: %+v %v", done, err)
	}
	for _, c := range f.calls {
		if strings.Contains(c, "--mux=") {
			t.Fatalf("rolled back a refusal: %q", f.calls)
		}
	}
}

// A command that fails after the server stopped, or a server that does not
// come back, brings the options read before back with restart, never with
// --fresh.
func TestStartOptionsApplyRollback(t *testing.T) {
	for _, mode := range []string{"fail", "never up"} {
		f := newFakeOptions()
		s := newTestOptions(f)
		if mode == "fail" {
			f.failAfter = "the server did not become healthy within 15s"
		} else {
			f.neverUp = true
		}
		done, err, _ := applyChange(t, s, StartChange{Port: ptr(7700), User: ptr("bob"), AllowHosts: &[]string{"a.lan", "b.lan"}}, true)
		if err == nil || !strings.Contains(err.Error(), "it was started again as before") || !done.Applied || !done.DevicesSignedOut {
			t.Fatalf("%s: %+v %v", mode, done, err)
		}
		if mode == "fail" && !strings.Contains(err.Error(), "within 15s") {
			t.Errorf("%s: the CLI's reason is lost: %v", mode, err)
		}
		last := f.calls[len(f.calls)-1]
		if !strings.HasPrefix(last, "restart --port=7680 ") || !strings.Contains(last, "--user=admin") || !strings.Contains(last, "--remove-host=b.lan") || strings.Contains(last, "--fresh") {
			t.Fatalf("%s: rollback %q", mode, last)
		}
		if f.saved.Port != 7680 || f.saved.User != "admin" || !slices.Equal(f.saved.AllowHosts, []string{"a.lan"}) {
			t.Fatalf("%s: not restored: %+v", mode, f.saved)
		}
	}
	// --fresh never goes again in the rollback.
	f := newFakeOptions()
	f.saved.HasService = false
	f.neverUp = true
	s := newTestOptions(f)
	_, err, _ := applyChange(t, s, StartChange{Fresh: true, LAN: ptr(true)}, true)
	if err == nil || strings.Contains(f.calls[len(f.calls)-1], "--fresh") || !strings.HasPrefix(f.calls[len(f.calls)-1], "restart ") {
		t.Fatalf("fresh rollback: %v %q", err, f.calls)
	}
}

// A rollback that fails too says both, and what to run.
func TestStartOptionsApplyRollbackFails(t *testing.T) {
	f := newFakeOptions()
	f.failAfter = "the server exited right after starting"
	f.restoreFails = "port 7680 is in use by another program"
	s := newTestOptions(f)
	_, err, _ := applyChange(t, s, StartChange{Port: ptr(7700)}, true)
	if err == nil || !strings.Contains(err.Error(), "exited right after starting") || !strings.Contains(err.Error(), "port 7680 is in use") ||
		!strings.Contains(err.Error(), "termote logs server") {
		t.Fatalf("both: %v", err)
	}
	// The rollback ran, but the server still does not answer.
	f = newFakeOptions()
	f.neverUp = true
	s = newTestOptions(f)
	s.Run = func(ctx context.Context, argv []string) ([]byte, error) {
		return []byte(`{"running":false,"status":"down"}`), nil
	}
	_, err, _ = applyChange(t, s, StartChange{Port: ptr(7700)}, true)
	if err == nil || !strings.Contains(err.Error(), "does not answer yet") {
		t.Fatalf("still down: %v", err)
	}
}

func TestCLIRefusal(t *testing.T) {
	for _, c := range []struct {
		err  error
		want string
	}{
		{&CommandError{Message: "x", Stderr: "[ERROR] first\n\x1b[31m[ERROR]\x1b[0m second\nlast log line\n"}, "second"},
		{&CommandError{Message: "x", Stderr: "sh: termote: not found\n"}, "sh: termote: not found"},
		{&CommandError{Message: "only the message"}, "only the message"},
		// wsl.exe failed itself: all it said, the cause first, not its
		// last line (an error code).
		{&CommandError{Message: "Catastrophic failure\nError code: Wsl/Service/E_UNEXPECTED", WSL: true}, "Catastrophic failure Error code: Wsl/Service/E_UNEXPECTED"},
		{&CommandError{Message: "x", Stderr: "[ERROR] " + strings.Repeat("é", 400)}, strings.Repeat("é", autoMessageMax) + "…"},
	} {
		got := cliRefusal(c.err)
		if !IsCLIRefusal(got) || got.Error() != c.want {
			t.Errorf("%q: %q", c.err.(*CommandError).Stderr, got)
		}
	}
	plain := errors.New("plain")
	if cliRefusal(plain) != plain {
		t.Fatal("a plain error changed")
	}
}

// The user's PATH is read once and used again for pathKeep.
func TestStartOptionsUserPathKept(t *testing.T) {
	n := 0
	s := &StartOptions{Path: func(context.Context, Target) UserPath { n++; return UserPath{Path: "/p"} }}
	for range 3 {
		if p := s.userPath(context.Background(), optTarget); p != "/p" {
			t.Fatal(p)
		}
	}
	if n != 1 {
		t.Fatalf("read %d times", n)
	}
	if (&StartOptions{}).userPath(context.Background(), optTarget) != "" {
		t.Fatal("no reader")
	}
	if NewStartOptions().TargetGOOS(WSLTarget("Ubuntu")) != "linux" {
		t.Fatal("WSL is Linux")
	}
}

// The user's own password reaches the CLI only on Apply's standard input,
// never in argv, the dry run, the preview's JSON or the rollback.
func TestStartOptionsApplyOwnPassword(t *testing.T) {
	const pw = "my own secret"
	f := newFakeOptions()
	s := newTestOptions(f)
	p, err := s.Preview(context.Background(), optTarget, StartChange{Password: ptr(pw)})
	if err != nil || !p.Fresh || !p.OwnPassword || p.Password != pw || !p.Next.DevicesWillSignOut {
		t.Fatalf("preview: %+v %v", p, err)
	}
	if b, _ := json.Marshal(p); strings.Contains(string(b), pw) {
		t.Fatalf("preview JSON holds the password: %s", b)
	}
	done, err := s.Apply(context.Background(), optTarget, p, func(StartPreview) bool { return true })
	if err != nil || !done.Applied || !done.DevicesSignedOut {
		t.Fatalf("apply: %+v %v", done, err)
	}
	if got := f.calls[len(f.calls)-1]; got != "restart --fresh --password-stdin" {
		t.Fatalf("ran %q", got)
	}
	if len(f.stdins) != 1 || string(f.stdins[0]) != pw+"\n" {
		t.Fatalf("stdin: %q", f.stdins)
	}
	for _, c := range f.calls {
		if strings.Contains(c, pw) {
			t.Fatalf("argv holds the password: %q", c)
		}
	}
	// A generated password needs no stdin.
	f.stdins = nil
	if _, err, _ := applyChange(t, s, StartChange{Fresh: true}, true); err != nil || len(f.stdins) != 0 {
		t.Fatalf("fresh: %v %q", err, f.stdins)
	}
	// The command fails after the server stopped: the rollback runs
	// without the password, and without stdin.
	f.stdins, f.calls = nil, nil
	f.failAfter = "the server did not start"
	p, _ = s.Preview(context.Background(), optTarget, StartChange{Password: ptr(pw)})
	if _, err := s.Apply(context.Background(), optTarget, p, func(StartPreview) bool { return true }); err == nil {
		t.Fatal("no error after the failure")
	}
	if len(f.stdins) != 1 || slices.ContainsFunc(f.calls, func(c string) bool {
		return strings.Contains(c, pw) || strings.HasPrefix(c, "restart --port") && strings.Contains(c, "fresh")
	}) {
		t.Fatalf("rollback: %q %q", f.calls, f.stdins)
	}
}

// A Termote without --password-stdin asks to be updated.
func TestStartOptionsOwnPasswordOld(t *testing.T) {
	f := newFakeOptions()
	f.noStdin = true
	s := newTestOptions(f)
	if _, err := s.Preview(context.Background(), optTarget, StartChange{Password: ptr("my own secret")}); !errors.Is(err, ErrStartOptionsOld) {
		t.Fatalf("got %v", err)
	}
}
