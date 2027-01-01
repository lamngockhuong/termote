package main

import "regexp"

var (
	tmuxKeyRe   = regexp.MustCompile(`^(?:[%@][0-9]+|(?:\$[0-9]+:)?@?[0-9]+)$`)
	zellijKeyRe = regexp.MustCompile(`^z[A-Za-z0-9_-]+(?::[pt][0-9]+|/terminal_[0-9]+)$`)
	hcTabKeyRe  = regexp.MustCompile(`^tb[0-9A-Za-z-]+$`)
)

// keyBackend is the backend whose panes and tabs have ids and keys written
// like key, "" when none has. No two write them alike.
func keyBackend(key string) string {
	switch {
	case tmuxKeyRe.MatchString(key):
		return "tmux"
	case herdrPaneIDRe.MatchString(key), herdrTabIDRe.MatchString(key):
		return "herdr"
	case zellijKeyRe.MatchString(key):
		return "zellij"
	case validHcAddress(key), hcTabKeyRe.MatchString(key):
		return "hc"
	}
	return ""
}

// keptElsewhere: key names a pane or a tab of another backend than m, which
// Termote ran before (termote backend switch) and which runs on. What is there
// cannot be seen from here: it is not gone, so nothing starts again, fails or
// is removed for it.
func keptElsewhere(m Mux, key string) bool {
	b := keyBackend(key)
	return b != "" && b != m.Name() && backendCommand(m.Name()) != ""
}
