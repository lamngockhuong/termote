package main

import (
	"context"
	"sync/atomic"
	"testing"
	"time"
)

func TestWatchParentCancelsOnceParentIsGone(t *testing.T) {
	var alive, released atomic.Bool
	alive.Store(true)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan struct{})
	go func() {
		watchParent(ctx, cancel, parentWatch{alive: alive.Load, release: func() { released.Store(true) }})
		close(done)
	}()
	time.Sleep(50 * time.Millisecond)
	if ctx.Err() != nil {
		t.Fatal("cancelled while the parent runs")
	}
	alive.Store(false)
	select {
	case <-done:
	case <-time.After(5 * claudeHookParentPoll):
		t.Fatal("not cancelled after the parent ended")
	}
	if ctx.Err() == nil || !released.Load() {
		t.Fatalf("cancelled=%v released=%v, want both", ctx.Err() != nil, released.Load())
	}
}

func TestWatchParentGoneAtStart(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	watchParent(ctx, cancel, parentWatch{alive: func() bool { return false }, release: func() {}})
	if ctx.Err() == nil {
		t.Fatal("a parent already gone must cancel at once")
	}
}

func TestWatchParentReleasesWhenDone(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	released := false
	watchParent(ctx, func() { t.Error("cancelled for a running parent") }, parentWatch{alive: func() bool { return true }, release: func() { released = true }})
	if !released {
		t.Fatal("not released")
	}
}
