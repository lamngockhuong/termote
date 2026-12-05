package core

import (
	"context"
	"errors"
	"net/http"
	"runtime"
	"slices"
	"strings"
	"testing"
)

func TestLogsQuery(t *testing.T) {
	for _, tt := range []struct {
		which, lines string
		want         string
		n            int
		ok           bool
	}{
		{"", "", "server", 200, true},
		{"all", "50", "all", 50, true},
		{"server", "2000", "server", 2000, true},
		{"server", "49", "", 0, false},
		{"server", "2001", "", 0, false},
		{"server", "x", "", 0, false},
		{"clean", "", "", 0, false},
		{"--lines=1", "", "", 0, false},
	} {
		which, n, err := LogsQuery(tt.which, tt.lines)
		var pe *PhoneError
		if tt.ok != (err == nil) || which != tt.want || n != tt.n || !tt.ok && (!errors.As(err, &pe) || pe.Status != http.StatusBadRequest) {
			t.Errorf("%q %q: %q %d %v", tt.which, tt.lines, which, n, err)
		}
	}
}

func TestLogsRead(t *testing.T) {
	var ran [][]string
	l := &Logs{RunTail: func(_ context.Context, argv []string) ([]byte, bool, error) {
		ran = append(ran, argv)
		return []byte("half a line\n\x1b[1m=== termote ===\x1b[0m\nok \xff\n"), true, nil
	}}
	a, err := l.Read(context.Background(), NativeTarget("termote"), "all", 100)
	if err != nil || a.Text != "=== termote ===\nok �\n" || !a.Cut {
		t.Fatalf("%+v %v", a, err)
	}
	if !slices.Equal(ran[0], []string{"termote", "logs", "all", "--lines=100", "--max-bytes=262144"}) {
		t.Errorf("argv %q", ran[0])
	}
	// A Termote without --max-bytes is read without it.
	ran = nil
	l.RunTail = func(_ context.Context, argv []string) ([]byte, bool, error) {
		ran = append(ran, argv)
		if has(argv, "--max-bytes=262144") {
			return nil, false, &CommandError{Message: "flag provided but not defined: -max-bytes"}
		}
		return []byte("line\n"), false, nil
	}
	if a, err := l.Read(context.Background(), NativeTarget("termote"), "server", 50); err != nil || a.Text != "line\n" || len(ran) != 2 || len(ran[1]) != 4 {
		t.Fatalf("old: %+v %v %q", a, err, ran)
	}
	l.RunTail = func(context.Context, []string) ([]byte, bool, error) {
		return nil, false, &CommandError{Message: "x", Stderr: "[ERROR] no log dir\n"}
	}
	if _, err := l.Read(context.Background(), NativeTarget("termote"), "server", 50); !IsCLIRefusal(err) {
		t.Errorf("refused: %v", err)
	}
}

func TestLogsClean(t *testing.T) {
	var ran [][]string
	answer := `{"files":[{"name":"termote.log","bytes":10}],"bytes":10}`
	var runErr error
	l := &Logs{Run: func(_ context.Context, argv []string) ([]byte, error) {
		ran = append(ran, argv)
		return []byte(answer), runErr
	}}
	tgt := NativeTarget("termote")
	var asked []MachineConfirm
	if c, err := l.Clean(context.Background(), tgt, answers(&asked, false)); err != nil || c.Cleaned || len(ran) != 0 || len(asked) != 1 {
		t.Fatalf("no: %+v %v", c, err)
	}
	c, err := l.Clean(context.Background(), tgt, answers(&asked, true))
	if err != nil || !c.Cleaned || c.Bytes != 10 || !slices.Equal(ran[0], []string{"termote", "logs", "clean", "--json"}) {
		t.Fatalf("yes: %+v %v %q", c, err, ran)
	}
	// One log not emptied fails it, whatever the exit code.
	answer = `{"files":[{"name":"termote.log","bytes":10},{"name":"herdr-autostart.log","error":"permission denied"}],"bytes":10}`
	for _, e := range []error{nil, &CommandError{Message: "exit status 1"}} {
		runErr = e
		if _, err := l.Clean(context.Background(), tgt, answers(&asked, true)); err == nil || !strings.Contains(err.Error(), "herdr-autostart.log could not be emptied: permission denied") {
			t.Errorf("%v: %v", e, err)
		}
	}
	answer, runErr = `{"files":[]}`, &CommandError{Message: "x", Stderr: "[ERROR] broken\n"}
	if _, err := l.Clean(context.Background(), tgt, answers(&asked, true)); !IsCLIRefusal(err) {
		t.Errorf("exit 1 without an error named: %v", err)
	}
	answer = "nope"
	if _, err := l.Clean(context.Background(), tgt, answers(&asked, true)); !IsCLIRefusal(err) {
		t.Errorf("garbage, failed: %v", err)
	}
	runErr = nil
	if _, err := l.Clean(context.Background(), tgt, answers(&asked, true)); err == nil {
		t.Error("garbage")
	}
	runErr = &CommandError{Message: "flag provided but not defined: -json"}
	if _, err := l.Clean(context.Background(), tgt, answers(&asked, true)); !errors.Is(err, errLogsOld) {
		t.Errorf("old: %v", err)
	}
	if !strings.Contains(LogsCleanText("en", "this computer").Message, "Empty the logs of Termote on this computer?") {
		t.Error("text")
	}
}

// runCommandTail keeps the end of a long answer.
func TestRunCommandTail(t *testing.T) {
	b := &logTail{max: 4}
	b.Write([]byte("ab"))
	b.Write([]byte("cdef"))
	if string(b.buf) != "cdef" || !b.cut {
		t.Fatalf("%q %v", b.buf, b.cut)
	}
	if _, _, err := runCommandTail(context.Background(), nil); err == nil {
		t.Error("no command")
	}
	if runtime.GOOS == "windows" {
		return
	}
	out, cut, err := runCommandTail(context.Background(), []string{"sh", "-c", "echo out; echo '[ERROR] bad' >&2; exit 1"})
	var ce *CommandError
	if string(out) != "out\n" || cut || !errors.As(err, &ce) || ce.Message != "bad" {
		t.Fatalf("%q %v %v", out, cut, err)
	}
	if out, _, err := runCommandTail(context.Background(), []string{"sh", "-c", "echo fine"}); err != nil || string(out) != "fine\n" {
		t.Fatalf("%q %v", out, err)
	}
}
