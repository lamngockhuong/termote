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
	// proofTimeout bounds one look at the files of a proof, which may lead to
	// a network mount that hangs. Past it git is asked, under its own timeout.
	proofTimeout = 2 * time.Second
	// proofMaxRunning caps the looks going on in one cache, so those that
	// hang do not pile up; with none left git is asked.
	proofMaxRunning = 16
)

// provenCache keeps, per directory, an answer of git and the proof it was
// given under. Errors are never kept.
type provenCache[V any] struct {
	mu      sync.Mutex
	entries map[string]provenEntry[V]
	// looking holds the directories whose files are being looked at, one
	// that hung included until it returns.
	looking map[string]bool
	settle  time.Duration
	timeout time.Duration
	now     func() time.Time
	prove   func(dir string) (rootProof, bool) // proveRoot; tests replace it
}

type provenEntry[V any] struct {
	val V
	sum [sha256.Size]byte
	at  time.Time
}

func newProvenCache[V any]() *provenCache[V] {
	return &provenCache[V]{entries: map[string]provenEntry[V]{}, looking: map[string]bool{},
		settle: provenSettle, timeout: proofTimeout, now: time.Now, prove: proveRoot}
}

// look runs look, which reads files for dir, for at most c.timeout. It is
// false when look is, when it takes longer (a blocked stat cannot be
// cancelled: it is left to end on its own), while an earlier one for dir
// still runs, and when proofMaxRunning do.
func (c *provenCache[V]) look(dir string, look func() (rootProof, bool)) (rootProof, bool) {
	c.mu.Lock()
	if c.looking[dir] || len(c.looking) >= proofMaxRunning {
		c.mu.Unlock()
		return rootProof{}, false
	}
	c.looking[dir] = true
	c.mu.Unlock()
	type result struct {
		p  rootProof
		ok bool
	}
	done := make(chan result, 1)
	go func() {
		var r result
		defer func() {
			c.mu.Lock()
			delete(c.looking, dir)
			c.mu.Unlock()
			done <- r
		}()
		r.p, r.ok = look()
	}()
	t := time.NewTimer(c.timeout)
	defer t.Stop()
	select {
	case r := <-done:
		return r.p, r.ok
	case <-t.C:
		return rootProof{}, false
	}
}

// do returns what load last answered for dir while dir's proof is the same,
// else load's answer now. dir is absolute and resolved. fits reports whether
// an answer is the one the proof is about; another is not kept. load runs
// outside the lock: callers asking for one dir at once may each run it.
func (c *provenCache[V]) do(dir string, load func() (V, error), fits func(V, rootProof) bool) (V, error) {
	asked := c.now()
	proof, ok := c.look(dir, func() (rootProof, bool) { return c.prove(dir) })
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
	settled := asked.Add(-c.settle)
	if !proof.changed.Before(settled) || !fits(v, proof) {
		return v, nil
	}
	// The same proof after git ran and the configs were read: both saw the
	// files it describes. A directory moved away and back meanwhile is the
	// same one, and only its ctime tells.
	again, ok := c.look(dir, func() (rootProof, bool) {
		if !selfContainedConfigs(proof.configs) {
			return rootProof{}, false
		}
		return c.prove(dir)
	})
	if !ok || again.sum != proof.sum || !again.dirsChanged.Before(settled) {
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
	// dirsChanged is the latest ctime among the directories. It is not in
	// sum: a git dir's moves with every index write.
	dirsChanged time.Time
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
// A file is described with its ctime. A directory's is only noted apart
// (dirsChanged), as what counts inside is looked at by name.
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
			if id.ctime.After(p.dirsChanged) {
				p.dirsChanged = id.ctime
			}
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
	// addLinks describes every link on the way to path (absolute), which
	// need not exist.
	addLinks := func(path string) bool {
		at, rest, links := "/", strings.Split(path, "/"), 0
		for len(rest) > 0 {
			name := rest[0]
			rest = rest[1:]
			next := filepath.Join(at, name) // at holds no link: ".." is its parent
			fi, err := os.Lstat(next)
			if errors.Is(err, os.ErrNotExist) {
				return true
			}
			if err != nil {
				return false
			}
			if fi.Mode()&os.ModeSymlink == 0 {
				at = next
				continue
			}
			id, ok := fileIdentOf(fi)
			to, err := os.Readlink(next)
			if links++; !ok || err != nil || links > 40 {
				return false
			}
			fmt.Fprintf(h, "%q -> %q %d %d %d\n", next, to, id.dev, id.ino, id.ctime.UnixNano())
			if id.ctime.After(p.changed) {
				p.changed = id.ctime
			}
			if filepath.IsAbs(to) {
				at = "/"
			}
			rest = append(strings.Split(to, "/"), rest...)
		}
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
		// Followed: a dotfiles manager links ~/.gitconfig or a folder above
		// it. The links are described as well as the file, so one moved to
		// another file shows, even once it is moved back.
		if !addLinks(c) {
			return p, false
		}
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

// readAtMost reads the first limit bytes of the regular file at path. Opened
// without waiting and checked once open: a FIFO may have taken its place
// since the caller's stat, and reading one waits for its writer.
func readAtMost(path string, limit int64) ([]byte, error) {
	f, err := os.OpenFile(path, os.O_RDONLY|openNonblock, 0)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	if fi, err := f.Stat(); err != nil || !fi.Mode().IsRegular() {
		return nil, errors.New("not a regular file")
	}
	return io.ReadAll(io.LimitReader(f, limit))
}
