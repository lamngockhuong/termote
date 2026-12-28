package core

import (
	"context"
	"errors"
	"fmt"
	"runtime"
	"strings"
	"testing"
	"time"
)

// fakeCLI answers status and restart as a Termote whose web port is web.
type fakeCLI struct {
	web      bool
	running  bool
	starts   []string // the restarts run
	refuse   string   // a restart --web=false refusal
	old      bool     // a Termote before restart --web
	noReturn bool     // the server does not come back after a restart
	failBack bool     // starting it again fails
	statusOK bool     // status answers nothing
}

func (f *fakeCLI) run(_ context.Context, argv []string) ([]byte, error) {
	args := strings.Join(argv[1:], " ")
	switch {
	case args == "status --json" || args == "status --json --no-probe":
		if f.statusOK {
			return nil, &CommandError{Message: "no status"}
		}
		status := "ok"
		if !f.running {
			return []byte(`{"running":false}`), &CommandError{Message: "not running"}
		}
		return fmt.Appendf(nil, `{"running":true,"status":%q,"web":%v,"port":7795}`, status, f.web), nil
	case strings.HasPrefix(args, "restart "):
		f.starts = append(f.starts, args)
		if f.old {
			return nil, &CommandError{Message: "flag provided but not defined: -web"}
		}
		if f.failBack && len(f.starts) > 1 {
			return nil, &CommandError{Message: "cannot start"}
		}
		if f.refuse != "" && args == "restart --web=false" {
			return nil, &CommandError{Message: f.refuse}
		}
		if f.noReturn && len(f.starts) == 1 {
			f.running = false
			return nil, nil
		}
		f.running = true
		f.web = args == "restart --web"
		return nil, nil
	}
	return nil, errors.New("unknown " + args)
}

func newToggle(f *fakeCLI) *WebToggle {
	w := NewWebToggle(NativeTarget("termote"))
	w.Run, w.Wait, w.Poll = f.run, 50*time.Millisecond, 5*time.Millisecond
	return w
}

func TestWebToggle(t *testing.T) {
	ctx := context.Background()
	f := &fakeCLI{running: true, web: true}
	w := newToggle(f)
	if err := w.Set(ctx, true); err != nil || len(f.starts) != 0 {
		t.Fatalf("no-op: %v %v", err, f.starts)
	}
	if err := w.Set(ctx, false); err != nil || f.web || f.starts[0] != "restart --web=false" {
		t.Fatalf("off: %v %+v", err, f)
	}
	if err := w.Set(ctx, true); err != nil || !f.web {
		t.Fatalf("on: %v", err)
	}
	// A refusal comes back as the CLI said it, and nothing else runs.
	f = &fakeCLI{running: true, web: true, refuse: "--web=false cannot be used while --lan is saved"}
	var ce *CommandError
	if err := newToggle(f).Set(ctx, false); !errors.As(err, &ce) || !strings.Contains(ce.Message, "--lan") || len(f.starts) != 1 {
		t.Fatalf("refused: %v %v", err, f.starts)
	}
	// Not running.
	if err := newToggle(&fakeCLI{}).Set(ctx, false); !errors.Is(err, errNotRunning) {
		t.Fatalf("not running: %v", err)
	}
	if err := newToggle(&fakeCLI{statusOK: true}).Set(ctx, false); err == nil || err.Error() != "no status" {
		t.Fatalf("no status: %v", err)
	}
	// It does not come back: started again as before.
	f = &fakeCLI{running: true, web: true, noReturn: true}
	if err := newToggle(f).Set(ctx, false); err == nil || !strings.Contains(err.Error(), "started again as before") ||
		f.starts[1] != "restart --web" || !f.web {
		t.Fatalf("rollback: %v %v", err, f.starts)
	}
	f = &fakeCLI{running: true, web: true, noReturn: true, failBack: true}
	if err := newToggle(f).Set(ctx, false); err == nil || !strings.Contains(err.Error(), "starting it again as before failed") {
		t.Fatalf("rollback failed: %v", err)
	}
	// A start that failed after it stopped the server: started again too.
	f = &fakeCLI{running: true, web: true, refuse: "boom"}
	tg := newToggle(f)
	run := tg.Run
	tg.Run = func(ctx context.Context, argv []string) ([]byte, error) {
		out, err := run(ctx, argv)
		if strings.Join(argv[1:], " ") == "restart --web=false" {
			f.running = false
		}
		return out, err
	}
	if err := tg.Set(ctx, false); err == nil || !strings.Contains(err.Error(), "started again") {
		t.Fatalf("failed start: %v", err)
	}
	// A cancelled wait.
	cctx, cancel := context.WithCancel(ctx)
	f = &fakeCLI{running: true, web: true, noReturn: true}
	tg = newToggle(f)
	tg.Wait = time.Hour
	go func() { time.Sleep(30 * time.Millisecond); cancel() }()
	if tg.waitFor(cctx, false) {
		t.Fatal("waitFor after cancel")
	}
}

