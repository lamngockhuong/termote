package core

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

const goodCode = "AAAAA-11111"

// pairAnswer is what a fake pair command prints for code.
func pairAnswer(code, role, target string) []byte {
	return []byte(`{"code":"` + code + `","role":"` + role + `","name":"Desktop","expiresAt":"2026-01-01T00:05:00Z","validFor":0,"target":"` + target + `"}` + "\n")
}

// fakeRunner answers each argv with the answer of its first matching
// argument list, and records what it ran.
type fakeRunner struct {
	mu   sync.Mutex
	ran  [][]string
	on   func(argv []string) ([]byte, error)
	runs atomic.Int32
}

func (f *fakeRunner) run(ctx context.Context, argv []string) ([]byte, error) {
	f.mu.Lock()
	f.ran = append(f.ran, argv)
	f.mu.Unlock()
	f.runs.Add(1)
	return f.on(argv)
}

func has(argv []string, arg string) bool { return slices.Contains(argv, arg) }

func refused(msg string) error { return &CommandError{Message: msg} }

func TestAutoPairJSON(t *testing.T) {
	stubHostname(t, "studio.local", nil)
	var logs bytes.Buffer
	log.SetOutput(&logs)
	t.Cleanup(func() { log.SetOutput(io.Discard) })
	b := newFakeBackend(t, "serve")
	f := &fakeRunner{on: func([]string) ([]byte, error) { return pairAnswer(goodCode, "full", "native"), nil }}
	ans, minted := autoPair(context.Background(), f.run, b)
	if !ans.OK || !minted {
		t.Fatalf("auto pair: %+v %v", ans, minted)
	}
	if got := b.Cookies.Header(); got != "termote_dev=auto1" {
		t.Fatalf("cookie %q", got)
	}
	want := b.Target.Command("pair", "--json", "--role", "full", "--name", "Desktop (studio)", "--expires", "never")
	if len(f.ran) != 1 || !slices.Equal(f.ran[0], want) {
		t.Fatalf("ran %q", f.ran)
	}
	// The code goes into no argv and no log.
	if strings.Contains(logs.String(), goodCode) {
		t.Fatalf("the code was logged: %s", logs.String())
	}
}

func TestAutoPairRefusals(t *testing.T) {
	b := newFakeBackend(t, "serve")
	for _, tc := range []struct {
		name   string
		out    []byte
		err    error
		want   string
		minted bool
	}{
		{"container", pairAnswer(goodCode, "full", "container"), nil, "auto_container", true},
		{"no target", pairAnswer(goodCode, "full", ""), nil, "auto_container", true},
		{"view role", pairAnswer(goodCode, "view", "native"), nil, "failed", true},
		{"bad code", pairAnswer("aaaaa-11111", "full", "native"), nil, "failed", true},
		{"garbage", []byte("Pair a device\n"), nil, "failed", true},
		{"too much", append(pairAnswer(goodCode, "full", "native"), bytes.Repeat([]byte(" "), autoPairMaxOut)...), nil, "failed", true},
		{"too many devices", pairAnswer("CCCCC-11111", "full", "native"), nil, "auto_too_many_devices", true},
		{"wrong code", pairAnswer("BBBBB-11111", "full", "native"), nil, "wrong", true},
		{"no --json", nil, refused("flag provided but not defined: -json\nsee: termote help"), "auto_old", false},
		{"too many codes", nil, refused("the server refused: too many pairing codes waiting; use one or wait 5 minutes"), "auto_too_many_codes", false},
		{"not running", nil, refused("Termote is not running on port 7680; start it: termote start\nmore"), "auto_refused", false},
		{"not installed", nil, errors.New("exec: \"termote\": executable file not found in $PATH"), "auto_refused", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := &fakeRunner{on: func([]string) ([]byte, error) { return tc.out, tc.err }}
			ans, minted := autoPair(context.Background(), f.run, b)
			if ans.OK || ans.Error != tc.want || minted != tc.minted {
				t.Fatalf("got %+v minted=%v", ans, minted)
			}
			if tc.want == "auto_refused" && (ans.Message == "" || strings.Contains(ans.Message, "\n")) {
				t.Fatalf("message %q", ans.Message)
			}
		})
	}
	// A link that does not start: nothing is run.
	dead := NewBackend(NativeTarget(""), NewLink([]string{filepath.Join(t.TempDir(), "no-termote")}, nil), OpenCookieStore(filepath.Join(t.TempDir(), "c")))
	defer dead.Close()
	f := &fakeRunner{on: func([]string) ([]byte, error) { t.Fatal("ran"); return nil, nil }}
	if ans, _ := autoPair(context.Background(), f.run, dead); ans.Error != "unreachable" {
		t.Fatalf("dead: %+v", ans)
	}
}

