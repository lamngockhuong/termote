package core

import (
	"io"
	"slices"
	"strings"
	"testing"
)

func TestParseUpdateProgress(t *testing.T) {
	for s, want := range map[string][2]int64{
		"download 0 100":                   {0, 100},
		"download 57 100":                  {57, 100},
		"download 100 100":                 {100, 100},
		"download 1073741824 1073741824":   {1 << 30, 1 << 30},
		"end":                              {},
		"":                                 {},
		"install 1 2":                      {},
		"download 1 1073741825":            {}, // over the bound
		"download 101 100":                 {},
		"download 0 0":                     {},
		"download -1 100":                  {},
		"download 1 -1":                    {},
		"download 1.5 100":                 {},
		"download 1 100 ":                  {},
		"download 1 100 <b>":               {},
		"download 1 99999999999999999999":  {},
		"download 99999999999999999999 10": {},
	} {
		if done, total := parseUpdateProgress(s); done != want[0] || total != want[1] {
			t.Errorf("%q: %d %d", s, done, total)
		}
	}
}

func TestUpdateProgressText(t *testing.T) {
	for want, v := range map[string][2]int64{"": {5, 0}, "0%": {0, 9}, "33%": {1, 3}, "100%": {200, 100}} {
		if got := updateProgressText(v[0], v[1]); got != want {
			t.Errorf("%v: %q", v, got)
		}
	}
	if got := updateProgressText(1, -1); got != "" {
		t.Errorf("unknown size: %q", got)
	}
}

// The variable reaches a native Termote as it is, and one inside WSL through
// WSLENV, which keeps what the user names there.
func TestAskProgress(t *testing.T) {
	base := make([]string, 1, 4)
	base[0] = "A=1"
	t.Setenv("WSLENV", "")
	for _, argv := range [][]string{{"/x/termote", "update"}, {`C:/x/termote.exe`, "update"}} {
		if got := askProgress(argv, base); !slices.Equal(got, []string{"A=1", "TERMOTE_UPDATE_PROGRESS=1"}) {
			t.Fatalf("%q: %q", argv, got)
		}
	}
	wsl := Target{Distro: "Ubuntu"}.Command("update")
	if got := askProgress(wsl, base); !slices.Equal(got, []string{"A=1", "TERMOTE_UPDATE_PROGRESS=1", "WSLENV=TERMOTE_UPDATE_PROGRESS/u"}) {
		t.Fatalf("wsl: %q", got)
	}
	t.Setenv("WSLENV", "GOPATH/p:X")
	if got := askProgress(wsl, base); got[len(got)-1] != "WSLENV=GOPATH/p:X:TERMOTE_UPDATE_PROGRESS/u" {
		t.Fatalf("kept WSLENV: %q", got)
	}
	// The Updater's other commands are asked nothing, on this computer or
	// inside WSL
	brew := [][]string{nil, {"/p/bin/brew", "upgrade", "termote"}, {"/p/bin/termote", "restart"}}
	inWSL, _ := HomebrewSteps(Target{Distro: "Ubuntu"})
	for _, argv := range append(brew, inWSL...) {
		if got := askProgress(argv, base); !slices.Equal(got, base) {
			t.Fatalf("%q: %q", argv, got)
		}
	}
	if spare := base[:2]; spare[1] != "" {
		t.Fatal("wrote into the caller's environment")
	}
}

// Progress lines, whole or cut between two reads, valid or not, never show;
// the last one is the download until another line comes.
func TestLineTailProgress(t *testing.T) {
	l := lineTail{progress: true}
	write := func(s string) { io.WriteString(&l, s) }
	expect := func(done, total int64, lines ...string) {
		t.Helper()
		d, n := l.download()
		if got := l.lines(); d != done || n != total || !slices.Equal(got, lines) {
			t.Fatalf("%d/%d %q", d, n, got)
		}
	}
	write("Downloading x...\n::termote-pro")
	expect(0, 0, "Downloading x...")
	write("gress:: download 5")
	expect(0, 0, "Downloading x...")
	write("0 100\r\n") // as wsl.exe may end a line
	expect(50, 100, "Downloading x...")
	write("::termote-progress:: download 60 100\n")
	expect(60, 100, "Downloading x...")
	write("::termote-progress:: download 999 100 <b>\n")
	expect(0, 0, "Downloading x...")
	write("::termote-progress:: download 70 100\n::termote-progress:: end\n")
	expect(0, 0, "Downloading x...")
	// The download failed with no "end" (the run was killed)
	write("::termote-progress:: download 80 100\n[ERROR] gone\n")
	expect(0, 0, "Downloading x...", "[ERROR] gone")
	// No progress line: only its start counts
	write("a ::termote-progress:: download 1 2\n")
	expect(0, 0, "Downloading x...", "[ERROR] gone", "a ::termote-progress:: download 1 2")
	// A flood keeps nothing
	before := l.lines()
	write(strings.Repeat("::termote-progress:: "+strings.Repeat("9", 2*updateLineMax)+"\n", 500))
	expect(0, 0, before...)

	// Another run's output (the installer's) is left as it is
	var plain lineTail
	io.WriteString(&plain, "::termote-progress:: download 1 2\n::t")
	if got := plain.lines(); !slices.Equal(got, []string{"::termote-progress:: download 1 2", "::t"}) {
		t.Fatalf("%q", got)
	}
}

// A run's download is told while it goes on, and never past its end; a
// Termote that tells none (older, or a Homebrew install) updates as before.
func TestUpdaterProgress(t *testing.T) {
	tg := NativeTarget("/x/termote")
	for name, c := range map[string]struct {
		out         string
		done, total int64
		lines       []string
	}{
		"new CLI": {"Updating v1 -> v2\n::termote-progress:: download 3 4\n", 3, 4, []string{"Updating v1 -> v2"}},
		"old CLI": {"Updating v1 -> v2\nDownloading x...\n", 0, 0, []string{"Updating v1 -> v2", "Downloading x..."}},
	} {
		u, _, _, done := testUpdater(t, "2.40.0")
		hold, wrote := make(chan struct{}), make(chan struct{})
		u.Spawn = func(_ []string, out io.Writer) (func() error, error) {
			io.WriteString(out, c.out)
			close(wrote)
			return func() error { <-hold; return nil }, nil
		}
		u.Begin(tg, "2.37.0")
		u.Start(tg, false)
		<-wrote
		if st := u.Status(tg); st.State != UpdateRunning || st.Done != c.done || st.Total != c.total || !slices.Equal(st.Lines, c.lines) {
			t.Fatalf("%s: %+v", name, st)
		}
		close(hold)
		if !waitDone(t, done) {
			t.Fatalf("%s: not updated", name)
		}
		if st := u.Status(tg); st.State != UpdateDone || st.Total != 0 || !slices.Equal(st.Lines, c.lines) {
			t.Fatalf("%s ended: %+v", name, st)
		}
	}
}