func TestStatusWithoutAnswer(t *testing.T) {
	w := NewWebToggle(NativeTarget("termote"))
	w.Run = func(context.Context, []string) ([]byte, error) { return []byte("nope"), nil }
	if _, err := w.Status(context.Background()); err == nil {
		t.Fatal("no error")
	}
}

func TestWebConfirmText(t *testing.T) {
	s := ServerStatus{Port: 7680}
	if on := WebConfirmText("en", s, true, StartOptionsInfo{}); !strings.Contains(on, "on?") || !strings.Contains(on, "7680") {
		t.Fatal(on)
	}
	if off := WebConfirmText("en", s, false, StartOptionsInfo{}); !strings.Contains(off, "off?") || !strings.Contains(off, "7680") {
		t.Fatal(off)
	}
	for _, on := range []bool{true, false} {
		if text := WebConfirmText("en", s, on, StartOptionsInfo{}); !strings.Contains(text, "signed in with the password") {
			t.Fatal(text)
		}
	}
}

// A port that moves when web access comes on is named, old and new; a
// Termote that does not say (no portMoved) keeps the plain question.
func TestWebConfirmTextPortMoved(t *testing.T) {
	s := ServerStatus{Port: 7680}
	for _, lang := range []string{"en", "vi"} {
		text := WebConfirmText(lang, s, true, StartOptionsInfo{Port: 17680, PortMoved: true, PreviousPort: 7680})
		if !strings.Contains(text, "7680") || !strings.Contains(text, "17680") || strings.Contains(text, "%!") {
			t.Fatalf("%s: %s", lang, text)
		}
	}
	if text := WebConfirmText("en", s, true, StartOptionsInfo{Port: 7680}); text != WebConfirmText("en", s, true, StartOptionsInfo{}) {
		t.Fatalf("not moved: %s", text)
	}
	if text := WebConfirmText("en", s, false, StartOptionsInfo{Port: 17680, PortMoved: true}); strings.Contains(text, "17680") {
		t.Fatalf("turning off named a moved port: %s", text)
	}
}

func TestWebMovedText(t *testing.T) {
	if got := WebMovedText("en", 7680, ServerStatus{Web: true, Port: 7680}); got != "" {
		t.Fatalf("same port: %q", got)
	}
	if got := WebMovedText("en", 7680, ServerStatus{Web: false, Port: 17680}); got != "" {
		t.Fatalf("web off: %q", got)
	}
	got := WebMovedText("en", 7680, ServerStatus{Web: true, Port: 17680})
	if !strings.Contains(got, "7680") || !strings.Contains(got, "http://127.0.0.1:17680") {
		t.Fatalf("moved: %q", got)
	}
	got = WebMovedText("vi", 7680, ServerStatus{Web: true, Port: 17680, URLs: ServerURLs{Local: "http://127.0.0.1:17680"}})
	if !strings.Contains(got, "http://127.0.0.1:17680") || strings.Contains(got, "%!") {
		t.Fatalf("vi: %q", got)
	}
}

