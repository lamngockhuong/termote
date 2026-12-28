package core

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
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
	for kind, title := range map[string]string{"schedule_missed": "A scheduled run did not start",
		"schedule_skipped": "A scheduled run was skipped: the one before is not done", "schedule_proposed": "An agent proposes a schedule",
		"pr_trigger_proposed": "An agent proposes a pull request trigger"} {
		if n, ok := compose(feedEvent{Kind: kind}); !ok || n.Title != title || n.Link != planLink || !ValidLink(n.Link) ||
			n.ID != "termote-"+strings.ReplaceAll(kind, "_", "-") {
			t.Fatalf("%s: %+v", kind, n)
		}
	}
	if n, ok := compose(feedEvent{Kind: "job_review", JobID: "aaaaaaaaaaaaaaaa"}); !ok || n.Body != "Fix the login" ||
		n.Link != "/#/overview?plan=1&job=aaaaaaaaaaaaaaaa" || n.ID != "termote-job-aaaaaaaaaaaaaaaa" || !ValidLink(n.Link) {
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

// handlerTransport answers a client's requests from a handler.
type handlerTransport struct{ http.Handler }

func (h handlerTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w.Result(), nil
}

// A tab nobody named is called by its conversation's title, on a machine too;
// by the backend's name in a workspace hidden here or a worktree of one, and
// while the page has not told which ones are hidden. The pane a click opens
// stays the event's. No title is logged.
func TestComposeTitles(t *testing.T) {
	const machine = "0123456789abcdef"
	var logged bytes.Buffer
	log.SetOutput(&logged)
	t.Cleanup(func() { log.SetOutput(os.Stderr) })
	mux := http.NewServeMux()
	answer := func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, titledSnapshot) }
	mux.HandleFunc("/api/mux/snapshot", answer)
	mux.HandleFunc("/api/machines/"+machine+"/mux/snapshot", answer)
	f, b := newTestFeed(t, "serve")
	b.client = &http.Client{Transport: handlerTransport{mux}}
	prefs := f.proxy.Prefs
	body := func(group, tab, pane, on string) string {
		t.Helper()
		ev := feedEvent{Kind: "blocked", GroupID: group, TabID: tab, PaneID: pane, MachineID: on}
		n, ok := f.compose(context.Background(), b, ev)
		if !ok || n.Link != paneLink(on, ev) || n.pane != pane {
			t.Fatalf("%+v", n)
		}
		return n.Body
	}
	check := func(what, got, want string) {
		t.Helper()
		if got != want {
			t.Errorf("%s: %q, want %q", what, got, want)
		}
	}
	check("hidden not known", body("$1", "@1", "%2", ""), "claude · proj / 6")
	postPrefs(t, prefs, `{"hidden":["\u0000secret"]}`)
	check("titled", body("$1", "@1", "%2", ""), "claude · proj / Fix the login bug")
	check("another pane of the tab", body("$1", "@1", "%1", ""), "claude · proj / Fix the login bug")
	check("a name the user gave", body("$1", "@5", "%5", ""), "codex · proj / api")
	check("nothing left once cleaned", body("$1", "@6", "%6", ""), "codex · proj / 7")
	check("hidden", body("$2", "@2", "%3", ""), "claude · 8")
	check("hidden checkout", body("$3", "@3", "%4", ""), "claude · 9")
	check("a machine's, hidden here only", body("$2", "@2", "%3", machine), "claude · secret / Ship the secret")
	postPrefs(t, prefs, `{"hidden":["`+machine+`\u0000secret"]}`)
	check("hidden on the machine", body("$2", "@2", "%3", machine), "claude · 8")
	check("its worktree", body("$3", "@3", "%4", machine), "claude · 9")
	prefs.ForgetHidden()
	check("forgotten", body("$1", "@1", "%2", ""), "claude · proj / 6")
	// No snapshot: no name at all.
	postPrefs(t, prefs, `{"hidden":[]}`)
	check("no snapshot", body("$1", "@1", "%2", "fedcba9876543210"), "")
	if logged.Len() != 0 {
		t.Errorf("logged: %s", logged.String())
	}
}

