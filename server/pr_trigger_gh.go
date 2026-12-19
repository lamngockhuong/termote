package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"strconv"
	"time"
	"unicode/utf8"
)

// The GitHub reads and the one write of the pull request triggers, all
// through ghRunner (its budget, its environment, gh's text never sent):
// the open pull requests of a repository, a user's numeric id, and the
// review a draft became once the user approved it, posted as a comment.

// prListMax pull requests are read per poll: the newest opened.
const prListMax = 100

// ghRepoPRsJq keeps what a trigger decides on: never a title, a body or a
// branch name, which are the author's text.
const ghRepoPRsJq = `map({number, draft, created_at, head_sha: .head.sha, head_repo: (.head.repo.full_name // ""), ` +
	`user_id: (.user.id // 0), user_type: (.user.type // "")})`

// ghUserJq keeps a user's id, login and type.
const ghUserJq = `{id, login, type}`

// ghRepoPR is an open pull request as ghRepoPRsJq keeps it.
type ghRepoPR struct {
	Number   int       `json:"number"`
	Draft    bool      `json:"draft"`
	Created  time.Time `json:"created_at"`
	HeadSHA  string    `json:"head_sha"`
	HeadRepo string    `json:"head_repo"`
	UserID   int64     `json:"user_id"`
	UserType string    `json:"user_type"`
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

// maxReviewPostBytes bounds a review posted (GitHub takes 65536
// characters).
const maxReviewPostBytes = 60000

var errReviewPostTooLong = &codedError{"pr_review_too_long", fmt.Sprintf("the review is longer than %d bytes or not text", maxReviewPostBytes), http.StatusRequestEntityTooLarge}

// postPRComment posts body as a review of pull request n of repo that
// only comments: never an approval nor a request for changes.
func (g *ghRunner) postPRComment(ctx context.Context, repo ghRepo, n int, body []byte) error {
	if len(body) == 0 || len(body) > maxReviewPostBytes || !utf8.Valid(body) {
		return errReviewPostTooLong
	}
	f, err := os.CreateTemp(g.dir, ".review-*.md")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, werr := f.Write(body)
	if cerr := f.Close(); werr == nil {
		werr = cerr
	}
	if werr != nil {
		return werr
	}
	_, err = g.run(ctx, "pr", "review", strconv.Itoa(n), "--repo="+repo.String(), "--comment", "--body-file="+f.Name())
	return err
}
