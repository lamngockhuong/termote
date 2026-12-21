package main

import (
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

// The variables of a pull request trigger's prompt: {pr}, {head}, {head7},
// {repo}, {base}, {author}, {round} and {url}, filled in by deriveJob from a
// round's runParams; {{ and }} write a brace. Every value comes from the
// pull request's numbers, commit, base branch and author's login, each
// checked before the round is recorded (prRunValuesOK, in decidePRRounds),
// never from its title, description, head branch or comments. A prompt with
// any other variable, or a lone brace, is refused when saved
// (pr_trigger_placeholder), and so is one too long once every variable is
// filled in at its longest (prPromptMaxLen).

var errPRTriggerPlaceholder = &codedError{"pr_trigger_placeholder", "the prompt names a variable a trigger does not have (write {{ and }} for a brace)", http.StatusBadRequest}

// prVarNames are the variables, in the order the PWA lists them.
var prVarNames = []string{"pr", "head", "head7", "repo", "base", "author", "round", "url"}

// The longest each value can be once checked (prRunValuesOK).
const (
	prNumberMaxLen = 10 // a pull request's number, below 1e10
	prOwnerMaxLen  = 39
	prNameMaxLen   = 100
	prHostMaxLen   = 253
	prLoginMaxLen  = 39 + len("[bot]")
	prNumberMost   = 9_999_999_999
)

var prRepoPartRe = regexp.MustCompile(`^[A-Za-z0-9._-]+$`)

// prVarMaxLen is the longest value of variable name.
func prVarMaxLen(name string) int {
	repo := prOwnerMaxLen + 1 + prNameMaxLen
	switch name {
	case "pr":
		return prNumberMaxLen
	case "head":
		return 40
	case "head7":
		return 7
	case "repo":
		return repo
	case "base":
		return maxBranchName
	case "author":
		return prLoginMaxLen
	case "round":
		return len(strconv.Itoa(prRoundsMost))
	case "url":
		return len("https://") + prHostMaxLen + 1 + repo + len("/pull/") + prNumberMaxLen
	}
	return 0
}

// prPromptParts splits prompt into its text and variables, calling text for
// each run of text (braces unescaped) and name for each variable; false
// when it holds an unknown variable or a lone brace.
func prPromptParts(prompt string, text func(string), name func(string)) bool {
	var b strings.Builder
	for i := 0; i < len(prompt); i++ {
		c := prompt[i]
		switch {
		case c == '{' && i+1 < len(prompt) && prompt[i+1] == '{', c == '}' && i+1 < len(prompt) && prompt[i+1] == '}':
			b.WriteByte(c)
			i++
		case c == '{':
			end := strings.IndexByte(prompt[i+1:], '}')
			if end < 0 {
				return false
			}
			n := prompt[i+1 : i+1+end]
			if prVarMaxLen(n) == 0 {
				return false
			}
			text(b.String())
			b.Reset()
			name(n)
			i += end + 1
		case c == '}':
			return false
		default:
			b.WriteByte(c)
		}
	}
	text(b.String())
	return true
}

// checkPRPrompt is nil when prompt's variables are all known and its braces
// paired, and the longest it fills in to (prPromptMaxLen).
func checkPRPrompt(prompt string) (int, error) {
	n := 0
	ok := prPromptParts(prompt, func(s string) { n += len(s) }, func(name string) { n += prVarMaxLen(name) })
	if !ok {
		return 0, errPRTriggerPlaceholder
	}
	return n, nil
}

// fillPRPrompt is prompt with p's values in place of its variables; a
// prompt never saved so (an unknown variable) comes back as it is.
func fillPRPrompt(prompt string, p runParams) string {
	var b strings.Builder
	if !prPromptParts(prompt, func(s string) { b.WriteString(s) }, func(name string) { b.WriteString(prVarValue(name, p)) }) {
		return prompt
	}
	return b.String()
}

// prVarValue is variable name's value for run p.
func prVarValue(name string, p runParams) string {
	gr, _ := parseRepoString(p.GHRepo)
	switch name {
	case "pr":
		return strconv.Itoa(p.PR)
	case "head":
		return p.Head
	case "head7":
		return p.Head[:min(7, len(p.Head))]
	case "repo":
		return gr.Owner + "/" + gr.Name
	case "base":
		return p.Base
	case "author":
		return p.Login
	case "round":
		return strconv.Itoa(p.Round)
	case "url":
		return "https://" + gr.Host + "/" + gr.Owner + "/" + gr.Name + "/pull/" + strconv.Itoa(p.PR)
	}
	return ""
}

// prRunValuesOK: every value of run p a prompt may hold is one a variable
// takes, within its longest.
func prRunValuesOK(p runParams) bool {
	gr, ok := parseRepoString(p.GHRepo)
	return ok && p.PR >= 1 && p.PR <= prNumberMost && ghHeadRe.MatchString(p.Head) && validBranchName(p.Base) &&
		ghLoginRe.MatchString(p.Login) && p.Round >= 1 && p.Round <= prRoundsMost &&
		len(gr.Host) <= prHostMaxLen && len(gr.Owner) <= prOwnerMaxLen && len(gr.Name) <= prNameMaxLen &&
		prRepoPartRe.MatchString(gr.Owner) && prRepoPartRe.MatchString(gr.Name) && !strings.ContainsAny(gr.Host, "/\\ ")
}

// prJobTitle is the title of a round's job: the trigger's, the pull
// request's number, and the round after the first.
func prJobTitle(title string, p runParams) string {
	t := title + " · PR #" + strconv.Itoa(p.PR)
	if p.Round > 1 {
		t += " (round " + strconv.Itoa(p.Round) + ")"
	}
	return t
}

// prTitleMost runes of a trigger's title leave room for the longest
// prJobTitle adds, within maxJobTitle.
var prTitleMost = maxJobTitle - utf8.RuneCountInString(prJobTitle("", runParams{PR: prNumberMost, Round: prRoundsMost}))

// prJobShortLen characters of the round's job id end its branch.
const prJobShortLen = 6

// prBranchSuffix ends the branch of a round's worktree: the pull request's
// number, the round and the job's id, so a pull request opened again, a
// head pushed back, or two triggers of the same branch never make the same
// name.
func prBranchSuffix(p runParams) string {
	return "-pr" + strconv.Itoa(p.PR) + "-r" + strconv.Itoa(p.Round) + "-" + p.Job[:min(prJobShortLen, len(p.Job))]
}

// prBranchLongest is the longest suffix prBranchSuffix makes, checked on the
// template's branch when saved.
var prBranchLongest = prBranchSuffix(runParams{PR: prNumberMost, Round: prRoundsMost, Job: strings.Repeat("f", jobIDLen)})
