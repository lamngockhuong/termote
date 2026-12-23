package main

import (
	"net/http"
	"regexp"
	"slices"
	"strings"
	"time"
)

// The jobs this server's orchestrators made or started on its machines
// (termote agents --machine): the ledger of such a job is the machine's, its
// owner there the origin key of this server (origin:<instance-id>), never a
// pane. Which pane here owns it is kept here only, in the job ledger's file
// under its lock (jobFile.Remote): the one source of wait --mine and jobs
// --mine for a machine's jobs, so a machine never adds a job to an
// orchestrator's round by naming it. Whether a job is finished there is
// noted as the CLI last saw it, for the PWA's count only. GET, POST, PATCH
// and DELETE /api/mux/remote-jobs, the local socket's only; the proxy never
// forwards the route to a machine.

const remoteJobsRoute = "/api/mux/remote-jobs"

// originKeyPrefix starts the owner a machine keeps for a job another
// Termote's orchestrator made or started there; originKeyRe is the whole
// key: that Termote's instance id.
const originKeyPrefix = "origin:"

var originKeyRe = regexp.MustCompile(`^origin:[0-9a-f]{16}$`)

// originKey is the owner key of the server with instance id id.
func originKey(id string) string { return originKeyPrefix + id }

// errJobNotOrigin: a bridge request of another Termote's orchestrator for a
// job it neither made nor started.
var errJobNotOrigin = &codedError{"job_not_mine", "the job was not made or started from the Termote that sent this", http.StatusForbidden}

// remoteJob is one job on a machine and the pane here that owns it.
type remoteJob struct {
	Machine string    `json:"machine"`
	Job     string    `json:"job"`
	Owner   string    `json:"owner"`
	Created time.Time `json:"created"`
	// Finished: done, failed, abandoned or gone from the machine's ledger
	// when this server's CLI last read or wrote it there; the owner stays,
	// so the commands that check it still take the job.
	Finished bool `json:"finished,omitempty"`
}

type remoteJobInput struct {
	Machine  string `json:"machine"`
	Job      string `json:"job"`
	Owner    string `json:"owner"`
	Finished *bool  `json:"finished"`
}

// remoteJobs returns a copy of the index.
func (s *jobStore) remoteJobs() []remoteJob {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.maybeReloadLocked()
	return slices.Clone(s.remote)
}

// remoteOwner is the owner of job on machine, or "".
func remoteOwner(list []remoteJob, machine, job string) string {
	for _, r := range list {
		if r.Machine == machine && r.Job == job {
			return r.Owner
		}
	}
	return ""
}

// addRemoteJob records that owner made or started job on machine; the
// newest start holds it, as a job's StartedBy. The oldest goes past maxJobs.
func (s *jobStore) addRemoteJob(in remoteJob) error {
	return s.changeFile(func(f *jobFile) error {
		f.Remote = slices.DeleteFunc(f.Remote, func(r remoteJob) bool { return r.Machine == in.Machine && r.Job == in.Job })
		in.Created = s.now().UTC().Round(0)
		f.Remote = append(f.Remote, in)
		if n := len(f.Remote) - maxJobs; n > 0 {
			f.Remote = slices.Delete(f.Remote, 0, n)
		}
		return nil
	})
}

// setRemoteFinished notes whether job on machine is finished; a job not in
// the index is left out, and nothing is written when the note holds already.
func (s *jobStore) setRemoteFinished(machine, job string, finished bool) error {
	differs := func(list []remoteJob) bool {
		return slices.ContainsFunc(list, func(r remoteJob) bool {
			return r.Machine == machine && r.Job == job && r.Finished != finished
		})
	}
	s.mu.Lock()
	s.maybeReloadLocked()
	stale := differs(s.remote)
	s.mu.Unlock()
	if !stale {
		return nil
	}
	return s.changeFile(func(f *jobFile) error {
		for i := range f.Remote {
			if r := &f.Remote[i]; r.Machine == machine && r.Job == job {
				r.Finished = finished
			}
		}
		return nil
	})
}

// dropRemoteJob forgets job on machine.
func (s *jobStore) dropRemoteJob(machine, job string) error {
	return s.changeFile(func(f *jobFile) error {
		f.Remote = slices.DeleteFunc(f.Remote, func(r remoteJob) bool { return r.Machine == machine && r.Job == job })
		return nil
	})
}

// forgetMachines drops the jobs of every machine not in keep, and dismisses
// the open asks about them: a machine removed takes its jobs with it.
// Nothing is written when there is none.
func (s *jobStore) forgetMachines(keep map[string]bool) error {
	gone := func(m string) bool { return m != "" && !keep[m] }
	s.mu.Lock()
	s.maybeReloadLocked()
	stale := slices.ContainsFunc(s.remote, func(r remoteJob) bool { return gone(r.Machine) }) ||
		slices.ContainsFunc(s.asks, func(q ask) bool { return q.State == askOpen && gone(q.Machine) })
	s.mu.Unlock()
	if !stale {
		return nil
	}
	return s.changeFile(func(f *jobFile) error {
		f.Remote = slices.DeleteFunc(f.Remote, func(r remoteJob) bool { return gone(r.Machine) })
		now := s.now().UTC().Round(0)
		for i := range f.Asks {
			if q := &f.Asks[i]; q.State == askOpen && gone(q.Machine) {
				q.State, q.AnsweredBy, q.Answer, q.Updated = askDismissed, "server", "the machine was removed", now
			}
		}
		return nil
	})
}

func (a *agentAPI) handleRemoteJobs(w http.ResponseWriter, r *http.Request) {
	if !isLocalSocket(r.Context()) {
		jsonErrorCode(w, "socket_only", "only termote agents on this machine keeps the jobs of its machines", http.StatusForbidden)
		return
	}
	if a.jobs == nil {
		writeJobError(w, errJobsUnavailable)
		return
	}
	switch r.Method {
	case http.MethodGet:
		jsonOK(w, map[string]any{"jobs": a.jobs.remoteJobs()})
		return
	case http.MethodPost, http.MethodPatch, http.MethodDelete:
	default:
		w.Header().Set("Allow", "GET, POST, PATCH, DELETE")
		jsonError(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if !requireWriteRole(w, r) {
		return
	}
	var in remoteJobInput
	if r.Method != http.MethodDelete {
		if !decodeJobBody(w, r, &in) {
			return
		}
	} else {
		q := r.URL.Query()
		in.Machine, in.Job = q.Get("machine"), q.Get("job")
	}
	if !machineIDRe.MatchString(in.Machine) || !validTemplateID(in.Job) {
		writeJobError(w, invalidJob("a machine id and a job id are required"))
		return
	}
	var err error
	switch r.Method {
	case http.MethodDelete:
		err = a.jobs.dropRemoteJob(in.Machine, in.Job)
	case http.MethodPatch:
		if in.Finished == nil {
			writeJobError(w, invalidJob("finished is required"))
			return
		}
		err = a.jobs.setRemoteFinished(in.Machine, in.Job, *in.Finished)
	default:
		owner := clipJobText(in.Owner, 128)
		switch {
		case owner == "" || strings.HasPrefix(owner, originKeyPrefix):
			writeJobError(w, invalidJob("owner is the activity key of a pane here"))
			return
		case a.machines.link(in.Machine) == nil:
			writeCoded(w, a.machines.noLink(in.Machine))
			return
		}
		err = a.jobs.addRemoteJob(remoteJob{Machine: in.Machine, Job: in.Job, Owner: owner})
	}
	if err != nil {
		writeJobError(w, err)
		return
	}
	jsonOK(w, map[string]bool{"ok": true})
}
