package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
)

// grant is the user's leave, given ahead from the PWA, for the orchestrator
// to answer one narrow kind of permission dialog of one job's agent
// (agent_delegate.go). It is pinned to the agent and, for file edits, the
// directory the job had when it was made.
type grant struct {
	ID      string     `json:"id"`
	Job     string     `json:"job,omitempty"`
	Agent   jobAgent   `json:"agent"`
	Dir     string     `json:"dir,omitempty"`
	Kind    string     `json:"kind"`
	Prefix  string     `json:"prefix,omitempty"`
	Created string     `json:"created"`
	Expires string     `json:"expires"`
	Revoked string     `json:"revoked,omitempty"`
	Uses    []grantUse `json:"uses,omitempty"`
	// Bots: for a review grant, the logins of the review apps whose reviews
	// count besides those of the repository's people (reviewCounts).
	Bots []string `json:"bots,omitempty"`
}

// maxGrantUses answers are kept on a grant, the newest.
const maxGrantUses = 50

// grantUse is one dialog answered under a grant.
type grantUse struct {
	At      string `json:"at"`
	Command string `json:"command,omitempty"`
	Path    string `json:"path,omitempty"`
}

const (
	// maxGrantsPerJob grants are kept on a job, those in force first.
	maxGrantsPerJob = 20
	// grantMostMinutes: a grant lasts a day at most, less when asked.
	grantMostMinutes = 24 * 60
	// maxGrantBots logins a review grant names.
	maxGrantBots = 10
)

var errGrantPWAOnly = &codedError{"grant_pwa_only",
	"a grant is given from the PWA, signed in with the password or a paired device", http.StatusForbidden}

// errGrantOutsideWorktree: an edit grant covers the job's worktree, and
// the job's agent works in another folder now (the job was moved).
var errGrantOutsideWorktree = &codedError{"grant_outside_worktree",
	"the job's agent works outside the job's worktree: a grant to edit files covers only the worktree", http.StatusConflict}

// canGrant: r comes from a browser signed in with the password or as a full
// paired device, here or on another termote that forwards it over the
// bridge (its full client could type the same in a terminal of this
// machine). Never the CLI (the local socket, or another termote's), Basic
// auth or a server without sign-in, here or there: a change it guards is the
// user's own say, given where the user reads it. It is not a wall against a
// process of the same OS user, which can read the password anyway.
func canGrant(r *http.Request) bool {
	if isLocalSocket(r.Context()) {
		return false
	}
	a, ok := authFrom(r.Context())
	if !ok || a.Role != roleFull {
		return false
	}
	switch a.Kind {
	case authSession, authDevice:
		return true
	case authMachine:
		return signedInBrowserOrigin(a.OriginAuth)
	}
	return false
}

// canGrantJob is canGrant for the job ledger: a grant to answer dialogs and
// a finish's confirm are given from this server's own PWA only, never
// through another termote (machineForbiddenPath refuses the routes first;
// this holds without it).
func canGrantJob(r *http.Request) bool {
	a, _ := authFrom(r.Context())
	return canGrant(r) && a.Kind != authMachine && !isBridge(r.Context())
}

type grantInput struct {
	Kind    string   `json:"kind"`
	Prefix  string   `json:"prefix"`
	Minutes int      `json:"minutes"`
	Bots    []string `json:"bots"`
}

