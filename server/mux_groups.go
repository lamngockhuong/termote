package main

import (
	"context"
	"errors"
	"io/fs"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"unicode"
)

// Errors of the group routes. Each carries a code the PWA words its message
// from; the same codes as the files routes where they mean the same.
var (
	errInvalidGroupName  = &codedError{"invalid_name", "invalid name", http.StatusBadRequest}
	errInvalidGroupID    = &codedError{"invalid_group_id", "invalid group id", http.StatusBadRequest}
	errUnknownGroup      = &codedError{"unknown_group", "unknown group", http.StatusNotFound}
	errGroupExists       = &codedError{"exists", "a group with this name already exists", http.StatusConflict}
	errDefaultSession    = &codedError{"default_session", "the default session cannot be renamed", http.StatusConflict}
	errHasWorktrees      = &codedError{"has_worktrees", "this workspace has linked worktrees; close it in Herdr", http.StatusConflict}
	errGroupsUnsupported = &codedError{"unsupported", "groups cannot be changed on this backend", http.StatusNotImplemented}
	errInvalidCwd        = &codedError{"invalid_cwd", "the directory must be an absolute path or ~/... on this host", http.StatusBadRequest}
	errCwdNotFound       = &codedError{"not_found", "no such directory", http.StatusBadRequest}
	errCwdNotDirectory   = &codedError{"not_directory", "not a directory", http.StatusConflict}
	errCwdNotAllowed     = &codedError{"not_allowed", "this directory is not allowed", http.StatusForbidden}
	errCwdBusy           = &codedError{"busy", "the directory did not answer in time; try again", http.StatusServiceUnavailable}
	errGroupsBusy        = &codedError{"busy", "another group change is still running; try again", http.StatusServiceUnavailable}
)

// groupAPI serves /api/mux/groups*. Creating, renaming and closing run one
// at a time, so a client that repeats a request does not open shells in
// parallel.
type groupAPI struct {
	m    Mux
	deny []string
	// recent keeps each group created with a directory; nil keeps none.
	recent *recentGroupStore
	// closing is told the group about to be closed, and what it returns
	// runs once it was (nil: nobody is told).
	closing func(groupID string) func()
	mu      sync.Mutex
}

// registerGroupRoutes mounts the group routes. deny is the files routes'
// deny list (system dirs, Termote's own dirs, both as given and resolved): a
// new group never starts in one of them. recent, when not nil, is told of
// each group created with a directory. Patterns carry no method so a wrong
// one gets a JSON 405.
func registerGroupRoutes(mux *http.ServeMux, m Mux, deny []string, recent *recentGroupStore, closing func(string) func()) {
	g := &groupAPI{m: m, deny: deny, recent: recent, closing: closing}
	mux.HandleFunc("/api/mux/groups", g.handleCreate)
	mux.HandleFunc("/api/mux/groups/{id}", g.handleGroup)
}

