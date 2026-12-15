package core

import "sync"

// The feed's loop never waits on a read for a notification (the snapshot,
// a job, the dialog of a blocked pane, its session): it only ends the
// pane's tokens, then hands the work to the worker of what the event is
// about. Each worker runs one job at a time and holds one more; an event
// that comes while one waits takes its place, so the newest wins.

// workers runs the jobs of each key, one at a time.
type workers struct {
	mu      sync.Mutex
	pending map[string]func()
	running map[string]bool
}

func newWorkers() *workers {
	return &workers{pending: map[string]func(){}, running: map[string]bool{}}
}

// post runs job on key's worker, after the one running, in place of one
// still waiting.
func (w *workers) post(key string, job func()) {
	w.mu.Lock()
	w.pending[key] = job
	if w.running[key] {
		w.mu.Unlock()
		return
	}
	w.running[key] = true
	w.mu.Unlock()
	go w.loop(key)
}

func (w *workers) loop(key string) {
	for {
		w.mu.Lock()
		job, ok := w.pending[key]
		if !ok {
			delete(w.running, key)
			w.mu.Unlock()
			return
		}
		delete(w.pending, key)
		w.mu.Unlock()
		job()
	}
}
