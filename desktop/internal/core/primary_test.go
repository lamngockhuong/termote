package core

import (
	"io"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// shortClaimWaits shortens Claim's and the channel's times for a test.
func shortClaimWaits(t *testing.T) {
	t.Helper()
	orig, origIO := claimWaits, instanceIOWait
	t.Cleanup(func() { claimWaits, instanceIOWait = orig, origIO })
	claimWaits.nonce = 400 * time.Millisecond
	claimWaits.answer = 400 * time.Millisecond
	claimWaits.handover = 1200 * time.Millisecond
	claimWaits.poll = 20 * time.Millisecond
	instanceIOWait = 300 * time.Millisecond
}

// openLock opens an InstanceLock in dir, one copy of the app, closed with
// the test.
func openLock(t *testing.T, dir string) *InstanceLock {
	t.Helper()
	l, err := OpenInstanceLockWait(dir, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(l.Close)
	return l
}

// servePrimary makes l the primary of its dir, listening, and counts the
// windows shown.
func servePrimary(t *testing.T, l *InstanceLock) *atomic.Int32 {
	t.Helper()
	if got := l.Claim(""); got != ClaimPrimary {
		t.Fatalf("first copy: %v", got)
	}
	var shown atomic.Int32
	if err := l.ServeShow(func() bool { shown.Add(1); return true }); err != nil {
		t.Fatal(err)
	}
	return &shown
}

func waitShown(t *testing.T, shown *atomic.Int32, want int32) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for shown.Load() < want {
		if time.Now().After(deadline) {
			t.Fatalf("shown %d times, want %d", shown.Load(), want)
		}
		time.Sleep(5 * time.Millisecond)
	}
	time.Sleep(50 * time.Millisecond)
	if got := shown.Load(); got != want {
		t.Fatalf("shown %d times, want %d", got, want)
	}
}

// Two copies in one dir: the second shows the first's window and does not
// run; the first shows it once.
func TestPrimaryClaimShows(t *testing.T) {
	shortClaimWaits(t)
	dir := t.TempDir()
	a := openLock(t, dir)
	shown := servePrimary(t, a)
	if err := a.ServeShow(func() bool { return true }); err == nil {
		t.Fatal("listened twice")
	}
	b := openLock(t, dir)
	if got := b.Claim(""); got != ClaimShown {
		t.Fatalf("second copy: %v", got)
	}
	waitShown(t, shown, 1)
	if err := b.ServeShow(func() bool { return true }); err == nil {
		t.Fatal("a copy that is not the primary listened")
	}
	// Another launch within instanceShowGap is answered, but shows nothing
	// more.
	if err := sendShow(dir); err != nil {
		t.Fatal(err)
	}
	waitShown(t, shown, 1)
	time.Sleep(instanceShowGap)
	if err := sendShow(dir); err != nil {
		t.Fatal(err)
	}
	waitShown(t, shown, 2)
}

// What a launch does not send is dropped, unanswered; a connection that
// sends nothing is cut after instanceIOWait; neither shows the window.
func TestPrimaryDropsOtherLines(t *testing.T) {
	shortClaimWaits(t)
	dir := t.TempDir()
	shown := servePrimary(t, openLock(t, dir))
	for _, line := range []string{"termote-desktop/1 open termote://x\n", "termote-desktop/2 show\n", "show\n", string(make([]byte, 300)) + "\n", ""} {
		c, err := dialInstance(dir)
		if err != nil {
			t.Fatal(err)
		}
		_ = c.SetDeadline(time.Now().Add(2 * time.Second))
		if line != "" {
			// A long line may fail part way: the primary cut it (a Windows
			// pipe then refuses the rest).
			_, _ = io.WriteString(c, line)
		}
		start := time.Now()
		b, _ := io.ReadAll(c)
		c.Close()
		if len(b) != 0 {
			t.Fatalf("%q answered %q", line, b)
		}
		if line == "" && time.Since(start) < instanceIOWait/2 {
			t.Fatal("a silent connection was cut at once")
		}
	}
	waitShown(t, shown, 0)
	if err := sendShow(dir); err != nil {
		t.Fatal(err)
	}
	waitShown(t, shown, 1)
}

// ReleaseRunning (the old copy of an update) lets the new one in at once,
// and closes the channel.
func TestPrimaryReleaseRunning(t *testing.T) {
	shortClaimWaits(t)
	dir := t.TempDir()
	a := openLock(t, dir)
	servePrimary(t, a)
	a.ReleaseRunning()
	if err := sendShow(dir); err == nil {
		t.Fatal("the channel answered after ReleaseRunning")
	}
	b := openLock(t, dir)
	start := time.Now()
	if got := b.Claim("nonce"); got != ClaimPrimary {
		t.Fatalf("new copy: %v", got)
	}
	if time.Since(start) > 200*time.Millisecond {
		t.Fatal("the new copy waited")
	}
	shown := servePrimary(t, b)
	c := openLock(t, dir)
	if got := c.Claim(""); got != ClaimShown {
		t.Fatalf("a launch after the update: %v", got)
	}
	waitShown(t, shown, 1)
}

// The new copy of an update waits for the lock, and ends when it never
// comes.
func TestPrimaryNonceWaits(t *testing.T) {
	shortClaimWaits(t)
	dir := t.TempDir()
	a := openLock(t, dir)
	servePrimary(t, a)
	b := openLock(t, dir)
	if got := b.Claim("nonce"); got != ClaimLate {
		t.Fatalf("lock never let go: %v", got)
	}
	go func() {
		time.Sleep(100 * time.Millisecond)
		a.ReleaseRunning()
	}()
	if got := b.Claim("nonce"); got != ClaimPrimary {
		t.Fatalf("lock let go: %v", got)
	}
}

// A copy holding the lock that never answers: the launch gives up and
// says so, never running beside it.
func TestPrimaryNoAnswer(t *testing.T) {
	shortClaimWaits(t)
	dir := t.TempDir()
	a := openLock(t, dir)
	if got := a.Claim(""); got != ClaimPrimary {
		t.Fatal(got)
	}
	b := openLock(t, dir)
	start := time.Now()
	if got := b.Claim(""); got != ClaimNoAnswer {
		t.Fatalf("no answer: %v", got)
	}
	if time.Since(start) < claimWaits.answer {
		t.Fatal("gave up early")
	}
}

// A launch finding the lock free while an update hands over (another
// process holds self-update.lock) waits for the update's new copy and
// shows it, rather than taking its place.
func TestPrimaryHandover(t *testing.T) {
	shortClaimWaits(t)
	dir := t.TempDir()
	old := openLock(t, dir)
	if err := old.BeginUpdate(); err != nil {
		t.Fatal(err)
	}
	old.EndUpdate()
	old.mu.Lock()
	if err := old.takeUpdate(); err != nil {
		t.Fatal(err)
	}
	old.mu.Unlock()
	old.ReleaseRunning()

	launch := openLock(t, dir)
	newCopy := openLock(t, dir)
	shown := make(chan *atomic.Int32, 1)
	go func() {
		time.Sleep(200 * time.Millisecond)
		if got := newCopy.Claim("nonce"); got != ClaimPrimary {
			t.Errorf("new copy: %v", got)
			shown <- nil
			return
		}
		var n atomic.Int32
		if err := newCopy.ServeShow(func() bool { n.Add(1); return true }); err != nil {
			t.Error(err)
		}
		shown <- &n
	}()
	if got := launch.Claim(""); got != ClaimShown {
		t.Fatalf("launch during the handover: %v", got)
	}
	if n := <-shown; n != nil {
		waitShown(t, n, 1)
	}
}

// When the update's new copy never comes, the launch runs once the
// handover's time is up.
func TestPrimaryHandoverTimesOut(t *testing.T) {
	shortClaimWaits(t)
	dir := t.TempDir()
	old := openLock(t, dir)
	old.mu.Lock()
	if err := old.takeUpdate(); err != nil {
		t.Fatal(err)
	}
	old.mu.Unlock()
	old.ReleaseRunning()
	launch := openLock(t, dir)
	start := time.Now()
	if got := launch.Claim(""); got != ClaimPrimary {
		t.Fatalf("after the handover: %v", got)
	}
	if time.Since(start) < claimWaits.handover {
		t.Fatal("ran during the handover")
	}
	if launch.updateHeld() != true {
		t.Fatal("the old copy's update lock not seen")
	}
	old.Close()
	if launch.updateHeld() {
		t.Fatal("update lock held after the old copy ended")
	}
}

// The update lock this copy holds itself is no handover.
func TestPrimaryOwnUpdateNotHeld(t *testing.T) {
	l := openLock(t, t.TempDir())
	if err := l.BeginStage(); err != nil {
		t.Fatal(err)
	}
	if l.updateHeld() {
		t.Fatal("its own update lock")
	}
}

func TestReadInstanceLine(t *testing.T) {
	for in, want := range map[string]string{
		"termote-desktop/1 show\n":       "termote-desktop/1 show",
		"ok\nmore":                       "ok",
		"no newline":                     "",
		string(make([]byte, 256)) + "\n": "",
	} {
		got, err := readInstanceLine(strings.NewReader(in))
		if got != want || (want == "") != (err != nil) {
			t.Fatalf("%q: %q, %v", in, got, err)
		}
	}
}

func TestInstanceHash(t *testing.T) {
	a, b := instanceHash("/a/termote-desktop"), instanceHash("/a/termote-desktop-store")
	if len(a) != 16 || a == b || a != instanceHash("/a/termote-desktop") {
		t.Fatalf("%q %q", a, b)
	}
}

// A primary that refuses (it quits) does not answer: the launch tries again,
// and runs once that copy is gone.
func TestPrimaryRefusesWhileQuitting(t *testing.T) {
	shortClaimWaits(t)
	dir := t.TempDir()
	a := openLock(t, dir)
	if a.Claim("") != ClaimPrimary {
		t.Fatal("not primary")
	}
	var asked atomic.Int32
	if err := a.ServeShow(func() bool { asked.Add(1); return false }); err != nil {
		t.Fatal(err)
	}
	if err := sendShow(dir); err == nil {
		t.Fatal("answered while quitting")
	}
	go func() {
		time.Sleep(150 * time.Millisecond)
		a.Close()
	}()
	b := openLock(t, dir)
	if got := b.Claim(""); got != ClaimPrimary {
		t.Fatalf("launch while the other quit: %v", got)
	}
	if asked.Load() < 2 {
		t.Fatalf("asked %d times", asked.Load())
	}
}

// A launch at login finding a copy running ends at once, without showing
// its window; finding none it runs; with a nonce it is Claim.
func TestPrimaryClaimQuiet(t *testing.T) {
	shortClaimWaits(t)
	dir := t.TempDir()
	a := openLock(t, dir)
	if got := a.ClaimQuiet(""); got != ClaimPrimary {
		t.Fatalf("first copy: %v", got)
	}
	var shown atomic.Int32
	if err := a.ServeShow(func() bool { shown.Add(1); return true }); err != nil {
		t.Fatal(err)
	}
	b := openLock(t, dir)
	start := time.Now()
	if got := b.ClaimQuiet(""); got != ClaimRunning {
		t.Fatalf("second copy: %v", got)
	}
	if time.Since(start) > claimWaits.answer {
		t.Fatal("waited for an answer")
	}
	time.Sleep(50 * time.Millisecond)
	if shown.Load() != 0 {
		t.Fatal("the running copy's window was shown")
	}
	if got := b.ClaimQuiet("nonce"); got != ClaimLate {
		t.Fatalf("with a nonce: %v", got)
	}
	// A copy that never answers: still no wait.
	c := openLock(t, t.TempDir())
	if got := c.Claim(""); got != ClaimPrimary {
		t.Fatal(got)
	}
	d := openLock(t, c.dir)
	start = time.Now()
	if got := d.ClaimQuiet(""); got != ClaimRunning || time.Since(start) > claimWaits.answer {
		t.Fatalf("silent copy: %v", got)
	}
}

// A launch at login during an update's handover ends once the new copy
// holds the lock, without showing it; when none comes, it runs.
func TestPrimaryClaimQuietHandover(t *testing.T) {
	shortClaimWaits(t)
	handover := func(dir string) *InstanceLock {
		old := openLock(t, dir)
		old.mu.Lock()
		if err := old.takeUpdate(); err != nil {
			t.Fatal(err)
		}
		old.mu.Unlock()
		old.ReleaseRunning()
		return old
	}
	dir := t.TempDir()
	handover(dir)
	launch := openLock(t, dir)
	newCopy := openLock(t, dir)
	go func() {
		time.Sleep(200 * time.Millisecond)
		if got := newCopy.Claim("nonce"); got != ClaimPrimary {
			t.Errorf("new copy: %v", got)
		}
	}()
	if got := launch.ClaimQuiet(""); got != ClaimRunning {
		t.Fatalf("launch during the handover: %v", got)
	}

	dir = t.TempDir()
	handover(dir)
	launch = openLock(t, dir)
	start := time.Now()
	if got := launch.ClaimQuiet(""); got != ClaimPrimary {
		t.Fatalf("after the handover: %v", got)
	}
	if time.Since(start) < claimWaits.handover {
		t.Fatal("ran during the handover")
	}
}
