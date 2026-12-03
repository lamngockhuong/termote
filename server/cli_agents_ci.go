package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// termote agents job ci: a job's pull requests and their checks, as the
// server's gh read them (job_ci.go), and sending the failed checks to the
// job's agent, or the number of their new reviews. The skill has the
// orchestrator ask the user before --send and --send-review.

// prNumberFlag adds each --pr/--no-pr value to list.
func prNumberFlag(list *[]int) func(string) error {
	return func(s string) error {
		n, err := strconv.Atoi(strings.TrimPrefix(s, "#"))
		if err != nil || n < 1 || n > maxPRNumber {
			return fmt.Errorf("%q is not a pull request number", s)
		}
		*list = append(*list, n)
		return nil
	}
}

// ciShort is a summary for the jobs table: "fail (2)".
func ciShort(s *jobCISummary) string {
	if s == nil {
		return ""
	}
	return fmt.Sprintf("%s (%d)", s.Worst, s.Count)
}

// ciLine is "#12 fail, #15 pass" for job show.
func ciLine(c *jobCI) string {
	if c == nil {
		return ""
	}
	var parts []string
	for _, p := range c.PRs {
		parts = append(parts, "#"+strconv.Itoa(p.Number)+" "+ciState(p))
	}
	if len(parts) == 0 && c.Error != "" {
		return plainText(c.Error)
	}
	return strings.Join(parts, ", ")
}

// ciState is what a pull request shows: merged, closed, draft, or its
// checks.
func ciState(p jobPR) string {
	switch {
	case p.State != prOpen:
		return p.State
	case p.Draft:
		return "draft"
	case p.Checks == "":
		return ciNone
	}
	return p.Checks
}

func (c *cli) agentsJobCI(args []string) error {
	refresh, send, sendReview, asJSON := false, false, false, false
	fs := c.newFlagSet("agents job ci")
	fs.BoolVar(&refresh, "refresh", false, "")
	fs.BoolVar(&send, "send", false, "")
	fs.BoolVar(&sendReview, "send-review", false, "")
	fs.BoolVar(&asJSON, "json", false, "")
	pos, err := parseArgs(fs, args)
	if err != nil {
		return flagErr(err)
	}
	if len(pos) != 1 {
		return usageError("job ci takes one job id\n%s", jobCIUsage)
	}
	if send && sendReview {
		return usageError("job ci takes --send or --send-review, not both\n%s", jobCIUsage)
	}
	port, err := c.agentsPort()
	if err != nil {
		return err
	}
	list, err := c.jobsGet(port, true)
	if err != nil {
		return err
	}
	j, ok := findJob(list, pos[0])
	if !ok {
		return fmt.Errorf("no job %s; see: termote agents jobs --all", plainText(pos[0]))
	}
	path := "/api/mux/jobs/" + url.PathEscape(j.ID) + "/ci"
	if refresh {
		if j, err = c.jobCICall(port, path, "refresh"); err != nil {
			return err
		}
	}
	if send || sendReview {
		action, what := "send", "the failed checks"
		if sendReview {
			action, what = "send_review", "the new reviews"
		}
		r, err := c.agentsCall(port, http.MethodPost, path, map[string]string{"action": action}, agentsWriteTimeout)
		if err != nil {
			return err
		}
		if r.status != http.StatusOK {
			err := agentsRefusal(r)
			switch r.failure().Code {
			case "ci_nothing_failed", "review_nothing_new":
				fmt.Fprintln(c.out, err)
				return &exitError{code: agentsExitNothingFailed}
			case "job_no_agent":
				fmt.Fprintln(c.out, err)
				return &exitError{code: agentsExitNoAgent}
			}
			return err
		}
		var out struct {
			Queued bool `json:"queued"`
		}
		json.Unmarshal(r.body, &out)
		if j, err = jobReply(r); err != nil {
			return err
		}
		verb := "Sent " + what + " to"
		if out.Queued {
			verb = "Queued " + what + " for"
		}
		c.infof("%s %s (%s)", verb, plainText(j.Live.Ref), plainText(j.Live.PaneID))
	}
	if asJSON {
		ci, reviews := ciWithoutLogins(j.CI, reviewBots(j.job))
		return writeJSON(c.out, map[string]any{"id": j.ID, "ci": ci, "ciSummary": j.CISummary, "ciChecked": j.CIChecked, "reviews": reviews})
	}
	c.printCI(j)
	return nil
}

// reviewBots is the bots of the job's review grant in force.
func reviewBots(j job) []string {
	if g := reviewGrant(&j, time.Now()); g != nil {
		return g.Bots
	}
	return nil
}

// prReviews is how many reviews a pull request has at its head, and how
// many of them count (their author has a say in the repository, or is a
// bot of the review grant).
type prReviews struct {
	PR      int `json:"pr"`
	Count   int `json:"count"`
	Counted int `json:"counted"`
}

