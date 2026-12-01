package main

import (
	"errors"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// A Zellij pane's shell, for the Chat view (the agent runs under it, as
// under a tmux pane's shell). Zellij reports no pid, so: the server is the
// process listening on the session's socket (never found by its argv or a
// pane's ZELLIJ_SESSION_NAME: both keep the old name after a rename), and
// the shell is the one child of that server whose environment has exactly
// ZELLIJ_PANE_ID=<N>. Anything ambiguous is not found.
//
// Zellij 0.45 names a session's socket after the session (a rename renames
// the file). Zellij 0.46 names it after a random 12-hex session id and
// keeps the name only in its session index (SQLite) and in the session's
// metadata file, which the server rewrites (about once a second) with its
// current name: a session not found at its name is looked up there.

// zellijServerTTL caches a session's server pid.
const zellijServerTTL = 3 * time.Second

var zellijServers = newTTLCache[int](zellijServerTTL)

var errZellijServerNotFound = errors.New("zellij server not found")

// zellijServerPID returns the pid of the process listening on session's
// socket, cached for zellijServerTTL unless fresh.
func zellijServerPID(session string, fresh bool) (int, bool) {
	if fresh {
		pid, err := zellijFindServer(session)
		return pid, err == nil
	}
	pid, err := zellijServers.do(session, func() (int, error) { return zellijFindServer(session) })
	return pid, err == nil
}

// zellijFindServer finds session's server: at the socket named after it
// (Zellij 0.45, or 0.46 without a session index), else by the name in the
// metadata of each session id's socket (Zellij 0.46). A name that could be
// a session id is only looked up by its metadata, so another session's
// socket is never taken for it.
func zellijFindServer(session string) (int, error) {
	return zellijFindServerIn(filepath.Join(zellijSocketDir(), zellijContractDir), zellijSessionInfoDir(), session, zellijSocketOwner, procEnviron)
}

// zellijFindServerIn is zellijFindServer over the sockets in sockDir and the
// metadata in infoDir.
func zellijFindServerIn(sockDir, infoDir, session string, owner func(string) (int, error), environ func(int) ([]string, bool)) (int, error) {
	if !zellijIsSessionID(session) {
		if pid, err := owner(filepath.Join(sockDir, session)); err == nil {
			return pid, nil
		}
	}
	return zellijServerByName(sockDir, infoDir, session, owner, environ)
}

// zellijSessionIDLen is the length of a Zellij 0.46 session id.
const zellijSessionIDLen = 12

// zellijIsSessionID reports whether name has the shape of a session id:
// 12 lowercase hex digits.
func zellijIsSessionID(name string) bool {
	if len(name) != zellijSessionIDLen {
		return false
	}
	for _, c := range []byte(name) {
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return false
		}
	}
	return true
}

// zellijServerByName returns the one server whose session is named session
// among the sockets in sockDir: a socket's session name is the one in
// infoDir/<socket name>/session-metadata.kdl, or the ZELLIJ_SESSION_NAME the
// server started with while it is too new to have written that file
// (zellijMetadataYoung). The environment keeps the name of a session renamed
// since, so a socket whose metadata cannot be read (a wrong cache dir, a
// name Zellij wrote in another form), or that has had time to write it, is
// never named by it. owner finds the server holding a socket (this user's
// only); none or more than one is not found.
func zellijServerByName(sockDir, infoDir, session string, owner func(string) (int, error), environ func(int) ([]string, bool)) (int, error) {
	entries, err := os.ReadDir(sockDir)
	if err != nil {
		return 0, errZellijServerNotFound
	}
	found := 0
	for _, e := range entries {
		if e.Type()&fs.ModeSocket == 0 {
			continue
		}
		name, state := zellijMetadataName(filepath.Join(infoDir, e.Name(), zellijMetadataFile))
		switch state {
		case zellijMetaKnown:
			if name != session {
				continue
			}
		case zellijMetaAbsent:
			if fi, err := e.Info(); err != nil || !zellijSocketYoung(fi.ModTime(), time.Now()) {
				continue
			}
		default:
			continue
		}
		pid, err := owner(filepath.Join(sockDir, e.Name()))
		if err != nil {
			continue
		}
		if state == zellijMetaAbsent {
			env, ok := environ(pid)
			if !ok || zellijEnvValue(env, "ZELLIJ_SESSION_NAME") != session {
				continue
			}
		}
		if found != 0 && found != pid {
			return 0, errZellijServerNotFound
		}
		found = pid
	}
	if found == 0 {
		return 0, errZellijServerNotFound
	}
	return found, nil
}

// zellijMetaState is what a session's metadata file says of its name.
type zellijMetaState int

const (
	// zellijMetaKnown: the file names the session.
	zellijMetaKnown zellijMetaState = iota
	// zellijMetaAbsent: there is no file (yet).
	zellijMetaAbsent
	// zellijMetaUnreadable: a file that is not a regular file of this user,
	// cannot be read, or names no session in a form parsed here.
	zellijMetaUnreadable
)

// zellijMetadataYoung is how long after its socket was made a server is
// named by its starting environment while it has no metadata file: Zellij
// writes the file about once a second, so a server past this has had time
// to write it, and one without it is not named at all.
const zellijMetadataYoung = 5 * time.Second

// zellijSocketYoung reports whether a socket last changed at mod is at most
// zellijMetadataYoung old at now (a clock step back of up to a second
// tolerated).
func zellijSocketYoung(mod, now time.Time) bool {
	age := now.Sub(mod)
	return age > -time.Second && age <= zellijMetadataYoung
}

