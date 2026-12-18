package core

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"
)

// The variable turns debug mode on for the run and is removed once read,
// "1" or not; --debug counts only without a termote:// link, and a link
// beside it is no link either.
func TestDebugLaunch(t *testing.T) {
	for _, tc := range []struct {
		value string
		set   bool
		args  []string
		want  string
	}{
		{"1", true, nil, DebugEnvOn},
		{"0", true, []string{"--debug"}, DebugFlagOn},
		{"", false, []string{"--debug"}, DebugFlagOn},
		{"", false, []string{"--debug", "termote://open?target=local"}, ""},
		{"", false, []string{"--debugx"}, ""},
		{"", false, nil, ""},
	} {
		os.Unsetenv(DebugEnv)
		if tc.set {
			t.Setenv(DebugEnv, tc.value)
		}
		if got := DebugLaunch(tc.args); got != tc.want {
			t.Errorf("%q %v: %q, want %q", tc.value, tc.args, got, tc.want)
		}
		if _, ok := os.LookupEnv(DebugEnv); ok {
			t.Errorf("%q: the variable stayed", tc.value)
		}
	}
	if _, ok := LinkArg([]string{"--debug", "termote://open?target=local"}); ok {
		t.Fatal("a link beside --debug was read")
	}
}

// The run's own way wins; the setting counts until DebugMaxAge after it was
// turned on.
func TestDebugSource(t *testing.T) {
	now := time.Date(2026, 12, 17, 10, 0, 0, 0, time.UTC)
	on := AppSettings{Debug: true, DebugSince: now.Add(-time.Hour).Unix()}
	old := AppSettings{Debug: true, DebugSince: now.Add(-DebugMaxAge).Unix()}
	for _, tc := range []struct {
		launch string
		a      AppSettings
		want   string
	}{
		{"", AppSettings{}, DebugOff},
		{"", on, DebugSetting},
		{"", old, DebugOff},
		{DebugEnvOn, old, DebugEnvOn},
		{DebugFlagOn, AppSettings{}, DebugFlagOn},
		// A clock a little behind still counts; one far ahead is expired.
		{"", AppSettings{Debug: true, DebugSince: now.Add(30 * time.Second).Unix()}, DebugSetting},
		{"", AppSettings{Debug: true, DebugSince: now.Add(time.Hour).Unix()}, DebugOff},
	} {
		if got := DebugSource(tc.launch, tc.a, now); got != tc.want {
			t.Errorf("%q %+v: %q, want %q", tc.launch, tc.a, got, tc.want)
		}
	}
}

// The trace writes only while on and never waits: a full queue drops lines
// and the next one written says how many; Close writes what is queued, and
// a line after it is dropped quietly.
func TestDebugTrace(t *testing.T) {
	var mu sync.Mutex
	var lines []string
	gate := make(chan struct{})
	tr := NewDebugTrace(func(l string) {
		<-gate
		mu.Lock()
		lines = append(lines, l)
		mu.Unlock()
	})
	tr.Printf("off %d", 1)
	tr.Set(true)
	if !tr.On() {
		t.Fatal("not on")
	}
	// The writer takes one line and waits at the gate: the queue fills.
	for i := 0; i < debugTraceQueue+5; i++ {
		tr.Printf("line %d", i)
	}
	opened := make(chan struct{})
	go func() {
		defer close(opened)
		for {
			select {
			case gate <- struct{}{}:
			case <-time.After(time.Second):
				return
			}
		}
	}()
	// Once the queue drained, the next line carries the count.
	for start := time.Now(); ; {
		mu.Lock()
		n := len(lines)
		mu.Unlock()
		if n >= debugTraceQueue+1 || time.Since(start) > 5*time.Second {
			break
		}
		time.Sleep(time.Millisecond)
	}
	tr.Printf("after")
	tr.Close()
	tr.Printf("closed")
	tr.Close()
	<-opened
	mu.Lock()
	defer mu.Unlock()
	all := strings.Join(lines, "\n")
	if strings.Contains(all, "off 1") || strings.Contains(all, "closed") || !strings.Contains(all, "debug: line 0") || !strings.Contains(all, "debug: after") {
		t.Fatalf("%s", all)
	}
	if !strings.Contains(all, "trace lines dropped") {
		t.Fatalf("no drop count: %s", all)
	}
	var nilTrace *DebugTrace
	nilTrace.Set(true)
	nilTrace.Printf("x")
	nilTrace.Close()
	if nilTrace.On() {
		t.Fatal("a nil trace is on")
	}
}

