package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
)

// Proposals of pull request triggers (<jobs dir>/pr-trigger-proposals.json):
// what an agent proposed with termote agents trigger propose, for the user
// to look at, edit and save in the PWA. A file of its own, with its own lock:
// the triggers' store (schedules.json) holds nothing of them, so neither the
// loop that reads pull requests nor the dispatcher ever sees one. Expired
// ones are dropped with the next write and never listed. The lock is never
// held while another store is called, nor taken under another's.

const (
	prProposalsFile   = "pr-trigger-proposals.json"
	prProposalsLock   = "pr-trigger-proposals.lock"
	prProposalsPrefix = "pr-trigger-proposals"
	// prProposalsFormat is the format of a file holding a proposal with
	// reviewers; one without is written as 1, which a Termote from before
	// them still changes.
	prProposalsFormat = 2
	// maxPRProposals wait at once: past them a new one is refused, so an
	// agent proposing over and over never pushes out one the user has not
	// seen.
	maxPRProposals     = 10
	prProposalTTL      = 7 * 24 * time.Hour
	maxPRProposalsRead = 2 << 20
)

var prProposalPartRe = regexp.MustCompile(`^\.pr-trigger-proposals-[0-9a-f]{16}\.part$`)

var errTooManyPRProposals = &codedError{"too_many_pr_proposals",
	fmt.Sprintf("%d proposed triggers wait already: the user saves or dismisses some first, in the PWA", maxPRProposals), http.StatusConflict}

// prTriggerProposal is one proposal. Input is as the agent gave it, checked:
// its authors and reviewers are logins, never read on GitHub here. Repo and RepoLabel come
// from the workspace it named, looked up by the server; Repo never reaches a
// client.
type prTriggerProposal struct {
	ID        string         `json:"id"`
	Input     prTriggerInput `json:"input"`
	Repo      string         `json:"repo"`
	RepoLabel string         `json:"repoLabel"`
	// From: the Termote whose CLI proposed it over the bridge, as
	// scheduleProposal.From; "" when this machine's own CLI did.
	From string `json:"from,omitempty"`
	// Pane: the pane here it was proposed from, as its CLI said (none: a
	// shell outside Termote's panes, or another Termote).
	Pane    *prProposalPane `json:"pane,omitempty"`
	Created time.Time       `json:"created"`
	Expires time.Time       `json:"expires"`
}

// prProposalPane names a pane as it was when it proposed: workspace/tab, and
// its workspace's id then, for a browser that hides that workspace.
type prProposalPane struct {
	Ref       string `json:"ref"`
	Workspace string `json:"workspace"`
}

type prProposalFile struct {
	V         int                 `json:"v"`
	Proposals []prTriggerProposal `json:"proposals"`
	// Reviewed: in the file only, the proposals that name reviewers, apart
	// from the rest: a Termote from before them would show one without its
	// reviewers, for the user to save so. Read, they are among Proposals.
	Reviewed []prTriggerProposal `json:"reviewed,omitempty"`
}

// namesReviewers: p is kept in the file's Reviewed.
func namesReviewers(p prTriggerProposal) bool { return len(p.Input.Reviewers) > 0 }

type prProposalStore struct {
	dir     string
	now     func() time.Time
	writeMu sync.Mutex
}

func newPRProposalStore(dir string) (*prProposalStore, error) {
	if dir == "" {
		return nil, errors.New("no jobs state dir")
	}
	removeStatePartsLocked(dir, prProposalsLock, schedulesLockWait, prProposalPartRe)
	s := &prProposalStore{dir: dir, now: time.Now}
	if _, err := s.read(); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *prProposalStore) path() string { return filepath.Join(s.dir, prProposalsFile) }

// read is the file as it is now; one that cannot be read is an error, never
// an empty list. A file not made yet is none.
func (s *prProposalStore) read() (prProposalFile, error) {
	fi, err := os.Lstat(s.path())
	if errors.Is(err, os.ErrNotExist) {
		return prProposalFile{V: prProposalsFormat}, nil
	}
	if err != nil {
		return prProposalFile{}, fmt.Errorf("read %s: %w", prProposalsFile, err)
	}
	if fi.Size() > maxPRProposalsRead {
		return prProposalFile{}, fmt.Errorf("%s is larger than %d bytes", prProposalsFile, maxPRProposalsRead)
	}
	data, err := readStateFile(s.path())
	if err != nil {
		return prProposalFile{}, fmt.Errorf("read %s: %w", prProposalsFile, err)
	}
	var f prProposalFile
	if err := json.Unmarshal(data, &f); err != nil {
		return prProposalFile{}, fmt.Errorf("%s is corrupt: %w", prProposalsFile, err)
	}
	if f.V < 1 {
		return prProposalFile{}, fmt.Errorf("%s is corrupt: no format version", prProposalsFile)
	}
	if len(f.Reviewed) > 0 {
		f.Proposals, f.Reviewed = append(f.Proposals, f.Reviewed...), nil
		slices.SortStableFunc(f.Proposals, func(a, b prTriggerProposal) int { return a.Created.Compare(b.Created) })
	}
	return f, nil
}

