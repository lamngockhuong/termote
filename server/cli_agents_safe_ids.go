package main

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
	"unicode"
)

// The agents CLI prints commands for an agent to run (next:, wait again:,
// read it: ...), and under --machine or in a wait over several machines the
// ids in them come from another computer over the bridge. Two checks keep a
// machine from turning such a line into a command here: what a machine sends
// is kept only when each id has a form a backend or the job ledger makes
// (keepSafeRemotePanes, keepSafeRemoteJobs), and every argument of a printed
// command is one word that POSIX sh and PowerShell both read as itself
// (shellArg).

// remotePaneIDMax bounds a machine's pane id: a Zellij one carries its
// session's name in base64.
const remotePaneIDMax = 512

var (
	// tmux's tab id, the pane id of a tab whose pane id tmux did not print
	// and psmux's (formatTmuxID): an index, or $session:index.
	remoteTmuxTabIDRe = regexp.MustCompile(`^(?:\$[0-9]{1,9}:)?[0-9]{1,9}$`)
	// zellijPaneID: z, the session's name in base64url, :p and a Zellij
	// number.
	remoteZellijPaneIDRe = regexp.MustCompile(`^z[A-Za-z0-9_-]+:p(?:0|[1-9][0-9]{0,8})$`)
)

// validRemotePaneID: id has the form of a pane id some backend makes
// (tmux/psmux, Herdr, Zellij, herdr-core).
func validRemotePaneID(id string) bool {
	if len(id) > remotePaneIDMax {
		return false
	}
	return tmuxPaneIDRe.MatchString(id) || remoteTmuxTabIDRe.MatchString(id) || herdrPaneIDRe.MatchString(id) ||
		remoteZellijPaneIDRe.MatchString(id) || validHcAddress(id)
}

// keepSafeRemotePanes drops from s every pane whose id no backend makes,
// and says how many it dropped.
func keepSafeRemotePanes(s *Snapshot) int {
	n := 0
	for gi := range s.Groups {
		for ti := range s.Groups[gi].Tabs {
			t := &s.Groups[gi].Tabs[ti]
			before := len(t.Panes)
			t.Panes = slices.DeleteFunc(t.Panes, func(p Pane) bool { return !validRemotePaneID(p.ID) })
			n += before - len(t.Panes)
		}
	}
	return n
}

// safeRemoteJob: every id j carries has the form the ledger and the
// backends make.
func safeRemoteJob(j jobView) bool {
	if !validTemplateID(j.ID) || (j.Live.PaneID != "" && !validRemotePaneID(j.Live.PaneID)) {
		return false
	}
	for _, ids := range [][]string{j.After, j.WaitsOn, j.WaitsOnFailed} {
		if slices.ContainsFunc(ids, func(id string) bool { return !validTemplateID(id) }) {
			return false
		}
	}
	return !slices.ContainsFunc(j.AutoWaits, func(aw autoWait) bool { return aw.Job != "" && !validTemplateID(aw.Job) })
}

// keepSafeRemoteJobs is jobs without those carrying an id the ledger or a
// backend does not make, and how many it dropped.
func keepSafeRemoteJobs(jobs []jobView) ([]jobView, int) {
	before := len(jobs)
	jobs = slices.DeleteFunc(jobs, func(j jobView) bool { return !safeRemoteJob(j) })
	return jobs, before - len(jobs)
}

// keepSafeRemote applies the checks above to what a machine answered (v,
// as agentsGet decoded it) and warns once per command that something was
// left out, never with what it was.
func (c *cli) keepSafeRemote(v any) {
	if c.machine.id == "" {
		return
	}
	n := 0
	switch x := v.(type) {
	case *Snapshot:
		n = keepSafeRemotePanes(x)
	case *jobsListing:
		x.Jobs, n = keepSafeRemoteJobs(x.Jobs)
	}
	c.warnUnsafeRemote(n)
}

// warnUnsafeRemote says, once per command, that n things a machine sent
// were left out.
func (c *cli) warnUnsafeRemote(n int) {
	if n == 0 || c.unsafeRemoteWarned {
		return
	}
	c.unsafeRemoteWarned = true
	fmt.Fprintf(c.errOut, "%s machine %s (%s) sent ids not in a form Termote makes; what holds them is left out\n",
		c.paint(ansiYellow, "[WARN]"), plainText(c.machine.label), c.machine.id)
}

// shellWordRe is a word POSIX sh (bash, zsh too) and PowerShell both read
// as itself: no character either expands, splits or redirects on, and no
// leading one that starts a flag, a splat, a comment or a tilde.
var shellWordRe = regexp.MustCompile(`^[A-Za-z0-9%_][A-Za-z0-9%_.:/@+=-]*$`)

// shellArg is s as one argument of a printed command line: as is when it is
// a plain word, else in single quotes, which neither sh nor PowerShell
// expands inside. A single quote inside (PowerShell also takes U+2018 to
// U+201B as one) is doubled: PowerShell reads that as the quote, sh as the
// quoted string ending and starting again, so neither ever leaves the
// quotes. A control, hidden or bidi character becomes ?, which no id holds:
// the line stays one line and never names another pane than the one meant.
func shellArg(s string) string {
	s = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || hiddenRune(r) {
			return '?'
		}
		return r
	}, s)
	if shellWordRe.MatchString(s) {
		return s
	}
	var b strings.Builder
	b.WriteByte('\'')
	for _, r := range s {
		b.WriteRune(r)
		switch r {
		case '\'', '‘', '’', '‚', '‛':
			b.WriteRune(r)
		}
	}
	b.WriteByte('\'')
	return b.String()
}

// shellArgs is each of xs as shellArg, separated by spaces.
func shellArgs(xs []string) string {
	out := make([]string, len(xs))
	for i, x := range xs {
		out[i] = shellArg(x)
	}
	return strings.Join(out, " ")
}
