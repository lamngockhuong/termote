package core

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func i64(v int64) *int64 { return &v }

func newTestFeed(t *testing.T, mode string) (*Feed, *Backend) {
	t.Helper()
	b := newFakeBackend(t, mode)
	_ = b.Cookies.Update([]*http.Cookie{{Name: "termote_dev", Value: "dev1"}})
	p, _ := newTestProxy(t, b)
	return NewFeed(p, func(Notification) error { return nil }, nil), b
}

func TestCompose(t *testing.T) {
	f, b := newTestFeed(t, "serve")
	ctx := context.Background()
	compose := func(ev feedEvent) (Notification, bool) { return f.compose(ctx, b, ev) }
	pane := feedEvent{Kind: "blocked", GroupID: "$1", TabID: "@1", PaneID: "%1"}

	n, ok := compose(pane)
	if !ok || n.Title != "Agent needs you" || n.Body != "Claude Code · proj / main" || n.ID != "%1" || n.Link != "/#/s/%241/%401/%251" {
		t.Fatalf("blocked: %+v", n)
	}
	// A named pane, Vietnamese.
	f.proxy.Prefs.locale = "vi"
	n, _ = compose(feedEvent{Kind: "done", GroupID: "$1", TabID: "@1", PaneID: "%2"})
	if n.Title != "Agent đã xong" || n.Body != "reviewer · proj / main" {
		t.Fatalf("done vi: %+v", n)
	}
	f.proxy.Prefs.locale = "fr"
	if n, _ = compose(pane); n.Title != "Agent needs you" {
		t.Fatalf("unknown locale: %+v", n)
	}
	f.proxy.Prefs.locale = ""
	// A hidden workspace, and a worktree whose checkout is hidden.
	f.proxy.Prefs.hidden = map[string]bool{"\x00secret": true}
	if n, _ = compose(feedEvent{Kind: "blocked", GroupID: "$2", TabID: "@2", PaneID: "%3"}); n.Body != "Codex · work" {
		t.Fatalf("hidden: %+v", n)
	}
	if n, _ = compose(feedEvent{Kind: "blocked", GroupID: "$3", TabID: "@3", PaneID: "%4"}); n.Body != "Agent · wt" {
		t.Fatalf("hidden parent: %+v", n)
	}
	f.proxy.Prefs.hidden = nil
	// A machine's pane.
	n, _ = compose(feedEvent{Kind: "blocked", GroupID: "$1", TabID: "@1", PaneID: "%1", MachineID: "0123456789abcdef"})
	if n.ID != "0123456789abcdef/%1" || n.Link != "/?machine=0123456789abcdef#/s/%241/%401/%251" || n.Body == "" || !ValidLink(n.Link) {
		t.Fatalf("machine: %+v", n)
	}
	// A bad machine id is this server's; a pane gone from the snapshot has no body.
	if n, _ = compose(feedEvent{Kind: "blocked", GroupID: "$9", TabID: "@9", PaneID: "%9", MachineID: "../x"}); n.Body != "Agent" || n.ID != "%9" {
		t.Fatalf("gone: %+v", n)
	}
	// Finished turns as the page chose.
	f.proxy.Prefs.notifyDone = "off"
	if _, ok := compose(feedEvent{Kind: "done", GroupID: "$1", TabID: "@1", PaneID: "%1"}); ok {
		t.Fatal("done while off")
	}
	f.proxy.Prefs.notifyDone = "long"
	if _, ok := compose(feedEvent{Kind: "done", GroupID: "$1", TabID: "@1", PaneID: "%1", WorkedMs: i64(1000)}); ok {
		t.Fatal("short turn while long")
	}
	if _, ok := compose(feedEvent{Kind: "done", GroupID: "$1", TabID: "@1", PaneID: "%1", WorkedMs: i64(61000)}); !ok {
		t.Fatal("long turn")
	}
	// Focused window: no pane notification.
	f.quiet = func() bool { return true }
	if _, ok := compose(pane); ok {
		t.Fatal("quiet")
	}
	// Settings and jobs notify even then.
	if n, ok := compose(feedEvent{Kind: "settings"}); !ok || n.ID != "termote-settings" || n.Link != "/" {
		t.Fatalf("settings: %+v", n)
	}
	if n, ok := compose(feedEvent{Kind: "worktree-setup"}); !ok || n.Title != "An agent proposes a worktree setup" {
		t.Fatalf("worktree: %+v", n)
	}
	if n, ok := compose(feedEvent{Kind: "job_review", JobID: "aaaaaaaaaaaaaaaa"}); !ok || n.Body != "Fix the login" ||
		n.Link != planLink || n.ID != "termote-job-aaaaaaaaaaaaaaaa" || !ValidLink(n.Link) {
		t.Fatalf("job: %+v", n)
	}
	if n, _ := compose(feedEvent{Kind: "job_review", JobID: "bbbbbbbbbbbbbbbb"}); n.Body != "A job is ready for you to review" {
		t.Fatalf("job fallback: %+v", n)
	}
	if n, _ := compose(feedEvent{Kind: "job_merged", JobID: "bbbbbbbbbbbbbbbb"}); n.Body != "A job of the plan needs a look" || n.Title != "Pull requests merged" {
		t.Fatalf("job other: %+v", n)
	}
	for _, ev := range []feedEvent{
		{Kind: "job_ci_failed", JobID: "nope"},
		{Kind: "unknown"},
		{Kind: "blocked", GroupID: "$1"},
	} {
		if _, ok := compose(ev); ok {
			t.Errorf("%+v notified", ev)
		}
	}
}

