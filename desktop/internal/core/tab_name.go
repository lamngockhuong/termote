package core

import (
	"regexp"
	"strings"
	"unicode"
)

// The name of a tab nobody named, as the page shows it: the title Claude
// Code or Codex gave the conversation in one of its panes. This is
// autoTabName of pwa/src/utils/tab-auto-name.ts in Go (pwa/public/notify-sw.js
// has a copy too); the tests hold all three to
// pwa/src/utils/tab-auto-name-cases.json: change every one. The title may name
// the project, so it is asked for only through shownTabName.

// titledAgents are the agents whose title names the conversation, with the
// names they go by.
var titledAgents = map[string]string{"claude": "claude code", "codex": "codex"}

// autoNameMax is AUTO_NAME_MAX of tab-auto-name.ts, in graphemes.
const autoNameMax = 32

var (
	pathTitleRe  = regexp.MustCompile(`^(/|~(/|$)|\.\.?/|[A-Za-z]:[\\/])`)
	asciiWordRe  = regexp.MustCompile(`^[\x21-\x7e]*$`)
	shellTitleRe = regexp.MustCompile(`^[^ ]+@[^ ]+:`)
	// JavaScript's "." matches no line end.
	dirEndRe  = regexp.MustCompile(`[\\/]+$`)
	dirHeadRe = regexp.MustCompile(`^[^\n\r\x{2028}\x{2029}]*[\\/]`)
)

// shownTabName is what a notification and the waiting agents menu call t:
// its conversation's title while nobody named it, else (or when nothing of
// the title is left once cleaned) the backend's name. titles false: a
// workspace hidden on this device, or the page has not told which ones are.
func shownTabName(t snapshotTab, titles bool) string {
	if titles {
		if name := cleanName(autoTabName(t)); name != "" {
			return name
		}
	}
	return cleanName(t.Name)
}

// autoTabName is the title t goes by, the active pane's first; "" when
// somebody named the tab or no pane has one.
func autoTabName(t snapshotTab) string {
	if !t.AutoNamed {
		return ""
	}
	for _, active := range []bool{true, false} {
		for _, p := range t.Panes {
			if p.Active != active {
				continue
			}
			if name := paneAutoName(p); name != "" {
				return shortenAutoName(name)
			}
		}
	}
	return ""
}

// paneAutoName is the title of the conversation in p, "" when it has none
// that names one: a path, a lone ASCII word, a user@host: title, the agent's
// own name or command line, or the pane's folder.
func paneAutoName(p snapshotPane) string {
	if p.Agent == nil {
		return ""
	}
	agent := p.Agent.Name
	label, ok := titledAgents[agent]
	if !ok {
		return ""
	}
	title := strings.TrimLeftFunc(p.Title, func(r rune) bool {
		return r == '·' || r == '*' || jsSpace(r) || unicode.In(r, unicode.So, unicode.Sm)
	})
	title = strings.TrimFunc(title, jsSpace)
	if agent == "codex" {
		// Codex may add the folder after " | ".
		title, _, _ = strings.Cut(title, " | ")
	}
	title = strings.Join(strings.FieldsFunc(title, jsSpace), " ")
	if pathTitleRe.MatchString(title) || asciiWordRe.MatchString(title) || shellTitleRe.MatchString(title) {
		return ""
	}
	w := titleWords(title)
	if w == label || strings.HasPrefix(w, agent+" ") {
		return ""
	}
	folder := titleWords(dirHeadRe.ReplaceAllString(dirEndRe.ReplaceAllString(p.Process.Cwd, ""), ""))
	if folder != "" && w == folder {
		return ""
	}
	return title
}

// jsLower makes strings.ToLower compare as JavaScript's toLowerCase: a dotted
// capital I keeps its dot, and a sigma is the same at the end of a word.
var jsLower = strings.NewReplacer("İ", "i\u0307", "ς", "σ")

// titleWords is s in lower case, one space between its words.
func titleWords(s string) string {
	return strings.Join(strings.FieldsFunc(strings.ToLower(jsLower.Replace(s)), jsSpace), " ")
}

// jsSpace is \s of a JavaScript regular expression, which trim removes too.
func jsSpace(r rune) bool {
	return r >= '\t' && r <= '\r' || r == 0xfeff || r == 0x2028 || r == 0x2029 || unicode.Is(unicode.Zs, r)
}

// shortenAutoName is name cut to autoNameMax graphemes with an ellipsis, at a
// space when one is past the middle.
func shortenAutoName(name string) string {
	g := graphemes(name)
	if len(g) <= autoNameMax {
		return name
	}
	cut := g[:autoNameMax-1]
	for i := len(cut) - 1; 2*i > len(cut); i-- {
		if cut[i] == " " {
			cut = cut[:i]
			break
		}
	}
	return strings.TrimRightFunc(strings.Join(cut, ""), jsSpace) + "…"
}
