package main

import (
	"context"
	"errors"
	"slices"
	"strings"
)

// Which pane here made or started a job: what the PWA marks as an
// orchestrator. The ledger keeps only the owner's activity key, never its
// agent's pid or start time, so a key is resolved to the pane that has it
// and runs an agent now: once tmux restarts and reuses %N, a job's owner
// reads as whichever agent runs there, as an ask's does without its agent
// record. Read from the tracker's last snapshot, never inside a store call.

// jobOwner is a pane here that made or started a job.
type jobOwner struct {
	// Role: started (StartedBy) or created (CreatedBy).
	Role string `json:"role"`
	// Status: running (the pane at the key runs an agent), or gone.
	Status string `json:"status"`
	PaneID string `json:"paneId,omitempty"`
	Ref    string `json:"ref,omitempty"`
}

// remoteOwned is a job on a machine and the pane here that made or started
// it, from the Remote jobs index (remote_jobs.go).
type remoteOwned struct {
	Machine      string   `json:"machine"`
	MachineLabel string   `json:"machineLabel"`
	Job          string   `json:"job"`
	Owner        jobOwner `json:"owner"`
}

// isPaneOwnerKey: key names a pane, not the PWA, another Termote, or a CLI
// that could not tell its pane.
func isPaneOwnerKey(key string) bool {
	switch key {
	case "", "pwa", "machine", "cli":
		return false
	}
	return !strings.HasPrefix(key, originKeyPrefix)
}

// ownerIn resolves the owner key in snap.
func ownerIn(snap Snapshot, role, key string) jobOwner {
	if p, ok := findJobPane(snap, key); ok {
		return jobOwner{Role: role, Status: "running", PaneID: p.pane.ID, Ref: p.ref()}
	}
	return jobOwner{Role: role, Status: "gone"}
}

// ownersIn are the panes that started (first) and made j, at most 2: one
// when the same pane did both, none for a job of the PWA, a machine or a CLI
// that named no pane.
func ownersIn(snap Snapshot, j job) []jobOwner {
	var out []jobOwner
	if isPaneOwnerKey(j.StartedBy) {
		out = append(out, ownerIn(snap, "started", j.StartedBy))
	}
	if isPaneOwnerKey(j.CreatedBy) && j.CreatedBy != j.StartedBy {
		out = append(out, ownerIn(snap, "created", j.CreatedBy))
	}
	return out
}

// remoteOwnedIn is the index with each owner resolved in snap; a row of a
// machine no longer known, or of a job the CLI last saw finished, is left
// out. No machine is asked anything.
func (a *agentAPI) remoteOwnedIn(snap Snapshot, index []remoteJob) []remoteOwned {
	out := []remoteOwned{}
	for _, r := range index {
		label, known := a.machines.label(r.Machine)
		if !known || r.Finished || !isPaneOwnerKey(r.Owner) {
			continue
		}
		out = append(out, remoteOwned{Machine: r.Machine, MachineLabel: label, Job: r.Job,
			Owner: ownerIn(snap, "started", r.Owner)})
	}
	return out
}

// orphanKeys are the keys of the panes that made and started j, for a job
// no other owner has a claim on; none when no pane owned it, or when one of
// its owners is somebody Termote cannot tell gone: a CLI or a machine that
// named no pane, or the orchestrator of another Termote. The PWA, the
// dispatcher and an approved template are no pane, and claim nothing.
func orphanKeys(j job) []string {
	var keys []string
	for _, k := range []string{j.CreatedBy, j.StartedBy} {
		switch {
		case k == "" || k == "pwa" || k == startedByDispatcher ||
			strings.HasPrefix(k, scheduleSource+":") || strings.HasPrefix(k, prTriggerSource+":"):
		case !isPaneOwnerKey(k):
			return nil
		case !slices.Contains(keys, k):
			keys = append(keys, k)
		}
	}
	return keys
}

// keyInSnapshot: a pane of snap is at key, whatever runs there. A shell the
// orchestrator left, and another program at a tmux %N used again, both
// count: only an address nothing has is free.
func keyInSnapshot(snap Snapshot, key string) bool {
	return slices.ContainsFunc(snapshotPanes(snap), func(p snapPane) bool {
		return p.pane.ID == key || p.key() == key || paneKey(p.pane) == key
	})
}

// orphanedIn: panes owned j and snap shows none of them. The server asks the
// backend about each as well (ownersGone); the CLI has only this.
func orphanedIn(snap Snapshot, j job) bool {
	keys := orphanKeys(j)
	return len(keys) > 0 && !slices.ContainsFunc(keys, func(k string) bool { return keyInSnapshot(snap, k) })
}

// paneGoneTeller is a backend that says itself whether a pane is gone, where
// its IdleShell calls more than that gone.
type paneGoneTeller interface {
	paneGone(ctx context.Context, id string) (bool, error)
}

// ownersGone: the panes that made and started j are all closed, and by, a
// pane here, is there to finish it instead. Missing from a snapshot is not
// enough (tmux shows only each window's active pane when its pane list
// fails), so the backend must also say of each one that it does not exist;
// a snapshot or an answer that fails, and a key of another backend, count
// as a pane still there.
func (a *agentAPI) ownersGone(ctx context.Context, j job, by string) bool {
	keys := orphanKeys(j)
	if len(keys) == 0 {
		return false
	}
	snap, err := a.finishSnapshot(ctx)
	if err != nil || !orphanedIn(snap, j) {
		return false
	}
	if _, ok := findPaneByKey(snap, by); !ok {
		return false
	}
	return !slices.ContainsFunc(keys, func(k string) bool { return !a.paneGone(ctx, k) })
}

// paneGone: the backend answered that it has no pane id.
func (a *agentAPI) paneGone(ctx context.Context, id string) bool {
	ctx, cancel := context.WithTimeout(ctx, muxTimeout)
	defer cancel()
	if t, ok := a.m.(paneGoneTeller); ok {
		gone, err := t.paneGone(ctx, id)
		return err == nil && gone
	}
	tm, ok := a.m.(taskMux)
	if !ok {
		return false
	}
	_, _, _, err := tm.IdleShell(ctx, id)
	return errors.Is(err, errTaskTargetGone)
}
