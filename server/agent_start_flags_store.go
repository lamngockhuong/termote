package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sync"
)

// The extra flags each agent kind starts with (agent/start, agent/resume from
// a browser or the desktop app; never from the CLI), kept in
// <stateDir>/agent-start-flags and changed only from the desktop app
// (agent_start_flags_routes.go). Every token is checked when saved and again
// when a start reads it (checkStartFlags), so a file edited by hand never
// adds a flag that changes the agent's permissions: such a kind's list is
// dropped whole, and logged. See the Starting an agent entry of
// docs/security-invariants/agents.md.

const (
	agentStartFlagsFile = "agent-start-flags.json"
	agentStartFlagsLock = "agent-start-flags.lock"
	// agentStartFlagsFormat is the file's v; a higher one is a newer
	// Termote's: never written, and a start reads no flag from it.
	agentStartFlagsFormat = 1
	// maxStartFlagsFile bounds the file as read.
	maxStartFlagsFile = 1 << 20
	// agentStartFlagsBody bounds a PUT.
	agentStartFlagsBody = 16 << 10
)

var startFlagsPartRe = regexp.MustCompile(`^\.agent-start-flags-[0-9a-f]{16}\.part$`)

var (
	errStartFlagsUnreadable = &codedError{"flags_unreadable",
		"the saved flags cannot be read (or a newer Termote saved them): fix or remove the file to change them", http.StatusConflict}
	errStartFlagsConflict = &codedError{"flags_conflict", "the flags were changed elsewhere: load them again", http.StatusConflict}
	errStartFlagsBusy     = &codedError{"busy", "another process is changing the flags: try again", http.StatusServiceUnavailable}
)

// startFlagsEntry is one kind's flags and the count of writes that made
// them, which a PUT names to change them.
type startFlagsEntry struct {
	Flags   []string `json:"flags"`
	Version int      `json:"version"`
}

type startFlagsFileData struct {
	V     int                        `json:"v"`
	Kinds map[string]startFlagsEntry `json:"kinds"`
}

// agentStartFlagsStore keeps the flags as worktreeSetupStore keeps the
// setups: every write holds the lock and reads the file again first, and a
// file that cannot be read is never overwritten.
type agentStartFlagsStore struct {
	dir     string
	writeMu sync.Mutex
	mu      sync.Mutex
	// warned: a kind whose saved list was refused, logged once until it
	// reads fine again.
	warned map[string]bool
}

func newAgentStartFlagsStore(dir string) (*agentStartFlagsStore, error) {
	if dir == "" {
		return nil, errors.New("no agent start flags state dir")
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
	// Under the writers' lock: another server's save in progress keeps its
	// .part file; one that holds the lock now leaves the cleanup for later
	if unlock, err := lockStateFile(filepath.Join(dir, agentStartFlagsLock), 0); err == nil {
		removeStateParts(dir, startFlagsPartRe)
		unlock()
	}
	return &agentStartFlagsStore{dir: dir, warned: map[string]bool{}}, nil
}

func (s *agentStartFlagsStore) path() string { return filepath.Join(s.dir, agentStartFlagsFile) }

// read is the file as it is now: none is an empty one; one that cannot be
// read, is corrupt or is a newer Termote's is an error.
func (s *agentStartFlagsStore) read() (startFlagsFileData, error) {
	fi, err := os.Lstat(s.path())
	if errors.Is(err, os.ErrNotExist) {
		return startFlagsFileData{V: agentStartFlagsFormat, Kinds: map[string]startFlagsEntry{}}, nil
	}
	if err != nil {
		return startFlagsFileData{}, err
	}
	if fi.Size() > maxStartFlagsFile {
		return startFlagsFileData{}, fmt.Errorf("%s is larger than %d bytes", agentStartFlagsFile, maxStartFlagsFile)
	}
	data, err := readStateFile(s.path())
	if err != nil {
		return startFlagsFileData{}, err
	}
	var f startFlagsFileData
	if err := json.Unmarshal(data, &f); err != nil {
		return startFlagsFileData{}, fmt.Errorf("%s is corrupt: %w", agentStartFlagsFile, err)
	}
	switch {
	case f.V < 1:
		return startFlagsFileData{}, fmt.Errorf("%s is corrupt: no format version", agentStartFlagsFile)
	case f.V > agentStartFlagsFormat:
		return startFlagsFileData{}, fmt.Errorf("%s was saved by a newer Termote (format %d)", agentStartFlagsFile, f.V)
	}
	if f.Kinds == nil {
		f.Kinds = map[string]startFlagsEntry{}
	}
	return f, nil
}

// all is every kind's entry, nil and an error when the file cannot be read.
func (s *agentStartFlagsStore) all() (map[string]startFlagsEntry, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	f, err := s.read()
	if err != nil {
		return nil, err
	}
	out := map[string]startFlagsEntry{}
	for kind := range agentStartArgs {
		e := f.Kinds[kind]
		if e.Flags == nil {
			e.Flags = []string{}
		}
		out[kind] = e
	}
	return out, nil
}

// forStart is kind's flags for a start: none when the file cannot be read or
// the list fails the checks (logged once, without the tokens).
func (s *agentStartFlagsStore) forStart(kind string) []string {
	if s == nil {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	f, err := s.read()
	if err != nil {
		if !s.warned[""] {
			s.warned[""] = true
			log.Printf("agent start flags: %v; starting without extra flags", err)
		}
		return nil
	}
	delete(s.warned, "")
	flags := f.Kinds[kind].Flags
	if bad := checkStartFlags(kind, flags); bad != nil {
		if !s.warned[kind] {
			s.warned[kind] = true
			log.Printf("agent start flags: the saved flags of %s are refused (token %d: %s); starting without them", kind, bad.index, bad.msg)
		}
		return nil
	}
	delete(s.warned, kind)
	return slices.Clone(flags)
}

// put saves kind's flags when version is the entry's now (0 for none), and
// returns the new version.
func (s *agentStartFlagsStore) put(kind string, flags []string, version int) (int, error) {
	if bad := checkStartFlags(kind, flags); bad != nil {
		return 0, bad
	}
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	unlock, err := lockStateFile(filepath.Join(s.dir, agentStartFlagsLock), tasksLockWait)
	if errors.Is(err, errStateLockTimeout) {
		return 0, errStartFlagsBusy
	}
	if err != nil {
		return 0, fmt.Errorf("lock %s: %w", agentStartFlagsFile, err)
	}
	defer unlock()
	s.mu.Lock()
	defer s.mu.Unlock()
	f, err := s.read()
	if err != nil {
		log.Printf("agent start flags: %v; not saved", err)
		return 0, errStartFlagsUnreadable
	}
	cur := f.Kinds[kind]
	if cur.Version != version {
		return 0, errStartFlagsConflict
	}
	next := startFlagsEntry{Flags: slices.Clone(flags), Version: cur.Version + 1}
	if next.Flags == nil {
		next.Flags = []string{}
	}
	f.Kinds[kind] = next
	f.V = agentStartFlagsFormat
	data, err := json.Marshal(f)
	if err != nil {
		return 0, err
	}
	if err := writeStateFile("agent start flags", s.dir, "agent-start-flags", s.path(), data, false); err != nil {
		return 0, fmt.Errorf("write %s: %w", agentStartFlagsFile, err)
	}
	return next.Version, nil
}