func TestComposeHiddenJob(t *testing.T) {
	f, b := newTestFeed(t, "serve")
	ctx := context.Background()
	body := func(kind, job, machine string) string {
		t.Helper()
		n, ok := f.compose(ctx, b, feedEvent{Kind: kind, JobID: job, MachineID: machine})
		if !ok || n.Title == "" || n.Link != planLink {
			t.Fatalf("%s %s %s: %+v", kind, job, machine, n)
		}
		return n.Body
	}
	const (
		review   = "A job is ready for you to review"
		other    = "A job of the plan needs a look"
		machine  = "0123456789abcdef"
		noSnapMc = "fedcba9876543210"
	)
	// Nothing hidden: every title, without reading a snapshot (the second
	// machine answers none).
	for _, c := range [][2]string{{"cccccccccccccccc", "Ship secret"}, {"dddddddddddddddd", "Tidy secret"}, {"eeeeeeeeeeeeeeee", "Old work"}} {
		if got := body("job_review", c[0], ""); got != c[1] {
			t.Errorf("%s: %q", c[0], got)
		}
		if got := body("job_review", c[0], noSnapMc); got != c[1] {
			t.Errorf("%s without snapshot: %q", c[0], got)
		}
	}
	// "secret" hidden here: its job and its worktree's (workspaceNow) are
	// not named; a job with no workspace or a gone one is.
	f.proxy.Prefs.hidden = map[string]bool{"\x00secret": true}
	if got := body("job_review", "cccccccccccccccc", ""); got != review {
		t.Errorf("hidden: %q", got)
	}
	if got := body("job_merged", "dddddddddddddddd", ""); got != other {
		t.Errorf("hidden checkout: %q", got)
	}
	if got := body("job_review", "aaaaaaaaaaaaaaaa", ""); got != "Fix the login" {
		t.Errorf("no workspace: %q", got)
	}
	if got := body("job_review", "eeeeeeeeeeeeeeee", ""); got != "Old work" {
		t.Errorf("gone workspace: %q", got)
	}
	// A machine's job follows that machine's key.
	if got := body("job_review", "cccccccccccccccc", machine); got != "Ship secret" {
		t.Errorf("machine, hidden here only: %q", got)
	}
	f.proxy.Prefs.hidden = map[string]bool{machine + "\x00secret": true}
	if got := body("job_ci_failed", "cccccccccccccccc", machine); got != other {
		t.Errorf("machine hidden: %q", got)
	}
	if got := body("job_review", "cccccccccccccccc", ""); got != "Ship secret" {
		t.Errorf("hidden on the machine only: %q", got)
	}
	// Something hidden and no snapshot: the generic text.
	if got := body("job_review", "aaaaaaaaaaaaaaaa", noSnapMc); got != "Fix the login" {
		t.Errorf("no workspace, no snapshot: %q", got)
	}
	if got := body("job_review", "cccccccccccccccc", noSnapMc); got != review {
		t.Errorf("no snapshot: %q", got)
	}
}

func TestComposeWithoutSnapshot(t *testing.T) {
	f, _ := newTestFeed(t, "serve")
	dead := NewBackend(NativeTarget(""), NewLink([]string{"/nonexistent/termote"}, nil), OpenCookieStore(t.TempDir()+"/c"))
	defer dead.Close()
	n, ok := f.compose(context.Background(), dead, feedEvent{Kind: "blocked", GroupID: "$1", TabID: "@1", PaneID: "%1"})
	if !ok || n.Body != "" {
		t.Fatalf("%+v", n)
	}
	if n, _ := f.compose(context.Background(), dead, feedEvent{Kind: "job_pr_review", JobID: "aaaaaaaaaaaaaaaa"}); n.Body != "A job of the plan needs a look" {
		t.Fatalf("%+v", n)
	}
}