func TestComposeHiddenJob(t *testing.T) {
	f, b := newTestFeed(t, "serve")
	ctx := context.Background()
	body := func(kind, job, machine string) string {
		t.Helper()
		n, ok := f.compose(ctx, b, feedEvent{Kind: kind, JobID: job, MachineID: machine})
		if !ok || n.Title == "" || n.Link != jobLink(machine, job) || !ValidLink(n.Link) {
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
	if n, _ := f.compose(context.Background(), dead, feedEvent{Kind: "job_check", JobID: "aaaaaaaaaaaaaaaa"}); n.Title != "A job's check did not pass, or it stopped" {
		t.Fatalf("%+v", n)
	}
	if n, _ := f.compose(context.Background(), dead, feedEvent{Kind: "job_dispatch_failed", JobID: "aaaaaaaaaaaaaaaa"}); n.Title != "Termote could not start a job's agent" ||
		n.Body != "A job of the plan needs a look" {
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
	for _, ok := range []string{"/", "/#/s/a/b/c", "/?machine=0123456789abcdef", "/#/overview?plan=1", "/#/overview?plan=1&job=0123456789abcdef"} {
		if !ValidLink(ok) {
			t.Errorf("%q refused", ok)
		}
	}
	for _, bad := range []string{"", "//evil", "/#/s/a/b", "/#/s/a b/c/d", "javascript:alert(1)", "/?machine=x#/s/a/b/c", "/x",
		"/#/overview?plan=1&job=x", "/#/overview?plan=1&job=0123456789abcdef&x=1", "/#/overview?job=0123456789abcdef"} {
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
	// waitUntil waits until the notifications shown so far satisfy ok. The
	// event workers show theirs in any order, another machine's among them,
	// so a count says nothing about which ones arrived.
	waitUntil := func(what string, ok func([]Notification) bool) {
		t.Helper()
		deadline := time.Now().Add(10 * time.Second)
		for {
			mu.Lock()
			done := ok(got)
			l := append([]Notification(nil), got...)
			mu.Unlock()
			if done {
				return
			}
			if time.Now().After(deadline) {
				t.Fatalf("%s: %+v", what, l)
			}
			time.Sleep(10 * time.Millisecond)
		}
	}
	// Each event's worker shows its own: in any order.
	waitUntil("this machine's notifications", func(got []Notification) bool {
		titles := map[string]string{}
		for _, n := range got {
			titles[n.ID] = n.Title
		}
		return titles["%1"] == "Agent needs you" && titles["%3"] == "Agent finished" && titles["termote-settings"] != ""
	})
	// A wake reads the feed again from its start.
	f.Wake()
	f.Wake()
	// The second read shows this machine's two agents again.
	waitUntil("a second read", func(got []Notification) bool {
		seen := map[string]int{}
		for _, n := range got {
			seen[n.ID+" "+n.Title]++
		}
		return seen["%1 Agent needs you"] >= 2 && seen["%3 Agent finished"] >= 2
	})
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

// Every event of a pane ends its token on the feed's loop, shown or not;
// a new read of the feed ends them all.
func TestFeedEndsTokens(t *testing.T) {
	f, b := newTestFeed(t, "serve")
	a := newAnswers(func() (AgentClient, string) { return b, b.Target.ID }, func() string { return "en" })
	a.Buttons = func() bool { return false }
	f.Answers = a
	var quiet atomic.Bool
	quiet.Store(true)
	f.quiet = quiet.Load
	has := func(tok string) bool {
		a.mu.Lock()
		defer a.mu.Unlock()
		return a.records[tok] != nil
	}
	for _, ev := range []feedEvent{
		{Kind: "blocked", GroupID: "$1", TabID: "@1", PaneID: "%1"},
		{Kind: "done", GroupID: "$1", TabID: "@1", PaneID: "%1"},
		{Kind: "blocked", GroupID: "$1", TabID: "@1", PaneID: "%1", MachineID: "0123456789abcdef"},
	} {
		machine := eventMachine(ev)
		tok := a.issue(&answerRecord{machine: machine, pane: "%1"}, a.stamp(paneKey(machine, "%1")))
		other := a.issue(&answerRecord{pane: "%2"}, a.stamp("/%2"))
		f.handle(context.Background(), b, ev)
		if has(tok) || !has(other) {
			t.Fatalf("%+v: tokens %v", ev, a.records)
		}
	}
	quiet.Store(false)
	tok := a.issue(&answerRecord{pane: "%2"}, a.stamp("/%2"))
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if connected, _ := f.read(ctx, b); !connected || has(tok) {
		t.Fatal("a read of the feed kept a token")
	}
	// The feed's end ends them too, before it is read again.
	tok = a.issue(&answerRecord{pane: "%2"}, a.stamp("/%2"))
	f.retry = time.Hour
	ctx, cancel = context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer cancel()
	f.proxy.SetBackend(newFakeBackend(t, "fail"))
	f.Run(ctx)
	if has(tok) {
		t.Fatal("the feed's end kept a token")
	}
}

// A blocked notification gets its buttons on its worker, and a click on
// Deny answers through the link; the feed's loop never waits on a dialog's
// read, the server hanging.
func TestFeedAnswerButtons(t *testing.T) {
	f, b := newTestFeed(t, "serve")
	a := newAnswers(func() (AgentClient, string) { return b, b.Target.ID }, func() string { return "en" })
	a.unknownUnlocked = true
	removed := make(chan string, 1)
	a.Remove = func(id string) { removed <- id }
	f.Answers = a
	shown := make(chan Notification, 8)
	f.notify = func(n Notification) error { shown <- n; return nil }
	f.handle(context.Background(), b, feedEvent{Kind: "blocked", GroupID: "$1", TabID: "@1", PaneID: "%1"})
	var n Notification
	select {
	case n = <-shown:
	case <-time.After(10 * time.Second):
		t.Fatal("no notification")
	}
	if n.Category != categoryPermYesNo || n.Token == "" || n.Body != "Claude Code · proj / main\nBash command\ntouch x" {
		t.Fatalf("%+v", n)
	}
	a.Click(n.Token, "answer-1")
	select {
	case id := <-removed:
		if id != "%1" {
			t.Fatal(id)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("not answered")
	}
	// Allow once is refused by this server: the notice says so.
	n2 := f.Answers.Attach(context.Background(), b, b.Target.ID, "", "%1", Notification{ID: "%1"})
	notices := make(chan Notification, 1)
	a.Notify = func(n Notification) error { notices <- n; return nil }
	if out := a.answer(context.Background(), n2.Token, 0); out != "refused" || (<-notices).Body != NativeText("en", "notify.answer.refused") {
		t.Fatalf("allow once: %q", out)
	}

	// The server hangs on the dialog: the other events show first, the blocked pane after its reads' budget, without
	// buttons.
	f, b = newTestFeed(t, "hangprompt")
	a = newAnswers(func() (AgentClient, string) { return b, b.Target.ID }, func() string { return "en" })
	a.readBudget = 700 * time.Millisecond
	f.Answers = a
	var mu sync.Mutex
	var got []Notification
	f.notify = func(n Notification) error { mu.Lock(); got = append(got, n); mu.Unlock(); return nil }
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go f.Run(ctx)
	deadline := time.Now().Add(10 * time.Second)
	for {
		mu.Lock()
		ids := make([]string, len(got))
		for i, n := range got {
			ids[i] = n.ID
		}
		mu.Unlock()
		// The feed's other events (finished turns, the settings, a
		// machine's pane) all show before the blocked pane.
		if len(ids) >= 4 {
			if ids[3] != "%1" {
				t.Fatalf("order %v", ids)
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("got %v", ids)
		}
		time.Sleep(10 * time.Millisecond)
	}
	mu.Lock()
	defer mu.Unlock()
	if got[3].Category != "" || got[3].Token != "" {
		t.Fatalf("%+v", got[3])
	}
}

// The worker of a key runs one job at a time; a job posted while one
// waits takes its place.
func TestWorkers(t *testing.T) {
	w := newWorkers()
	release := make(chan struct{})
	var mu sync.Mutex
	var ran []int
	job := func(i int) func() {
		return func() {
			if i == 0 {
				<-release
			}
			mu.Lock()
			ran = append(ran, i)
			mu.Unlock()
		}
	}
	w.post("a", job(0))
	time.Sleep(20 * time.Millisecond)
	w.post("a", job(1))
	w.post("a", job(2))
	other := make(chan struct{})
	w.post("b", func() { close(other) })
	select {
	case <-other:
	case <-time.After(5 * time.Second):
		t.Fatal("another key waited")
	}
	close(release)
	deadline := time.Now().Add(5 * time.Second)
	for {
		mu.Lock()
		n := len(ran)
		mu.Unlock()
		w.mu.Lock()
		idle := len(w.running) == 0
		w.mu.Unlock()
		if n == 2 && idle {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("ran %v", ran)
		}
		time.Sleep(5 * time.Millisecond)
	}
	if ran[0] != 0 || ran[1] != 2 {
		t.Fatalf("ran %v", ran)
	}
}

// New addresses of the target's computer reach their own hook only, and
// notify of nothing; a machine's are not the target's.
func TestFeedAddresses(t *testing.T) {
	h := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, `{"seq":4,"kind":"hello"}`+"\n"+`{"seq":5,"kind":"addresses"}`+"\n"+`{"seq":6,"kind":"addresses","machineId":"0123456789abcdef"}`+"\n")
	})
	f, b := newTestFeed(t, "serve")
	b.client = &http.Client{Transport: handlerTransport{h}}
	var told int
	other := func(kind string) { t.Errorf("event %q", kind) }
	f.OnAddresses, f.OnEvent, f.OnTargetEvent = func() { told++ }, other, other
	f.notify = func(n Notification) error { t.Errorf("notified %+v", n); return nil }
	if ok, err := f.read(context.Background(), b); !ok || err != nil || told != 1 {
		t.Errorf("read %v %v, told %d", ok, err, told)
	}
	f.OnAddresses = nil
	f.read(context.Background(), b)
}

// Events the server dropped for a reader that fell behind show as a gap in
// the numbers: one may have told of new addresses.
func TestFeedLostEventsReadAddresses(t *testing.T) {
	for name, c := range map[string]struct {
		lines string
		want  int
	}{
		"none lost":            {`{"seq":4,"kind":"hello"}` + "\n" + `{"seq":5,"kind":"x"}` + "\n" + `{"seq":6,"kind":"x"}`, 0},
		"before hello":         {`{"seq":70,"kind":"hello"}` + "\n" + `{"seq":71,"kind":"x"}`, 0},
		"some lost":            {`{"seq":4,"kind":"hello"}` + "\n" + `{"seq":9,"kind":"x"}` + "\n" + `{"seq":10,"kind":"x"}`, 1},
		"lost before a change": {`{"seq":4,"kind":"hello"}` + "\n" + `{"seq":9,"kind":"addresses"}`, 1},
		"lost twice":           {`{"seq":4,"kind":"hello"}` + "\n" + `{"seq":6,"kind":"x"}` + "\n" + `{"seq":8,"kind":"x"}`, 2},
	} {
		f, b := newTestFeed(t, "serve")
		b.client = &http.Client{Transport: handlerTransport{http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			_, _ = io.WriteString(w, c.lines+"\n")
		})}}
		var told, events int
		f.OnAddresses, f.OnEvent = func() { told++ }, func(string) { events++ }
		if ok, err := f.read(context.Background(), b); !ok || err != nil || told != c.want || events != strings.Count(c.lines, `"x"`) {
			t.Errorf("%s: read %v %v, told %d, want %d, %d events", name, ok, err, told, c.want, events)
		}
	}
}
