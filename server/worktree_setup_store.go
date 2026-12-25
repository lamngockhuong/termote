package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"
)

// The worktree setup of each repository (worktree_setup_*.go): files copied
// from the main checkout into a worktree Termote makes, symlinks made there,
// commands run there after it is made, commands run there before Termote
// removes it, and commands that check a job's work there. Kept in the state dir, by the main checkout's real path: no
// file in the repository is ever read or written for it. See the Worktree
// setup entry of docs/security-invariants/mux.md.

const (
	worktreeSetupFile = "worktree-setup.json"
	worktreeSetupLock = "worktree-setup.lock"
	// worktreeSetupFormat is the highest v this Termote reads and writes; a
	// higher one is a newer Termote's: read, never written. A file is
	// written as worktreeSetupFormatCheck only while an entry has a check
	// (worktreeSetupFileV): a Termote that knows no check would drop it at
	// its next write, so that file is read only there.
	worktreeSetupFormat      = worktreeSetupFormatCheck
	worktreeSetupFormatBase  = 1
	worktreeSetupFormatCheck = 2
	// maxSetupRepos bounds the file: one entry per repository.
	maxSetupRepos    = 200
	maxSetupCopies   = 100
	maxSetupLinks    = 20
	maxSetupCommands = 20
	// maxSetupCommand is in bytes, maxSetupItem (a copied or linked path)
	// too.
	maxSetupCommand = 4096
	maxSetupItem    = 1024
	// maxSetupSpaces: a longer run of spaces could push the rest of a
	// command far from its start in the PWA, which shows each wrapped.
	maxSetupSpaces = 8
	// Timeouts are in minutes, for the whole block of commands.
	defaultSetupTimeout    = 10
	maxSetupTimeout        = 60
	defaultTeardownTimeout = 5
	maxTeardownTimeout     = 30
	defaultCheckTimeout    = 20
	maxCheckTimeout        = 60
	// maxSetupFileRead bounds the file as read, well above 200 full
	// entries.
	maxSetupFileRead = 64 << 20
	// worktreeSetupBody bounds a PUT or a proposal: one entry whose every
	// command byte JSON escapes to six.
	worktreeSetupBody = 64 << 10
)

var setupPartRe = regexp.MustCompile(`^\.worktree-setup-[0-9a-f]{16}\.part$`)

var (
	errSetupUnavailable = &codedError{"worktree_setup_unavailable", "worktree setup is not available on this server", http.StatusServiceUnavailable}
	errSetupNewer       = &codedError{"newer_format", "the worktree setup was saved by a newer Termote: update it to change it", http.StatusConflict}
	errSetupBusy        = &codedError{"busy", "another process is changing the worktree setup: try again", http.StatusServiceUnavailable}
	errSetupTooMany     = &codedError{"too_many", fmt.Sprintf("worktree setup is kept for up to %d repositories", maxSetupRepos), http.StatusConflict}
	errSetupTooLarge    = &codedError{"too_large", "request body too large", http.StatusRequestEntityTooLarge}
	errSetupPWAOnly     = &codedError{"worktree_setup_pwa_only",
		"the worktree setup is changed from the PWA, signed in with the password or a full paired device", http.StatusForbidden}
)

// worktreeSetupConfig is what the user sets for one repository.
type worktreeSetupConfig struct {
	Copy     []string `json:"copy"`
	Symlink  []string `json:"symlink"`
	Setup    []string `json:"setup"`
	Teardown []string `json:"teardown"`
	// Check: the commands that check a job's work in its worktree; nothing
	// but a job whose run asks for it runs them.
	Check []string `json:"check"`
	// SetupTimeout, TeardownTimeout and CheckTimeout are minutes; 0 is the
	// default.
	SetupTimeout    int `json:"setupTimeout"`
	TeardownTimeout int `json:"teardownTimeout"`
	CheckTimeout    int `json:"checkTimeout"`
}