// zellijMetadataFile is the file a Zellij server keeps its session's
// metadata in, under the session info dir.
const zellijMetadataFile = "session-metadata.kdl"

// zellijMetadataMax is how much of a metadata file is read: its name node
// comes first.
const zellijMetadataMax = 4096

// zellijSessionInfoDir is where Zellij keeps each session's metadata,
// resolved as Zellij does: its cache dir (macOS
// ~/Library/Caches/org.Zellij-Contributors.Zellij, else
// $XDG_CACHE_HOME/zellij or ~/.cache/zellij), then the contract dir.
func zellijSessionInfoDir() string {
	home, _ := os.UserHomeDir()
	var cache string
	switch {
	case runtime.GOOS == "darwin":
		cache = filepath.Join(home, "Library", "Caches", "org.Zellij-Contributors.Zellij")
	case filepath.IsAbs(os.Getenv("XDG_CACHE_HOME")):
		cache = filepath.Join(os.Getenv("XDG_CACHE_HOME"), "zellij")
	default:
		cache = filepath.Join(home, ".cache", "zellij")
	}
	return filepath.Join(cache, zellijContractDir, "session_info")
}

// parseZellijMetadataName reads the top-level `name "<session>"` node of a
// session's metadata.
func parseZellijMetadataName(b []byte) (string, bool) {
	for _, line := range strings.Split(string(b), "\n") {
		if rest, ok := strings.CutPrefix(line, `name "`); ok {
			return parseKDLString(rest)
		}
	}
	return "", false
}

// parseKDLString decodes a KDL string whose opening quote is already read,
// up to its closing quote, which only blanks may follow. An escape KDL does
// not have fails.
func parseKDLString(s string) (string, bool) {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c == '"':
			if strings.TrimRight(s[i+1:], " \t\r") != "" {
				return "", false
			}
			return b.String(), true
		case c != '\\':
			b.WriteByte(c)
			continue
		}
		i++
		if i == len(s) {
			return "", false
		}
		switch s[i] {
		case '"', '\\', '/':
			b.WriteByte(s[i])
		case 'n':
			b.WriteByte('\n')
		case 'r':
			b.WriteByte('\r')
		case 't':
			b.WriteByte('\t')
		case 'b':
			b.WriteByte('\b')
		case 'f':
			b.WriteByte('\f')
		case 'u':
			hex, rest, ok := strings.Cut(s[i+1:], "}")
			if !ok || !strings.HasPrefix(hex, "{") || len(hex) < 2 || len(hex) > 7 {
				return "", false
			}
			r, err := strconv.ParseUint(hex[1:], 16, 32)
			if err != nil || !utf8.ValidRune(rune(r)) {
				return "", false
			}
			b.WriteRune(rune(r))
			i = len(s) - len(rest) - 1
		default:
			return "", false
		}
	}
	return "", false
}

// zellijPaneShell returns the pid of terminal_n's shell in session.
func zellijPaneShell(session string, n int, fresh bool) (int, bool) {
	children, err := procChildrenFunc()
	if err != nil {
		return 0, false
	}
	return zellijPaneShellIn(session, n, fresh, children)
}

// zellijPaneShellIn is zellijPaneShell with a process table shared by the
// panes of one snapshot.
func zellijPaneShellIn(session string, n int, fresh bool, children func(int) []int) (int, bool) {
	server, ok := zellijServerPID(session, fresh)
	if !ok {
		return 0, false
	}
	want := strconv.Itoa(n)
	found := 0
	for _, c := range children(server) {
		env, ok := procEnviron(c)
		if !ok || zellijEnvValue(env, "ZELLIJ_PANE_ID") != want {
			continue
		}
		if found != 0 {
			return 0, false
		}
		found = c
	}
	return found, found != 0
}

// zellijEnvValue returns key's value when env sets it exactly once.
func zellijEnvValue(env []string, key string) string {
	val, seen := "", 0
	for _, kv := range env {
		if k, v, ok := strings.Cut(kv, "="); ok && k == key {
			val, seen = v, seen+1
		}
	}
	if seen != 1 {
		return ""
	}
	return val
}

// parseLsofUnixOwners reads `lsof -U -Fpn` output: the pids holding a
// socket named exactly path.
func parseLsofUnixOwners(out, path string) []int {
	var pids []int
	pid := 0
	for _, line := range strings.Split(out, "\n") {
		switch {
		case strings.HasPrefix(line, "p"):
			pid, _ = strconv.Atoi(line[1:])
		case strings.HasPrefix(line, "n") && line[1:] == path && pid > 0:
			if len(pids) == 0 || pids[len(pids)-1] != pid {
				pids = append(pids, pid)
			}
		}
	}
	return pids
}

// warnZellijTermoteEnv logs each Zellij server of this user whose
// environment holds a TERMOTE_* variable: every pane it opens inherits it,
// and Zellij, unlike tmux, cannot unset it. Restarting that session is the
// fix.
func warnZellijTermoteEnv() {
	for _, pid := range procAllPIDs() {
		if procExeBase(pid) != "zellij" {
			continue
		}
		if args := procArgs(pid); len(args) < 2 || args[1] != "--server" {
			continue
		}
		env, ok := procEnviron(pid)
		if !ok {
			continue
		}
		for _, kv := range env {
			if isTermoteEnv(kv) {
				log.Printf("warning: the Zellij server (pid %d) has TERMOTE_* variables in its environment, which its panes inherit; restart that session", pid)
				break
			}
		}
	}
}