func TestDoneAllowed(t *testing.T) {
	if doneAllowed("off", nil) || !doneAllowed("always", i64(1)) || !doneAllowed("long", nil) ||
		doneAllowed("long", i64(59999)) || !doneAllowed("long", i64(60000)) {
		t.Fatal("doneAllowed")
	}
}

func TestLinksAndNames(t *testing.T) {
	if got := encodeURIComponent("a b/é$-_.!~*'()"); got != "a%20b%2F%C3%A9%24-_.!~*'()" {
		t.Fatal(got)
	}
	for _, ok := range []string{"/", "/#/s/a/b/c", "/?machine=0123456789abcdef", "/#/overview?plan=1"} {
		if !ValidLink(ok) {
			t.Errorf("%q refused", ok)
		}
	}
	for _, bad := range []string{"", "//evil", "/#/s/a/b", "/#/s/a b/c/d", "javascript:alert(1)", "/?machine=x#/s/a/b/c", "/x"} {
		if ValidLink(bad) {
			t.Errorf("%q accepted", bad)
		}
	}
	if got := cleanName(" \u202eab\u200bc\x07\ufeff\u00ad "); got != "abc" {
		t.Fatalf("%q", got)
	}
	if got := cleanName(strings.Repeat("é", 70)); len([]rune(got)) != nameMax {
		t.Fatal(len([]rune(got)))
	}
	for _, r := range []rune{0x1f, 0x85, 0x2061, 0x2067, 0xfffa, 0xe0001, 0x61c, 0x3164} {
		if !unsafeRune(r) {
			t.Errorf("%U", r)
		}
	}
	if unsafeRune('a') || unsafeRune('é') {
		t.Fatal("safe runes")
	}
	if hiddenKey("m", " x ") != "m\x00x" {
		t.Fatal("hiddenKey")
	}
}

func TestFeedRunNotifies(t *testing.T) {
	f, _ := newTestFeed(t, "serve")
	var mu sync.Mutex
	var got []Notification
	f.notify = func(n Notification) error {
		mu.Lock()
		got = append(got, n)
		mu.Unlock()
		return errors.New("logged only")
	}
	var connects atomic.Int32
	f.OnConnect = func() { connects.Add(1) }
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { f.Run(ctx); close(done) }()
	waitFor := func(n int) {
		t.Helper()
		deadline := time.Now().Add(10 * time.Second)
		for {
			mu.Lock()
			l := len(got)
			mu.Unlock()
			if l >= n {
				return
			}
			if time.Now().After(deadline) {
				t.Fatalf("got %d notifications, want %d", l, n)
			}
			time.Sleep(10 * time.Millisecond)
		}
	}
	waitFor(3)
	mu.Lock()
	if got[0].Title != "Agent needs you" || got[1].Title != "Agent finished" || got[2].ID != "termote-settings" {
		t.Fatalf("%+v", got)
	}
	mu.Unlock()
	// A wake reads the feed again from its start.
	f.Wake()
	f.Wake()
	waitFor(6)
	// Once per read of the feed, not per event.
	if n := connects.Load(); n < 2 || n > 3 {
		t.Fatalf("%d connects", n)
	}
	cancel()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("Run did not end")
	}
}

func TestFeedRunRetries(t *testing.T) {
	// Signed out: the feed answers 401, and Run waits before it tries again.
	b := newFakeBackend(t, "serve")
	p, _ := newTestProxy(t, b)
	calls := 0
	f := NewFeed(p, func(Notification) error { calls++; return nil }, nil)
	f.retry, f.retryMax = 10*time.Millisecond, 20*time.Millisecond
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	f.Run(ctx)
	if calls != 0 {
		t.Fatal(calls)
	}
	// No backend: it waits, and a wake ends the wait.
	p.SetBackend(nil)
	f.retry = time.Hour
	ctx, cancel = context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { f.Run(ctx); close(done) }()
	f.Wake()
	time.Sleep(50 * time.Millisecond)
	cancel()
	<-done
	// A read that cannot start.
	var nilCtx context.Context
	if _, err := f.read(nilCtx, b); err == nil {
		t.Fatal("nil ctx")
	}
	dead := NewBackend(NativeTarget(""), NewLink([]string{"/nonexistent/termote"}, nil), b.Cookies)
	defer dead.Close()
	if _, err := f.read(context.Background(), dead); err == nil {
		t.Fatal("dead")
	}
}

func TestFeedWakeAndHandle(t *testing.T) {
	f, b := newTestFeed(t, "serve")
	f.Wake()
	f.Wake() // a second wake while one waits changes nothing
	if len(f.wake) != 1 {
		t.Fatal(len(f.wake))
	}
	called := false
	f.notify = func(Notification) error { called = true; return nil }
	f.handle(context.Background(), b, feedEvent{Kind: "unknown"})
	if called {
		t.Fatal("notified an unknown kind")
	}
}