// The setting is kept with the time it was turned on, and turns itself off
// past DebugMaxAge, once.
func TestSettingsDebugExpires(t *testing.T) {
	s := NewSettingsStore(t.TempDir())
	now := time.Date(2026, 12, 17, 10, 0, 0, 0, time.UTC)
	if expired, err := s.ExpireDebug(now); expired || err != nil {
		t.Fatalf("off: %v %v", expired, err)
	}
	if err := s.SetDebug(true, now); err != nil {
		t.Fatal(err)
	}
	if a := s.App(); !a.Debug || a.DebugSince != now.Unix() || !a.DebugOn(now) {
		t.Fatalf("%+v", a)
	}
	if expired, _ := s.ExpireDebug(now.Add(DebugMaxAge - time.Second)); expired {
		t.Fatal("expired early")
	}
	if expired, err := s.ExpireDebug(now.Add(DebugMaxAge)); !expired || err != nil {
		t.Fatalf("not expired: %v", err)
	}
	if a := s.App(); a.Debug || a.DebugSince != 0 {
		t.Fatalf("%+v", a)
	}
	if expired, _ := s.ExpireDebug(now.Add(DebugMaxAge)); expired {
		t.Fatal("expired twice")
	}
	if err := s.SetDebug(false, now); err != nil || s.App().DebugSince != 0 {
		t.Fatalf("off: %v %+v", err, s.App())
	}
}

func TestDebugEnds(t *testing.T) {
	now := time.Date(2026, 12, 17, 10, 0, 0, 0, time.UTC)
	if !(AppSettings{}).DebugEnds().IsZero() {
		t.Fatal("off has an end")
	}
	if got := (AppSettings{Debug: true, DebugSince: now.Unix()}).DebugEnds(); !got.Equal(now.Add(DebugMaxAge)) {
		t.Fatalf("%v", got)
	}
}

// A setting past its age that cannot be saved off reads as off from then
// on, even when the clock goes back into its day; a later call saves it,
// and a setting turned on again meanwhile is never turned off.
func TestSettingsDebugRetiredUnsaved(t *testing.T) {
	if runtime.GOOS == "windows" || os.Getuid() == 0 {
		t.Skip("a read-only folder needs a Unix user")
	}
	dir := filepath.Join(t.TempDir(), "cfg")
	s := NewSettingsStore(dir)
	now := time.Date(2026, 12, 17, 10, 0, 0, 0, time.UTC)
	if err := s.SetDebug(true, now); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(dir, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o700) })
	if expired, err := s.ExpireDebug(now.Add(DebugMaxAge)); expired || err == nil {
		t.Fatalf("saved: %v %v", expired, err)
	}
	if LoadSettings(dir).App.DebugSince != now.Unix() {
		t.Fatal("the file changed")
	}
	if a := s.App(); a.Debug || a.DebugOn(now.Add(time.Hour)) || !a.DebugEnds().IsZero() {
		t.Fatalf("still on: %+v", a)
	}
	// The clock back in its day: still off, and saved again.
	if expired, err := s.ExpireDebug(now.Add(time.Hour)); expired || err == nil {
		t.Fatalf("not tried again: %v %v", expired, err)
	}
	if err := os.Chmod(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if expired, err := s.ExpireDebug(now.Add(time.Hour)); !expired || err != nil {
		t.Fatalf("not saved: %v %v", expired, err)
	}
	if LoadSettings(dir).App.Debug {
		t.Fatal("still on in the file")
	}
	// Turned on again: a new choice, not the retired one.
	later := now.Add(2 * DebugMaxAge)
	if err := s.SetDebug(true, later); err != nil {
		t.Fatal(err)
	}
	if !s.App().DebugOn(later) {
		t.Fatal("a new choice read as off")
	}
}

// A setting on without debugSince (a hand-edited file) is past its age; not
// saved off, it reads as off too.
func TestSettingsDebugWithoutSinceRetired(t *testing.T) {
	if runtime.GOOS == "windows" || os.Getuid() == 0 {
		t.Skip("a read-only folder needs a Unix user")
	}
	dir := filepath.Join(t.TempDir(), "cfg")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "settings.json"), []byte(`{"app":{"debug":true}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	s := NewSettingsStore(dir)
	if err := os.Chmod(dir, 0o500); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o700) })
	if _, err := s.ExpireDebug(time.Now()); err == nil {
		t.Fatal("saved")
	}
	if a := s.App(); a.Debug || !a.DebugEnds().IsZero() {
		t.Fatalf("still on: %+v", a)
	}
}