func (g *groupAPI) handleCreate(w http.ResponseWriter, r *http.Request) {
	if !requireWriteRole(w, r) || !requireMethod(w, r, http.MethodPost) {
		return
	}
	var body struct {
		Name string `json:"name"`
		Cwd  string `json:"cwd"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), muxTimeout)
	defer cancel()
	// hc names a new space after its folder (herdr-app does), so it takes
	// no name; every other backend needs one. The PWA asks for none on hc,
	// but the type decides here.
	_, unnamed := g.m.(*hcMux)
	if unnamed {
		body.Name = ""
	} else if !validateTmuxTarget(body.Name) {
		groupError(w, g.m, "new group", errInvalidGroupName)
		return
	}
	body.Cwd = trimCwdInput(body.Cwd)
	cwd, err := resolveGroupCwd(ctx, body.Cwd, g.deny)
	if err != nil {
		groupError(w, g.m, "new group", err)
		return
	}
	if !g.lock(ctx) {
		groupError(w, g.m, "new group", errGroupsBusy)
		return
	}
	// Released before the recent groups are written (their file lock, held
	// by another process, must not hold up another group change), and on a
	// panic in the backend too.
	id, err := func() (string, error) {
		defer g.mu.Unlock()
		return g.m.NewGroup(ctx, body.Name, cwd)
	}()
	if err != nil {
		groupError(w, g.m, "new group", err)
		return
	}
	// The directory as typed is what the list shows; an empty one (home)
	// is not suggested. A failed write never fails the group.
	if g.recent != nil && strings.TrimSpace(body.Cwd) != "" {
		// An hc space is listed under its folder's name, the one herdr-app
		// gives it.
		name := body.Name
		if unnamed {
			name = filepath.Base(cwd)
		}
		if err := g.recent.record(name, filepath.Clean(body.Cwd), cwd); err != nil {
			log.Printf("recent groups: %v", err)
		}
	}
	jsonOK(w, map[string]any{"ok": true, "id": id})
}

func (g *groupAPI) handleGroup(w http.ResponseWriter, r *http.Request) {
	if !requireWriteRole(w, r) {
		return
	}
	id := r.PathValue("id")
	ctx, cancel := context.WithTimeout(r.Context(), muxTimeout)
	defer cancel()
	switch r.Method {
	case http.MethodPatch:
		var body struct {
			Name string `json:"name"`
		}
		if !decodeJSON(w, r, &body) {
			return
		}
		if !validateTmuxTarget(body.Name) {
			groupError(w, g.m, "rename group", errInvalidGroupName)
			return
		}
		if !g.lock(ctx) {
			groupError(w, g.m, "rename group", errGroupsBusy)
			return
		}
		defer g.mu.Unlock()
		if err := g.m.RenameGroup(ctx, id, body.Name); err != nil {
			groupError(w, g.m, "rename group", err)
			return
		}
	case http.MethodDelete:
		if !g.lock(ctx) {
			groupError(w, g.m, "close group", errGroupsBusy)
			return
		}
		defer g.mu.Unlock()
		closed := func() {}
		if g.closing != nil {
			closed = g.closing(id)
		}
		if err := g.m.CloseGroup(ctx, id); err != nil {
			groupError(w, g.m, "close group", err)
			return
		}
		closed()
	default:
		w.Header().Set("Allow", "PATCH, DELETE")
		jsonError(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	jsonOK(w, map[string]any{"ok": true})
}

// lock takes the group mutex; false (not held) when ctx ended while waiting,
// since a backend call would then fail on the dead context.
func (g *groupAPI) lock(ctx context.Context) bool {
	g.mu.Lock()
	if ctx.Err() != nil {
		g.mu.Unlock()
		return false
	}
	return true
}

// groupError is muxError with an operation the backend lacks answered with
// a code too, as every other failure of these routes is.
func groupError(w http.ResponseWriter, m Mux, op string, err error) {
	if errors.Is(err, errUnsupported) {
		err = errGroupsUnsupported
	}
	muxError(w, m, op, err)
}

// resolveGroupCwd checks the directory a new group starts in and returns it
// with its symlinks resolved; empty is the server user's home directory, as
// is ~, and ~/dir (~\dir on Windows) is dir in it: no shell reads the path
// to expand them.
// This keeps a mistyped or unwanted directory out, it is no security
// boundary: the shell that opens can cd anywhere, and signing in (plus
// requireWriteRole) is what guards it. The checks run in a goroutine bounded
// by ctx, since a hung network mount would otherwise hold the request.
func resolveGroupCwd(ctx context.Context, cwd string, deny []string) (string, error) {
	cwd = trimCwdInput(cwd)
	if rest, ok := homeRelativeCwd(cwd, runtime.GOOS == "windows"); ok {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		cwd = filepath.Join(home, rest)
	}
	if !validCwdForm(cwd, runtime.GOOS == "windows") {
		return "", errInvalidCwd
	}
	type result struct {
		dir string
		err error
	}
	done := make(chan result, 1)
	// Read once here: the goroutine can outlive this call (a hung mount).
	check := groupCwdCheck
	go func() {
		dir, err := check(filepath.Clean(cwd), deny)
		done <- result{dir, err}
	}()
	select {
	case r := <-done:
		return r.dir, r.err
	case <-ctx.Done():
		return "", errCwdBusy
	}
}

// trimCwdInput drops spaces and invisible format characters (Cf) around a
// typed directory: one copied from the PWA's Files header carries the LRM
// marks that keep it in reading order there.
func trimCwdInput(p string) string {
	return strings.TrimFunc(p, func(r rune) bool { return unicode.IsSpace(r) || unicode.Is(unicode.Cf, r) })
}

// homeRelativeCwd reports whether p is empty, ~, or starts with ~/ (or ~\
// on Windows), and returns the part after the home directory. ~user is not
// one: it names another user's home, which validCwdForm then refuses.
func homeRelativeCwd(p string, windows bool) (string, bool) {
	if p == "" || p == "~" {
		return "", true
	}
	if strings.HasPrefix(p, "~/") || (windows && strings.HasPrefix(p, `~\`)) {
		return p[2:], true
	}
	return "", false
}

// validCwdForm accepts an absolute path, on Windows only one on a drive
// letter: a UNC path (\\host\share, \\?\, \\.\) would make the first stat
// open an SMB connection to that host and send it the user's NTLM hash.
func validCwdForm(p string, windows bool) bool {
	if strings.ContainsRune(p, 0) || invalidTmuxChars.MatchString(p) {
		return false
	}
	if !windows {
		return strings.HasPrefix(p, "/")
	}
	if len(p) < 3 || p[1] != ':' || (p[2] != '\\' && p[2] != '/') {
		return false
	}
	c := p[0] | 0x20
	return c >= 'a' && c <= 'z'
}

// missingCwd tells a directory that is not there from a path that runs
// through a file, which Windows reports as missing too: the nearest parent
// that exists decides.
func missingCwd(dir string) error {
	for p := filepath.Dir(dir); p != dir; dir, p = p, filepath.Dir(p) {
		if info, err := os.Stat(p); err == nil {
			if !info.IsDir() {
				return errCwdNotDirectory
			}
			break
		}
	}
	return errCwdNotFound
}

// groupCwdCheck is checkGroupCwd; tests replace it with one that hangs.
var groupCwdCheck = checkGroupCwd

// checkGroupCwd resolves dir and refuses one that is missing, not a
// directory, or under a denied dir, as given or resolved.
func checkGroupCwd(dir string, deny []string) (string, error) {
	real, err := filepath.EvalSymlinks(dir)
	if err == nil {
		var info os.FileInfo
		if info, err = os.Stat(real); err == nil && !info.IsDir() {
			return "", errCwdNotDirectory
		}
	}
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return "", missingCwd(dir)
	case errors.Is(err, syscall.ENOTDIR):
		return "", errCwdNotDirectory
	case err != nil:
		return "", errCwdNotAllowed
	}
	for _, p := range []string{dir, real} {
		for _, d := range deny {
			if underDir(d, p) {
				return "", errCwdNotAllowed
			}
		}
	}
	return real, nil
}
