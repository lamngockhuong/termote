package main

import (
	"cmp"
	"errors"
	"log"
	"slices"
)

// Why Termote's last start (or resume) of a job's agent failed: the code the
// ledger keeps (jobDispatch.Error), and for the CLI the sentence with the
// cause and what to do about it. The PWA has its own, by the same codes
// (jobs.run.error.<code>; a test compares the two). What the system, git or
// the backend said stays in the server's log.

// The codes of a start that got no pane to run its agent in. An older
// Termote kept them all as "tab".
const (
	tabOpenFailed   = "tab_open_failed"
	paneOtherFolder = "pane_other_folder"
	paneNotShown    = "pane_not_shown"
)

// leaseAbandoned: a lease that ended on its own, cut short by a restart, with
// no word of what failed.
const leaseAbandoned = "abandoned"

// resumeUnsupported: the agent of a job that went back to todo was gone and
// could not be resumed here.
const resumeUnsupported = "resume_unsupported"

// startFailure is an error of a start's step with the code it is kept under.
type startFailure struct {
	code string
	err  error
}

func (e *startFailure) Error() string { return e.err.Error() }
func (e *startFailure) Unwrap() error { return e.err }

func failedAs(code string, err error) error { return &startFailure{code, err} }

// startCode is err's code when its step gave it one, else fallback.
func startCode(err error, fallback string) string {
	var f *startFailure
	if errors.As(err, &f) {
		return f.code
	}
	return fallback
}

var startFailureTexts = map[string]string{
	errRunNoFolder.code: "the panes of its workspace are in different folders, so Termote cannot tell where it starts; put them all in the folder its run was approved for, or give the run a worktree",
	tabOpenFailed:       "the terminal backend did not open a tab; check that it runs and the workspace is still open",
	paneOtherFolder:     "the new terminal opened in another folder than the job's; check that the folder is still there and that no shell startup file changes folder",
	paneNotShown:        "the new terminal did not show in time; the machine may be busy, retry it once it has room",
	"tab":               "Termote could not open a tab in the workspace's folder; check that the workspace is open and its panes are in the repository's folder",
	"snapshot":          "Termote could not read the panes; check that the terminal backend runs",
	"no_workspace":      "no workspace the job can start in is open; open its repository in one (its main checkout, for the job of a schedule or a trigger without a branch)",
	errRunMismatch:      "the job is no longer in the workspace asked for; start it again in the workspace it is in now",
	"worktree":          "Termote could not make or open its worktree; check that its branch name is free and its base exists, and that the backend can make worktrees",
	worktreeLeft:        "the worktree it made could not be removed after a failed start; look at it, then retry",
	tabLeft:             "the tab it opened may still be open, and Termote cannot tell it from another; look at the tabs, then retry",
	"mode":              "this server cannot start that agent in that mode; choose another mode for the run",
	"start":             "Termote could not type the agent's command into the new terminal; check that a shell is ready there, then retry",
	"start_exited":      "the agent exited right after it started; run it once in a terminal there to see why (not installed, not signed in, a wrong setting)",
	"start_timeout":     "the agent did not show in time; run it once in a terminal there to see what it waits for",
	"ended":             "the job was ended while its agent was starting; set it to do again to start it",
	unapprovedCode:      "its approval ended while it was starting, or its workspace went to another folder than the one approved; bring the workspace back, or the user approves it again (or saves its schedule or trigger again)",
	leaseAbandoned:      "the start was cut short, as when Termote restarts; retry it",
	dialogClosed:        "the agent's trust or folder dialog was closed; retry it once you can answer the dialog",
	chainBaseMissing:    "the commit it goes on from is no longer in the repository; bring that commit back, or change what the job waits on",
	chainBranchExists:   "a branch with its name exists already; remove or rename that branch, or give the job another one",
	chainBaseOther:      "its worktree did not start at the commit of the job before; look at the branch it made, then retry",

	errBaseFetchFailed.code: "the base branch could not be fetched from GitHub; check the network, that gh is signed in on the server, and that the branch exists there",
	errBaseFetchConfig.code: "the repository's own git config sets http options or rewrites the URL, or that config and the user's own together have too many http and remote settings to check, so Termote fetches nothing there; remove those settings",
	errGhMissing.code:       "gh, the GitHub CLI, is not installed on the server; install it there",
	errGhAuth.code:          "gh is not signed in on the server; run gh auth login there",
	errNoRepo.code:          "the job's folder is not a GitHub repository gh is signed in to; check its remote and gh auth status on the server",

	"session_not_found": "the session of its agent is no longer in its folder, so it could not be resumed; start the work again as a new job",
	"dir":               "the folder its agent worked in is gone or not allowed, so it could not be resumed; bring the folder back",
	"resume":            "Termote could not open its agent's session again; resume it by hand from the session history",
	"bind":              "the agent started, but Termote did not find its session; look at its tab before you retry",
	resumeUnsupported:   "its agent is gone and cannot be resumed on this server; start the job again",

	"agent_gone":            "its agent left before the prompt was sent; start the job again",
	"prompt_not_approved":   "the run changed after its approval, so the prompt was not sent; look at the job and approve it again",
	errRunPromptHidden.code: "the prompt has characters its reader would not see; write it without them and have it approved again",
	errPromptTooLong.code:   "the prompt is too long with Termote's note in front of it; shorten it",
	promptUnsure:            "the prompt is in the agent's input box but was not submitted; submit it in the terminal",
	"input_has_draft":       "the agent's input box held other text, so the prompt was not sent; send or clear that text in the terminal",
	"input_not_ready":       "the agent could not take the prompt; see what its terminal shows",
	"input_busy":            "another message to the agent was still being sent; send it the prompt in the terminal",
	"partial_paste":         "only a part of the prompt reached the agent's input box; clear it in the terminal",
	"paste_not_confirmed":   "the prompt did not show in the agent's input box; see what its terminal shows",
	"agent_blocked":         "the agent waits for an answer to a dialog; answer it in the terminal",
	"agent_unavailable":     "the agent did not answer when the prompt was sent; see what its terminal shows",
}

