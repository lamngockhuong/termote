package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"strconv"
	"strings"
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

// ghReviewsQuery reads a page of a pull request's reviews, going back from
// before (null: the newest), with, for each, whether the signed-in account
// wrote it, its commit and its body.
const ghReviewsQuery = `query($owner:String!,$name:String!,$n:Int!,$before:String){repository(owner:$owner,name:$name){` +
	`pullRequest(number:$n){reviews(last:5,before:$before){pageInfo{hasPreviousPage startCursor}` +
	`nodes{viewerDidAuthor body commit{oid}}}}}}`

// ghReviewsJq keeps of a page the bodies of the signed-in account's
// reviews on commit head (a checked hex name), so the page's output stays
// under ghOutputMax: 5 bodies of at most maxReviewPostBytes each.
func ghReviewsJq(head string) string {
	return `.data.repository.pullRequest.reviews | {more: .pageInfo.hasPreviousPage, cursor: .pageInfo.startCursor, ` +
		`bodies: [.nodes[] | select(.viewerDidAuthor and .commit.oid == "` + head + `") | .body]}`
}

// prReviewPagesMost bounds the pages read back for a duplicate (200
// reviews): past them the review is posted.
const prReviewPagesMost = 40

// postPRComment posts body as a review of pull request n of repo on commit
// head that only comments: never an approval nor a request for changes.
// The review names the commit, so it stays on the one reviewed whatever
// was pushed since. One the signed-in account already posted there with
// the same text (a post whose answer was lost, then approved again) is
// not posted twice.
func (g *ghRunner) postPRComment(ctx context.Context, repo ghRepo, n int, head string, body []byte) error {
	if len(body) == 0 || len(body) > maxReviewPostBytes || !utf8.Valid(body) {
		return errReviewPostTooLong
	}
	if !ghHeadRe.MatchString(head) {
		return errGhFailed
	}
	// One post at a time with its check: two approvals of the same text
	// never both find nothing.
	g.posting.Lock()
	defer g.posting.Unlock()
	if posted, err := g.reviewPosted(ctx, repo, n, head, body); err != nil || posted {
		return err
	}
	in, err := json.Marshal(map[string]string{"commit_id": head, "event": "COMMENT", "body": string(body)})
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(g.dir, ".review-*.json")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, werr := f.Write(in)
	if cerr := f.Close(); werr == nil {
		werr = cerr
	}
	if werr != nil {
		return werr
	}
	_, err = g.run(ctx, "api", "--method=POST", "--hostname="+repo.Host,
		fmt.Sprintf("repos/%s/%s/pulls/%d/reviews", repo.Owner, repo.Name, n), "--input="+f.Name(), "--jq=.id")
	return err
}

// reviewPosted: one of the signed-in account's reviews of pull request n
// on commit head holds body (line endings and the spaces around it aside).
// Read page by page from the newest, never from another call's answer (a
// post may have just landed).
func (g *ghRunner) reviewPosted(ctx context.Context, repo ghRepo, n int, head string, body []byte) (bool, error) {
	want := postedReviewText(string(body))
	before := "-F"
	cursor := "before=null"
	for range prReviewPagesMost {
		out, err := g.runFresh(ctx, "api", "graphql", "--hostname="+repo.Host, "-f", "owner="+repo.Owner, "-f", "name="+repo.Name,
			"-F", "n="+strconv.Itoa(n), before, cursor, "-f", "query="+ghReviewsQuery, "--jq="+ghReviewsJq(head))
		if err != nil {
			return false, err
		}
		var page struct {
			More   bool     `json:"more"`
			Cursor string   `json:"cursor"`
			Bodies []string `json:"bodies"`
		}
		if err := json.Unmarshal(out, &page); err != nil {
			log.Printf("pr review: reviews of #%d of %s: %v", n, repo, err)
			return false, errGhFailed
		}
		for _, b := range page.Bodies {
			if postedReviewText(b) == want {
				return true, nil
			}
		}
		if !page.More || page.Cursor == "" {
			return false, nil
		}
		before, cursor = "-f", "before="+page.Cursor
	}
	return false, nil
}

func postedReviewText(s string) string {
	return strings.TrimSpace(strings.ReplaceAll(s, "\r\n", "\n"))
}
