package core

import (
	"archive/zip"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// fakeSwap is an OS whose app is the file cur and whose package is the
// app itself; launch runs onLaunch.
type fakeSwap struct {
	cur      string
	locErr   error
	checkErr error
	mu       sync.Mutex
	launched []string // the nonces, "" for a start without one
	onLaunch func(path, nonce string) (*os.Process, error)
}

func (f *fakeSwap) locate(string) (string, error) { return f.cur, f.locErr }
func (f *fakeSwap) checkCurrent(context.Context, string, string, func(context.Context, string) ([]byte, error)) error {
	return f.checkErr
}
func (f *fakeSwap) prepare(pkg, _, _, _ string) (string, error) { return pkg, nil }
func (f *fakeSwap) launch(path, nonce string) (*os.Process, error) {
	f.mu.Lock()
	f.launched = append(f.launched, nonce)
	f.mu.Unlock()
	if f.onLaunch != nil {
		return f.onLaunch(path, nonce)
	}
	return nil, nil
}

func (f *fakeSwap) starts() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.launched...)
}

type swapHarness struct {
	t     *testing.T
	dir   string // the config dir
	cur   string // the app
	plat  *fakeSwap
	rel   *fakeRelease
	lock  *InstanceLock
	inst  *SelfInstaller
	clock *fakeClock
}

const (
	oldApp = "old app"
	newApp = "new app"
)

func newSwapHarness(t *testing.T) *swapHarness {
	t.Helper()
	h := &swapHarness{t: t, dir: t.TempDir(), clock: newFakeClock()}
	h.cur = filepath.Join(t.TempDir(), "Termote.AppImage")
	if err := os.WriteFile(h.cur, []byte(oldApp), 0o755); err != nil {
		t.Fatal(err)
	}
	h.plat = &fakeSwap{cur: h.cur}
	h.rel = newFakeRelease(t)
	h.rel.publish("2.40.0", map[string][]byte{packageName("linux", "amd64", "2.40.0"): []byte(newApp)})
	h.inst = h.installer("2.39.0")
	return h
}

// installer is the app at version, with a lock of its own (a copy).
func (h *swapHarness) installer(version string) *SelfInstaller {
	h.t.Helper()
	lock, err := OpenInstanceLock(h.dir)
	if err != nil {
		h.t.Fatal(err)
	}
	h.t.Cleanup(lock.Close)
	if h.lock == nil {
		h.lock = lock
	}
	return &SelfInstaller{
		dir: h.dir, version: version, exe: "/opt/x", lock: lock, fetch: h.rel.fetcher("/dl/"), plat: h.plat,
		goos: "linux", goarch: "amd64", now: h.clock.now, wait: 300 * time.Millisecond,
	}
}

func (h *swapHarness) read(p string) string {
	b, err := os.ReadFile(p)
	if err != nil {
		return ""
	}
	return string(b)
}

func (h *swapHarness) apply() *Handoff {
	h.t.Helper()
	var steps []string
	ho, err := h.inst.Apply(context.Background(), "2.40.0", func(s string) { steps = append(steps, s) })
	if err != nil {
		h.t.Fatal(err)
	}
	if len(steps) < 3 || !strings.HasPrefix(steps[len(steps)-1], "Installing") {
		h.t.Fatalf("steps %v", steps)
	}
	if h.read(h.cur) != newApp || h.read(h.cur+".old") != oldApp {
		h.t.Fatalf("not swapped: %q %q", h.read(h.cur), h.read(h.cur+".old"))
	}
	if _, err := readMarker(h.dir); err != nil {
		h.t.Fatal("no marker before the start")
	}
	return ho
}

func TestSelfSwapNewComesUp(t *testing.T) {
	h := newSwapHarness(t)
	ho := h.apply()
	h.plat.onLaunch = func(path, nonce string) (*os.Process, error) {
		go func() {
			time.Sleep(50 * time.Millisecond)
			// The new copy starts: its nonce, then its window.
			inst := h.installer("2.40.0")
			defer inst.lock.Close() // it ends, for the test
			a := inst.AtStart(nonce)
			if a.Exit || a.Confirm == nil || !a.Confirm() {
				t.Errorf("new copy: %+v", a)
			}
		}()
		return nil, nil
	}
	ho.Run()
	if h.read(h.cur) != newApp || readResult(h.dir, ho.marker.Nonce) != resultOK || len(h.plat.starts()) != 1 {
		t.Fatalf("%q %q %v", h.read(h.cur), readResult(h.dir, ho.marker.Nonce), h.plat.starts())
	}
	// The old copy ended (its locks with it): the next start of the new
	// version removes what the update left.
	h.inst.lock.Close()
	if a := h.installer("2.40.0").AtStart(""); a.Exit || a.Confirm != nil {
		t.Fatalf("%+v", a)
	}
	if _, err := os.Stat(h.cur + ".old"); !os.IsNotExist(err) {
		t.Fatal(".old left")
	}
	if _, err := readMarker(h.dir); !os.IsNotExist(err) || readResult(h.dir, ho.marker.Nonce) != "" {
		t.Fatal("marker left")
	}
	if _, err := os.Stat(ho.marker.Tmp); !os.IsNotExist(err) {
		t.Fatal("temporary directory left")
	}
}