// startFailureText is code's sentence with the code after it; a code this
// version does not know (another version's) alone.
func startFailureText(code string) string { return codeText(startFailureTexts, code) }

func codeText(texts map[string]string, code string) string {
	if text, ok := texts[code]; ok {
		return text + " (" + code + ")"
	}
	return plainText(code)
}

// text is why the start failed as the CLI words it, with what failed first
// when something was left.
func (d *jobDispatch) text() string {
	text := startFailureText(d.Error)
	if c := d.leftCause(); c != "" {
		text += "; cause: " + startFailureText(c)
	}
	return text
}

// keepLeaseCode records on job id's lease the code its start failed with,
// while what it made cannot be undone yet; its time stays, so it is settled
// as soon as it would have been.
func (s *jobStore) keepLeaseCode(id, code string) {
	err := s.changeFile(func(f *jobFile) error {
		i := slices.IndexFunc(f.Jobs, func(j job) bool { return j.ID == id })
		if i < 0 || !f.Jobs[i].leasing() || code == leaseAbandoned {
			return errNoChange
		}
		f.Jobs[i].Dispatch.Lease.Code = code
		return nil
	})
	if err != nil && !errors.Is(err, errNoChange) {
		log.Printf("dispatch %s: record why it failed: %v", id, err)
	}
}

// startFailed is the code of the last start of j's agent, when it failed and
// j still waits to start (what failed first, when something was left);
// "" otherwise. A job back to do because its agent
// could not be resumed has had its start.
func (j job) startFailed() string {
	d := j.Dispatch
	if d == nil || d.Lease != nil || j.State != "todo" || j.Agent != nil || d.Error == resumeUnsupported {
		return ""
	}
	return cmp.Or(d.leftCause(), d.Error)
}

// leftCause is what failed before the tab or the worktree Error says was
// left; "" with any other Error (set later, Cause of an older failure).
func (d *jobDispatch) leftCause() string {
	if d.Error != tabLeft && d.Error != worktreeLeft {
		return ""
	}
	return d.Cause
}
