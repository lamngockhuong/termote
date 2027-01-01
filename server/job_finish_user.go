package main

import (
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"slices"
	"time"
)

// POST /api/mux/jobs/{id}/finish/user: the user finishes a job in the PWA
// (the job's details), closing its agent's tab and removing the worktree it
// made, when no orchestrator is left to run termote agents job finish. It is
// the same finish (finishJob), with every check of it but three that only
// make sense for a pane: who made the job, the pane the command runs in, and
// the read mark, which only an orchestrator's read moves. For the last one
// the request says whether the user was shown its agent (agent) and up to
// when its answers (readTs): a later one refuses, whoever read it, and so
// does an agent that left since. Only a browser that may give a grant
// (canGrant) reaches it, as finish/env: never the local socket, nor another
// Termote's CLI, which would get past the owner's check here. A refusal over
// ignored env files or other tabs waits for the user in finish/env.

// finishUserBody bounds the request: four short fields.
const finishUserBody = 4 << 10

var errFinishUserPWAOnly = &codedError{"finish_user_pwa_only",
	"a job is finished this way only in the PWA, signed in with the password or a paired device", http.StatusForbidden}

// finishUserInput is the request: the job as the user read it, what the
// dialog named, whether the agent was there (live.status) and the time of
// its last entry shown (live.lastTs).
type finishUserInput struct {
	Updated        string `json:"updated"`
	Close          bool   `json:"close"`
	RemoveWorktree bool   `json:"removeWorktree"`
	Agent          bool   `json:"agent"`
	ReadTS         string `json:"readTs"`
}

func (a *agentAPI) handleFinishUser(w http.ResponseWriter, r *http.Request) {
	if !requireMethod(w, r, http.MethodPost) || !requireWriteRole(w, r) {
		return
	}
	if !canGrant(r) {
		writeJobError(w, errFinishUserPWAOnly)
		return
	}
	var in finishUserInput
	r.Body = http.MaxBytesReader(w, r.Body, finishUserBody)
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		if errors.As(err, new(*http.MaxBytesError)) {
			writeJobError(w, errJobsTooLarge)
		} else {
			jsonErrorCode(w, "invalid_request", "invalid JSON body", http.StatusBadRequest)
		}
		return
	}
	if (!in.Close && !in.RemoveWorktree) || in.Updated == "" {
		jsonErrorCode(w, "invalid_request", "close or removeWorktree, and updated, are required", http.StatusBadRequest)
		return
	}
	if _, err := time.Parse(time.RFC3339Nano, in.ReadTS); in.ReadTS != "" && err != nil {
		jsonErrorCode(w, "invalid_request", "readTs is not a time", http.StatusBadRequest)
		return
	}
	if a.jobs == nil {
		writeJobError(w, errJobsUnavailable)
		return
	}
	id := r.PathValue("id")
	if _, ok := a.jobs.job(id); !validTemplateID(id) || !ok {
		writeJobError(w, errJobNotFound)
		return
	}
	// It could not say the job is done.
	if _, readOnly := a.jobs.jobs(); readOnly {
		writeJobError(w, errJobsNewer)
		return
	}
	_, via := auditWho(r)
	auditf("job_finish_user", "job", id, "close", in.Close, "worktree", in.RemoveWorktree, "via", via)
	res, closed, err := a.finishJob(r.Context(), w, id, jobFinishInput{Updated: in.Updated, By: "pwa", Close: in.Close,
		RemoveWorktree: in.RemoveWorktree, user: true, agentShown: in.Agent, readTS: in.ReadTS})
	if err != nil {
		finishError(w, err, closed)
		return
	}
	jsonOK(w, res)
}

// jobCleanup is what a job in review or finished left behind, which the
// user may close and remove in the PWA; a full client's only. A hint: the
// finish checks everything itself.
type jobCleanup struct {
	// Tab: the tab of its agent, or of the shell its agent left.
	Tab *jobCleanupTab `json:"tab,omitempty"`
	// Worktree: the worktree the job made is still there.
	Worktree bool `json:"worktree,omitempty"`
	// WorktreeLeft: the job works in a worktree it did not make, still
	// there, which stays when Tab closes; never without Tab.
	WorktreeLeft bool `json:"worktreeLeft,omitempty"`
}

// jobCleanupTab names the tab as its backend does. Key (Tab.Key) lets the PWA
// find the name it shows for a tab nobody named, for display only: the finish
// takes no tab from the client.
type jobCleanupTab struct {
	Key   string `json:"key,omitempty"`
	Name  string `json:"name"`
	Group string `json:"group"`
}

// cleanupOf is what j, whose agent does live in snap, left behind, nil when
// nothing or when the user's finish of it would be refused for another job
// of list (jobUsedByOther).
func (a *agentAPI) cleanupOf(snap Snapshot, list []job, j job, live jobLive) *jobCleanup {
	if j.State != "review" && !jobFinished(j.State) || j.Agent != nil && keptElsewhere(a.m, j.Agent.Key) {
		return nil
	}
	var c jobCleanup
	if j.Agent != nil {
		if p, ok := findPaneByKey(snap, j.Agent.Key); ok {
			// As finishCheck takes it: the job's own agent, or a shell where
			// that agent was.
			mine := live.Status != "gone"
			if p.pane.Agent == nil {
				mine = p.group.ID == j.Agent.GroupID && p.ref() == j.Agent.Ref
			}
			if mine {
				c.Tab = &jobCleanupTab{Key: p.tab.Key, Name: plainText(p.tab.Name), Group: plainText(p.group.Name)}
			}
		}
	}
	if t := j.Worktree; t != nil && t.Made && a.wm != nil && a.m.Caps().Worktrees && !inLegacyPRTrees(a.home, t.Dir) {
		fi, err := os.Stat(t.Dir)
		c.Worktree = err == nil && fi.IsDir()
	} else if t != nil && !t.Made && c.Tab != nil {
		fi, err := os.Stat(t.Dir)
		c.WorktreeLeft = err == nil && fi.IsDir()
	}
	if c == (jobCleanup{}) || jobUsedByOther(list, j, c.Worktree) {
		return nil
	}
	return &c
}

// jobUsedByOther: another job of list not finished has j's agent (a second
// task given to it) or its worktree, or one, finished or not, says it made
// that worktree too, so the user's finish of j could close or remove what is
// no longer j's. Nothing recorded says which of two made it last (one
// removed outside a finish keeps its mark), so neither is taken for it. A
// job that did not make its worktree only has its tab closed, which leaves
// the worktree to whoever claims it: unless remove, only its agent counts.
func jobUsedByOther(list []job, j job, remove bool) bool {
	tree := j.Worktree != nil && (remove || j.Worktree.Made)
	return slices.ContainsFunc(list, func(o job) bool {
		if o.ID == j.ID {
			return false
		}
		open := !jobFinished(o.State)
		if open && j.Agent != nil && o.Agent != nil && j.Agent.recorded(*o.Agent) {
			return true
		}
		return tree && o.Worktree != nil && sameAllowPath(j.Worktree.Dir, o.Worktree.Dir) &&
			(open || o.Worktree.Made)
	})
}
