package main

import "strings"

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
