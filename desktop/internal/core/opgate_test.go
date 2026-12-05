package core

import (
	"testing"
	"time"
)

// One kind of operation holds a target at a time; the same kind overlaps,
// other targets are free, and a hold ends with Release, its deadline or
// its alive func.
func TestOpGate(t *testing.T) {
	g := NewOpGate()
	now := time.Unix(1000, 0)
	g.now = func() time.Time { return now }

	web, err := g.Hold("local", OpWeb, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := g.Hold("local", OpServer, 0); !IsBusy(err) || err.(*ErrBusy).Op != OpWeb {
		t.Fatalf("second kind: %v", err)
	}
	if err := (&ErrBusy{Op: OpWeb}); err.Error() == "" {
		t.Fatal("no message")
	}
	if _, err := g.Hold("wsl:Ubuntu", OpServer, 0); err != nil {
		t.Fatalf("another target: %v", err)
	}
	same, err := g.Hold("local", OpWeb, 0)
	if err != nil {
		t.Fatalf("same kind: %v", err)
	}
	same.Release()
	same.Release() // twice: nothing
	if g.Busy("local") != OpWeb {
		t.Fatalf("busy %q", g.Busy("local"))
	}
	// The deadline ends a hold left waiting on a dialog; Keep drops it.
	now = now.Add(time.Minute)
	if g.Busy("local") != "" {
		t.Fatal("past its deadline: still held")
	}
	web.Release()

	up, _ := g.Hold("local", OpUpdate, time.Second)
	up.Keep()
	now = now.Add(time.Hour)
	if g.Busy("local") != OpUpdate {
		t.Fatal("kept hold expired")
	}
	running := true
	up.While(func() bool { return running })
	if g.Busy("local") != OpUpdate {
		t.Fatal("alive hold dropped")
	}
	running = false
	if g.Busy("local") != "" {
		t.Fatal("ended hold still held")
	}
	if _, err := g.Hold("local", OpServer, 0); err != nil {
		t.Fatalf("after the end: %v", err)
	}

	// A nil hold (no gate) does nothing.
	var none *OpHold
	none.Keep()
	none.While(nil)
	none.Release()
	if IsBusy(nil) {
		t.Fatal("nil is busy")
	}
}

// The Updater holds the target in its gate from Begin to its run's end,
// and refuses while another kind holds it.
func TestUpdaterUsesTheGate(t *testing.T) {
	g := NewOpGate()
	u := NewUpdater(nil, nil)
	u.Gate = g
	tg := NativeTarget("termote")
	hold, _ := g.Hold(tg.ID, OpServer, 0)
	if u.Begin(tg, "") {
		t.Fatal("begun under a server action")
	}
	hold.Release()
	if !u.Begin(tg, "") {
		t.Fatal("not begun")
	}
	if g.Busy(tg.ID) != OpUpdate {
		t.Fatalf("busy %q", g.Busy(tg.ID))
	}
	if _, err := g.Hold(tg.ID, OpWeb, 0); !IsBusy(err) {
		t.Fatal("web toggled during an update")
	}
	u.Cancel(tg)
	if g.Busy(tg.ID) != "" {
		t.Fatalf("held after cancel: %q", g.Busy(tg.ID))
	}
	// A Begin refused by the Updater itself (within updateGap) lets go.
	if u.Begin(tg, "") || g.Busy(tg.ID) != "" {
		t.Fatalf("refused begin kept the gate: %q", g.Busy(tg.ID))
	}
}
