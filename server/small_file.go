package main

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
)

// Small files of other tools that Termote reads, and changes in place one
// key at a time (Claude Code's settings.json, herdr-core's config.toml).

// errSmallFileUnreadable: not a regular file, or larger than the limit.
var errSmallFileUnreadable = errors.New("not a small regular file")

// readSmallRegular reads a regular file of at most limit bytes, opened
// non-blocking.
func readSmallRegular(path string, limit int64) ([]byte, error) {
	b, _, err := readSmallFile(path, limit)
	return b, err
}

// readSmallFile reads a regular file of at most limit bytes, opened
// non-blocking, with its info (an error of fs.ErrNotExist: none);
// errSmallFileUnreadable for anything else than a regular file or one too
// large.
func readSmallFile(path string, limit int64) ([]byte, fs.FileInfo, error) {
	f, err := os.OpenFile(path, os.O_RDONLY|openNonblock, 0)
	if err != nil {
		return nil, nil, err
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil {
		return nil, nil, err
	}
	if !fi.Mode().IsRegular() || fi.Size() > limit {
		return nil, nil, errSmallFileUnreadable
	}
	b, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil {
		return nil, nil, err
	}
	if int64(len(b)) > limit {
		return nil, nil, errSmallFileUnreadable
	}
	return b, fi, nil
}

// replaceIfUnchanged writes data over path through a temporary file, unless
// path no longer holds before (with fi's size and mtime; fi nil: path did
// not exist): false then. The rename is atomic, so a reader sees the old file
// or the new one, never half of it.
func replaceIfUnchanged(path string, before []byte, fi fs.FileInfo, data []byte, mode fs.FileMode, limit int64) (bool, error) {
	tmp, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".termote-*")
	if err != nil {
		return false, err
	}
	name := tmp.Name()
	defer os.Remove(name)
	_, err = tmp.Write(data)
	if err == nil {
		err = tmp.Sync()
	}
	if cerr := tmp.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Chmod(name, mode)
	}
	if err != nil {
		return false, err
	}
	now, nfi, err := readSmallFile(path, limit)
	switch {
	case fi == nil && errors.Is(err, fs.ErrNotExist):
	case fi == nil || err != nil || nfi.Size() != fi.Size() || !nfi.ModTime().Equal(fi.ModTime()) ||
		sha256.Sum256(now) != sha256.Sum256(before):
		return false, nil
	}
	if err := os.Rename(name, path); err != nil {
		return false, fmt.Errorf("replace %s: %w", filepath.Base(path), err)
	}
	return true, nil
}
