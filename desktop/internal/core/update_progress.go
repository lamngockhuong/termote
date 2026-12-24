package core

import (
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

// The progress lines of `termote update`'s download. The app asks for them
// with updateProgressEnv; a Termote that does not know it says nothing, and
// the update then shows without a percentage. What the target writes is not
// trusted: a line starting with updateProgressPrefix never shows in the
// run's output, and only its two numbers, checked and bounded, are kept.
// Both constants are server/cli_update_progress.go's, whose test compares
// them.
const (
	updateProgressEnv    = "TERMOTE_UPDATE_PROGRESS"
	updateProgressPrefix = "::termote-progress:: "
	// updateProgressMax bounds the size a target may tell: far over a
	// release's archive, far under what overflows a percentage.
	updateProgressMax = 1 << 30
)

var updateProgressRe = regexp.MustCompile(`^download ([0-9]{1,10}) ([0-9]{1,10})$`)

// parseUpdateProgress reads a progress line past its prefix; 0, 0 for its
// end and for anything that is no download within its bounds.
func parseUpdateProgress(s string) (done, total int64) {
	m := updateProgressRe.FindStringSubmatch(s)
	if m == nil {
		return 0, 0
	}
	// At most 10 digits each: neither can fail.
	done, _ = strconv.ParseInt(m[1], 10, 64)
	total, _ = strconv.ParseInt(m[2], 10, 64)
	if total == 0 || total > updateProgressMax || done > total {
		return 0, 0
	}
	return done, total
}

// partOfProgress reports whether s, a line still being written, is or may
// become a progress line.
func partOfProgress(s string) bool {
	return strings.HasPrefix(s, updateProgressPrefix) || strings.HasPrefix(updateProgressPrefix, s)
}

// updateProgressText is "57%" for a download under way, "" otherwise.
func updateProgressText(done, total int64) string {
	if total <= 0 {
		return ""
	}
	return strconv.FormatInt(min(done*100/total, 100), 10) + "%"
}

// askProgress is env with what asks argv for its progress lines when it is
// `termote update`, whose command ends in that word; any other command the
// Updater runs (brew's upgrade, termote's restart) gets env as it is. Through wsl.exe the variable crosses into the distro only when
// WSLENV names it (/u: towards Linux only), after what the user's own WSLENV
// already names.
func askProgress(argv, env []string) []string {
	if len(argv) == 0 || argv[len(argv)-1] != "update" {
		return env
	}
	env = append(env[:len(env):len(env)], updateProgressEnv+"=1")
	if !strings.EqualFold(filepath.Base(argv[0]), "wsl.exe") {
		return env
	}
	names := updateProgressEnv + "/u"
	if v := os.Getenv("WSLENV"); v != "" {
		names = v + ":" + names
	}
	return append(env, "WSLENV="+names)
}