// worktreeSetupEntry is one repository's setup as saved: Repo is the key,
// the main checkout's real path (worktreeSetupKey), never sent to a client.
type worktreeSetupEntry struct {
	Repo string `json:"repo"`
	worktreeSetupConfig
	Updated time.Time `json:"updated"`
}

type worktreeSetupFileData struct {
	V     int                  `json:"v"`
	Repos []worktreeSetupEntry `json:"repos"`
}

// setupProblem names what is wrong with a setup: field is copy, symlink,
// setup, teardown, check, setupTimeout, teardownTimeout or checkTimeout,
// index the item's (-1 for the field as a whole).
type setupProblem struct {
	Field  string `json:"field"`
	Index  int    `json:"index"`
	Reason string `json:"reason"`
}

// setupInputError is a setup that cannot be saved, with its problems.
type setupInputError struct {
	codedError
	problems []setupProblem
}

func invalidSetup(problems []setupProblem) *setupInputError {
	return &setupInputError{codedError{"invalid_worktree_setup", "the worktree setup is not valid", http.StatusBadRequest}, problems}
}

// setupConflict is a write whose updated is not the entry's any more:
// another device (or an applied proposal) changed it. It carries the
// current entry, nil when there is none now.
type setupConflict struct {
	codedError
	current *worktreeSetupEntry
}

func newSetupConflict(cur *worktreeSetupEntry) *setupConflict {
	return &setupConflict{codedError{"worktree_setup_conflict", "the worktree setup was changed elsewhere", http.StatusConflict}, cur}
}

// timeouts are the setup's, in time, its defaults filled in.
func (c worktreeSetupConfig) timeouts() (setup, teardown time.Duration) {
	s, t := c.SetupTimeout, c.TeardownTimeout
	if s <= 0 {
		s = defaultSetupTimeout
	}
	if t <= 0 {
		t = defaultTeardownTimeout
	}
	return time.Duration(s) * time.Minute, time.Duration(t) * time.Minute
}

// checkTimeout is how long the check may run, its default filled in.
func (c worktreeSetupConfig) checkTimeout() time.Duration {
	if c.CheckTimeout <= 0 {
		return defaultCheckTimeout * time.Minute
	}
	return time.Duration(c.CheckTimeout) * time.Minute
}

// keepCheck is c, as a client sent it, with the check of prev (the setup it
// replaces) where the client named none: a page or an agent that knows no
// check never drops one unseen. An empty list removes it.
func (c worktreeSetupConfig) keepCheck(prev *worktreeSetupEntry) worktreeSetupConfig {
	if c.Check != nil || prev == nil {
		return c
	}
	c.Check = slices.Clone(prev.Check)
	if c.CheckTimeout == 0 {
		c.CheckTimeout = prev.CheckTimeout
	}
	return c
}