func TestSelfSwapNewNeverComesUp(t *testing.T) {
	h := newSwapHarness(t)
	ho := h.apply()
	ho.Run() // nothing starts: the wait runs out
	if h.read(h.cur) != oldApp || h.read(h.cur+".failed") != newApp || readResult(h.dir, ho.marker.Nonce) != resultAbandoned {
		t.Fatalf("%q %q %q", h.read(h.cur), h.read(h.cur+".failed"), readResult(h.dir, ho.marker.Nonce))
	}
	if s := h.plat.starts(); len(s) != 2 || s[0] != ho.marker.Nonce || s[1] != "" {
		t.Fatalf("starts %v", s)
	}
	// The new copy, late, ends without a word; its Confirm says so.
	late := h.installer("2.40.0")
	if a := late.AtStart(ho.marker.Nonce); !a.Exit {
		t.Fatalf("%+v", a)
	}
	late.lock.Close()
	// The old version, started again, removes what the update left.
	h.inst.lock.Close()
	if a := h.installer("2.39.0").AtStart(""); a.Exit || a.Confirm != nil {
		t.Fatalf("%+v", a)
	}
	if _, err := os.Stat(h.cur + ".failed"); !os.IsNotExist(err) {
		t.Fatal(".failed left")
	}
	if _, err := readMarker(h.dir); !os.IsNotExist(err) {
		t.Fatal("marker left")
	}
}

func TestSelfSwapNewExitsEarly(t *testing.T) {
	h := newSwapHarness(t)
	ho := h.apply()
	h.inst.wait = time.Minute
	h.plat.onLaunch = func(path, nonce string) (*os.Process, error) {
		if nonce == "" {
			return nil, nil
		}
		cmd := exec.Command(os.Args[0])
		cmd.Env = append(os.Environ(), fakeLinkEnv+"=quiet-fail")
		if err := cmd.Start(); err != nil {
			return nil, err
		}
		return cmd.Process, nil
	}
	start := time.Now()
	ho.Run()
	if time.Since(start) > 30*time.Second || h.read(h.cur) != oldApp || readResult(h.dir, ho.marker.Nonce) != resultAbandoned {
		t.Fatalf("%s %q", time.Since(start), h.read(h.cur))
	}
	// Not even started: put back at once.
	h2 := newSwapHarness(t)
	ho2 := h2.apply()
	h2.plat.onLaunch = func(path, nonce string) (*os.Process, error) {
		if nonce != "" {
			return nil, errors.New("exec format error")
		}
		return nil, nil
	}
	ho2.Run()
	if h2.read(h2.cur) != oldApp {
		t.Fatal("not put back")
	}
}

