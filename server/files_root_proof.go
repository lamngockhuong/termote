package main

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
)

// What git answers about a directory's repository (rootResolver.toplevel,
// gitFileSettings) is kept past filesRootTTL only while a rootProof shows
// that nothing git read for it has changed. The open tabs' folders are
// resolved every few seconds for as long as Termote runs, and each time cost
// several git processes.
//
// A proof is a handful of stats, and covers only what stats can: a
// repository found through a .git entry in a real directory, all of it the
// server user's own, whose config files include no other file. Anything else
// has no proof, and git is asked as before.

const (
	// provenSettle: a file changed this recently is not trusted to show its
	// next change (two writes within one tick of the file system's clock
	// leave the same ctime), so nothing is kept until it is older.
	provenSettle = 2 * time.Second
	// provenMaxAge: git is asked again after this long whatever the proof
	// says, for what no stat shows (git itself was updated).
	provenMaxAge = 5 * time.Minute
	// provenMax bounds the directories kept (the cache is cleared when full).
	provenMax = 256
	// provenConfigMax: a config file larger than this is not read for
	// includes, so its repository is not kept.
	provenConfigMax = 1 << 20
)

// provenCache keeps, per directory, an answer of git and the proof it was
// given under. Errors are never kept.
type provenCache[V any] struct {
	mu      sync.Mutex
	entries map[string]provenEntry[V]
	settle  time.Duration
	now     func() time.Time
}

type provenEntry[V any] struct {
	val V
	sum [sha256.Size]byte
	at  time.Time
}

func newProvenCache[V any]() *provenCache[V] {
	return &provenCache[V]{entries: map[string]provenEntry[V]{}, settle: provenSettle, now: time.Now}
}

// do returns what load last answered for dir while dir's proof is the same,
// else load's answer now. dir is absolute and resolved. fits reports whether
// an answer is the one the proof is about; another is not kept. load runs
// outside the lock: callers asking for one dir at once may each run it.
func (c *provenCache[V]) do(dir string, load func() (V, error), fits func(V, rootProof) bool) (V, error) {
	asked := c.now()
	proof, ok := proveRoot(dir)
	if !ok {
		c.drop(dir)
		return load()
	}
	c.mu.Lock()
	e, found := c.entries[dir]
	c.mu.Unlock()
	if age := asked.Sub(e.at); found && e.sum == proof.sum && age >= 0 && age < provenMaxAge {
		return e.val, nil
	}
	c.drop(dir)
	v, err := load()
	if err != nil {
		return v, err
	}
	if !proof.changed.Before(asked.Add(-c.settle)) || !fits(v, proof) || !selfContainedConfigs(proof.configs) {
		return v, nil
	}
	// The same proof after git ran and the configs were read: both saw the
	// files it describes.
	if again, ok := proveRoot(dir); !ok || again.sum != proof.sum {
		return v, nil
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.entries) >= provenMax {
		clear(c.entries)
	}
	c.entries[dir] = provenEntry[V]{val: v, sum: proof.sum, at: asked}
	return v, nil
}

func (c *provenCache[V]) drop(dir string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.entries, dir)
}

// rootProof describes what git reads to find a directory's repository.
type rootProof struct {
	top, gitDir string
	// sum covers every path looked at and what was found there.
	sum [sha256.Size]byte
	// changed is the latest ctime among the files whose content counts.
	changed time.Time
	// configs are the config files that exist.
	configs []string
}

// fileIdent is what a stat tells of a file beyond os.FileInfo. ctime moves
// with every write, rename or chmod and, unlike mtime, cannot be set back.
type fileIdent struct {
	dev, ino uint64
	uid, gid uint32
	ctime    time.Time
}