// handleGrants gives a grant to job {id} (POST), or ends grant {gid}
// (DELETE /grants/{gid}).
func (a *agentAPI) handleGrants(w http.ResponseWriter, r *http.Request) {
	del := r.PathValue("gid") != ""
	if (del && r.Method != http.MethodDelete) || (!del && r.Method != http.MethodPost) {
		w.Header().Set("Allow", map[bool]string{true: "DELETE", false: "POST"}[del])
		jsonError(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if !requireWriteRole(w, r) {
		return
	}
	if !canGrantJob(r) {
		writeJobError(w, errGrantPWAOnly)
		return
	}
	var in grantInput
	if !del && !decodeJobBody(w, r, &in) {
		return
	}
	if a.jobs == nil {
		writeJobError(w, errJobsUnavailable)
		return
	}
	id := r.PathValue("id")
	if !validTemplateID(id) {
		writeJobError(w, errJobNotFound)
		return
	}
	auth, _ := authFrom(r.Context())
	_, via := auditWho(r)
	now := a.jobs.now()
	if del {
		gid := r.PathValue("gid")
		j, err := a.jobs.update(id, "", func(j *job) error {
			for i := range j.Grants {
				if j.Grants[i].ID == gid {
					if j.Grants[i].Revoked == "" {
						j.Grants[i].Revoked = now.UTC().Format(activityTimeFormat)
						a.jobs.addEvent(j, "revoked", grantText(j.Grants[i]))
					}
					return nil
				}
			}
			return &codedError{"grant_not_found", "no such grant", http.StatusNotFound}
		})
		if err != nil {
			writeJobError(w, err)
			return
		}
		auditf("grant_revoked", "grant", gid, "job", id, "by", auditBy(auth), "via", via)
		jsonOK(w, map[string]any{"job": a.viewJob(j)})
		return
	}
	g, err := newGrant(in, now)
	if err != nil {
		writeJobError(w, err)
		return
	}
	// What the job's agent is now decides; the grant is pinned to it.
	cur, ok := a.jobs.job(id)
	if !ok {
		writeJobError(w, errJobNotFound)
		return
	}
	live := a.viewJob(cur).Live
	if cur.Agent == nil || live.Status == "gone" || live.Status == "unknown" {
		writeJobError(w, invalidJob("the job's agent does not run: a grant needs it"))
		return
	}
	if g.Kind == "edit" && live.OutsideWorktree {
		writeJobError(w, errGrantOutsideWorktree)
		return
	}
	var replaced []string
	j, err := a.jobs.update(id, "", func(j *job) error {
		if jobFinished(j.State) || j.Agent == nil || !sameJobAgent(*j.Agent, *cur.Agent) {
			return invalidJob("the job changed: look at it again")
		}
		g.Job, g.Agent = j.ID, *j.Agent
		if g.Kind == "bash" {
			// The folder a tool's files stay in (checkToolPaths): the
			// job's worktree while the agent's pane is in it, else the
			// pane's folder now.
			g.Dir = live.Dir
			if j.Worktree != nil && j.Worktree.Dir != "" && !live.OutsideWorktree {
				g.Dir = j.Worktree.Dir
			}
			first, _, _ := strings.Cut(g.Prefix, " ")
			if g.Dir == "" && isDelegateTool(first) {
				return invalidJob("the agent's folder is not known: a grant for " + first + " needs it")
			}
			// A tool reads the files of its folder: never the home dir's,
			// which hold every key and token of the user.
			if isDelegateTool(first) && jobDirTooWide(g.Dir, a.home) {
				return invalidJob("the agent works in the home folder or above it: a grant for " + first + " needs a project folder")
			}
		}
		if g.Kind == "edit" {
			if j.Worktree == nil || j.Worktree.Dir == "" {
				return invalidJob("a grant to edit files needs the job's worktree")
			}
			g.Dir = j.Worktree.Dir
		}
		replaced = nil
		if g.Kind == "ci" || g.Kind == "review" {
			// One ci and one review grant per job: a new one ends the one
			// before.
			for i := range j.Grants {
				if j.Grants[i].Kind == g.Kind && j.Grants[i].Revoked == "" {
					if grantUnexpired(j.Grants[i], now) {
						replaced = append(replaced, j.Grants[i].ID)
					}
					j.Grants[i].Revoked = now.UTC().Format(activityTimeFormat)
				}
			}
		}
		j.Grants = append(j.Grants, g)
		trimGrants(j, now)
		a.jobs.addEvent(j, "grant", grantText(g))
		return nil
	})
	if err != nil {
		writeJobError(w, err)
		return
	}
	for _, gid := range replaced {
		auditf("grant_revoked", "grant", gid, "job", id, "reason", "replaced", "by", auditBy(auth), "via", via)
	}
	if g.Kind == "review" {
		// How many bots, never their logins
		auditf("grant_created", "grant", g.ID, "job", id, "kind", g.Kind, "bots", strconv.Itoa(len(g.Bots)), "expires", g.Expires,
			"by", auditBy(auth), "via", via)
	} else {
		auditf("grant_created", "grant", g.ID, "job", id, "kind", g.Kind, "prefix", g.Prefix, "expires", g.Expires, "by", auditBy(auth), "via", via)
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(map[string]any{"job": a.viewJob(j), "grant": g.ID})
}

// newGrant checks in: a prefix the rules accept (bash), and a length.
func newGrant(in grantInput, now time.Time) (grant, error) {
	g := grant{ID: newTemplateID(), Kind: in.Kind, Created: now.UTC().Format(activityTimeFormat)}
	if in.Kind != "review" && len(in.Bots) > 0 {
		return grant{}, invalidGrant("bots")
	}
	switch in.Kind {
	case "bash":
		p := strings.TrimSpace(in.Prefix)
		if len(p) > maxGrantPrefix {
			return grant{}, invalidGrant("chars")
		}
		if code := checkGrantPrefix(p); code != "" {
			return grant{}, invalidGrant(code)
		}
		g.Prefix = p
	case "edit", "ci":
		if in.Prefix != "" {
			return grant{}, invalidGrant("chars")
		}
	case "review":
		if in.Prefix != "" {
			return grant{}, invalidGrant("chars")
		}
		bots, err := grantBots(in.Bots)
		if err != nil {
			return grant{}, err
		}
		g.Bots = bots
	default:
		return grant{}, invalidJob("a grant is to run a command (bash), edit files (edit), send failed checks (ci) or send new reviews (review)")
	}
	minutes := in.Minutes
	if minutes == 0 {
		minutes = grantMostMinutes
	}
	if minutes < 1 || minutes > grantMostMinutes {
		return grant{}, invalidJob("a grant lasts 1 minute to 24 hours")
	}
	g.Expires = now.Add(time.Duration(minutes) * time.Minute).UTC().Format(time.RFC3339Nano)
	return g, nil
}

// grantBots checks a review grant's bots: logins in GitHub's charset (an
// app's with its [bot] suffix), at most maxGrantBots, each once whatever
// its case.
func grantBots(in []string) ([]string, error) {
	var out []string
	for _, b := range in {
		b = strings.TrimSpace(b)
		if !ghLoginRe.MatchString(b) {
			return nil, invalidGrant("bots")
		}
		if !slices.ContainsFunc(out, func(o string) bool { return sameLogin(o, b) }) {
			out = append(out, b)
		}
	}
	if len(out) > maxGrantBots {
		return nil, invalidGrant("bots")
	}
	return out, nil
}

// invalidGrant names the rule a grant's prefix breaks.
func invalidGrant(reason string) error {
	if reason == "bots" {
		return &codedError{"grant_invalid", fmt.Sprintf("the bots are refused: up to %d GitHub logins, only for a review grant", maxGrantBots),
			http.StatusBadRequest}
	}
	return &codedError{"grant_invalid", "the command prefix is refused (" + reason + ")", http.StatusBadRequest}
}

// trimGrants keeps maxGrantsPerJob grants, dropping ended ones first.
func trimGrants(j *job, now time.Time) {
	for len(j.Grants) > maxGrantsPerJob {
		i := slices.IndexFunc(j.Grants, func(g grant) bool { return !grantInForce(*j, g, now) })
		if i < 0 {
			i = 0
		}
		j.Grants = slices.Delete(j.Grants, i, i+1)
	}
}

func grantText(g grant) string {
	switch g.Kind {
	case "bash":
		return "run " + g.Prefix
	case "ci":
		return fmt.Sprintf("send failed checks to the agent (up to %d times)", maxCIRounds)
	case "review":
		return fmt.Sprintf("send new reviews to the agent (up to %d times)", maxCIRounds)
	}
	return "edit files in the worktree"
}