func TestRunCommand(t *testing.T) {
	ctx := context.Background()
	if _, err := RunCommand(ctx, nil); err == nil {
		t.Fatal("no command")
	}
	if runtime.GOOS == "windows" {
		t.Skip("sh")
	}
	out, err := RunCommand(ctx, []string{"sh", "-c", "echo out"})
	if err != nil || string(out) != "out\n" {
		t.Fatalf("%q %v", out, err)
	}
	_, err = RunCommand(ctx, []string{"sh", "-c", "echo '[ERROR] refused here' >&2; echo '[WARN] and this' >&2; exit 1"})
	if err == nil || err.Error() != "refused here" {
		t.Fatalf("%v", err)
	}
	_, err = RunCommand(ctx, []string{"sh", "-c", "echo '[WARN] only this' >&2; exit 1"})
	if err == nil || err.Error() != "only this" {
		t.Fatalf("%v", err)
	}
	_, err = RunCommand(ctx, []string{"sh", "-c", "exit 3"})
	if err == nil || err.Error() != "exit status 3" {
		t.Fatalf("%v", err)
	}
	// Only the first commandOutMax bytes are kept; the command still ends.
	out, err = RunCommand(ctx, []string{"sh", "-c", "head -c 2000000 /dev/zero"})
	if err != nil || len(out) != commandOutMax {
		t.Fatalf("%d %v", len(out), err)
	}
}

// A Termote without restart --web is told to update; nothing else runs.
func TestWebToggleOldServer(t *testing.T) {
	f := &fakeCLI{running: true, web: true, old: true}
	if err := newToggle(f).Set(context.Background(), false); !errors.Is(err, errOldServer) || len(f.starts) != 1 || !f.web {
		t.Fatalf("old server: %v %v", err, f.starts)
	}
}

// The dev shim colours its marks: the codes and its warning stay out of
// the message, and an unmarked line (the CLI's refusal) stays in it.
func TestCommandMessageColours(t *testing.T) {
	stderr := "\x1b[1;33m[WARN]\x1b[0m Go not found; running the existing (older) Termote build\n" +
		"--web=false turns the port off\n\x1b[0;31m[ERROR]\x1b[0m and this\n"
	if got := commandMessage(stderr, errors.New("exit")); got != "--web=false turns the port off\nand this" {
		t.Fatalf("%q", got)
	}
	if got := commandMessage("\x1b[0;32m[INFO]\x1b[0m Building\n", errors.New("exit")); got != "Building" {
		t.Fatalf("%q", got)
	}
}

// Web access goes off with whatever opens Termote beyond this computer,
// and the question names each with its addresses.
func TestWebOffChange(t *testing.T) {
	if _, ok := WebOffChange(StartOptionsInfo{Port: 7680, Mux: "tmux"}); ok {
		t.Fatal("nothing open, yet a change")
	}
	info := StartOptionsInfo{Port: 7680, Web: true, LAN: true, Mux: "tmux", Tailscale: "box.ts.net",
		Cloudflare: "term.example.com", ProxyClientHeader: "CF-Connecting-IP"}
	c, ok := WebOffChange(info)
	if got := strings.Join(c.Flags(info), " "); !ok || got != "--web=false --lan=false --no-tailscale --no-cloudflare --no-proxy-client-header" {
		t.Fatalf("%v %q", ok, got)
	}
	lanOnly := StartOptionsInfo{Port: 7680, Web: true, LAN: true, Mux: "tmux"}
	if c, ok = WebOffChange(lanOnly); !ok || strings.Join(c.Flags(lanOnly), " ") != "--web=false --lan=false" {
		t.Fatalf("lan only: %v %v", ok, c.Flags(lanOnly))
	}
	st := ServerStatus{URLs: ServerURLs{LAN: []string{"http://192.168.1.5:7680", "http://10.0.0.2:7680"}, Tailscale: "https://box.ts.net"}}
	en := WebOffExposedText("en", info, st)
	for _, want := range []string{"LAN (other devices on your network): http://192.168.1.5:7680, http://10.0.0.2:7680",
		"Tailscale: https://box.ts.net", "Cloudflare Tunnel: term.example.com", "CF-Connecting-IP", "lose access", "(7680)"} {
		if !strings.Contains(en, want) {
			t.Errorf("en lacks %q:\n%s", want, en)
		}
	}
	if vi := WebOffExposedText("vi", lanOnly, ServerStatus{}); !strings.Contains(vi, "• LAN (các thiết bị khác trong mạng của bạn)\n") ||
		!strings.Contains(vi, "mất quyền truy cập") {
		t.Errorf("vi:\n%s", vi)
	}
}

