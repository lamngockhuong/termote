package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/url"
	"strings"
	"time"
)

// The GitHub reads of the pull request triggers, through ghRunner (its
// budget, its environment, gh's text never sent): the open pull requests of
// a repository and a user's numeric id. The triggers write nothing on
// GitHub.

// prListMax pull requests are read per poll: the newest opened.
const prListMax = 100

// ghRepoPRsJq keeps what a trigger decides on: never a title, a body or the
// head's branch, which are the author's text. The base branch is kept to be
// compared with the trigger's and to fill {base} (checked, prRunValuesOK),
// the author's login to fill {author} (checked the same), and the numeric
// ids of the people asked to review it (never the teams).
const ghRepoPRsJq = `map({number, draft, created_at, head_sha: .head.sha, head_repo: (.head.repo.full_name // ""), ` +
	`base: (.base.ref // ""), user_id: (.user.id // 0), user_login: (.user.login // ""), user_type: (.user.type // ""), ` +
	`reviewer_ids: [(.requested_reviewers // [])[] | .id // 0]})`

// ghUserJq keeps a user's id, login and type.
const ghUserJq = `{id, login, type}`

// ghRepoPR is an open pull request as ghRepoPRsJq keeps it.
type ghRepoPR struct {
	Number   int       `json:"number"`
	Draft    bool      `json:"draft"`
	Created  time.Time `json:"created_at"`
	HeadSHA  string    `json:"head_sha"`
	HeadRepo string    `json:"head_repo"`
	Base     string    `json:"base"`
	UserID   int64     `json:"user_id"`
	Login    string    `json:"user_login"`
	UserType string    `json:"user_type"`
	// ReviewerIDs: who is asked to review it now; GitHub takes one out once
	// their review is in.
	ReviewerIDs []int64 `json:"reviewer_ids"`
}

// ghUser is a GitHub account.
type ghUser struct {
	ID    int64  `json:"id"`
	Login string `json:"login"`
	Type  string `json:"type"`
}

// listRepoPRs reads repo's open pull requests, the newest opened first.
func (g *ghRunner) listRepoPRs(ctx context.Context, repo ghRepo) ([]ghRepoPR, error) {
	out, err := g.run(ctx, "api", "--method=GET", "--hostname="+repo.Host,
		fmt.Sprintf("repos/%s/%s/pulls?state=open&sort=created&direction=desc&per_page=%d", repo.Owner, repo.Name, prListMax),
		"--jq="+ghRepoPRsJq)
	if err != nil {
		return nil, err
	}
	var list []ghRepoPR
	if err := json.Unmarshal(out, &list); err != nil {
		log.Printf("pr triggers: pulls of %s: %v", repo, err)
		return nil, errGhFailed
	}
	return list, nil
}

// branchExists is nil when repo has branch base, errPRBaseUnknown when it
// has none.
func (g *ghRunner) branchExists(ctx context.Context, repo ghRepo, base string) error {
	parts := strings.Split(base, "/")
	for i, p := range parts {
		// Each part escaped: gh fills in a {placeholder}, and a branch may
		// hold a "?" or a "#" no more than its name says.
		parts[i] = url.PathEscape(p)
	}
	_, err := g.run(ctx, "api", "--method=GET", "--hostname="+repo.Host,
		fmt.Sprintf("repos/%s/%s/git/ref/heads/%s", repo.Owner, repo.Name, strings.Join(parts, "/")), "--jq=.ref")
	if errors.Is(err, errGhNotFound) {
		return errPRBaseUnknown
	}
	return err
}

// userByLogin reads the account login names on host.
func (g *ghRunner) userByLogin(ctx context.Context, host, login string) (ghUser, error) {
	if !ghLoginRe.MatchString(login) {
		return ghUser{}, errGhNotFound
	}
	out, err := g.run(ctx, "api", "--method=GET", "--hostname="+host, "users/"+login, "--jq="+ghUserJq)
	if err != nil {
		return ghUser{}, err
	}
	var u ghUser
	if err := json.Unmarshal(out, &u); err != nil || u.ID < 1 || !ghLoginRe.MatchString(u.Login) {
		log.Printf("pr triggers: user %s: %v", login, err)
		return ghUser{}, errGhFailed
	}
	return u, nil
}