// proveRoot looks for dir's repository as git does, going up from dir to the
// first .git, and describes what decides git's answer:
//
//   - each directory on the way (device, inode, owner, mode), with no .git and
//     no HEAD below the top (with a HEAD it could be a bare repository);
//   - the .git entry, a directory or a gitfile, where it leads now, and the
//     shared git dir its commondir names;
//   - what makes a git dir valid: HEAD, objects and refs;
//   - the config files git reads, present or not: the repository's, the
//     worktree's and the user's (gitEnv leaves out the system's). They hold
//     safe.directory, core.worktree, core.bare and the core.*File settings.
//
// A file is described with its ctime. A directory is not: a git dir's changes
// with every index write, and what counts inside is looked at by name.
//
// ok is false where that would not be enough: no repository, a link or
// anything but a plain file or directory in one of these places, or an owner
// other than the server's user, for whom git goes by safe.directory (compared
// after following links, which no stat here covers) and the server by
// trustRepo. It is false on Windows too, whose stat has no ctime.
func proveRoot(dir string) (p rootProof, ok bool) {
	home, xdg := os.Getenv("HOME"), os.Getenv("XDG_CONFIG_HOME")
	if xdg == "" {
		xdg = filepath.Join(home, ".config")
	}
	if !filepath.IsAbs(dir) || !filepath.IsAbs(home) || !filepath.IsAbs(xdg) {
		return p, false
	}
	h := sha256.New()
	// add describes path, which must be a real directory or a regular file.
	add := func(path string, fi os.FileInfo, own bool) bool {
		id, ok := fileIdentOf(fi)
		if !ok || own && int(id.uid) != proofUID() {
			return false
		}
		fmt.Fprintf(h, "%q %d %d %d %d %o", path, id.dev, id.ino, id.uid, id.gid, fi.Mode())
		switch {
		case fi.IsDir():
		case fi.Mode().IsRegular():
			fmt.Fprintf(h, " %d %d %d", fi.Size(), fi.ModTime().UnixNano(), id.ctime.UnixNano())
			if id.ctime.After(p.changed) {
				p.changed = id.ctime
			}
		default:
			return false
		}
		fmt.Fprintln(h)
		return true
	}
	absent := func(path string) bool {
		_, err := os.Lstat(path)
		return errors.Is(err, os.ErrNotExist)
	}
	addDir := func(path string, own bool) bool {
		fi, err := os.Lstat(path)
		return err == nil && fi.IsDir() && add(path, fi, own)
	}

	for d := dir; ; {
		entry := filepath.Join(d, ".git")
		fi, err := os.Lstat(entry)
		if err == nil {
			if !addDir(d, true) || !add(entry, fi, true) {
				return p, false
			}
			p.top = d
			break
		}
		parent := filepath.Dir(d)
		if !errors.Is(err, os.ErrNotExist) || !absent(filepath.Join(d, "HEAD")) || !addDir(d, false) || parent == d {
			return p, false
		}
		d = parent
	}
	if p.gitDir, ok = gitEntryTarget(p.top); !ok || !addDir(p.gitDir, true) {
		return p, false
	}

	common := p.gitDir
	commonFile := filepath.Join(p.gitDir, "commondir")
	if fi, err := os.Lstat(commonFile); err == nil {
		if !fi.Mode().IsRegular() || !add(commonFile, fi, false) {
			return p, false
		}
		b, err := readAtMost(commonFile, 4096)
		if err != nil {
			return p, false
		}
		common = strings.TrimRight(string(b), "\r\n")
		if !filepath.IsAbs(common) {
			common = filepath.Join(p.gitDir, common)
		}
		if common, err = evalSymlinks(common); err != nil {
			return p, false
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return p, false
	}
	if !addDir(common, false) || !addDir(filepath.Join(common, "objects"), false) || !addDir(filepath.Join(common, "refs"), false) {
		return p, false
	}
	head := filepath.Join(p.gitDir, "HEAD")
	if fi, err := os.Lstat(head); err != nil || !fi.Mode().IsRegular() || !add(head, fi, false) {
		return p, false
	}

	configs := []string{
		filepath.Join(xdg, "git", "config"), filepath.Join(home, ".gitconfig"),
		filepath.Join(common, "config"), filepath.Join(common, "config.worktree"),
	}
	if common != p.gitDir {
		configs = append(configs, filepath.Join(p.gitDir, "config"), filepath.Join(p.gitDir, "config.worktree"))
	}
	for _, c := range configs {
		// Followed: a dotfiles manager links ~/.gitconfig, and the file it
		// leads to is described, so a link moved to another one shows.
		fi, err := os.Stat(c)
		switch {
		case err == nil && fi.Mode().IsRegular() && add(c, fi, false):
			p.configs = append(p.configs, c)
		case errors.Is(err, os.ErrNotExist):
			fmt.Fprintf(h, "%q absent\n", c)
		default:
			return p, false
		}
	}
	h.Sum(p.sum[:0])
	return p, true
}

// configReachesOut matches a config whose meaning depends on a file the proof
// does not cover: another config (include.path, includeIf.*.path), a work tree
// (core.worktree, whose path may go through a link), or an ignore or
// attributes file set as ":(optional)<path>", which git leaves out while it is
// missing. The last is matched by its parenthesis, over continued lines, as
// quotes may split the word. Following these as git does is git's job. A
// comment may match too, which only costs a git call.
var configReachesOut = regexp.MustCompile(`(?i)include|(^|[^a-z0-9-])worktree([^a-z0-9-]|$)|` +
	`(excludes|attributes)file([^\n(]|\\\r?\n)*\(`)

// proofUID is the user whose repositories are proven; tests replace it.
var proofUID = os.Geteuid

// selfContainedConfigs reports whether no file of configs matches
// configReachesOut.
func selfContainedConfigs(configs []string) bool {
	return !slices.ContainsFunc(configs, func(c string) bool {
		b, err := readAtMost(c, provenConfigMax+1)
		return err != nil || len(b) > provenConfigMax || configReachesOut.Match(b)
	})
}

// readAtMost reads the first limit bytes of the file at path, which was a
// regular one: opened without waiting, should a FIFO have taken its place.
func readAtMost(path string, limit int64) ([]byte, error) {
	f, err := os.OpenFile(path, os.O_RDONLY|openNonblock, 0)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return io.ReadAll(io.LimitReader(f, limit))
}