// ok and abandoned race for one file: whichever comes first stands.
func TestSelfSwapDecide(t *testing.T) {
	dir := t.TempDir()
	n := newNonce()
	if !decide(dir, n, resultOK) || decide(dir, n, resultAbandoned) || !decide(dir, n, resultOK) || readResult(dir, n) != resultOK {
		t.Fatal("decide")
	}
	n2 := newNonce()
	var wg sync.WaitGroup
	var oks, abandons int
	var mu sync.Mutex
	for i := range 20 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			what := resultOK
			if i%2 == 1 {
				what = resultAbandoned
			}
			if decide(dir, n2, what) {
				mu.Lock()
				if what == resultOK {
					oks++
				} else {
					abandons++
				}
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	if oks > 0 && abandons > 0 || oks+abandons == 0 {
		t.Fatalf("%d oks, %d abandons", oks, abandons)
	}
}

// The old copy died after the swap: the new version, started by hand,
// comes up on its first try; a second start that never came up puts the
// old version back.
func TestSelfSwapOldDied(t *testing.T) {
	h := newSwapHarness(t)
	ho := h.apply()
	h.inst.lock.Close()
	h.clock.add(time.Hour)
	a := h.installer("2.40.0").AtStart("")
	if a.Exit || a.Confirm == nil {
		t.Fatalf("first: %+v", a)
	}
	m, _ := readMarker(h.dir)
	if m.Attempts != 1 {
		t.Fatalf("attempts %d", m.Attempts)
	}
	// It crashed before its window: the second start gives up.
	a = h.installer("2.40.0").AtStart("")
	if !a.Exit || h.read(h.cur) != oldApp || readResult(h.dir, ho.marker.Nonce) != resultAbandoned {
		t.Fatalf("second: %+v %q", a, h.read(h.cur))
	}
	if s := h.plat.starts(); len(s) != 1 || s[0] != "" {
		t.Fatalf("starts %v", s)
	}
	// Came up on the first try: its Confirm stands.
	h2 := newSwapHarness(t)
	ho2 := h2.apply()
	h2.inst.lock.Close()
	h2.clock.add(time.Hour)
	if a := h2.installer("2.40.0").AtStart(""); a.Confirm == nil || !a.Confirm() || readResult(h2.dir, ho2.marker.Nonce) != resultOK {
		t.Fatal("confirm")
	}
}

func TestSelfSwapAtStartLeftovers(t *testing.T) {
	h := newSwapHarness(t)
	// No marker: .old and .failed go once this copy is alone.
	os.WriteFile(h.cur+".old", []byte("x"), 0o600)
	os.WriteFile(h.cur+".failed", []byte("x"), 0o600)
	other := h.installer("2.39.0") // a second copy runs
	if a := h.inst.AtStart(""); a.Exit || a.Confirm != nil {
		t.Fatalf("%+v", a)
	}
	if _, err := os.Stat(h.cur + ".old"); err != nil {
		t.Fatal("removed while another copy runs")
	}
	other.lock.Close()
	h.inst.AtStart("")
	for _, p := range []string{h.cur + ".old", h.cur + ".failed"} {
		if _, err := os.Stat(p); !os.IsNotExist(err) {
			t.Fatalf("%s left", p)
		}
	}
	// A marker of another copy of the app: its paths untouched, and kept
	// while that copy may still be handing over (in time, or still there);
	// dropped once its time ran out and it is gone.
	os.WriteFile(h.cur+".old", []byte("keep"), 0o600)
	elsewhere := filepath.Join(t.TempDir(), "Other.AppImage")
	now := h.clock.now().UnixMilli()
	for _, c := range []struct {
		deadline int64
		exists   bool
		kept     bool
	}{
		{now + 1000, false, true},
		{now - 1, true, true},
		{now - 1, false, false},
	} {
		os.Remove(elsewhere)
		if c.exists {
			os.WriteFile(elsewhere, []byte("x"), 0o700)
		}
		writeMarker(h.dir, &updateMarker{Nonce: newNonce(), To: "2.39.0", Cur: elsewhere, Deadline: c.deadline})
		if a := h.inst.AtStart(""); a.Exit || a.Confirm != nil {
			t.Fatalf("%+v", a)
		}
		if _, err := readMarker(h.dir); (err == nil) != c.kept {
			t.Fatalf("%+v: %v", c, err)
		}
		if h.read(h.cur+".old") != "keep" {
			t.Fatal("touched")
		}
	}
	os.WriteFile(filepath.Join(h.dir, markerName), []byte(`{"nonce":"../x"}`), 0o600)
	h.inst.AtStart("")
	if _, err := os.Stat(filepath.Join(h.dir, markerName)); !os.IsNotExist(err) {
		t.Fatal("broken marker kept")
	}
	// Cannot locate itself: nothing touched.
	os.Remove(h.cur + ".old")
	h.plat.locErr = errors.New("not an AppImage")
	if a := h.inst.AtStart(""); a.Exit || a.Confirm != nil {
		t.Fatalf("%+v", a)
	}
}

// A packaged copy (the Store's) never updates itself, whatever its version
// or exe, and never touches a marker or what an update left.
func TestSelfSwapPackaged(t *testing.T) {
	ctx := context.Background()
	h := newSwapHarness(t)
	h.inst.packaged = func() bool { return true }
	if ok, why := h.inst.Supported(); ok || !strings.Contains(why, "Microsoft Store") {
		t.Fatalf("supported %v: %s", ok, why)
	}
	dev := h.installer(DevVersion)
	dev.packaged = h.inst.packaged
	dev.exe = ""
	if ok, why := dev.Supported(); ok || !strings.Contains(why, "Microsoft Store") {
		t.Fatalf("dev: %s", why)
	}
	dev.lock.Close()
	if _, err := h.inst.Apply(ctx, "2.40.0", func(string) {}); !errors.Is(err, errStore) {
		t.Fatalf("staged: %v", err)
	}
	if err := h.lock.BeginStage(); err != nil {
		t.Fatalf("the refusal kept the update lock: %v", err)
	}
	h.lock.EndUpdate()
	if h.read(h.cur) != oldApp || len(h.plat.starts()) != 0 {
		t.Fatal("the app was touched")
	}
	writeMarker(h.dir, &updateMarker{Nonce: newNonce(), From: "2.39.0", To: "2.40.0", Cur: h.cur, Deadline: 1})
	if err := os.WriteFile(h.cur+".old", []byte(oldApp), 0o644); err != nil {
		t.Fatal(err)
	}
	if a := h.inst.AtStart(""); a.Exit || a.Confirm != nil {
		t.Fatalf("%+v", a)
	}
	if _, err := readMarker(h.dir); err != nil {
		t.Fatal("the marker was removed")
	}
	if h.read(h.cur+".old") != oldApp {
		t.Fatal("the leftover was removed")
	}
}

func TestSelfSwapApplyRefusals(t *testing.T) {
	ctx := context.Background()
	step := func(string) {}
	h := newSwapHarness(t)
	for _, v := range []string{"2.39.0", "2.38.0", "1.9.0", "x"} {
		if _, err := h.inst.Apply(ctx, v, step); err == nil || !strings.Contains(err.Error(), "not a newer signed release") {
			t.Fatalf("%s: %v", v, err)
		}
	}
	dev := h.installer(DevVersion)
	if _, err := dev.Apply(ctx, "2.40.0", step); err == nil {
		t.Fatal("a development build updated")
	}
	if ok, why := dev.Supported(); ok || !strings.Contains(why, "from source") {
		t.Fatal(why)
	}
	if ok, why := h.inst.Supported(); !ok || why != "" {
		t.Fatal(why)
	}
	// Another copy runs.
	if _, err := h.inst.Apply(ctx, "2.40.0", step); !errors.Is(err, ErrOtherCopies) {
		t.Fatalf("other copy: %v", err)
	}
	dev.lock.Close()
	// No package for this platform: no failure, nothing touched.
	h.inst.goarch = "riscv64"
	if _, err := h.inst.Apply(ctx, "2.40.0", step); !errors.Is(err, ErrNoPackage) {
		t.Fatalf("no package: %v", err)
	}
	h.inst.goarch = "amd64"
	h.plat.checkErr = errors.New("not the AppImage of v2.39.0")
	if _, err := h.inst.Apply(ctx, "2.40.0", step); err == nil || !strings.Contains(err.Error(), "not the AppImage") {
		t.Fatal(err)
	}
	h.plat.checkErr = nil
	h.plat.locErr = errors.New("not an AppImage")
	if _, err := h.inst.Apply(ctx, "2.40.0", step); err == nil {
		t.Fatal("located")
	}
	if ok, _ := h.inst.Supported(); ok {
		t.Fatal("supported")
	}
	h.plat.locErr = nil
	// A package whose sha256 is not the listed one.
	h.rel.put("v2.40.0/"+packageName("linux", "amd64", "2.40.0"), []byte("tampered"))
	if _, err := h.inst.Apply(ctx, "2.40.0", step); err == nil || !strings.Contains(err.Error(), "sha256") {
		t.Fatalf("tampered: %v", err)
	}
	// Each refusal left the app, the marker and the locks as they were.
	if h.read(h.cur) != oldApp {
		t.Fatal("touched")
	}
	if _, err := readMarker(h.dir); !os.IsNotExist(err) {
		t.Fatal("marker")
	}
	entries, _ := os.ReadDir(filepath.Dir(h.cur))
	if len(entries) != 1 {
		t.Fatalf("left %v", entries)
	}
	if err := h.inst.lock.BeginUpdate(); err != nil {
		t.Fatalf("locks kept: %v", err)
	}
	h.inst.lock.EndUpdate()
}

// The second rename failing puts the first back at once.
func TestSelfSwapSecondRenameFails(t *testing.T) {
	dir := t.TempDir()
	cur, next := filepath.Join(dir, "app"), filepath.Join(dir, "new")
	os.WriteFile(cur, []byte(oldApp), 0o600)
	os.WriteFile(next, []byte(newApp), 0o600)
	os.WriteFile(cur+".old", []byte("stale"), 0o600)
	calls := 0
	renameFile = func(a, b string) error {
		calls++
		if calls == 2 {
			return errors.New("sharing violation")
		}
		return os.Rename(a, b)
	}
	t.Cleanup(func() { renameFile = os.Rename })
	if err := swapIn(cur, next); err == nil {
		t.Fatal("no error")
	}
	if b, _ := os.ReadFile(cur); string(b) != oldApp {
		t.Fatalf("%q", b)
	}
	if _, err := os.Stat(cur + ".old"); !os.IsNotExist(err) {
		t.Fatal(".old")
	}
	// Both failing: told how to put it back by hand.
	calls = 0
	renameFile = func(a, b string) error {
		calls++
		if calls >= 2 {
			return errors.New("denied")
		}
		return os.Rename(a, b)
	}
	if err := swapIn(cur, next); err == nil || !strings.Contains(err.Error(), "by hand") {
		t.Fatal(err)
	}
	renameFile = os.Rename
	if err := restoreOld(filepath.Join(dir, "none")); err == nil {
		t.Fatal("restored nothing")
	}
}

func TestUpdateNonce(t *testing.T) {
	t.Setenv(NonceEnv, "")
	args := os.Args
	t.Cleanup(func() { os.Args = args })
	os.Args = []string{"x", nonceFlag + "abc"}
	if UpdateNonce() != "abc" {
		t.Fatal("flag")
	}
	t.Setenv(NonceEnv, "def")
	if UpdateNonce() != "def" {
		t.Fatal("env")
	}
	if _, ok := os.LookupEnv(NonceEnv); ok {
		t.Fatal("the variable is left for the app's children")
	}
	env := launchEnv("")
	for _, kv := range env {
		if strings.HasPrefix(kv, NonceEnv+"=") {
			t.Fatal("kept its own nonce")
		}
	}
	if env := launchEnv("n1"); env[len(env)-1] != NonceEnv+"=n1" {
		t.Fatal(env[len(env)-1])
	}
}

// writeZip writes a zip of name -> body at path.
func writeZip(t *testing.T, path string, files map[string]string) {
	t.Helper()
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	for name, body := range files {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		w.Write([]byte(body))
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	f.Close()
}

func TestExtractOne(t *testing.T) {
	dir := t.TempDir()
	entry := "termote-desktop-2.40.0-windows-amd64/termote-desktop.exe"
	good := filepath.Join(dir, "good.zip")
	writeZip(t, good, map[string]string{entry: "exe", "termote-desktop-2.40.0-windows-amd64/LICENSE": "l"})
	dst := filepath.Join(dir, "out.exe")
	if err := extractOne(good, entry, dst, 0o755, 100); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(dst); string(b) != "exe" {
		t.Fatal(string(b))
	}
	if err := extractOne(good, entry, dst, 0o755, 100); err == nil {
		t.Fatal("wrote over a file")
	}
	for name, files := range map[string]map[string]string{
		"escape": {entry: "exe", "../x": "x"},
		"abs":    {entry: "exe", "/etc/x": "x"},
		"back":   {entry: "exe", `a\..\x`: "x"},
		"none":   {"other/termote-desktop.exe": "exe"},
		"big":    {entry: strings.Repeat("x", 101)},
	} {
		z := filepath.Join(dir, name+".zip")
		writeZip(t, z, files)
		out := filepath.Join(dir, name+".exe")
		if err := extractOne(z, entry, out, 0o755, 100); err == nil {
			t.Errorf("%s: extracted", name)
		}
		if _, err := os.Stat(out); !os.IsNotExist(err) {
			t.Errorf("%s: left %s", name, out)
		}
	}
	if err := extractOne(filepath.Join(dir, "missing.zip"), entry, filepath.Join(dir, "m"), 0o755, 100); err == nil {
		t.Fatal("no zip")
	}
}

// The old copy gave up on the new one but could not put itself back (or
// died first): the new one, once alone, puts it back itself, or runs on;
// it never ends at every start.
func TestSelfSwapPutBackFails(t *testing.T) {
	h := newSwapHarness(t)
	ho := h.apply()
	n := ho.marker.Nonce
	if !decide(h.dir, n, resultAbandoned) {
		t.Fatal("decide")
	}
	// The old copy still runs (putting itself back): the new one ends.
	h.inst.lock.ReleaseRunning() // as Handoff.Run does before the start
	ended := h.installer("2.40.0")
	if a := ended.AtStart(n); !a.Exit {
		t.Fatalf("while the old copy runs: %+v", a)
	}
	ended.lock.Close()
	h.inst.lock.Close()
	// Gone, the old version still beside: put back and started.
	if a := h.installer("2.40.0").AtStart(n); !a.Exit || h.read(h.cur) != oldApp || h.read(h.cur+".failed") != newApp {
		t.Fatalf("%+v %q", a, h.read(h.cur))
	}
	if s := h.plat.starts(); len(s) != 1 || s[0] != "" {
		t.Fatalf("starts %v", s)
	}

	// Nothing to go back to: the new version runs on, the marker goes.
	h2 := newSwapHarness(t)
	ho2 := h2.apply()
	decide(h2.dir, ho2.marker.Nonce, resultAbandoned)
	h2.inst.lock.Close()
	os.Remove(h2.cur + ".old")
	runs := h2.installer("2.40.0")
	if a := runs.AtStart(""); a.Exit {
		t.Fatalf("ended with nothing to go back to: %+v", a)
	}
	runs.lock.Close()
	if h2.read(h2.cur) != newApp {
		t.Fatal("cur touched")
	}
	if _, err := readMarker(h2.dir); !os.IsNotExist(err) {
		t.Fatal("marker kept")
	}
	if a := h2.installer("2.40.0").AtStart(""); a.Exit || a.Confirm != nil {
		t.Fatalf("next start: %+v", a)
	}
}

// Putting the old version back never leaves no version at cur.
func TestSelfSwapRestoreKeepsCur(t *testing.T) {
	dir := t.TempDir()
	cur := filepath.Join(dir, "app")
	os.WriteFile(cur, []byte(newApp), 0o600)
	os.WriteFile(cur+".old", []byte(oldApp), 0o600)
	renameFile = func(a, b string) error {
		if a == cur+".old" {
			return errors.New("denied")
		}
		return os.Rename(a, b)
	}
	t.Cleanup(func() { renameFile = os.Rename })
	if err := restoreOld(cur); err == nil {
		t.Fatal("no error")
	}
	if b, _ := os.ReadFile(cur); string(b) != newApp {
		t.Fatalf("%q", b)
	}
	if b, _ := os.ReadFile(cur + ".old"); string(b) != oldApp {
		t.Fatalf("%q", b)
	}
}

// The server no longer runs the version at the end of the stage: nothing
// replaced, nothing left.
func TestSelfSwapBeforeSwap(t *testing.T) {
	h := newSwapHarness(t)
	var asked string
	h.inst.BeforeSwap = func(_ context.Context, v string) error {
		asked = v
		return errors.New("the server now runs v2.39.0, not v2.40.0")
	}
	if _, err := h.inst.Stage(context.Background(), "2.40.0", func(string) {}, nil); err == nil || !strings.Contains(err.Error(), "now runs") {
		t.Fatal(err)
	}
	if asked != "2.40.0" || h.read(h.cur) != oldApp {
		t.Fatalf("%q %q", asked, h.read(h.cur))
	}
	if _, err := readMarker(h.dir); !os.IsNotExist(err) {
		t.Fatal("marker written")
	}
	if left, _ := filepath.Glob(filepath.Join(filepath.Dir(h.cur), ".termote-desktop-update-*")); len(left) != 0 {
		t.Fatalf("left %v", left)
	}
}

// What an update does when a step of the OS fails.
func TestSelfSwapFailures(t *testing.T) {
	t.Cleanup(func() { renameFile = os.Rename })
	failOn := func(from string) {
		renameFile = func(a, b string) error {
			if a == from {
				return errors.New("denied")
			}
			return os.Rename(a, b)
		}
	}
	// The first rename fails: nothing moved.
	dir := t.TempDir()
	cur, next := filepath.Join(dir, "app"), filepath.Join(dir, "new")
	os.WriteFile(cur, []byte(oldApp), 0o600)
	os.WriteFile(next, []byte(newApp), 0o600)
	failOn(cur)
	if err := swapIn(cur, next); err == nil || h0read(cur) != oldApp {
		t.Fatal(err)
	}
	// Putting back: cur cannot move aside.
	os.WriteFile(cur+".old", []byte("older"), 0o600)
	if err := restoreOld(cur); err == nil || h0read(cur) != oldApp || h0read(cur+".old") != "older" {
		t.Fatal(err)
	}
	renameFile = os.Rename

	// Apply: the swap fails, the marker goes, the app stays.
	h := newSwapHarness(t)
	failOn(h.cur)
	if _, err := h.inst.Apply(context.Background(), "2.40.0", func(string) {}); err == nil || !strings.Contains(err.Error(), "cannot replace") {
		t.Fatal(err)
	}
	renameFile = os.Rename
	if _, err := readMarker(h.dir); !os.IsNotExist(err) || h.read(h.cur) != oldApp {
		t.Fatal("marker or app")
	}
	// No exe known: refused.
	h.inst.exe = ""
	if ok, why := h.inst.Supported(); ok || why == "" {
		t.Fatal("supported")
	}
	if _, err := h.inst.Apply(context.Background(), "2.40.0", func(string) {}); err == nil {
		t.Fatal("applied")
	}

	// giveUp once the new copy said it came up: nothing.
	h2 := newSwapHarness(t)
	ho := h2.apply()
	decide(h2.dir, ho.marker.Nonce, resultOK)
	if ho.giveUp(nil) || h2.read(h2.cur) != newApp {
		t.Fatal("gave up after ok")
	}
	// giveUp with nothing to put back: it still decides, the new stays.
	h3 := newSwapHarness(t)
	ho3 := h3.apply()
	os.Remove(h3.cur + ".old")
	h3.plat.onLaunch = func(string, string) (*os.Process, error) { return nil, errors.New("no start") }
	if !ho3.giveUp(nil) || h3.read(h3.cur) != newApp || readResult(h3.dir, ho3.marker.Nonce) != resultAbandoned {
		t.Fatal("giveUp")
	}
	// Put back, but the old version cannot start: logged, still given up.
	h4 := newSwapHarness(t)
	ho4 := h4.apply()
	h4.plat.onLaunch = func(string, string) (*os.Process, error) { return nil, errors.New("no start") }
	if !ho4.giveUp(nil) || h4.read(h4.cur) != oldApp {
		t.Fatal("giveUp")
	}
	// finish never removes anything but the two copies it names.
	h4.inst.finish(ho4.marker, h4.cur, h4.cur)
	if h4.read(h4.cur) != oldApp {
		t.Fatal("finish removed the app")
	}
}

func h0read(p string) string {
	b, _ := os.ReadFile(p)
	return string(b)
}

// A start of the new version with another nonce still confirms; a give up
// after the start makes its Confirm say so.
func TestSelfSwapConfirmAfterGiveUp(t *testing.T) {
	h := newSwapHarness(t)
	ho := h.apply()
	h.inst.lock.ReleaseRunning()
	a := h.installer("2.40.0").AtStart("other")
	if a.Exit || a.Confirm == nil {
		t.Fatalf("%+v", a)
	}
	decide(h.dir, ho.marker.Nonce, resultAbandoned)
	if a.Confirm() {
		t.Fatal("confirmed after the old copy gave up")
	}
}

func TestExtractOneTwice(t *testing.T) {
	dir := t.TempDir()
	z := filepath.Join(dir, "twice.zip")
	f, _ := os.Create(z)
	zw := zip.NewWriter(f)
	for range 2 {
		w, _ := zw.Create("a/termote-desktop.exe")
		w.Write([]byte("exe"))
	}
	zw.Close()
	f.Close()
	if err := extractOne(z, "a/termote-desktop.exe", filepath.Join(dir, "out"), 0o755, 100); err == nil || !strings.Contains(err.Error(), "twice") {
		t.Fatal(err)
	}
}

// The installer as the app makes it: its own exe, the real release.
func TestNewSelfInstaller(t *testing.T) {
	lock, err := OpenInstanceLock(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer lock.Close()
	s := NewSelfInstaller(t.TempDir(), "2.39.0", lock)
	if s.exe == "" || s.fetch.base != releaseDownloadBase || s.wait != handoffWait || s.plat == nil {
		t.Fatalf("%+v", s)
	}
}

// nonceSwap is an OS whose launch gives no process, its copies found by
// nonce: alive says which runs.
type nonceSwap struct {
	*fakeSwap
	mu     sync.Mutex
	alive  map[string]bool
	killed []string
}

func (n *nonceSwap) running(nonce string) bool {
	n.mu.Lock()
	defer n.mu.Unlock()
	return n.alive[nonce]
}

func (n *nonceSwap) kill(nonce string) {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.killed = append(n.killed, nonce)
	delete(n.alive, nonce)
}

func (n *nonceSwap) set(nonce string, on bool) {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.alive[nonce] = on
}

// Without a process, a new copy that ends early is seen by its nonce: the
// old version comes back long before the wait runs out.
func TestSelfSwapNonceExitsEarly(t *testing.T) {
	old := nonceWatchPoll
	nonceWatchPoll = 10 * time.Millisecond
	t.Cleanup(func() { nonceWatchPoll = old })
	h := newSwapHarness(t)
	ns := &nonceSwap{fakeSwap: h.plat, alive: map[string]bool{}}
	h.inst.plat = ns
	ho := h.apply()
	h.inst.wait = time.Minute
	h.plat.onLaunch = func(path, nonce string) (*os.Process, error) {
		if nonce != "" {
			ns.set(nonce, true)
			go func() {
				time.Sleep(100 * time.Millisecond)
				ns.set(nonce, false)
			}()
		}
		return nil, nil
	}
	start := time.Now()
	ho.Run()
	if time.Since(start) > 10*time.Second {
		t.Fatalf("waited %s", time.Since(start))
	}
	if h.read(h.cur) != oldApp || readResult(h.dir, ho.marker.Nonce) != resultAbandoned {
		t.Fatalf("%q %q", h.read(h.cur), readResult(h.dir, ho.marker.Nonce))
	}
}

// A new copy that never says it came up is ended, by its nonce, before
// the old version starts again: the two never run side by side.
func TestSelfSwapNonceHungKilled(t *testing.T) {
	old := nonceWatchPoll
	nonceWatchPoll = 10 * time.Millisecond
	t.Cleanup(func() { nonceWatchPoll = old })
	h := newSwapHarness(t)
	ns := &nonceSwap{fakeSwap: h.plat, alive: map[string]bool{}}
	h.inst.plat = ns
	ho := h.apply()
	h.plat.onLaunch = func(path, nonce string) (*os.Process, error) {
		if nonce != "" {
			ns.set(nonce, true)
		} else if ns.running(ho.marker.Nonce) {
			t.Error("the old version started while the new one runs")
		}
		return nil, nil
	}
	ho.Run()
	if h.read(h.cur) != oldApp || len(ns.killed) != 1 || ns.killed[0] != ho.marker.Nonce {
		t.Fatalf("%q killed %v", h.read(h.cur), ns.killed)
	}
	if s := h.plat.starts(); len(s) != 2 || s[1] != "" {
		t.Fatalf("starts %v", s)
	}
}

// stage stages 2.40.0 and checks that the app was not touched.
func (h *swapHarness) stage() *Staged {
	h.t.Helper()
	var reports int
	st, err := h.inst.Stage(context.Background(), "2.40.0", func(string) {}, func(done, total int64) { reports++ })
	if err != nil {
		h.t.Fatal(err)
	}
	if reports == 0 || st.Version() != "2.40.0" {
		h.t.Fatalf("%d reports, %s", reports, st.Version())
	}
	if h.read(h.cur) != oldApp || h.read(st.next) != newApp {
		h.t.Fatalf("%q %q", h.read(h.cur), h.read(st.next))
	}
	if _, err := readMarker(h.dir); !os.IsNotExist(err) {
		h.t.Fatal("marker written by the stage")
	}
	return st
}

// stages lists the stages' directories beside the app.
func (h *swapHarness) stages() []string {
	left, _ := filepath.Glob(filepath.Join(filepath.Dir(h.cur), stagePrefix+"*"))
	return left
}

// The stage holds the update lock only: another copy starts meanwhile, and
// holds the commit off; Discard removes what it wrote.
func TestSelfSwapStageCommitDiscard(t *testing.T) {
	h := newSwapHarness(t)
	st := h.stage()
	other, err := OpenInstanceLockWait(h.dir, 0)
	if err != nil {
		t.Fatalf("a copy could not start while ready: %v", err)
	}
	if _, err := h.inst.Stage(context.Background(), "2.40.0", func(string) {}, nil); !errors.Is(err, ErrOtherCopies) {
		t.Fatalf("a second stage: %v", err)
	}
	if _, err := st.Commit(); !errors.Is(err, ErrOtherCopies) {
		t.Fatalf("commit with another copy: %v", err)
	}
	// The refused commit swapped nothing and kept the stage, the update
	// lock still held and the running lock shared (another copy starts).
	if len(h.stages()) != 1 || h.read(h.cur) != oldApp {
		t.Fatalf("stage %v", h.stages())
	}
	if err := h.inst.lock.BeginUpdate(); err == nil {
		t.Fatal("the update lock was let go")
	}
	third, err := OpenInstanceLockWait(h.dir, 0)
	if err != nil {
		t.Fatalf("running lock not shared again: %v", err)
	}
	third.Close()
	// Installing on quit while the other runs fails too, and discards.
	if err := st.CommitOnQuit(); !errors.Is(err, ErrOtherCopies) {
		t.Fatalf("quit with another copy: %v", err)
	}
	other.Close()
	if len(h.stages()) != 0 || h.read(h.cur) != oldApp {
		t.Fatalf("left %v", h.stages())
	}
	if _, err := st.Commit(); err == nil {
		t.Fatal("committed a discarded stage")
	}
	// Discard: nothing left, the lock free again.
	st = h.stage()
	st.Discard()
	st.Discard()
	if len(h.stages()) != 0 || h.read(h.cur) != oldApp {
		t.Fatalf("left %v", h.stages())
	}
	if err := h.inst.lock.BeginUpdate(); err != nil {
		t.Fatalf("lock kept: %v", err)
	}
	h.inst.lock.EndUpdate()
	// Commit swaps as Apply did; Discard after it does nothing.
	st = h.stage()
	ho, err := st.Commit()
	if err != nil || ho == nil {
		t.Fatal(err)
	}
	st.Discard()
	if h.read(h.cur) != newApp || h.read(h.cur+".old") != oldApp || ho.marker.Deferred {
		t.Fatalf("%q %+v", h.read(h.cur), ho.marker)
	}
	if err := st.CommitOnQuit(); err == nil {
		t.Fatal("committed twice")
	}
}

// Commit and Discard at once: one wins, never half of each.
func TestSelfSwapCommitDiscardRace(t *testing.T) {
	for range 10 {
		h := newSwapHarness(t)
		st := h.stage()
		var wg sync.WaitGroup
		var cerr error
		wg.Add(2)
		go func() { defer wg.Done(); _, cerr = st.Commit() }()
		go func() { defer wg.Done(); st.Discard() }()
		wg.Wait()
		_, merr := readMarker(h.dir)
		if cerr == nil {
			if h.read(h.cur) != newApp || merr != nil {
				t.Fatalf("committed: %q %v", h.read(h.cur), merr)
			}
		} else if h.read(h.cur) != oldApp || len(h.stages()) != 0 || !os.IsNotExist(merr) {
			t.Fatalf("discarded: %q %v %v", h.read(h.cur), h.stages(), merr)
		}
		h.inst.lock.Close()
	}
}

// A cancelled stage leaves nothing and lets the lock go.
func TestSelfSwapStageCancelled(t *testing.T) {
	h := newSwapHarness(t)
	ctx, cancel := context.WithCancel(context.Background())
	h.inst.BeforeSwap = func(context.Context, string) error { return nil }
	steps := 0
	_, err := h.inst.Stage(ctx, "2.40.0", func(string) {
		if steps++; steps == 3 {
			cancel() // as the download starts
		}
	}, nil)
	if err == nil {
		t.Fatal("a cancelled stage went on")
	}
	if len(h.stages()) != 0 || h.read(h.cur) != oldApp {
		t.Fatalf("left %v", h.stages())
	}
	if err := h.inst.lock.BeginUpdate(); err != nil {
		t.Fatalf("lock kept: %v", err)
	}
	h.inst.lock.EndUpdate()
}

// Installed on quit: nothing starts; the next launch runs the new version,
// confirms it, and the one after removes the old copy.
func TestSelfSwapCommitOnQuit(t *testing.T) {
	h := newSwapHarness(t)
	st := h.stage()
	if err := st.CommitOnQuit(); err != nil {
		t.Fatal(err)
	}
	m, err := readMarker(h.dir)
	if err != nil || !m.Deferred || m.Deadline != h.clock.now().UnixMilli() || len(h.plat.starts()) != 0 {
		t.Fatalf("%+v %v %v", m, err, h.plat.starts())
	}
	if h.read(h.cur) != newApp || h.read(h.cur+".old") != oldApp {
		t.Fatal("not swapped")
	}
	h.inst.lock.Close() // the app ended
	first := h.installer("2.40.0")
	a := first.AtStart("")
	if a.Exit || a.Confirm == nil || !a.Confirm() || readResult(h.dir, m.Nonce) != resultOK {
		t.Fatalf("%+v", a)
	}
	if h.read(h.cur+".old") != oldApp {
		t.Fatal(".old removed at the first start")
	}
	first.lock.Close()
	h.installer("2.40.0").AtStart("")
	if _, err := os.Stat(h.cur + ".old"); !os.IsNotExist(err) {
		t.Fatal(".old left after the second start")
	}
	if _, err := readMarker(h.dir); !os.IsNotExist(err) {
		t.Fatal("marker left")
	}
}

// A new version installed on quit that never confirms: the second start
// puts the old one back, only while no other copy runs.
func TestSelfSwapDeferredRollback(t *testing.T) {
	h := newSwapHarness(t)
	if err := h.stage().CommitOnQuit(); err != nil {
		t.Fatal(err)
	}
	h.inst.lock.Close()
	hung := h.installer("2.40.0") // first start: hangs, never confirms
	if a := hung.AtStart(""); a.Exit || a.Confirm == nil {
		t.Fatalf("%+v", a)
	}
	// Second start while the hung one still runs: no put back.
	second := h.installer("2.40.0")
	if a := second.AtStart(""); a.Exit || h.read(h.cur) != newApp {
		t.Fatalf("put back while another copy runs: %+v", a)
	}
	second.lock.Close()
	hung.lock.Close()
	third := h.installer("2.40.0")
	defer third.lock.Close()
	m, _ := readMarker(h.dir)
	if a := third.AtStart(""); !a.Exit || h.read(h.cur) != oldApp || readResult(h.dir, m.Nonce) != resultAbandoned {
		t.Fatalf("not put back: %+v %q", a, h.read(h.cur))
	}
	if s := h.plat.starts(); len(s) != 1 || s[0] != "" {
		t.Fatalf("starts %v", s)
	}
}

// The old version meets a deferred marker (killed between the marker and
// the swap): it cleans the marker and the stage up.
func TestSelfSwapDeferredOldCleans(t *testing.T) {
	h := newSwapHarness(t)
	st := h.stage()
	writeMarker(h.dir, &updateMarker{
		Nonce: newNonce(), From: "2.39.0", To: "2.40.0", Cur: h.cur, Tmp: st.tmp,
		Deadline: h.clock.now().UnixMilli(), Deferred: true,
	})
	h.inst.lock.Close()
	old := h.installer("2.39.0")
	defer old.lock.Close()
	if a := old.AtStart(""); a.Exit || a.Confirm != nil {
		t.Fatalf("%+v", a)
	}
	if _, err := readMarker(h.dir); !os.IsNotExist(err) || len(h.stages()) != 0 || h.read(h.cur) != oldApp {
		t.Fatalf("%v %v", err, h.stages())
	}
}

// A stage a killed process left goes at the next start, once alone.
func TestSelfSwapStrayStage(t *testing.T) {
	h := newSwapHarness(t)
	h.stage() // never committed nor discarded: the process died
	h.inst.lock.Close()
	next := h.installer("2.39.0")
	defer next.lock.Close()
	next.AtStart("")
	if len(h.stages()) != 0 {
		t.Fatalf("left %v", h.stages())
	}
}

// The old copy, the primary, lets go of primary.lock and its channel before
// it starts the new copy, which is the primary at once; a launch meanwhile
// shows the new copy's window rather than the old one's.
func TestSelfSwapHandsPrimaryOver(t *testing.T) {
	shortClaimWaits(t)
	h := newSwapHarness(t)
	if h.lock.Claim("") != ClaimPrimary {
		t.Fatal("the old copy is not the primary")
	}
	if err := h.lock.ServeShow(func() bool { t.Error("the old copy showed"); return true }); err != nil {
		t.Fatal(err)
	}
	ho := h.apply()
	var shown atomic.Int32
	h.plat.onLaunch = func(path, nonce string) (*os.Process, error) {
		inst := h.installer("2.40.0")
		if got := inst.lock.Claim(nonce); got != ClaimPrimary {
			t.Errorf("new copy: %v", got)
			return nil, nil
		}
		if err := inst.lock.ServeShow(func() bool { shown.Add(1); return true }); err != nil {
			t.Error(err)
		}
		go func() {
			// Another launch during the handover: the old copy still holds
			// self-update.lock.
			launch := h.installer("2.40.0")
			if got := launch.lock.Claim(""); got != ClaimShown {
				t.Errorf("launch during the handover: %v", got)
			}
			launch.lock.Close()
			a := inst.AtStart(nonce)
			if a.Exit || a.Confirm == nil || !a.Confirm() {
				t.Errorf("new copy: %+v", a)
			}
		}()
		return nil, nil
	}
	ho.Run()
	if readResult(h.dir, ho.marker.Nonce) != resultOK || shown.Load() != 1 {
		t.Fatalf("result %q, shown %d", readResult(h.dir, ho.marker.Nonce), shown.Load())
	}
}

// A swap whose rollback failed too says so in the log, without a path.
func TestSwapRollbackFailedNote(t *testing.T) {
	dir := t.TempDir()
	cur, next := filepath.Join(dir, "app"), filepath.Join(dir, "app.new")
	for _, f := range []string{cur, next} {
		if err := os.WriteFile(f, []byte("x"), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	calls := 0
	err := swapInWith(cur, next, func(from, to string) error {
		calls++
		if calls == 1 {
			return os.Rename(from, to)
		}
		return &os.LinkError{Op: "rename", Old: from, New: to, Err: os.ErrPermission}
	})
	if !errors.Is(err, errOldNotBack) {
		t.Fatalf("%v", err)
	}
	note := ErrKind(err) + oldNotBackNote(err)
	if strings.Contains(note, dir) || !strings.Contains(note, "was not put back") {
		t.Fatalf("%q", note)
	}
	if oldNotBackNote(errors.New("other")) != "" {
		t.Fatal("a note for another error")
	}
}
