package main

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
)

// Pointing the job ledger at an agent that moved to another backend
// (termote backend switch). Only what names that very agent is rewritten:
//
//   - a job's agent, with the workspace and the worktree's workspace of that
//     job when they are the one the agent was in;
//   - the owner of a job (createdBy, startedBy), of a question and of a job on
//     a machine, when it is the moved agent's pane: an owner that stayed keeps
//     what it owns;
//   - the agent of a question, whose answer then goes to the new pane.
//
// Not rewritten: the events of a job and who let it go on (what happened then
// is not changed), a start under way (its agent does not move), and a grant's
// agent. What the user allowed was for the process that ended: the grants of the
// jobs it works on or owns end, and so does Termote's own hand on the agent of a run it started
// (Dispatch.AgentKey), which would resume it in the run's mode and check it.

// jobsBackupFile is the ledger as it was before the last switch that moved
// agents, in the jobs dir.
const jobsBackupFile = "jobs.before-switch.json"

// relinked counts what one agent's move rewrote, for the user.
type relinked struct {
	Jobs  int `json:"jobs,omitempty"`
	Owned int `json:"owned,omitempty"`
	Asks  int `json:"asks,omitempty"`
	// Grants ended, and Runs Termote no longer checks or resumes.
	Grants int `json:"grants,omitempty"`
	Runs   int `json:"runs,omitempty"`
}

func (r *relinked) add(o relinked) {
	r.Jobs, r.Owned, r.Asks, r.Grants, r.Runs = r.Jobs+o.Jobs, r.Owned+o.Owned, r.Asks+o.Asks, r.Grants+o.Grants, r.Runs+o.Runs
}

// backUp copies the ledger to jobsBackupFile (0600), under its lock.
func (s *jobStore) backUp() error {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	unlock, err := lockStateFile(filepath.Join(s.dir, jobsLock), jobsLockWait)
	if errors.Is(err, errStateLockTimeout) {
		return errJobsBusy
	}
	if err != nil {
		return err
	}
	defer unlock()
	b, err := os.ReadFile(s.path())
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if err := writeStateFile("jobs", s.dir, "jobs", filepath.Join(s.dir, jobsBackupFile), b, false); err != nil {
		return fmt.Errorf("back up %s: %w", jobsFile, err)
	}
	return nil
}

// relink gives what the ledger holds of old to ag, the same conversation in a
// new pane and process, in one write. Done again it changes nothing.
func (s *jobStore) relink(old movingAgent, ag jobAgent) (relinked, error) {
	var out relinked
	var ended, review []string
	owner := func(key *string) bool {
		if *key != old.Key {
			return false
		}
		*key = ag.Key
		return true
	}
	err := s.changeFile(func(f *jobFile) error {
		out, ended, review = relinked{}, nil, nil
		for i := range f.Jobs {
			j := &f.Jobs[i]
			made, started := owner(&j.CreatedBy), owner(&j.StartedBy)
			if made || started {
				out.Owned++
			}
			works := j.Agent != nil && old.is(*j.Agent)
			if made || started || works || slices.ContainsFunc(j.Grants, func(g grant) bool { return old.is(g.Agent) }) {
				gone := revokeGrants(j, s.now())
				out.Grants, ended = out.Grants+len(gone), append(ended, gone...)
			}
			if works {
				out.Jobs++
				if old.Group != "" && ag.GroupID != "" {
					if j.Workspace == old.Group {
						j.Workspace = ag.GroupID
					}
					if j.Worktree != nil && j.Worktree.GroupID == old.Group {
						j.Worktree.GroupID = ag.GroupID
					}
				}
				if s.endRun(j, old.Key) {
					out.Runs++
					if j.State == "review" {
						review = append(review, j.ID)
					}
				}
				next := ag
				j.Agent = &next
				s.addEvent(j, "agent", ag.Ref)
			} else if !made && !started {
				continue
			}
			j.Updated = s.stamp(j.Updated)
		}
		for i := range f.Asks {
			q := &f.Asks[i]
			moved := owner(&q.CreatedBy)
			if old.is(q.Agent) {
				q.Agent, moved = ag, true
				if q.undelivered() {
					q.pendDelivery()
				}
			}
			if moved {
				out.Asks++
				q.Updated = s.stamp(q.Updated)
			}
		}
		remote := false
		for i := range f.Remote {
			if owner(&f.Remote[i].Owner) {
				out.Owned, remote = out.Owned+1, true
			}
		}
		if !remote && out == (relinked{}) {
			return errNoChange
		}
		return nil
	})
	if errors.Is(err, errNoChange) {
		return out, nil
	}
	if err != nil {
		return relinked{}, err
	}
	for _, g := range ended {
		auditf("grant_revoked", "grant", g, "reason", "backend_switch", "by", "server")
	}
	if tell := s.onReview.Load(); tell != nil {
		for _, id := range slices.Compact(review) {
			(*tell)(id)
		}
	}
	return out, nil
}

// endRun takes Termote's own hand off j's agent, which it bound as key: it is
// neither resumed in the mode of the run nor checked any more. A job whose
// turns Termote checked goes to review, its check stopped as one whose
// approval no longer holds. It reports whether there was anything to end.
func (s *jobStore) endRun(j *job, key string) bool {
	if j.Dispatch == nil || j.Dispatch.AgentKey == "" || j.Dispatch.AgentKey != key {
		return false
	}
	if checkWatched(*j) {
		c := j.check()
		c.State, c.Error, c.Nudge, c.PID, c.ProcStart, c.Waiting = checkStopped, checkUnapproved, nil, 0, "", nil
		s.addEvent(j, "check", "stopped: "+checkUnapproved)
		j.State = "review"
		s.addEvent(j, "state", "review")
	}
	j.Dispatch.AgentKey = ""
	return !jobFinished(j.State)
}
