package main

import (
	"strconv"
	"sync"
	"time"
)

// The wall time a process started at (procStartWall, per system), from the
// token procStartTime returns: to tell what an agent's file holds from before
// that process.

// bootClock turns a time since boot (wall) into wall time, or corrects a
// start read as wall time already (since). The wall clock can be
// stepped while a process runs (a VM catching up after its host slept), and
// a process start worked out with the new clock would then be later than
// rows that process wrote under the old one. So the wall time of the boot is
// kept each time it moves, and a start takes the earliest one that held
// since: never later than what the process's own rows say.
type bootClock struct {
	// read returns the wall time and the time since boot, the wall time
	// read first: a pause between the two makes the boot look earlier.
	read func() (wall time.Time, up time.Duration, ok bool)

	mu    sync.Mutex
	steps []bootStep
	back  time.Duration // how far the wall clock was set back, all steps together
}

// bootStep is the wall time of the boot as first read at up.
type bootStep struct {
	up   time.Duration
	boot time.Time
}

const (
	// bootStepMin is the smallest move of the wall clock kept as a step.
	bootStepMin  = time.Second
	bootStepsMax = 64
)

// note reads the clocks and keeps the boot's wall time if it moved.
func (c *bootClock) note() {
	wall, up, ok := c.read()
	if !ok {
		return
	}
	boot := wall.Round(0).Add(-up)
	c.mu.Lock()
	defer c.mu.Unlock()
	if n := len(c.steps); n > 0 {
		moved := boot.Sub(c.steps[n-1].boot)
		if moved.Abs() < bootStepMin {
			return
		}
		c.back += max(0, -moved)
	}
	if len(c.steps) >= bootStepsMax {
		c.steps = c.steps[1:]
	}
	c.steps = append(c.steps, bootStep{up, boot})
}

// wall is the wall time of up, zero when the clocks were not read before it:
// a step between up and the first read would go unseen.
func (c *bootClock) wall(up time.Duration) time.Time {
	c.note()
	c.mu.Lock()
	defer c.mu.Unlock()
	var boot time.Time
	for i := len(c.steps) - 1; i >= 0; i-- {
		if s := c.steps[i]; boot.IsZero() || s.boot.Before(boot) {
			boot = s.boot
		}
		if c.steps[i].up <= up {
			return boot.Add(up)
		}
	}
	return time.Time{}
}

// since is start, a process's start by the wall clock of then, no later than
// the rows it wrote since: earlier by all the clock was set back, as which of
// it came before the start cannot be told. Zero when the clocks were not read
// before start, as in wall.
func (c *bootClock) since(start time.Time) time.Time {
	c.note()
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.steps) == 0 || start.Before(c.steps[0].boot.Add(c.steps[0].up)) {
		return time.Time{}
	}
	return start.Add(-c.back)
}

// monoClock is a bootClock on Go's monotonic clock, read from now on, for a
// system whose token is wall time. That clock may stop while the computer
// sleeps, which looks like the wall clock set forward: since ignores that.
func monoClock() *bootClock {
	first := time.Now()
	c := &bootClock{read: func() (time.Time, time.Duration, bool) {
		now := time.Now()
		return now, now.Sub(first), true
	}}
	c.note()
	return c
}

// lstartWall reads macOS's token, `ps -o lstart=` in the C locale and UTC (to
// the second, cut); zero when it is none.
func lstartWall(start string) time.Time {
	t, err := time.Parse(time.ANSIC, start)
	if err != nil {
		return time.Time{}
	}
	return t
}

// filetimeWall reads Windows's token, a decimal FILETIME (100 ns since 1601,
// UTC); zero when it is none.
func filetimeWall(start string) time.Time {
	const perSecond, unixEpoch = 10_000_000, 11_644_473_600
	v, err := strconv.ParseInt(start, 10, 64)
	if err != nil || v <= 0 {
		return time.Time{}
	}
	return time.Unix(v/perSecond-unixEpoch, v%perSecond*100)
}