func reviewsOf(p jobPR, bots []string) prReviews {
	r := prReviews{PR: p.Number, Count: len(p.Reviews)}
	for _, v := range p.Reviews {
		if reviewCounts(v, bots) {
			r.Counted++
		}
	}
	return r
}

// ciWithoutLogins is c without its reviews, which name their authors, and
// how many reviews each pull request has: the orchestrator is told no
// login, as the agent is not.
func ciWithoutLogins(c *jobCI, bots []string) (*jobCI, []prReviews) {
	if c == nil {
		return nil, nil
	}
	c = c.clone()
	var out []prReviews
	for i := range c.PRs {
		if len(c.PRs[i].Reviews) > 0 {
			out = append(out, reviewsOf(c.PRs[i], bots))
		}
		c.PRs[i].Reviews = nil
	}
	return c, out
}

// withoutLogins is v as the CLI prints it: its pull requests' reviews,
// which name their authors, left out.
func (v jobView) withoutLogins() jobView {
	v.CI, _ = ciWithoutLogins(v.CI, nil)
	// An issue's title may be a stranger's words: never printed by the CLI.
	if v.Issue != nil {
		i := *v.Issue
		i.Title = ""
		v.Issue = &i
	}
	return v
}

// jobCICall runs action on the job's ci route and returns the job.
func (c *cli) jobCICall(port int, path, action string) (jobView, error) {
	r, err := c.agentsCall(port, http.MethodPost, path, map[string]string{"action": action}, agentsWriteTimeout)
	if err != nil {
		return jobView{}, err
	}
	if r.status != http.StatusOK {
		return jobView{}, agentsRefusal(r)
	}
	return jobReply(r)
}

func (c *cli) printCI(j jobView) {
	fmt.Fprintf(c.out, "Job %s: %s\n", plainText(j.ID), plainText(j.Title))
	ci := j.CI
	bots := reviewBots(j.job)
	if ci == nil || (len(ci.PRs) == 0 && ci.Error == "") {
		fmt.Fprintln(c.out, "No pull request found yet for the job's branch.")
	}
	if ci != nil {
		if ci.Repo != "" {
			fmt.Fprintf(c.out, "Repository: %s", plainText(ci.Repo))
			if ci.Branch != "" {
				fmt.Fprintf(c.out, ", branch %s", plainText(ci.Branch))
			}
			fmt.Fprintln(c.out)
		}
		for _, p := range ci.PRs {
			line := fmt.Sprintf("  #%d  %s", p.Number, ciState(p))
			if len(p.Failing) > 0 {
				var names []string
				for _, n := range p.Failing {
					names = append(names, strconv.Quote(plainText(n)))
				}
				line += ": " + strings.Join(names, ", ")
			}
			if p.Pinned {
				line += "  (attached)"
			}
			if r := reviewsOf(p, bots); r.Count > 0 {
				line += "  " + reviewText(r)
			}
			if p.Foreign {
				line += "  (from another repository: never sent on its own)"
			}
			if p.URL != "" {
				line += "  " + plainText(p.URL)
			}
			fmt.Fprintln(c.out, line)
		}
		if key := reviewKey(ci.PRs, nil, true); reviewKeyGains(key, ci.ReviewSent) {
			prs, _ := reviewKeyPRs(newReviews(key, ci.ReviewSent))
			fmt.Fprintf(c.out, "Reviews not sent to the agent yet on %s\n", prs)
		}
		if ci.Error != "" {
			fmt.Fprintf(c.out, "Last read failed: %s%s\n", plainText(ci.Error), ciErrorHint(ci.Error))
		}
		if ciSummary(ci) != nil && ciSummary(ci).AllMerged {
			fmt.Fprintln(c.out, "Every pull request is merged or closed: the user may set the job done.")
		}
	}
	if j.CIChecked != "" {
		if t, err := time.Parse(time.RFC3339, j.CIChecked); err == nil {
			fmt.Fprintf(c.out, "Checked %s ago\n", time.Since(t).Round(time.Second))
		}
	}
}

// reviewText is "2 reviews (1 not counted)".
func reviewText(r prReviews) string {
	s := fmt.Sprintf("%d review", r.Count)
	if r.Count != 1 {
		s += "s"
	}
	if n := r.Count - r.Counted; n > 0 {
		s += fmt.Sprintf(" (%d not counted)", n)
	}
	return s
}

func ciErrorHint(code string) string {
	switch code {
	case "ci_gh_auth":
		return " (the user runs gh auth login on the server's machine)"
	case "ci_gh_missing":
		return " (the user installs the GitHub CLI there)"
	case "ci_no_repo":
		return " (the branch is not on a GitHub repository gh is signed in to)"
	}
	return ""
}