// Turning web access off with what opens Termote: the options read once,
// one dry run of the change, then the change; a server that does not come
// back gets LAN and web access back; a refusal changes nothing.
func TestWebOffWithAccessFlow(t *testing.T) {
	ctx := context.Background()
	plan := func(f *fakeOptionsCLI) (*StartOptions, StartPreview) {
		t.Helper()
		s := newTestOptions(f)
		info, err := s.Read(ctx, optTarget)
		if err != nil {
			t.Fatal(err)
		}
		c, ok := WebOffChange(info)
		if !ok {
			t.Fatal("no change")
		}
		p, err := s.PreviewFrom(ctx, optTarget, info, c)
		if err != nil {
			t.Fatal(err)
		}
		return s, p
	}
	f := newFakeOptions()
	f.saved.LAN = true
	s, p := plan(f)
	if got := strings.Join(f.calls, "|"); got != "restart --dry-run --json|restart --dry-run --json --web=false --lan=false" {
		t.Fatalf("checks: %q", got)
	}
	done, err := s.Apply(ctx, optTarget, p, func(StartPreview) bool { return true })
	if err != nil || !done.Applied || f.saved.Web || f.saved.LAN || f.calls[len(f.calls)-1] != "restart --web=false --lan=false" {
		t.Fatalf("apply: %+v %v %q", done, err, f.calls)
	}

	f = newFakeOptions()
	f.saved.LAN, f.neverUp = true, true
	s, p = plan(f)
	if _, err := s.Apply(ctx, optTarget, p, func(StartPreview) bool { return true }); err == nil ||
		!strings.Contains(err.Error(), "started again as before") || !f.saved.Web || !f.saved.LAN {
		t.Fatalf("rollback: %v %+v", err, f.saved)
	}

	f = newFakeOptions()
	f.saved.LAN = true
	f.refuse = "--web=false turns the port off"
	s = newTestOptions(f)
	info, _ := s.Read(ctx, optTarget)
	c, _ := WebOffChange(info)
	var r *CLIRefusal
	if _, err := s.PreviewFrom(ctx, optTarget, info, c); !errors.As(err, &r) || !f.saved.LAN || !f.saved.Web {
		t.Fatalf("refused: %v %+v", err, f.saved)
	}
}

// Cloudflare or a proxy header: the question asks to stop the tunnel or
// proxy, which nothing behind the port answers any more.
func TestWebOffExposedTunnel(t *testing.T) {
	lan := StartOptionsInfo{Port: 7680, LAN: true}
	if strings.Contains(WebOffExposedText("en", lan, ServerStatus{}), "tunnel") {
		t.Fatal("tunnel note for LAN only")
	}
	for _, info := range []StartOptionsInfo{{Port: 7680, Cloudflare: "t.example.com"}, {Port: 7680, ProxyClientHeader: "X-Real-IP"}} {
		if en := WebOffExposedText("en", info, ServerStatus{}); !strings.Contains(en, "stop the tunnel or reverse proxy you run that points at port 7680") {
			t.Errorf("en: %s", en)
		}
		if vi := WebOffExposedText("vi", info, ServerStatus{}); !strings.Contains(vi, "dừng tunnel hoặc reverse proxy") {
			t.Errorf("vi: %s", vi)
		}
	}
}

