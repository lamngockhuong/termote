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
	if on := WebConfirmText("en", s, true); !strings.Contains(on, "on?") || !strings.Contains(on, "7680") {
		t.Fatal(on)
	}
	if off := WebConfirmText("en", s, false); !strings.Contains(off, "off?") || !strings.Contains(off, "7680") {
		t.Fatal(off)
	}
	for _, on := range []bool{true, false} {
		if text := WebConfirmText("en", s, on); !strings.Contains(text, "signed in with the password") {
			t.Fatal(text)
		}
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
	if err == nil || err.Error() != "refused here\nand this" {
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
