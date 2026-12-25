package main

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"
)

// A volume that does not answer costs one wait and one goroutine, however often
// the volumes are measured, and is measured again once it answers.
func TestGateVolumeHangs(t *testing.T) {
	looks := newGateLooks(50 * time.Millisecond)
	var asked atomic.Int32
	gone, back := make(chan struct{}), make(chan struct{})
	measure := func(path string) (measuredVolume, error) {
		switch path {
		case "/dead":
			if asked.Add(1) == 1 {
				<-gone
				defer close(back)
			}
		case "/bad":
			return measuredVolume{}, errors.New("no")
		}
		return measuredVolume{total: 100, free: 50, id: path, disks: []string{"d" + path}}, nil
	}
	look := func(ctx context.Context) string {
		out := ""
		for _, v := range askVolumes(ctx, looks, measure, []gateVolume{{Label: "workdir", Path: "/a", Counts: true}, {Label: "home", Path: ""}, {Label: "temp", Path: "/dead"}, {Label: "extra", Path: "/bad"}, {Label: "extra", Path: "/a", AtLeast: 7}, {Label: "extra", Path: "/b"}}).there {
			out += v.Label + v.Path + v.Disks[0] + " "
		}
		return out
	}
	const without = "workdir/ad/a extra/bd/b "
	for range 20 {
		if got := look(context.Background()); got != without {
			t.Fatalf("volumes = %q", got)
		}
	}
	if n := asked.Load(); n != 1 {
		t.Errorf("the volume that hangs was asked %d times", n)
	}
	close(gone)
	<-back
	gateUntil(t, "it is measured again", func() bool { return look(context.Background()) == "workdir/ad/a temp/deadd/dead extra/bd/b " })
}

func TestGateLookStops(t *testing.T) {
	looks := newGateLooks(time.Minute)
	hold := make(chan struct{})
	ctx, stop := context.WithCancel(context.Background())
	stop()
	if _, err := gateTry(ctx, looks, "x", func() (int, error) { <-hold; return 1, nil }); !errors.Is(err, context.Canceled) {
		t.Errorf("stopped = %v", err)
	}
	if _, err := gateTry(context.Background(), looks, "x", func() (int, error) { return 1, nil }); !errors.Is(err, errGateSlow) {
		t.Errorf("while the first still hangs = %v", err)
	}
	close(hold)
	gateUntil(t, "it is asked again", func() bool {
		v, err := gateTry(context.Background(), looks, "x", func() (int, error) { return 2, nil })
		return v == 2 && err == nil
	})
	// One that is back when the wait ends counts, and leaves no mark.
	for range 200 {
		l := startGateLook(looks, "y", func() int { return 3 })
		for len(l.came) == 0 {
			time.Sleep(time.Microsecond)
		}
		if v, err := l.answer(ctx); v != 3 || err != nil {
			t.Fatalf("an answer already there = %d, %v", v, err)
		}
	}
	if n := looks.stuck["y"]; n != 0 {
		t.Errorf("%d looks counted as hanging", n)
	}
}

// What hangs is missing from a reading; the rest is there.
func TestGateSamplerHangs(t *testing.T) {
	hold := make(chan struct{})
	defer close(hold)
	s := testSampler("")
	s.looks = newGateLooks(30 * time.Millisecond)
	s.disks = func() (gateDiskTable, error) { <-hold; return gateDiskTable{}, nil }
	r, err := s.read(context.Background())
	if err != nil || r.CPU == nil || r.Memory == nil || r.Missing[loadDisk] != gateMissSlow {
		t.Errorf("without disks = %+v, %v", r, err)
	}
	s.disks = testSampler("").disks
	s.looks = newGateLooks(30 * time.Millisecond)
	s.system = func(string, cpuTimes) (systemStats, cpuTimes, sysErrors) {
		<-hold
		return systemStats{}, cpuTimes{}, nil
	}
	r, err = s.read(context.Background())
	if err != nil || r.Missing[loadCPU] != gateMissSlow || r.Missing[loadMemory] != gateMissSlow || r.Missing["psi"] != gateMissUnsupported {
		t.Errorf("without the load = %+v, %v", r, err)
	}
}

// gateLooksBack waits for the looks a stopped caller left behind: they read
// what a test is about to change.
func gateLooksBack(t *testing.T) {
	t.Helper()
	gateUntil(t, "no look is left behind", func() bool {
		machineLooks.mu.Lock()
		defer machineLooks.mu.Unlock()
		for _, n := range machineLooks.stuck {
			if n > 0 {
				return false
			}
		}
		return true
	})
}
