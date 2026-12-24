package main

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"
)

// What the trigger's form asks GitHub for, before the user saves: the
// account each author's and reviewer's login names now (GET
// pr-trigger-authors), and the open pull requests that meet the form's
// conditions (GET pr-trigger-matches), decided as the loop decides
// (prMatches). Both only read: no job, no round, nothing kept but for a short
// while in memory.
// Only a browser that may save a trigger asks (userOnly), and prLooks bounds
// what the asking costs of gh's budget.

const (
	prAuthorsRoute = "/api/mux/pr-trigger-authors"
	prMatchesRoute = "/api/mux/pr-trigger-matches"
	// prLooksPerHour gh calls the form's reads make at most, and
	// prProposalLooksPerHour the bases of agents' proposals, counted apart:
	// an agent never uses up the user's.
	prLooksPerHour         = 200
	prProposalLooksPerHour = 30
	// How long an account, and a repository's open pull requests, read for
	// the form are shown again without asking GitHub.
	prLookUserTTL = time.Minute
	prLookListTTL = 30 * time.Second
)

var errPRAuthorChanged = &codedError{"pr_author_changed",
	"a login names another GitHub account than the one shown: look at the accounts again", http.StatusConflict}

// prLooks keeps what the form read, and how many calls it made. nil spends
// nothing (a server without the triggers).
type prLooks struct {
	now       func() time.Time
	mu        sync.Mutex
	calls     []time.Time
	proposals []time.Time
	users     map[string]prLookUser
	lists     map[string]prLookList
}

type prLookUser struct {
	user ghUser
	at   time.Time
}

type prLookList struct {
	prs []ghRepoPR
	at  time.Time
}

func newPRLooks() *prLooks {
	return &prLooks{now: time.Now, users: map[string]prLookUser{}, lists: map[string]prLookList{}}
}

// spendIn counts one more call in calls, unless most were made in the last
// hour.
func (l *prLooks) spendIn(calls *[]time.Time, most int) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	*calls = slices.DeleteFunc(*calls, func(t time.Time) bool { return now.Sub(t) >= time.Hour })
	if len(*calls) >= most {
		return false
	}
	*calls = append(*calls, now)
	return true
}

func (l *prLooks) spend() bool { return l != nil && l.spendIn(&l.calls, prLooksPerHour) }
func (l *prLooks) spendProposal() bool {
	return l != nil && l.spendIn(&l.proposals, prProposalLooksPerHour)
}

func lookUserKey(host, login string) string {
	return strings.ToLower(host) + "\x00" + strings.ToLower(login)
}

