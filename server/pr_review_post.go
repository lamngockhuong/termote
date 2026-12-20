package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"net/http"
	"os"
	"slices"
	"strconv"
)

// A draft review (a trigger's postReview: draft) is posted by the server,
// never by the agent: the agent writes TERMOTE_REVIEW.md in its worktree
// and asks a review of it; when the user approves that review in a
// browser signed in to this server (canGrant, never over the machine
// bridge), the server reads the file again through os.Root, checks its
// SHA-256 is the one the ask was added with (the content the user read and
// approved), and posts it as a review that only comments on the commit the
// job reviewed (postPRComment, GitHub's reviews API with commit_id and
// event COMMENT): never an approval, a request for changes or a merge, and
// never twice when the same text is already there on that commit. The
// outcome is audited (pr_review_posted) and recorded on the job; the file
// itself never reaches the ledger or a log.

// reviewPosted: the answer's reviewPost when the draft was posted;
// postDraftReview returns any other value as the code of why not.
const reviewPosted = "posted"

// reviewNotPosted refuses the approval of a draft the server could not
// post, the question left open; reason is the code of why.
type reviewNotPosted struct {
	codedError
	reason string
}

func newReviewNotPosted(reason string) *reviewNotPosted {
	return &reviewNotPosted{codedError{"review_not_posted", "the review was not posted on the pull request, and the answer not recorded: approve it again", http.StatusBadGateway}, reason}
}

// draftReviewFor is the job of review ask q when its approval posts a
// draft (a pull request trigger's review, postReview draft), and the index
// of the review file among q's files.
func (a *agentAPI) draftReviewFor(q ask) (job, int, bool) {
	if q.Kind != askReview || q.Machine != "" || len(q.Hashes) != len(q.Files) {
		return job{}, 0, false
	}
	i := slices.Index(q.Files, prReviewFile)
	if i < 0 {
		return job{}, 0, false
	}
	j, ok := a.jobs.job(q.Job)
	if !ok || j.Run == nil || j.Run.PR == nil || j.Run.PostReview != "draft" || j.Run.ApprovedFrom == nil ||
		j.Run.ApprovedFrom.Source != prTriggerSource || j.Worktree == nil || j.Worktree.Dir == "" {
		return job{}, 0, false
	}
	return j, i, true
}

// postDraftReview posts the review file of q, just approved, when q is a
// draft review of a pull request trigger's job; "" when it is not one.
func (a *agentAPI) postDraftReview(ctx context.Context, r *http.Request, q ask) string {
	j, i, ok := a.draftReviewFor(q)
	if !ok {
		return ""
	}
	pr := j.Run.PR
	code := reviewPosted
	if auth, _ := authFrom(r.Context()); !canGrant(r) || auth.Kind == authMachine {
		code = errRunUserOnly.code
	} else if body, err := a.readApprovedFile(j.Worktree.Dir, q.Files[i], q.Hashes[i]); err != nil {
		code = codeOr(err, errReviewFile.code)
	} else if gr, ok := parseRepoString(pr.Repo); !ok || !a.ci.available() {
		code = errCIUnavailable.code
	} else if err := a.ci.gh.postPRComment(ctx, gr, pr.Number, pr.Head, body); err != nil {
		code = codeOr(err, errGhFailed.code)
	}
	by, via := auditWho(r)
	auditf("pr_review_posted", "job", j.ID, "ask", q.ID, "pr", strconv.Itoa(pr.Number), "repo", pr.Repo, "result", code, "by", by, "via", via)
	text := "review posted as a comment on #" + strconv.Itoa(pr.Number)
	if code != reviewPosted {
		text = "review not posted on #" + strconv.Itoa(pr.Number) + " (" + code + ")"
	}
	a.jobs.update(j.ID, "", func(j *job) error {
		a.jobs.addEvent(j, "pr", text)
		return nil
	})
	return code
}

// readApprovedFile reads review file p of the worktree at dir through
// os.Root, with the checks of a review's file, only when its SHA-256 is
// sum.
func (a *agentAPI) readApprovedFile(dir, p, sum string) ([]byte, error) {
	rel, err := a.reviewFileOK(dir, p)
	if err != nil {
		return nil, err
	}
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	f, err := root.OpenFile(rel, os.O_RDONLY|openNonblock, 0)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	if fi, err := f.Stat(); err != nil || !fi.Mode().IsRegular() {
		return nil, errReviewFile
	}
	body, err := io.ReadAll(io.LimitReader(f, maxReviewPostBytes+1))
	if err != nil {
		return nil, err
	}
	if len(body) > maxReviewPostBytes {
		return nil, errReviewPostTooLong
	}
	if h := sha256.Sum256(body); hex.EncodeToString(h[:]) != sum {
		return nil, errReviewFile
	}
	return body, nil
}