// checkSum is the digest of what the check runs, its commands and timeout,
// that an approval of a job names; "" without a check.
func (c worktreeSetupConfig) checkSum() string {
	n := c.normalized()
	if len(n.Check) == 0 {
		return ""
	}
	b, _ := json.Marshal(struct {
		V       int      `json:"v"`
		Check   []string `json:"check"`
		Seconds int      `json:"seconds"`
	}{1, n.Check, int(n.checkTimeout() / time.Second)})
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

// worktreeSetupFileV is the v list is written as.
func worktreeSetupFileV(list []worktreeSetupEntry) int {
	if slices.ContainsFunc(list, func(e worktreeSetupEntry) bool { return len(e.Check) > 0 || e.CheckTimeout != 0 }) {
		return worktreeSetupFormatCheck
	}
	return worktreeSetupFormatBase
}

// empty: the setup does nothing.
func (c worktreeSetupConfig) empty() bool {
	return len(c.Copy) == 0 && len(c.Symlink) == 0 && len(c.Setup) == 0 && len(c.Teardown) == 0 && len(c.Check) == 0
}

// normalized is c with its commands trimmed, no nil list and the default
// timeouts as 0.
func (c worktreeSetupConfig) normalized() worktreeSetupConfig {
	trim := func(l []string) []string {
		out := make([]string, 0, len(l))
		for _, s := range l {
			out = append(out, strings.TrimSpace(s))
		}
		return out
	}
	keep := func(l []string) []string {
		if l == nil {
			return []string{}
		}
		return slices.Clone(l)
	}
	n := worktreeSetupConfig{Copy: keep(c.Copy), Symlink: keep(c.Symlink), Setup: trim(c.Setup), Teardown: trim(c.Teardown),
		Check: trim(c.Check), SetupTimeout: c.SetupTimeout, TeardownTimeout: c.TeardownTimeout, CheckTimeout: c.CheckTimeout}
	if n.SetupTimeout == defaultSetupTimeout {
		n.SetupTimeout = 0
	}
	if n.TeardownTimeout == defaultTeardownTimeout {
		n.TeardownTimeout = 0
	}
	if n.CheckTimeout == defaultCheckTimeout {
		n.CheckTimeout = 0
	}
	return n
}

// validateWorktreeSetup lists what keeps c from being saved; none for a
// setup that can be. Paths are checked again where they are used
// (setupItemPath); this is the first layer. A command is one line without
// control or hidden characters, so what the PWA shows is what runs.
func validateWorktreeSetup(c worktreeSetupConfig) []setupProblem {
	var out []setupProblem
	add := func(field string, i int, reason string) {
		out = append(out, setupProblem{field, i, reason})
	}
	paths := func(field string, l []string, most int) {
		if len(l) > most {
			add(field, -1, fmt.Sprintf("up to %d items", most))
			return
		}
		seen := map[string]bool{}
		for i, p := range l {
			if reason := setupItemProblem(p); reason != "" {
				add(field, i, reason)
				continue
			}
			k := p
			if foldPaths() {
				k = strings.ToLower(p)
			}
			if seen[k] {
				add(field, i, "listed twice")
			}
			seen[k] = true
		}
	}
	commands := func(field string, l []string) {
		if len(l) > maxSetupCommands {
			add(field, -1, fmt.Sprintf("up to %d commands", maxSetupCommands))
			return
		}
		for i, s := range l {
			if reason := setupCommandProblem(s); reason != "" {
				add(field, i, reason)
			}
		}
	}
	paths("copy", c.Copy, maxSetupCopies)
	paths("symlink", c.Symlink, maxSetupLinks)
	commands("setup", c.Setup)
	commands("teardown", c.Teardown)
	commands("check", c.Check)
	if c.SetupTimeout < 0 || c.SetupTimeout > maxSetupTimeout {
		add("setupTimeout", -1, fmt.Sprintf("from 1 to %d minutes", maxSetupTimeout))
	}
	if c.TeardownTimeout < 0 || c.TeardownTimeout > maxTeardownTimeout {
		add("teardownTimeout", -1, fmt.Sprintf("from 1 to %d minutes", maxTeardownTimeout))
	}
	if c.CheckTimeout < 0 || c.CheckTimeout > maxCheckTimeout {
		add("checkTimeout", -1, fmt.Sprintf("from 1 to %d minutes", maxCheckTimeout))
	}
	// Two items where one is a folder of the other would copy or link into
	// what the other made.
	all := append(slices.Clone(c.Copy), c.Symlink...)
	for i, p := range c.Symlink {
		for j, q := range all {
			if j == len(c.Copy)+i || setupItemProblem(p) != "" || setupItemProblem(q) != "" {
				continue
			}
			if setupItemInside(q, p) || setupItemInside(p, q) {
				add("symlink", i, "overlaps another copied or linked item")
				break
			}
		}
	}
	return out
}

// foldPaths: the platform's file names usually ignore case.
func foldPaths() bool { return runtime.GOOS == "windows" || runtime.GOOS == "darwin" }

// setupItemInside reports whether p is q or below it (both checked).
func setupItemInside(p, q string) bool {
	if foldPaths() {
		p, q = strings.ToLower(p), strings.ToLower(q)
	}
	return p == q || strings.HasPrefix(p, q+"/")
}

// setupItemProblem is why p cannot be a copied or linked item, "" when it
// can: a relative path with "/" between its parts, none of them empty, ".",
// ".." or .git (in any case), no backslash, colon (a drive, a Windows
// stream), control or hidden character.
func setupItemProblem(p string) string {
	switch {
	case p == "":
		return "empty"
	case len(p) > maxSetupItem:
		return fmt.Sprintf("longer than %d bytes", maxSetupItem)
	case !utf8.ValidString(p):
		return "not valid UTF-8"
	case strings.ContainsFunc(p, func(r rune) bool { return unicode.IsControl(r) || hiddenRune(r) }):
		return "contains control or hidden characters"
	case strings.ContainsAny(p, `\:`):
		return `contains \ or :`
	case strings.HasPrefix(p, "/"):
		return "not a relative path"
	}
	for _, c := range strings.Split(p, "/") {
		switch {
		case c == "" || c == ".":
			return "has an empty or . part"
		case c == "..":
			return "goes outside the checkout (..)"
		case strings.EqualFold(c, ".git"):
			return "is in .git"
		case strings.TrimRight(c, ". ") != c && runtime.GOOS == "windows":
			return "a part ends with a dot or a space"
		}
	}
	return ""
}

// setupCommandProblem is why s cannot be a command, "" when it can.
func setupCommandProblem(s string) string {
	switch t := strings.TrimSpace(s); {
	case !utf8.ValidString(s):
		return "not valid UTF-8"
	case t == "":
		return "empty"
	case len(t) > maxSetupCommand:
		return fmt.Sprintf("longer than %d bytes", maxSetupCommand)
	case strings.ContainsAny(s, "\n\r"):
		return "must be one line"
	case strings.ContainsFunc(s, func(r rune) bool { return unicode.IsControl(r) || hiddenRune(r) }):
		return "contains control or hidden characters"
	case strings.ContainsFunc(s, func(r rune) bool { return r != ' ' && unicode.IsSpace(r) }):
		return "contains a space other than the plain space"
	case strings.Contains(t, strings.Repeat(" ", maxSetupSpaces+1)):
		return fmt.Sprintf("has more than %d spaces in a row", maxSetupSpaces)
	}
	return ""
}

// setupRealPath is filepath.EvalSymlinks. A variable for tests.
var setupRealPath = filepath.EvalSymlinks

// worktreeSetupKey is the key of the main checkout at root: its real path,
// cleaned. Fails when root is gone.
func worktreeSetupKey(root string) (string, error) {
	if root == "" {
		return "", errors.New("no main checkout")
	}
	real, err := setupRealPath(root)
	if err != nil {
		return "", err
	}
	abs, err := filepath.Abs(real)
	if err != nil {
		return "", err
	}
	return filepath.Clean(abs), nil
}

// sameSetupKey compares two keys, without case where file names usually
// ignore it.
func sameSetupKey(a, b string) bool {
	if foldPaths() {
		return strings.EqualFold(a, b)
	}
	return a == b
}

// worktreeSetupStore keeps the setups in <stateDir>/worktree-setup, as
// taskStore keeps the tasks: a file that cannot be read is an error, never
// overwritten, and every write holds worktree-setup.lock and reads the file
// again first.
type worktreeSetupStore struct {
	dir string
	now func() time.Time

	writeMu  sync.Mutex
	mu       sync.Mutex
	repos    []worktreeSetupEntry
	readOnly bool
	modTime  time.Time
	size     int64
	badTime  time.Time
	badSize  int64
	// warned: repositories whose saved entry was refused once (logged by
	// name), so the log is not filled on every read
	warned map[string]bool
}

func newWorktreeSetupStore(dir string) (*worktreeSetupStore, error) {
	if dir == "" {
		return nil, errors.New("no worktree setup state dir")
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	if fi, err := os.Lstat(dir); err != nil || !fi.IsDir() {
		return nil, fmt.Errorf("%s is not a directory", dir)
	}
	if err := checkPrivateDir(dir); err != nil {
		return nil, err
	}
	s := &worktreeSetupStore{dir: dir, now: time.Now, warned: map[string]bool{}}
	removeStateParts(dir, setupPartRe)
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.reloadLocked(); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *worktreeSetupStore) path() string { return filepath.Join(s.dir, worktreeSetupFile) }

func (s *worktreeSetupStore) readLocked() (worktreeSetupFileData, os.FileInfo, error) {
	fi, err := os.Lstat(s.path())
	if errors.Is(err, os.ErrNotExist) {
		return worktreeSetupFileData{V: worktreeSetupFormat}, nil, nil
	}
	if err != nil {
		return worktreeSetupFileData{}, nil, fmt.Errorf("read %s: %w", worktreeSetupFile, err)
	}
	if fi.Size() > maxSetupFileRead {
		return worktreeSetupFileData{}, nil, fmt.Errorf("%s is larger than %d bytes", worktreeSetupFile, maxSetupFileRead)
	}
	data, err := readStateFile(s.path())
	if err != nil {
		return worktreeSetupFileData{}, nil, fmt.Errorf("read %s: %w", worktreeSetupFile, err)
	}
	var f worktreeSetupFileData
	if err := json.Unmarshal(data, &f); err != nil {
		return worktreeSetupFileData{}, nil, fmt.Errorf("%s is corrupt: %w", worktreeSetupFile, err)
	}
	if f.V < 1 {
		return worktreeSetupFileData{}, nil, fmt.Errorf("%s is corrupt: no format version", worktreeSetupFile)
	}
	return f, fi, nil
}

func (s *worktreeSetupStore) reloadLocked() error {
	f, fi, err := s.readLocked()
	if err != nil {
		return err
	}
	s.repos = f.Repos
	s.readOnly = f.V > worktreeSetupFormat
	s.modTime, s.size = time.Time{}, 0
	if fi != nil {
		s.modTime, s.size = fi.ModTime(), fi.Size()
	}
	return nil
}

func (s *worktreeSetupStore) maybeReloadLocked() {
	fi, err := os.Lstat(s.path())
	switch {
	case errors.Is(err, os.ErrNotExist):
		if s.size == 0 && s.modTime.IsZero() {
			return
		}
	case err != nil:
		return
	case fi.ModTime().Equal(s.modTime) && fi.Size() == s.size,
		fi.ModTime().Equal(s.badTime) && fi.Size() == s.badSize:
		return
	}
	if err := s.reloadLocked(); err != nil {
		log.Printf("worktree setup: %v", err)
		if fi != nil {
			s.badTime, s.badSize = fi.ModTime(), fi.Size()
		}
	}
}

// get is repo's setup as the file holds it now, and whether a newer
// version's file makes it read-only. A saved entry the checks refuse (the
// file edited by hand) counts as none; its repository is logged by name
// once, never its content.
func (s *worktreeSetupStore) get(repo string) (*worktreeSetupEntry, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.maybeReloadLocked()
	i := slices.IndexFunc(s.repos, func(e worktreeSetupEntry) bool { return sameSetupKey(e.Repo, repo) })
	if i < 0 {
		return nil, s.readOnly
	}
	e := s.repos[i]
	if problems := validateWorktreeSetup(e.worktreeSetupConfig); len(problems) > 0 {
		if !s.warned[e.Repo] {
			s.warned[e.Repo] = true
			log.Printf("worktree setup: the saved setup of %s is not valid (%d problems); ignored", filepath.Base(e.Repo), len(problems))
		}
		return nil, s.readOnly
	}
	e.worktreeSetupConfig = e.worktreeSetupConfig.normalized()
	return &e, s.readOnly
}

// put saves c as repo's setup when updated is the current entry's (zero
// for none), and returns what was saved. An empty setup removes the entry.
func (s *worktreeSetupStore) put(repo string, c worktreeSetupConfig, updated time.Time) (*worktreeSetupEntry, error) {
	c = c.normalized()
	if problems := validateWorktreeSetup(c); len(problems) > 0 {
		return nil, invalidSetup(problems)
	}
	var saved *worktreeSetupEntry
	err := s.change(func(list []worktreeSetupEntry) ([]worktreeSetupEntry, error) {
		i := slices.IndexFunc(list, func(e worktreeSetupEntry) bool { return sameSetupKey(e.Repo, repo) })
		var prev time.Time
		if i >= 0 {
			prev = list[i].Updated
		}
		if !prev.Equal(updated) {
			if i < 0 {
				return nil, newSetupConflict(nil)
			}
			cur := list[i]
			return nil, newSetupConflict(&cur)
		}
		if c.empty() {
			if i >= 0 {
				list = slices.Delete(list, i, i+1)
			}
			return list, nil
		}
		e := worktreeSetupEntry{Repo: repo, worktreeSetupConfig: c, Updated: s.stamp(prev)}
		if i >= 0 {
			list[i] = e
		} else {
			if len(list) >= maxSetupRepos {
				return nil, errSetupTooMany
			}
			list = append(list, e)
		}
		saved = &e
		return list, nil
	})
	if err != nil {
		return nil, err
	}
	return saved, nil
}

// change runs op on the entries as the file holds them now, under the
// lock, and writes the result; on failure nothing changes.
func (s *worktreeSetupStore) change(op func([]worktreeSetupEntry) ([]worktreeSetupEntry, error)) error {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	unlock, err := lockStateFile(filepath.Join(s.dir, worktreeSetupLock), tasksLockWait)
	if errors.Is(err, errStateLockTimeout) {
		log.Printf("worktree setup: %s still locked after %s", worktreeSetupLock, tasksLockWait)
		return errSetupBusy
	}
	if err != nil {
		return fmt.Errorf("lock %s: %w", worktreeSetupFile, err)
	}
	defer unlock()
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.reloadLocked(); err != nil {
		return err
	}
	if s.readOnly {
		return errSetupNewer
	}
	next, err := op(slices.Clone(s.repos))
	if err != nil {
		return err
	}
	if next == nil {
		next = []worktreeSetupEntry{}
	}
	data, err := json.Marshal(worktreeSetupFileData{V: worktreeSetupFileV(next), Repos: next})
	if err != nil {
		return err
	}
	if err := writeStateFile("worktree setup", s.dir, "worktree-setup", s.path(), data, false); err != nil {
		return fmt.Errorf("write %s: %w", worktreeSetupFile, err)
	}
	s.repos = next
	s.modTime, s.size = time.Time{}, 0
	if fi, err := os.Lstat(s.path()); err == nil {
		s.modTime, s.size = fi.ModTime(), fi.Size()
	}
	return nil
}

// stamp is a write's time, after prev.
func (s *worktreeSetupStore) stamp(prev time.Time) time.Time {
	t := s.now().UTC().Round(0)
	if !t.After(prev) {
		t = prev.Add(time.Nanosecond)
	}
	return t
}

// changedSetupFields names the fields b changes from a (nil a: none set),
// for an audit line: names only, never a value.
func changedSetupFields(a *worktreeSetupEntry, b worktreeSetupConfig) []string {
	var prev worktreeSetupConfig
	if a != nil {
		prev = a.worktreeSetupConfig
	}
	prev, b = prev.normalized(), b.normalized()
	var out []string
	for _, f := range []struct {
		name string
		same bool
	}{
		{"copy", slices.Equal(prev.Copy, b.Copy)},
		{"symlink", slices.Equal(prev.Symlink, b.Symlink)},
		{"setup", slices.Equal(prev.Setup, b.Setup)},
		{"teardown", slices.Equal(prev.Teardown, b.Teardown)},
		{"check", slices.Equal(prev.Check, b.Check)},
		{"setupTimeout", prev.SetupTimeout == b.SetupTimeout},
		{"teardownTimeout", prev.TeardownTimeout == b.TeardownTimeout},
		{"checkTimeout", prev.CheckTimeout == b.CheckTimeout},
	} {
		if !f.same {
			out = append(out, f.name)
		}
	}
	return out
}