func TestRunPairTimeout(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	_, err := runPair(ctx, func(ctx context.Context, _ []string) ([]byte, error) {
		<-ctx.Done()
		return nil, refused("signal: killed")
	}, []string{"termote"})
	if ans := pairRefusal(err); ans.Error != "unreachable" {
		t.Fatalf("timeout: %v %+v", err, ans)
	}
}

func TestCleanMessage(t *testing.T) {
	long := strings.Repeat("é", autoMessageMax+10)
	for in, want := range map[string]string{
		"  \x1b[31mno\x1b[0m server\x07​ here \nsecond": "no server here",
		long: strings.Repeat("é", autoMessageMax) + "…",
		"":   "",
	} {
		if got := cleanMessage(in); got != want {
			t.Errorf("cleanMessage(%q) = %q", in, got)
		}
	}
}

// A 2.38.x CLI has no --json: its text is read, only for a full code on
// its one Code: line, and only when a service is installed (so pair talks
// to the native server).
func TestAutoPairText238(t *testing.T) {
	b := newFakeBackend(t, "v2.38")
	text := "\n\x1b[1m=== Pair a device ===\x1b[0m\n  Code: \x1b[1m" + goodCode + "\x1b[0m (full access, works once, until 15:04)\n" +
		"  The device: never expires.\n  Open on the new device: http://127.0.0.1:7680/pair?code=" + goodCode + "\n"
	runner := func(status, pair string, pairErr error) *fakeRunner {
		return &fakeRunner{on: func(argv []string) ([]byte, error) {
			switch {
			case has(argv, "--json") && has(argv, "pair"):
				return nil, refused("flag provided but not defined: -json")
			case has(argv, "status"):
				return []byte(status), nil
			}
			return []byte(pair), pairErr
		}}
	}
	f := runner(`{"running":true,"supervisor":"systemd"}`, text, nil)
	ans, minted := autoPair(context.Background(), f.run, b)
	if !ans.OK || !minted || b.Cookies.Header() != "termote_dev=auto1" {
		t.Fatalf("2.38 text: %+v %v", ans, minted)
	}
	if want := b.Target.Command(pairTextArgs(appDeviceName())...); len(f.ran) != 3 || !slices.Equal(f.ran[2], want) {
		t.Fatalf("ran %q", f.ran)
	}
	for _, tc := range []struct {
		name, status, pair string
		pairErr            error
		want               string
		minted             bool
	}{
		{"no service", `{"running":true,"supervisor":""}`, text, nil, "auto_container", false},
		{"no status", `nope`, text, nil, "auto_container", false},
		{"too much", `{"supervisor":"systemd"}`, strings.Repeat(" ", autoPairMaxOut+1), nil, "failed", true},
		{"two codes", `{"supervisor":"systemd"}`, text + "  Code: BBBBB-22222 (full access)\n", nil, "failed", true},
		{"two on a line", `{"supervisor":"systemd"}`, "  Code: " + goodCode + " BBBBB-22222 (full access, x)\n", nil, "failed", true},
		{"view only", `{"supervisor":"systemd"}`, strings.Replace(text, "full access", "view only", 1), nil, "failed", true},
		{"refused", `{"supervisor":"launchd"}`, "", refused("too many pairing codes waiting"), "auto_too_many_codes", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ans, minted := autoPair(context.Background(), runner(tc.status, tc.pair, tc.pairErr).run, b)
			if ans.Error != tc.want || minted != tc.minted {
				t.Fatalf("got %+v minted=%v", ans, minted)
			}
		})
	}
	// Another version that refuses --json is told it is too old.
	b9 := newFakeBackend(t, "serve")
	if ans, _ := autoPair(context.Background(), runner("", text, nil).run, b9); ans.Error != "auto_old" {
		t.Fatalf("9.9.9 without --json: %+v", ans)
	}
}