// list is the proposals not expired, oldest first; errSchedulesUnreadable
// (logged) when the file cannot be read.
func (s *prProposalStore) list() ([]prTriggerProposal, error) {
	f, err := s.read()
	if err != nil {
		log.Printf("pr triggers: %v", err)
		return nil, errSchedulesUnreadable
	}
	return s.waiting(f.Proposals), nil
}

func (s *prProposalStore) waiting(list []prTriggerProposal) []prTriggerProposal {
	now := s.now()
	return slices.DeleteFunc(list, func(p prTriggerProposal) bool { return !now.Before(p.Expires) })
}

// get is proposal id, while it waits.
func (s *prProposalStore) get(id string) (prTriggerProposal, error) {
	list, err := s.list()
	if err != nil {
		return prTriggerProposal{}, err
	}
	i := slices.IndexFunc(list, func(p prTriggerProposal) bool { return p.ID == id })
	if i < 0 {
		return prTriggerProposal{}, errProposalNotFound
	}
	return list[i], nil
}

// change runs op on the proposals waiting now, under the file's lock, and
// writes what it leaves. On any failure nothing changes.
func (s *prProposalStore) change(op func(list []prTriggerProposal) ([]prTriggerProposal, error)) error {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	unlock, err := lockStateFile(filepath.Join(s.dir, prProposalsLock), schedulesLockWait)
	if errors.Is(err, errStateLockTimeout) {
		return errJobsBusy
	}
	if err != nil {
		return fmt.Errorf("lock %s: %w", prProposalsFile, err)
	}
	defer unlock()
	f, err := s.read()
	if err != nil {
		return err
	}
	if f.V > prProposalsFormat {
		return errSchedulesNewer
	}
	if f.Proposals, err = op(s.waiting(f.Proposals)); err != nil {
		return err
	}
	f.V = 1
	for _, p := range f.Proposals {
		if namesReviewers(p) {
			f.V, f.Reviewed = prProposalsFormat, append(f.Reviewed, p)
		}
	}
	f.Proposals = slices.DeleteFunc(f.Proposals, namesReviewers)
	data, err := json.Marshal(f)
	if err != nil {
		return err
	}
	if len(data) > maxPRProposalsRead {
		return errJobsFull
	}
	if err := writeStateFile("pr trigger proposals", s.dir, prProposalsPrefix, s.path(), data, false); err != nil {
		return fmt.Errorf("write %s: %w", prProposalsFile, err)
	}
	return nil
}

// add keeps p, unless one with its content and repository waits: that one is
// answered then, again true.
func (s *prProposalStore) add(p prTriggerProposal) (kept prTriggerProposal, again bool, err error) {
	kept = p
	err = s.change(func(list []prTriggerProposal) ([]prTriggerProposal, error) {
		if o, ok := samePRProposal(list, p); ok {
			kept, again = o, true
			return nil, errNoChange
		}
		if len(list) >= maxPRProposals {
			return nil, errTooManyPRProposals
		}
		return append(list, p), nil
	})
	if again {
		err = nil
	}
	return kept, again, err
}

// remove takes proposal id out; errProposalNotFound when it no longer waits.
func (s *prProposalStore) remove(id string) error {
	return s.change(func(list []prTriggerProposal) ([]prTriggerProposal, error) {
		i := slices.IndexFunc(list, func(p prTriggerProposal) bool { return p.ID == id })
		if i < 0 {
			return nil, errProposalNotFound
		}
		return slices.Delete(list, i, i+1), nil
	})
}

// samePRProposal is the one of list that would make the same trigger as p on
// the same repository, by the same authors and for the same reviewers, if any.
func samePRProposal(list []prTriggerProposal, p prTriggerProposal) (prTriggerProposal, bool) {
	pc, err := checkPRTriggerInput(p.Input)
	if err != nil {
		return prTriggerProposal{}, false
	}
	same := func(a, b []string) bool {
		lower := func(list []string) []string {
			out := make([]string, len(list))
			for i, l := range list {
				out[i] = strings.ToLower(l)
			}
			slices.Sort(out)
			return out
		}
		return slices.Equal(lower(a), lower(b))
	}
	for _, o := range list {
		if o.Repo != p.Repo {
			continue
		}
		if oc, err := checkPRTriggerInput(o.Input); err == nil && samePRTrigger(prTriggerOf(oc, o.Repo), prTriggerOf(pc, p.Repo)) &&
			same(oc.logins, pc.logins) && same(oc.reviewers, pc.reviewers) {
			return o, true
		}
	}
	return prTriggerProposal{}, false
}