// user is login's account on host: the one read lately, else read now.
func (l *prLooks) user(ctx context.Context, gh *ghRunner, host, login string) (ghUser, error) {
	key := lookUserKey(host, login)
	l.mu.Lock()
	u, ok := l.users[key]
	l.mu.Unlock()
	if ok && l.now().Sub(u.at) < prLookUserTTL {
		return u.user, nil
	}
	if !l.spend() {
		return ghUser{}, errCIBusy
	}
	got, err := gh.userByLogin(ctx, host, login)
	if err != nil {
		return ghUser{}, err
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	for k, o := range l.users {
		if now.Sub(o.at) >= prLookUserTTL {
			delete(l.users, k)
		}
	}
	l.users[key] = prLookUser{user: got, at: now}
	return got, nil
}

// forgetUsers has the next look read every account again: one was found to
// be another than the one shown.
func (l *prLooks) forgetUsers() {
	if l == nil {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	clear(l.users)
}

// openPRs is repo's open pull requests: read lately, else read now.
func (l *prLooks) openPRs(ctx context.Context, gh *ghRunner, repo ghRepo) ([]ghRepoPR, error) {
	key := repo.String()
	l.mu.Lock()
	c, ok := l.lists[key]
	l.mu.Unlock()
	if ok && l.now().Sub(c.at) < prLookListTTL {
		return c.prs, nil
	}
	if !l.spend() {
		return nil, errCIBusy
	}
	prs, err := gh.listRepoPRs(ctx, repo)
	if errors.Is(err, errGhNotFound) {
		// A repository gh cannot see
		err = errGhFailed
	}
	if err != nil {
		return nil, err
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	for k, o := range l.lists {
		if now.Sub(o.at) >= prLookListTTL {
			delete(l.lists, k)
		}
	}
	l.lists[key] = prLookList{prs: prs, at: now}
	return prs, nil
}

func (a *agentAPI) registerPRMatchRoutes(mux *http.ServeMux) {
	mux.HandleFunc(prAuthorsRoute, a.handlePRAuthors)
	mux.HandleFunc(prMatchesRoute, a.handlePRMatches)
}

// prAccount is the account a login named when the user was shown it: an id
// is one host's.
type prAccount struct {
	Login string `json:"login"`
	ID    int64  `json:"id"`
	Host  string `json:"host"`
}

// accountsAsShown is nil when every one of authors (or reviewers) is the
// account shown was for its login: what the user saw is what is saved.
func accountsAsShown(authors []prAuthor, shown []prAccount) error {
	for _, au := range authors {
		if !slices.ContainsFunc(shown, func(s prAccount) bool {
			return s.ID == au.ID && strings.EqualFold(s.Login, au.Login) && strings.EqualFold(s.Host, au.Host)
		}) {
			return errPRAuthorChanged
		}
	}
	return nil
}

// prAuthorView is what the form shows for a login: the account it names on
// the repository's host; ID 0 when there is none.
type prAuthorView struct {
	Login string `json:"login"`
	ID    int64  `json:"id"`
	Bot   bool   `json:"bot,omitempty"`
	Host  string `json:"host"`
}

// prLookAt is what both routes ask about: the checkout, its GitHub
// repository, the authors' logins and the reviewers', and those a trigger
// being changed holds, which keep their ids when it is saved.
type prLookAt struct {
	gr                ghRepo
	logins, asked     []string
	known, knownAsked []prAuthor
}

// lookAt reads r's workspace, or its trigger's repository when it names
// none, and its logins; ok false once it answered a refusal.
func (a *agentAPI) lookAt(ctx context.Context, w http.ResponseWriter, r *http.Request) (prLookAt, bool) {
	if !requireMethod(w, r, http.MethodGet) {
		return prLookAt{}, false
	}
	if msg := crossSiteRejection(a.allowed, r); msg != "" {
		jsonError(w, msg, http.StatusForbidden)
		return prLookAt{}, false
	}
	if !requireWriteRole(w, r) || !userOnly(w, r) || !a.prTriggersReady(w) {
		return prLookAt{}, false
	}
	at, err := a.readLookAt(ctx, r)
	if err != nil {
		writeJobError(w, err)
		return prLookAt{}, false
	}
	return at, true
}

func (a *agentAPI) readLookAt(ctx context.Context, r *http.Request) (prLookAt, error) {
	var at prLookAt
	if a.prLooks == nil || !a.ci.available() {
		return at, errGhMissing
	}
	q := r.URL.Query()
	logins, err := prLogins(q["login"])
	if err != nil {
		return at, err
	}
	asked, err := prReviewerLogins(q["reviewer"])
	if err != nil {
		return at, err
	}
	repo := a.workspaceMainRepo(q.Get("workspace"))
	if t, ok := a.schedules.trigger(q.Get("trigger")); ok {
		if q.Get("workspace") == "" {
			repo = t.Repo
		}
		at.known, at.knownAsked = t.Authors, t.Reviewers
	}
	if repo == "" {
		return at, errScheduleNoRepo
	}
	at.logins, at.asked = logins, asked
	at.gr, err = a.ci.issueRepo(ctx, repo)
	return at, err
}

// lookAccounts reads at's authors and reviewers.
func (a *agentAPI) lookAccounts(ctx context.Context, at prLookAt) (authors, reviewers []prAuthor, err error) {
	if authors, err = a.accountsOf(ctx, at.gr.Host, at.logins, at.known); err != nil {
		return nil, nil, err
	}
	reviewers, err = a.accountsOf(ctx, at.gr.Host, at.asked, at.knownAsked)
	return authors, reviewers, err
}

// accountsOf reads logins on host, in their order, keeping the ones known;
// one GitHub has no account for is left with id 0.
func (a *agentAPI) accountsOf(ctx context.Context, host string, logins []string, known []prAuthor) ([]prAuthor, error) {
	out := make([]prAuthor, 0, len(logins))
	for _, l := range logins {
		if k, ok := knownAuthor(known, host, l); ok {
			out = append(out, k)
			continue
		}
		u, err := a.prLooks.user(ctx, a.ci.gh, host, l)
		switch {
		case errors.Is(err, errGhNotFound):
			out = append(out, prAuthor{Login: l, Host: host})
		case err != nil:
			return nil, err
		default:
			out = append(out, authorOf(u, host))
		}
	}
	return out, nil
}

func accountViews(list []prAuthor) []prAuthorView {
	out := make([]prAuthorView, len(list))
	for i, au := range list {
		out[i] = prAuthorView{Login: au.Login, ID: au.ID, Bot: au.Bot, Host: au.Host}
	}
	return out
}

// handlePRAuthors: GET ?workspace=<id>|trigger=<id>&login=<login>...&reviewer=<login>...
// is the account each login names now. The reviewers are always answered: a
// Termote from before them leaves them out, which tells the form it would
// not hold a trigger to them.
func (a *agentAPI) handlePRAuthors(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), prAuthorResolveMost)
	defer cancel()
	at, ok := a.lookAt(ctx, w, r)
	if !ok {
		return
	}
	authors, reviewers, err := a.lookAccounts(ctx, at)
	if err != nil {
		writeJobError(w, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	jsonOK(w, map[string]any{"authors": accountViews(authors), "reviewers": accountViews(reviewers)})
}

// prMatchView is an open pull request the conditions take: never its title,
// which is its author's text.
type prMatchView struct {
	Number  int       `json:"number"`
	URL     string    `json:"url"`
	Author  string    `json:"author"`
	Draft   bool      `json:"draft,omitempty"`
	Created time.Time `json:"created"`
}

// handlePRMatches: GET ?workspace=|trigger=&login=...&reviewer=...&base=&drafts=1
// is the open pull requests that meet those conditions now, and the reviewers
// they were held to, as handlePRAuthors answers them.
func (a *agentAPI) handlePRMatches(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), prAuthorResolveMost)
	defer cancel()
	at, ok := a.lookAt(ctx, w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	t := prTrigger{GHRepo: at.gr.String(), Base: q.Get("base"), Drafts: q.Get("drafts") == "1"}
	if !validBranchName(t.Base) {
		writeJobError(w, invalidPRTrigger("base is the branch a pull request goes into"))
		return
	}
	var err error
	if t.Authors, t.Reviewers, err = a.lookAccounts(ctx, at); err != nil {
		writeJobError(w, err)
		return
	}
	if slices.ContainsFunc(t.accounts(true), func(au prAuthor) bool { return au.ID == 0 }) {
		writeJobError(w, errPRAuthorUnknown)
		return
	}
	prs, err := a.prLooks.openPRs(ctx, a.ci.gh, at.gr)
	if err != nil {
		writeJobError(w, err)
		return
	}
	out := []prMatchView{}
	for _, pr := range prs {
		if p, ok := t.matches(at.gr.Host, pr); ok {
			out = append(out, prMatchView{Number: pr.Number, URL: prVarValue("url", p), Author: pr.Login, Draft: pr.Draft, Created: pr.Created})
		}
	}
	w.Header().Set("Cache-Control", "no-store")
	// more: only the newest prListMax were read, as the loop reads them
	jsonOK(w, map[string]any{"prs": out, "more": len(prs) >= prListMax, "reviewers": accountViews(t.Reviewers)})
}

// takesPR: pr's author, an id on host, is one t takes, and pr is no draft
// unless t takes drafts.
func (t prTrigger) takesPR(host string, pr ghRepoPR) bool {
	return t.takes(host, pr.UserID) && (t.Drafts || !pr.Draft)
}

// matches: pr meets t's conditions, as decidePRRounds checks them for a
// first round, but for when it was opened; its parameters then.
func (t prTrigger) matches(host string, pr ghRepoPR) (runParams, bool) {
	p := prRunParams(t, pr.Number, prTriggerPR{Event: prEventOpened, Round: 1, Head: pr.HeadSHA, Base: pr.Base, Author: pr.UserID, Login: pr.Login})
	return p, t.takesPR(host, pr) && t.asksReview(host, pr.ReviewerIDs) && pr.Base == t.Base && prRunValuesOK(p)
}