// A failure of wsl.exe itself (exit 0xffffffff, no stderr) is shown as what
// it wrote on stdout, not as the bare exit status.
func TestWSLFailure(t *testing.T) {
	said := "There is no distribution with the supplied name.\r\nError code: Wsl/Service/WSL_E_DISTRO_NOT_FOUND\r\n"
	want := "There is no distribution with the supplied name.\nError code: Wsl/Service/WSL_E_DISTRO_NOT_FOUND"
	argv := WSLTarget("Ubuntu").Command("restart", "--web")
	for _, tc := range []struct {
		name   string
		argv   []string
		code   int
		stdout []byte
		want   string
	}{
		{"utf-16", argv, 0xffffffff, utf16le(said, false), want},
		{"utf-16 with BOM", argv, 0xffffffff, utf16le(said, true), want},
		{"utf-8", argv, 0xffffffff, []byte(said), want},
		{"said nothing", argv, 0xffffffff, nil, ""},
		{"trailer left out", argv, 0xffffffff, utf16le("Catastrophic failure\r\nError code: Wsl/Service/E_UNEXPECTED\r\nIf this error was unexpected, please consider searching for existing issues or filing a new issue at https://github.com/microsoft/WSL/issues.\r\n", false),
			"Catastrophic failure\nError code: Wsl/Service/E_UNEXPECTED"},
		{"only the trailer", argv, 0xffffffff, []byte("If this error was unexpected, file an issue.\r\n"), "If this error was unexpected, file an issue."},
		{"the command failed", argv, 1, []byte("out"), ""},
		{"the command exited 255", argv, 255, utf16le(said, false), ""},
		{"not wsl.exe", []string{"termote", "restart"}, 0xffffffff, []byte(said), ""},
		{"no argv", nil, 0xffffffff, []byte(said), ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := wslFailure(tc.argv, tc.code, tc.stdout); got != tc.want {
				t.Errorf("wslFailure = %q, want %q", got, tc.want)
			}
		})
	}
}

// The menu opens this computer's address and copies the one another device
// most likely reaches, only while the web port is on, and never a link that
// is not plain http or https.
func TestWebLinks(t *testing.T) {
	on := ServerStatus{Running: true, Status: "ok", Web: true}
	local := "http://127.0.0.1:7680"
	for _, c := range []struct {
		name       string
		s          ServerStatus
		open, copy string
	}{
		{"local only", withURLs(on, ServerURLs{Local: local}), local, local},
		{"lan", withURLs(on, ServerURLs{Local: local, LAN: []string{"http://192.168.1.5:7680", "http://10.0.0.2:7680"}}),
			local, "http://192.168.1.5:7680"},
		{"the one the server picks", withURLs(on, ServerURLs{Primary: "http://192.0.2.10:7680", Local: local,
			LAN: []string{"http://203.0.113.1:7680", "http://192.0.2.10:7680"}}), local, "http://192.0.2.10:7680"},
		{"only a bridge left", withURLs(on, ServerURLs{Primary: local, Local: local, LAN: []string{"http://203.0.113.1:7680"}}),
			local, local},
		{"bad pick skipped", withURLs(on, ServerURLs{Primary: "javascript:alert(1)", Local: local, LAN: []string{"http://192.0.2.10:7680"}}),
			local, "http://192.0.2.10:7680"},
		{"cloudflare over lan", withURLs(on, ServerURLs{Local: local, LAN: []string{"http://192.168.1.5:7680"},
			Cloudflare: "https://term.example.com"}), local, "https://term.example.com"},
		{"tailscale first", withURLs(on, ServerURLs{Local: local, Cloudflare: "https://term.example.com",
			Tailscale: "https://box.tail.ts.net"}), local, "https://box.tail.ts.net"},
		{"bad tailscale skipped", withURLs(on, ServerURLs{Local: local, Tailscale: "javascript:alert(1)"}), local, local},
		{"user info refused", withURLs(on, ServerURLs{Local: "http://admin:pw@127.0.0.1:7680"}), "", ""},
		{"control character refused", withURLs(on, ServerURLs{Local: local, LAN: []string{"http://192.168.1.5:7680\n"}}),
			local, local},
		{"web off", ServerStatus{Running: true, Status: "ok", URLs: ServerURLs{Local: local}}, "", ""},
		{"not running", ServerStatus{Web: true, URLs: ServerURLs{Local: local}}, "", ""},
		{"unhealthy", ServerStatus{Running: true, Status: "unauthorized", Web: true, URLs: ServerURLs{Local: local}}, "", ""},
		{"no address", on, "", ""},
	} {
		open, copyLink := WebLinks(c.s)
		if open != c.open || copyLink != c.copy {
			t.Errorf("%s: %q, %q, want %q, %q", c.name, open, copyLink, c.open, c.copy)
		}
	}
}

func withURLs(s ServerStatus, u ServerURLs) ServerStatus {
	s.URLs = u
	return s
}
