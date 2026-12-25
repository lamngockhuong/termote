package main

import (
	"cmp"
	"encoding/json"
	"fmt"
	"net/http"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

// Pull request triggers (schedules.json, triggers): a source of events, as
// a schedule is one of times. When an author the user named opens a pull
// request, or pushes a new head to one, into the template's base branch, the
// trigger makes a job from its template (rule pr-event-v1): the user's own
// prompt with the event's variables filled in (pr_trigger_vars.go), run as a
// schedule's is: a tab of the workspace, or a worktree of a new branch from
// the base as the repository's GitHub remote has it now (the dispatcher
// fetches it first, base_fetch.go), its setup only when the user turned it
// on. Termote checks nothing of the pull request out and adds no way of
// working to the prompt; the project's own skills do the work.
//
// The store, its lock and its lock order are the schedules' (see
// schedule_store.go); a file that holds a trigger, or the mark of triggers
// of the review kind dropped, is written as format 2, which a Termote of
// format 1 only reads.
//
// Only a signed-in browser (canGrant) creates, changes or
// approves a trigger, and saving one is its approval. Its authors are kept
// by GitHub's numeric id, resolved from the login when saved: a login
// someone else takes later never matches. So are its reviewers, when it names
// some: a pull request then makes its first round only while one of them is
// asked to review it. Its run never takes bypass, nor OpenCode's auto. A pull request's state (prs) lives with the trigger, not
// on its jobs, so rounds count even once a job is removed.

const (
	prTriggerSource = "pr"
	prEventRule     = "pr-event-v1"
	maxPRTriggers   = 20
	maxPRAuthors    = 50
	maxPRReviewers  = 50
	prQuietDefault  = 10
	prQuietMost     = 24 * 60
	prRoundsDefault = 5
	prRoundsMost    = 20
	// schedulesTriggersFormat is the format of a file holding a trigger.
	schedulesTriggersFormat = 2
	// schedulesReviewersFormat is the format of a file holding a trigger
	// with reviewers: a Termote from before them would read the trigger
	// without its condition, so it only reads the file and makes no job.
	schedulesReviewersFormat = 3
)

// Events a round is made for.
const (
	prEventOpened = "opened"
	prEventHead   = "head"
)

var (
	errPRTriggerNotFound = &codedError{"pr_trigger_not_found", "no such pull request trigger", http.StatusNotFound}
	errTooManyPRTriggers = &codedError{"too_many_pr_triggers", fmt.Sprintf("up to %d pull request triggers", maxPRTriggers), http.StatusConflict}
	errPRTriggerBypass   = &codedError{"pr_trigger_bypass", "a pull request trigger's agent never runs in bypass, nor in OpenCode's auto: it reads other people's text", http.StatusBadRequest}
	errPRTriggerChanged  = &codedError{"pr_trigger_changed", "the trigger changed since it was read: read it again", http.StatusConflict}
	errPRAuthorUnknown   = &codedError{"pr_author_unknown", "no GitHub account has that login", http.StatusBadRequest}
)

func invalidPRTrigger(msg string) *codedError {
	return &codedError{"pr_trigger_invalid", msg, http.StatusBadRequest}
}

// prTrigger is one trigger. Repo is the repository's main checkout, from
// the workspace the user picked; it never reaches a client.
type prTrigger struct {
	ID string `json:"id"`
	// Rule: the rule its jobs are made by (prEventRule), kept so a later
	// change tells this kind from another without guessing.
	Rule      string `json:"rule"`
	Title     string `json:"title"`
	Repo      string `json:"repo"`
	RepoLabel string `json:"repoLabel"`
	// GHRepo: the GitHub repository (host/owner/name) the last poll read.
	GHRepo  string     `json:"ghRepo,omitempty"`
	Authors []prAuthor `json:"authors"`
	// Reviewers: when there are some, a pull request makes its first round
	// only while one of them is asked to review it (never a team they are in).
	Reviewers []prAuthor `json:"reviewers,omitempty"`
	// Base: the branch a pull request must go into to make a job, and the
	// one a worktree of the run is made from.
	Base string `json:"base"`
	// Drafts: draft pull requests make jobs too.
	Drafts       bool   `json:"drafts,omitempty"`
	Rereview     bool   `json:"rereview"`
	QuietMinutes int    `json:"quietMinutes"`
	MaxRounds    int    `json:"maxRounds"`
	Prompt       string `json:"prompt"`
	// Run: the template's run (its worktree's base is Base); its approval
	// names templateDigest.
	Run     jobRun `json:"run"`
	Enabled bool   `json:"enabled"`
	// Since: pull requests opened after it are new to the trigger.
	Since time.Time `json:"since"`
	// PRs: each open pull request the trigger made a job for, by number.
	PRs map[int]*prTriggerPR `json:"prs,omitempty"`
	// LastPoll: when its pull requests were last read; Error: the code of
	// the last read that failed ("" after one that did not).
	LastPoll time.Time `json:"lastPoll,omitempty"`
	Error    string    `json:"error,omitempty"`
	Created  time.Time `json:"created"`
	Updated  time.Time `json:"updated"`
}

// prAuthor is an author the trigger takes, or a reviewer it waits for:
// GitHub's numeric id, which is matched, and the login it had when added, which is shown.
type prAuthor struct {
	ID    int64  `json:"id"`
	Login string `json:"login"`
	Bot   bool   `json:"bot,omitempty"`
	// Host: the GitHub host the id was read on; another host's account of
	// the same number is someone else.
	Host string `json:"host"`
}

// prTriggerPR is a pull request's rounds: the latest one's job, the event,
// head, base and author it was made for, and when it was decided. The job is
// recorded (Made false) before it is added to the ledger, then marked made,
// so a server that stops between the two makes that same job again. SeenHead
// is the newest head read, since SeenAt (the quiet time counts from it).
type prTriggerPR struct {
	Job      string    `json:"job"`
	Event    string    `json:"event"`
	Head     string    `json:"head"`
	Base     string    `json:"base"`
	Round    int       `json:"round"`
	Author   int64     `json:"author"`
	Login    string    `json:"login"`
	At       time.Time `json:"at"`
	Made     bool      `json:"made,omitempty"`
	SeenHead string    `json:"seenHead,omitempty"`
	SeenAt   time.Time `json:"seenAt,omitempty"`
	// Stale: the pull request was ready again at another head than its
	// waiting job's: the job no longer starts, and the head the pull
	// request is ready at makes the next round once it has ended.
	Stale bool `json:"stale,omitempty"`
	// SeenBase: the base the latest read showed (empty: the round's own,
	// Base). A pull request moved to another base leaves its waiting job
	// unapproved.
	SeenBase string `json:"seenBase,omitempty"`
	// Draft: the latest read showed the pull request as a draft. A trigger
	// that leaves drafts out starts none of its rounds then.
	Draft bool `json:"draft,omitempty"`
	// Reviewers: everyone asked to review the pull request, at its first
	// round or since, named by the trigger or not (it may be given reviewers
	// later). Kept, as GitHub takes one out of the list once their review is
	// in: further rounds ask for no more, while a trigger that names none of
	// them leaves the pull request out.
	Reviewers []int64 `json:"reviewers,omitempty"`
}

// seenBase is the base the latest read showed the pull request into.
func (st prTriggerPR) seenBase() string {
	if st.SeenBase != "" {
		return st.SeenBase
	}
	return st.Base
}

func (t prTrigger) clone() prTrigger {
	if r := t.Run.clone(); r != nil {
		t.Run = *r
	}
	t.Authors, t.Reviewers = slices.Clone(t.Authors), slices.Clone(t.Reviewers)
	if t.PRs != nil {
		prs := make(map[int]*prTriggerPR, len(t.PRs))
		for n, p := range t.PRs {
			c := *p
			c.Reviewers = slices.Clone(p.Reviewers)
			prs[n] = &c
		}
		t.PRs = prs
	}
	return t
}

// template is the run template t makes jobs from; the workspace is set per
// run.
func (t prTrigger) template() runTemplate {
	return runTemplate{Rule: t.Rule, Title: t.Title, Prompt: t.Prompt, Repo: t.Repo, Run: *t.Run.clone()}
}

// samePRTrigger: a and b hold the same content, whatever their id, times and
// pull requests.
func samePRTrigger(a, b prTrigger) bool {
	return templateDigest(a.template()) == templateDigest(b.template()) && a.Base == b.Base && a.Drafts == b.Drafts &&
		a.Rereview == b.Rereview && a.QuietMinutes == b.QuietMinutes && a.MaxRounds == b.MaxRounds && a.Enabled == b.Enabled &&
		sameAccounts(a.Authors, b.Authors) && sameAccounts(a.Reviewers, b.Reviewers)
}

// sameAccounts: a and b name the same accounts, in any order.
func sameAccounts(a, b []prAuthor) bool {
	byID := func(x, y prAuthor) int { return cmp.Compare(x.ID, y.ID) }
	return slices.EqualFunc(slices.SortedFunc(slices.Values(a), byID), slices.SortedFunc(slices.Values(b), byID),
		func(x, y prAuthor) bool { return x.ID == y.ID && strings.EqualFold(x.Host, y.Host) })
}

// approved: t is of the kind this Termote makes and its approval holds for
// it as it is.
func (t prTrigger) approved() bool {
	return t.Rule == prEventRule && t.Run.Approval != nil && t.Run.Approval.Digest == templateDigest(t.template())
}

// takes: id is one of t's authors.
func (t prTrigger) takes(host string, id int64) bool {
	return namesAccount(t.Authors, host, id)
}

// namesAccount: account id of host is one of list.
func namesAccount(list []prAuthor, host string, id int64) bool {
	return id > 0 && host != "" && slices.ContainsFunc(list, func(a prAuthor) bool { return a.ID == id && strings.EqualFold(a.Host, host) })
}

// asksReview: t names no reviewer, or one of ids, accounts of host, is among
// them.
func (t prTrigger) asksReview(host string, ids []int64) bool {
	return len(t.Reviewers) == 0 || slices.ContainsFunc(ids, func(id int64) bool { return namesAccount(t.Reviewers, host, id) })
}

// unreadReviewers: t names reviewers, and its pull requests were not read
// since it was saved: who is asked to review them now is not known yet.
func (t prTrigger) unreadReviewers() bool {
	return len(t.Reviewers) > 0 && (t.Error != "" || t.LastPoll.Before(t.Updated))
}

// ghHostOf is the host of a repository as GHRepo names it.
func ghHostOf(repo string) string {
	gr, ok := parseRepoString(repo)
	if !ok {
		return ""
	}
	return gr.Host
}

// prTriggerTemplates is the triggers as the dispatcher's runTemplateSource.
type prTriggerTemplates struct {
	s *scheduleStore
	// draftOK reads a pull request turned back to a draft as ready: what
	// prRoundHeld asks, the rest of the approval unchanged.
	draftOK bool
	// reviewersOK takes a pull request whoever was asked to review it: what
	// prRoundHeld asks too.
	reviewersOK bool
}

func (p prTriggerTemplates) runTemplate(id string) (runTemplate, bool) {
	t, ok := p.s.trigger(id)
	if !ok {
		return runTemplate{}, false
	}
	return t.template(), true
}

// runParamsOK: the trigger is on, the pull request still open with this
// job its latest round and not ready again at another head (Stale), not a
// draft as last read unless the trigger takes drafts, into the trigger's base when made and as last read, its values
// ones the variables take, its author still one the trigger takes and, when
// the trigger names reviewers, one of them asked to review it at its first
// round or since.
func (p prTriggerTemplates) runParamsOK(id string, rp runParams) bool {
	t, ok := p.s.trigger(id)
	if !ok || !t.Enabled {
		return false
	}
	st := t.PRs[rp.PR]
	return st != nil && st.Job == rp.Job && !st.Stale && (t.Drafts || !st.Draft || p.draftOK) && rp.Base == t.Base &&
		st.seenBase() == t.Base && prRunValuesOK(rp) &&
		t.takes(ghHostOf(rp.GHRepo), rp.Author) && (p.reviewersOK || t.asksReview(ghHostOf(rp.GHRepo), st.Reviewers))
}

// triggers is every trigger, oldest first; errSchedulesUnreadable when the
// file cannot be read.
func (s *scheduleStore) triggers() ([]prTrigger, bool, error) {
	f, newer, err := s.read()
	if err != nil {
		return nil, false, errSchedulesUnreadable
	}
	return f.Triggers, newer, nil
}

// trigger is trigger id; none when it is not there or the file cannot be
// read (the dispatcher's approval then fails closed).
func (s *scheduleStore) trigger(id string) (prTrigger, bool) {
	list, _, err := s.triggers()
	if err != nil {
		return prTrigger{}, false
	}
	i := slices.IndexFunc(list, func(t prTrigger) bool { return t.ID == id })
	if i < 0 {
		return prTrigger{}, false
	}
	return list[i].clone(), true
}

// updateTrigger runs op on trigger id, refusing a stale updated (when
// given), and stamps it when stamp.
func (s *scheduleStore) updateTrigger(id, updated string, stamp bool, op func(*prTrigger) error) (prTrigger, error) {
	var out prTrigger
	err := s.change(func(f *scheduleFile) error {
		i := slices.IndexFunc(f.Triggers, func(t prTrigger) bool { return t.ID == id })
		if i < 0 {
			return errPRTriggerNotFound
		}
		t := &f.Triggers[i]
		if updated != "" && updated != t.Updated.Format(time.RFC3339Nano) {
			return errPRTriggerChanged
		}
		if err := op(t); err != nil {
			return err
		}
		if stamp {
			t.Updated = s.stamp(t.Updated)
		}
		out = t.clone()
		return nil
	})
	return out, err
}

// prTriggerInput is what a client gives for a trigger. Repo is never one
// of them: the server reads it from the workspace; authors and reviewers
// are logins, resolved to ids by the server. Reviewers left out (nil) are a
// client's that does not know them, never "none" (an empty list): a change
// keeps the trigger's own then.
type prTriggerInput struct {
	Title        string          `json:"title"`
	Workspace    string          `json:"workspace"`
	Authors      []string        `json:"authors"`
	Reviewers    []string        `json:"reviewers,omitempty"`
	Base         string          `json:"base"`
	Drafts       bool            `json:"drafts"`
	Rereview     *bool           `json:"rereview"`
	QuietMinutes int             `json:"quietMinutes"`
	MaxRounds    int             `json:"maxRounds"`
	Prompt       string          `json:"prompt"`
	Run          json.RawMessage `json:"run"`
	Enabled      *bool           `json:"enabled"`
	// offPrompt: as scheduleInput's.
	offPrompt string
}

// checkedPRTrigger is an input once checked, its authors' logins not
// resolved yet.
type checkedPRTrigger struct {
	title, prompt   string
	base            string
	logins          []string
	reviewers       []string
	drafts          bool
	rereview        bool
	quiet, rounds   int
	run             *jobRun
	enabled, enable bool
}

// checkPRTriggerInput checks in's fields, not its workspace.
func checkPRTriggerInput(in prTriggerInput) (checkedPRTrigger, error) {
	var c checkedPRTrigger
	title, err := validJobTitle(in.Title)
	if err != nil || utf8.RuneCountInString(title) > prTitleMost {
		return c, invalidPRTrigger("the title is empty or too long")
	}
	p := in.Prompt
	if strings.TrimSpace(p) == "" || cleanText(p) != p || shellEscape([]string{p}) {
		return c, errRunPrompt
	}
	longest, err := checkPRPrompt(p)
	if err != nil {
		return c, err
	}
	if promptOverRoom(p, longest, in.offPrompt) {
		// The prompt, every variable filled in at its longest, and the
		// preamble in front of it must fit in one message.
		return c, errPromptTooLong
	}
	if !validBranchName(in.Base) || !validBase(prBaseRef("upstream", in.Base)) {
		return c, invalidPRTrigger("base is the branch a pull request goes into")
	}
	sample := runParams{GHRepo: "github.com/o/r", PR: 1, Head: strings.Repeat("0", 40), Base: in.Base, Login: "a", Round: 1}
	if shellEscape([]string{fillPRPrompt(p, sample)}) {
		// The base is the one value a prompt may start with that can
		// begin with "!": filled in, the line would run as a shell command.
		return c, errRunPrompt
	}
	run, _, err := parseRunInput(in.Run)
	if err != nil {
		return c, err
	}
	switch {
	case run == nil:
		return c, invalidPRTrigger("a trigger needs a run: the agent it starts")
	case run.Check:
		return c, errRunCheckTemplate
	case run.AfterCheck:
		return c, errRunChainTemplate
	case modeBypasses(run.Kind, run.Mode):
		return c, errPRTriggerBypass
	case run.Worktree != nil && run.Worktree.Base != "" && run.Worktree.Base != in.Base:
		return c, invalidPRTrigger("run.base is the trigger's base")
	case run.Worktree != nil && !validBranchName(run.Worktree.Branch+prBranchLongest):
		return c, invalidPRTrigger("the branch is too long once a round's suffix is added")
	}
	// Setup runs only when asked for: it may copy ignored files (.env) into
	// a folder where the agent reads other people's text.
	var given struct {
		Setup string `json:"setup"`
	}
	if json.Unmarshal(in.Run, &given) != nil || given.Setup == "" || run.Worktree == nil {
		run.Setup = runSetupNone
	}
	if run.Worktree != nil {
		run.Worktree.Base = in.Base
	}
	if c.logins, err = prLogins(in.Authors); err != nil {
		return c, err
	}
	if c.reviewers, err = prReviewerLogins(in.Reviewers); err != nil {
		return c, err
	}
	c.quiet, c.rounds = in.QuietMinutes, in.MaxRounds
	if c.quiet == 0 {
		c.quiet = prQuietDefault
	}
	if c.rounds == 0 {
		c.rounds = prRoundsDefault
	}
	if c.quiet < 1 || c.quiet > prQuietMost || c.rounds < 1 || c.rounds > prRoundsMost {
		return c, invalidPRTrigger(fmt.Sprintf("quietMinutes is 1 to %d, maxRounds 1 to %d", prQuietMost, prRoundsMost))
	}
	c.title, c.prompt, c.base, c.drafts, c.run = title, p, in.Base, in.Drafts, run
	c.rereview = in.Rereview == nil || *in.Rereview
	c.enabled, c.enable = in.Enabled == nil || *in.Enabled, in.Enabled != nil
	return c, nil
}

// prLogins checks a trigger's authors as given.
func prLogins(authors []string) ([]string, error) {
	if len(authors) == 0 || len(authors) > maxPRAuthors {
		return nil, invalidPRTrigger(fmt.Sprintf("a trigger names 1 to %d authors", maxPRAuthors))
	}
	return uniqueLogins(authors, "an author is a GitHub login")
}

// prReviewerLogins checks a trigger's reviewers as given: none is fine.
func prReviewerLogins(reviewers []string) ([]string, error) {
	if len(reviewers) > maxPRReviewers {
		return nil, invalidPRTrigger(fmt.Sprintf("a trigger names up to %d reviewers", maxPRReviewers))
	}
	return uniqueLogins(reviewers, "a reviewer is a GitHub login, never a team")
}

// uniqueLogins is list as GitHub logins, an "@" before one dropped, each once
// whatever its case; wrong says what one that is none should be.
func uniqueLogins(list []string, wrong string) ([]string, error) {
	var out []string
	for _, l := range list {
		l = strings.TrimPrefix(strings.TrimSpace(l), "@")
		if !ghLoginRe.MatchString(l) {
			return nil, invalidPRTrigger(wrong)
		}
		if !slices.ContainsFunc(out, func(o string) bool { return strings.EqualFold(o, l) }) {
			out = append(out, l)
		}
	}
	return out, nil
}

// legacyTrigger: t is a trigger of the review kind this Termote no longer
// makes (its run says how a review is posted).
func legacyTrigger(t prTrigger) bool {
	return t.Run.LegacyPostReview != ""
}

// legacyPRTreesDir is the folder the review kind's pull request worktrees
// were made in: a job's worktree there is never removed nor torn down by
// Termote (the user removes it, docs/features/worktrees.md).
func legacyPRTreesDir(home string) string {
	return filepath.Join(home, ".termote", "pr-worktrees")
}

// inLegacyPRTrees: dir is a folder under legacyPRTreesDir.
func inLegacyPRTrees(home, dir string) bool {
	base := legacyPRTreesDir(home)
	return home != "" && dir != "" && dir != base && dirInTree(base, dir)
}
