package core

import (
	"errors"
	"testing"
	"time"
)

// Each StartupTaskState stands for one registration: the user's off and the
// policy's either way are kept apart from the app's own on and off, and a
// state not known reads as off.
func TestStartupTaskEntry(t *testing.T) {
	f := &fakeAutostart{path: startupTaskID}
	a := &Autostart{plat: f}
	for _, tc := range []struct {
		state startupTaskState
		want  AutostartState
		on    bool
	}{
		{startupTaskDisabled, AutostartOff, false},
		{startupTaskDisabledByUser, AutostartDisabledBySystem, false},
		{startupTaskEnabled, AutostartOn, true},
		{startupTaskDisabledByPolicy, AutostartManagedByPolicy, false},
		{startupTaskEnabledByPolicy, AutostartManagedByPolicy, true},
		{startupTaskState(99), AutostartOff, false},
	} {
		f.entry = startupTaskEntry(tc.state)
		if s := a.State(); s.State != tc.want || s.On() != tc.on {
			t.Errorf("%d: %+v on %v", tc.state, s, s.On())
		}
		// The task's id is never another copy's file: Repair leaves it.
		if f.writes = 0; a.Repair() || f.writes != 0 {
			t.Errorf("%d: repaired", tc.state)
		}
	}
}

// RequestEnableAsync's answer: on, or refused when the user or the policy
// keeps it off; a state not known is an error.
func TestStartupTaskEnableResult(t *testing.T) {
	for s, want := range map[startupTaskState]error{
		startupTaskEnabled:          nil,
		startupTaskEnabledByPolicy:  nil,
		startupTaskDisabledByUser:   ErrAutostartRefused,
		startupTaskDisabledByPolicy: ErrAutostartRefused,
	} {
		if err := startupTaskEnableResult(s); !errors.Is(err, want) {
			t.Errorf("%d: %v", s, err)
		}
	}
	for _, s := range []startupTaskState{startupTaskDisabled, 99} {
		if err := startupTaskEnableResult(s); err == nil || errors.Is(err, ErrAutostartRefused) {
			t.Errorf("%d: %v", s, err)
		}
	}
}

// waitAsync asks until the operation ends, and gives up once the limit
// passed, sleeping between two asks only.
func TestWaitAsync(t *testing.T) {
	statuses := func(list ...asyncStatus) (func() (asyncStatus, error), *int) {
		n := 0
		return func() (asyncStatus, error) {
			s := list[min(n, len(list)-1)]
			n++
			return s, nil
		}, &n
	}
	var slept time.Duration
	sleep := func(d time.Duration) { slept += d }
	for _, tc := range []struct {
		name   string
		list   []asyncStatus
		want   error
		asks   int
		waited time.Duration
	}{
		{"at once", []asyncStatus{asyncCompleted}, nil, 1, 0},
		{"after two", []asyncStatus{asyncStarted, asyncStarted, asyncCompleted}, nil, 3, 40 * time.Millisecond},
		{"canceled", []asyncStatus{asyncStarted, asyncCanceled}, errAsyncFailed, 2, 20 * time.Millisecond},
		{"failed", []asyncStatus{asyncError}, errAsyncFailed, 1, 0},
		{"never", []asyncStatus{asyncStarted}, errAutostartTimeout, 6, 100 * time.Millisecond},
	} {
		slept = 0
		status, n := statuses(tc.list...)
		err := waitAsync(status, sleep, 20*time.Millisecond, 100*time.Millisecond)
		if !errors.Is(err, tc.want) || (tc.want == nil && err != nil) || *n != tc.asks || slept != tc.waited {
			t.Errorf("%s: %v after %d asks, %v", tc.name, err, *n, slept)
		}
	}
	broken := errors.New("no status")
	if err := waitAsync(func() (asyncStatus, error) { return 0, broken }, sleep, 1, 1); !errors.Is(err, broken) {
		t.Fatalf("status error: %v", err)
	}
}