// At most one code per gap, autoMintMax per launch; a press of the user's
// restarts the count once; only minted codes count.
func TestAutoPairerLimits(t *testing.T) {
	b := newFakeBackend(t, "serve")
	answer := pairAnswer(goodCode, "full", "native")
	var answerErr error
	f := &fakeRunner{on: func([]string) ([]byte, error) { return answer, answerErr }}
	a := NewAutoPairer(f.run)
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	a.now = func() time.Time { return now }
	ctx := context.Background()
	for i := range autoMintMax {
		if ans := a.Pair(ctx, b, false); !ans.OK {
			t.Fatalf("pair %d: %+v", i, ans)
		}
		// Within the gap: wait, or past the count, a restart.
		want := "auto_wait"
		if i == autoMintMax-1 {
			want = "auto_limit"
		}
		if ans := a.Pair(ctx, b, false); ans.Error != want {
			t.Fatalf("within the gap %d: %+v", i, ans)
		}
		now = now.Add(autoMintGap)
	}
	if ans := a.Pair(ctx, b, false); ans.Error != "auto_limit" {
		t.Fatalf("past the count: %+v", ans)
	}
	if ans := a.Pair(ctx, b, true); !ans.OK {
		t.Fatalf("the user's press: %+v", ans)
	}
	now = now.Add(autoMintGap)
	for range autoMintMax - 1 {
		_ = a.Pair(ctx, b, true)
		now = now.Add(autoMintGap)
	}
	if ans := a.Pair(ctx, b, true); ans.Error != "auto_limit" {
		t.Fatalf("restarted once only: %+v", ans)
	}
	if got := int(f.runs.Load()); got != 2*autoMintMax {
		t.Fatalf("ran %d", got)
	}
	// Another target has its own count; a failure that minted nothing
	// does not count, but attempts start at most once per autoTryGap.
	other := newFakeBackend(t, "serve")
	other.Target = WSLTarget("Ubuntu")
	answer, answerErr = nil, refused("Termote is not running")
	for range autoMintMax + 2 {
		if ans := a.Pair(ctx, other, false); ans.Error != "auto_refused" {
			t.Fatalf("not minted: %+v", ans)
		}
		if ans := a.Pair(ctx, other, true); ans.Error != "auto_wait" {
			t.Fatalf("right after an attempt: %+v", ans)
		}
		now = now.Add(autoTryGap)
	}
}

// A request while an attempt runs waits for its answer instead of
// starting another one.
func TestAutoPairerJoins(t *testing.T) {
	b := newFakeBackend(t, "serve")
	release := make(chan struct{})
	started := make(chan struct{}, 4)
	f := &fakeRunner{on: func([]string) ([]byte, error) {
		started <- struct{}{}
		<-release
		return pairAnswer(goodCode, "full", "native"), nil
	}}
	a := NewAutoPairer(f.run)
	answers := make(chan signinAnswer, 2)
	go func() { answers <- a.Pair(context.Background(), b, false) }()
	<-started
	go func() { answers <- a.Pair(context.Background(), b, true) }()
	// A waiter whose page went away stops waiting; the attempt goes on.
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if ans := a.Pair(ctx, b, false); ans.Error != "failed" {
		t.Fatalf("cancelled waiter: %+v", ans)
	}
	close(release)
	for range 2 {
		if ans := <-answers; !ans.OK {
			t.Fatalf("joined: %+v", ans)
		}
	}
	if n := f.runs.Load(); n != 1 {
		t.Fatalf("ran %d times", n)
	}
}

// A backend of the same target made after a switch away and back does not
// join the previous backend's attempt: its cookie goes to that one's store.
func TestAutoPairerOtherBackendWaits(t *testing.T) {
	b := newFakeBackend(t, "serve")
	release := make(chan struct{})
	started := make(chan struct{}, 1)
	f := &fakeRunner{on: func([]string) ([]byte, error) {
		started <- struct{}{}
		<-release
		return pairAnswer(goodCode, "full", "native"), nil
	}}
	a := NewAutoPairer(f.run)
	done := make(chan signinAnswer, 1)
	go func() { done <- a.Pair(context.Background(), b, false) }()
	<-started
	again := newFakeBackend(t, "serve")
	if ans := a.Pair(context.Background(), again, true); ans.Error != "auto_wait" {
		t.Fatalf("other backend: %+v", ans)
	}
	close(release)
	if ans := <-done; !ans.OK {
		t.Fatalf("first: %+v", ans)
	}
}

// A 2.38.x status that does not answer in time is no container.
func TestPairTextStatusTimeout(t *testing.T) {
	b := newFakeBackend(t, "v2.38")
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	_ = b.Link.Check(context.Background())
	_, ans, minted := pairText(ctx, func(ctx context.Context, _ []string) ([]byte, error) {
		<-ctx.Done()
		return nil, refused("signal: killed")
	}, b)
	if ans.Error != "unreachable" || minted {
		t.Fatalf("got %+v %v", ans, minted)
	}
}

func TestPairRefusalMessages(t *testing.T) {
	if ans := pairRefusal(context.DeadlineExceeded); ans.Error != "unreachable" {
		t.Fatal(ans)
	}
	if flagRefused(errors.New("flag provided but not defined: -json")) {
		t.Fatal("only the CLI's own refusal")
	}
}
