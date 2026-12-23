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
	"sync"
)

// The permission mode a start from the CLI that names none takes (`termote
// agents start` without --mode), per agent kind: the user's setting, kept in
// <stateDir>/cli-start-mode and changed in the PWA or the desktop app
// (cli_start_mode_routes.go). With nothing saved it is cliStartModeInitial.
// A job's approved run, a schedule and a trigger never read it: they start
// in the mode the user approved. See the Starting an agent entry of
// docs/security-invariants/agents.md.

const (
	cliStartModeFile = "cli-start-mode.json"
	cliStartModeLock = "cli-start-mode.lock"
	// cliStartModeFormat is the file's v; a higher one is a newer Termote's:
	// never written, and a start falls back to "default".
	cliStartModeFormat = 1
	// maxCLIStartModeFile bounds the file as read, cliStartModeBody a PUT.
	maxCLIStartModeFile = 64 << 10
	cliStartModeBody    = 4 << 10
)

var cliStartModePartRe = regexp.MustCompile(`^\.cli-start-mode-[0-9a-f]{16}\.part$`)

// cliStartModeChoices are the modes the setting may hold, for the kinds that
// have one. Never bypass: an agent the CLI starts always keeps a check.
var cliStartModeChoices = map[string]map[string]bool{
	"claude": {"default": true, "acceptEdits": true, "auto": true},
}

// cliStartModeInitial is each kind's mode until the user picks one.
var cliStartModeInitial = map[string]string{"claude": "auto"}

var (
	errCLIStartModeUnavailable = &codedError{"start_mode_unavailable", "the mode of CLI starts cannot be kept on this server", http.StatusServiceUnavailable}
	errCLIStartModeUnreadable  = &codedError{"start_mode_unreadable",
		"the saved mode cannot be read, so CLI starts ask first: update Termote if a newer one saved it, else fix the file (removing it makes them use auto again)", http.StatusConflict}
	errCLIStartModeBusy = &codedError{"busy", "another process is changing the mode: try again", http.StatusServiceUnavailable}
)

type cliStartModeData struct {
	V     int               `json:"v"`
	Modes map[string]string `json:"modes"`
}

// cliStartModeStore reads the file again at each start and each save.
type cliStartModeStore struct {
	dir string
	mu  sync.Mutex
	// warned: the file could not be read, logged once until it can.
	warned bool
}

func newCLIStartModeStore(dir string) (*cliStartModeStore, error) {
	if dir == "" {
		return nil, errors.New("no CLI start mode state dir")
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
	if unlock, err := lockStateFile(filepath.Join(dir, cliStartModeLock), 0); err == nil {
		removeStateParts(dir, cliStartModePartRe)
		unlock()
	}
	return &cliStartModeStore{dir: dir}, nil
}

func (s *cliStartModeStore) path() string { return filepath.Join(s.dir, cliStartModeFile) }

// read is every kind's mode as saved now, the initial one where none is. A
// file that cannot be read, is a newer Termote's or holds a mode the setting
// may not be is an error.
func (s *cliStartModeStore) read() (map[string]string, error) {
	modes := map[string]string{}
	for kind, mode := range cliStartModeInitial {
		modes[kind] = mode
	}
	fi, err := os.Lstat(s.path())
	if errors.Is(err, os.ErrNotExist) {
		return modes, nil
	}
	if err != nil {
		return nil, err
	}
	if fi.Size() > maxCLIStartModeFile {
		return nil, fmt.Errorf("%s is larger than %d bytes", cliStartModeFile, maxCLIStartModeFile)
	}
	data, err := readStateFile(s.path())
	if err != nil {
		return nil, err
	}
	var f cliStartModeData
	if err := json.Unmarshal(data, &f); err != nil {
		return nil, fmt.Errorf("%s is corrupt: %w", cliStartModeFile, err)
	}
	switch {
	case f.V < 1:
		return nil, fmt.Errorf("%s is corrupt: no format version", cliStartModeFile)
	case f.V > cliStartModeFormat:
		return nil, fmt.Errorf("%s was saved by a newer Termote (format %d)", cliStartModeFile, f.V)
	}
	for kind, mode := range f.Modes {
		if !cliStartModeChoices[kind][mode] {
			return nil, fmt.Errorf("%s holds a mode the setting may not be", cliStartModeFile)
		}
		modes[kind] = mode
	}
	return modes, nil
}

func (s *cliStartModeStore) all() (map[string]string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.read()
}

// forStart is the mode a CLI start of kind that names none takes: "default"
// for a kind without the setting, and whenever the setting cannot be read,
// so a broken file never loosens an agent.
func (s *cliStartModeStore) forStart(kind string) string {
	if s == nil || cliStartModeChoices[kind] == nil {
		return "default"
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	modes, err := s.read()
	if err != nil {
		if !s.warned {
			s.warned = true
			log.Printf("CLI start mode: %v; starting agents in the mode that asks first", err)
		}
		return "default"
	}
	s.warned = false
	return modes[kind]
}

// put saves kind's mode, which the caller checked (cliStartModeChoices).
func (s *cliStartModeStore) put(kind, mode string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	unlock, err := lockStateFile(filepath.Join(s.dir, cliStartModeLock), tasksLockWait)
	if errors.Is(err, errStateLockTimeout) {
		return errCLIStartModeBusy
	}
	if err != nil {
		return fmt.Errorf("lock %s: %w", cliStartModeFile, err)
	}
	defer unlock()
	modes, err := s.read()
	if err != nil {
		log.Printf("CLI start mode: %v; not saved", err)
		return errCLIStartModeUnreadable
	}
	modes[kind] = mode
	data, err := json.Marshal(cliStartModeData{V: cliStartModeFormat, Modes: modes})
	if err != nil {
		return err
	}
	return writeStateFile("CLI start mode", s.dir, "cli-start-mode", s.path(), data, false)
}
