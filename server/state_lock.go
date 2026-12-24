package main

import (
	"errors"
	"log"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// stateLockRetry is how often a lock held by another process is tried again.
const stateLockRetry = 10 * time.Millisecond

// errStateLockTimeout means another process held a state lock past the wait.
var errStateLockTimeout = errors.New("state file is locked by another process")

// unlockedStateFiles logs once that a file system does not lock.
var unlockedStateFiles sync.Once

// lockStateFile takes the exclusive lock of path (created 0600, owner only,
// never through a symlink), trying again until wait has passed, and returns
// what releases it. Every process that reads, changes and writes a state
// file holds it across the three, so none writes back what it read before
// another's write. A file system that cannot lock (NFS without lockd, some
// FUSE mounts) works as before the lock existed, and says so once.
func lockStateFile(path string, wait time.Duration) (func(), error) {
	f, err := openStateLock(path)
	if err != nil {
		return nil, err
	}
	deadline := time.Now().Add(wait)
	for {
		locked, err := tryLockFile(f)
		if lockUnsupported(err) {
			unlockedStateFiles.Do(func() {
				log.Printf("%s: this file system cannot lock (%v): a second process on the same state dir can undo a write", filepath.Base(path), err)
			})
			return func() { f.Close() }, nil
		}
		if err != nil {
			f.Close()
			return nil, err
		}
		if locked {
			return func() { unlockFile(f); f.Close() }, nil
		}
		if time.Now().After(deadline) {
			f.Close()
			return nil, errStateLockTimeout
		}
		time.Sleep(stateLockRetry)
	}
}

// errLockUnsupported means the file system cannot lock.
var errLockUnsupported = errors.New("this file system cannot lock files")

// tryStateLock takes the exclusive lock of path as lockStateFile does, but
// once and saying which of the three it met: errStateLockTimeout when another
// process holds it, errLockUnsupported when the file system cannot lock, or
// the error of opening it. Closing the file releases the lock, once every
// process that shares the open file has closed it.
func tryStateLock(path string) (*os.File, error) {
	f, err := openStateLock(path)
	if err != nil {
		return nil, err
	}
	locked, err := tryLockFile(f)
	switch {
	case lockUnsupported(err):
		err = errLockUnsupported
	case err == nil && !locked:
		err = errStateLockTimeout
	}
	if err != nil {
		f.Close()
		return nil, err
	}
	return f, nil
}

// stateLockHeld reports whether a process holds path's lock; one that cannot
// be looked at counts as free.
func stateLockHeld(path string) bool {
	held, err := probeStateLock(path)
	return err == nil && held
}

// probeStateLock is stateLockHeld for a caller that has to tell a free lock, or
// none, from one that could not be looked at. It writes nothing, so it also
// works where the state dir is read-only, and two probes never meet: each asks
// for a shared lock.
func probeStateLock(path string) (held bool, err error) {
	fi, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if !fi.Mode().IsRegular() {
		return false, errors.New("the lock is not a regular file")
	}
	f, err := os.Open(path)
	if err != nil {
		return false, err
	}
	defer f.Close()
	free, err := trySharedLock(f)
	return err == nil && !free, err
}
