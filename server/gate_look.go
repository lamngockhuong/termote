package main

import (
	"context"
	"errors"
	"sync"
	"time"
)

// A look at the machine may never come back: asking a filesystem whose server
// or drive is gone waits in the kernel, where nothing can end it. So each look
// runs beside its caller, which waits only so long and then takes the answer
// as not known.

// gateLooks remembers the looks that did not come back. While one hangs, the
// same thing is not asked again: a gate looks many times, and each time would
// leave one more goroutine, and its thread, behind.
type gateLooks struct {
	most  time.Duration // the longest wait for one look
	mu    sync.Mutex
	stuck map[string]int
}

// gateLookMost leaves room for the programs a look runs on macOS, which end
// after 2 s each.
const gateLookMost = 5 * time.Second

func newGateLooks(most time.Duration) *gateLooks {
	return &gateLooks{most: most, stuck: map[string]int{}}
}

// machineLooks are the looks of this process at its machine.
var machineLooks = newGateLooks(gateLookMost)

// errGateSlow is a look that took too long, or still hangs from before.
var errGateSlow = errors.New("no answer in time")

// gateLook is one look, running since startGateLook.
type gateLook[T any] struct {
	looks *gateLooks
	what  string
	until time.Time
	came  chan T // nil when an earlier one still hangs
	over  bool   // under looks.mu: it came back, or nobody waits any more
}

// startGateLook runs look beside the caller, unless what still hangs.
func startGateLook[T any](looks *gateLooks, what string, look func() T) *gateLook[T] {
	l := &gateLook[T]{looks: looks, what: what, until: time.Now().Add(looks.most)}
	looks.mu.Lock()
	defer looks.mu.Unlock()
	if looks.stuck[what] > 0 {
		return l
	}
	came := make(chan T, 1)
	l.came = came
	go func() {
		v := look()
		looks.mu.Lock()
		defer looks.mu.Unlock()
		if l.over {
			looks.stuck[what]--
		}
		l.over = true
		came <- v
	}()
	return l
}

// answer waits for the look, until its time is over or ctx ends.
func (l *gateLook[T]) answer(ctx context.Context) (T, error) {
	var none T
	if l.came == nil {
		return none, errGateSlow
	}
	err := errGateSlow
	select {
	case v := <-l.came:
		return v, nil
	case <-ctx.Done():
		err = ctx.Err()
	case <-time.After(time.Until(l.until)):
	}
	l.looks.mu.Lock()
	defer l.looks.mu.Unlock()
	if l.over { // it came back just now
		return <-l.came, nil
	}
	l.over = true
	l.looks.stuck[l.what]++
	return none, err
}

// gateAsk starts a look that can fail and returns how to wait for it.
func gateAsk[T any](ctx context.Context, looks *gateLooks, what string, look func() (T, error)) func() (T, error) {
	type answer struct {
		v   T
		err error
	}
	l := startGateLook(looks, what, func() answer {
		v, err := look()
		return answer{v, err}
	})
	return func() (T, error) {
		a, err := l.answer(ctx)
		if err != nil {
			return a.v, err
		}
		return a.v, a.err
	}
}

// gateTry is one look, waited for.
func gateTry[T any](ctx context.Context, looks *gateLooks, what string, look func() (T, error)) (T, error) {
	return gateAsk(ctx, looks, what, look)()
}
