package main

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// errCacheRuns means that Termote cannot tell what would run a tool.
var errCacheRuns = errors.New("what runs its program cannot be told")

// errCacheRunsProject means that a tool would run a program of a project.
type errCacheRunsProject struct{ path, why string }

func (e errCacheRunsProject) Error() string {
	return "its program can run " + e.path + ", which is " + e.why
}

// errCacheRunsUnsure means that Termote cannot tell what would run a program
// that the tool may run.
type errCacheRunsUnsure struct{ path string }

func (e errCacheRunsUnsure) Error() string {
	return "its program can run " + e.path + ", and what runs that one cannot be told"
}

const (
	maxCacheScript = 1 << 20 // the longest launcher read
	maxCacheRuns   = 5       // how many scripts may be the interpreter of one another; the system allows no more
)

// cacheRuns follows what a tool of a cache runs: the interpreter its first
// line names and, for a launcher that a shell or cmd.exe runs, each program
// its text may mean. One found in PATH may be a link into a project although
// its folder is in none.
type cacheRuns struct {
	c      *cli
	ctx    context.Context
	dirs   []string          // where the tool will find programs
	inPath map[string]string // what find found there
	seen   map[string]bool
	stamps []string // of each program followed
}

// programRuns checks what the program at path runs. The stamp changes with any
// of these programs.
func (c *cli) programRuns(ctx context.Context, path string) (stamp string, err error) {
	r := &cacheRuns{c: c, ctx: ctx, dirs: filepath.SplitList(c.cachePath()), inPath: map[string]string{}, seen: map[string]bool{path: true}}
	if c.goos == "windows" {
		r.dirs = append([]string{c.home}, r.dirs...) // cmd.exe looks in the current folder first
	}
	err = r.follow(path, maxCacheRuns)
	return strings.Join(r.stamps, "\n"), err
}

func (r *cacheRuns) follow(path string, left int) error {
	r.stamps = append(r.stamps, fileStamp(path))
	if left == 0 {
		return errCacheRuns
	}
	if ext := strings.ToLower(filepath.Ext(path)); r.c.goos == "windows" && !slices.Contains([]string{".cmd", ".bat", ".vbs", ".wsf"}, ext) {
		return nil // a first line means nothing there: npm.cmd names scripts for node
	}
	text, err := scriptText(path)
	if err != nil {
		return errCacheRuns
	}
	if r.c.goos == "windows" && text == "" {
		return errCacheRuns // in UTF-16, which Windows runs too
	}
	first, ok := strings.CutPrefix(text, "#!")
	if !ok || isBatchFile(path) {
		return r.words(path, text) // a shell runs one without a first line too
	}
	first, _, _ = strings.Cut(first, "\n")
	programs, err := r.interpreters(first)
	if err != nil {
		return err
	}
	for _, p := range programs {
		if err := r.use(p, left); err != nil {
			return err
		}
	}
	// The interpreter may only start a shell: nice sh.
	if !slices.ContainsFunc(append(programs, strings.Fields(first)...), r.shell) {
		text = first // what it hands to the interpreter
	}
	return r.words(path, text)
}

// shell reports whether name, a path or one in PATH, is a shell.
func (r *cacheRuns) shell(name string) bool {
	return isCacheShell(name) || programName.MatchString(name) && isCacheShell(r.find(name))
}

// cacheShell matches a shell's name, also with a version: zsh-5.9, ksh93. That
// of another program costs only a longer look.
var cacheShell = regexp.MustCompile(`^(\w*sh|busybox)([-.]?\d\S*|[-.]static)?$`)

// isCacheShell reports whether the program at path is a shell, by its name or
// by that of the file it is a link to.
func isCacheShell(path string) bool {
	real, _ := filepath.EvalSymlinks(path)
	return cacheShell.MatchString(filepath.Base(path)) || cacheShell.MatchString(filepath.Base(real))
}

// use checks the program at path, which another one runs.
func (r *cacheRuns) use(path string, left int) error {
	if err := r.noProject(path); err != nil {
		return err
	}
	return r.follow(path, left-1)
}

func (r *cacheRuns) noProject(path string) error {
	why := r.c.projectProgram(path)
	if real, err := filepath.EvalSymlinks(path); err == nil {
		why = cmp.Or(why, r.c.projectProgram(real))
	}
	if why != "" {
		return errCacheRunsProject{path, why}
	}
	return nil
}

// scriptText is the text of the script at path, "" of another program. Of one
// longer than maxCacheScript it is only a part, which words refuses.
func scriptText(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	head := make([]byte, 512)
	n, _ := io.ReadFull(f, head) // a read that fails fails again below
	if head = head[:n]; bytes.IndexByte(head, 0) >= 0 {
		return "", nil
	}
	b, err := io.ReadAll(io.LimitReader(f, maxCacheScript+1))
	return string(head) + string(b), err
}

// interpreters lists the programs the first line of a script names after its
// "#!": the interpreter, or env and the one env finds.
func (r *cacheRuns) interpreters(line string) ([]string, error) {
	line = strings.Trim(line, " \t")
	name, arg, _ := strings.Cut(strings.ReplaceAll(line, "\t", " "), " ")
	// The system cuts a long line. Quotes and the like mean something to env.
	if !filepath.IsAbs(name) || len(line) > 250 || strings.ContainsAny(line, "\\\"'$#\r") {
		return nil, errCacheRuns
	}
	exe, err := exec.LookPath(name)
	if err != nil {
		return nil, notFoundRun(name)
	}
	if filepath.Base(name) != "env" {
		return []string{exe}, nil
	}
	for _, split := range []string{"--split-string=", "--split-string ", "-S"} {
		if rest, ok := strings.CutPrefix(strings.TrimLeft(arg, " "), split); ok {
			arg = rest
			break
		}
	}
	for _, word := range strings.Fields(arg) {
		k, _, set := strings.Cut(word, "=")
		switch {
		case set && k != "PATH":
			continue
		case set, strings.HasPrefix(word, "-"), strings.Contains(word, "/") && !filepath.IsAbs(word):
			return nil, errCacheRuns
		}
		p := r.find(word)
		if filepath.IsAbs(word) {
			p, _ = exec.LookPath(word)
		}
		if p == "" {
			return nil, notFoundRun(word)
		}
		return []string{exe, p}, nil
	}
	return nil, errCacheRuns
}

func notFoundRun(name string) error {
	return fmt.Errorf("its program needs %s, which was not found", name)
}

// find is the program that name means in PATH, "" for none.
func (r *cacheRuns) find(name string) string {
	if p, ok := r.inPath[name]; ok {
		return p
	}
	r.inPath[name] = ""
	for _, dir := range r.dirs {
		if path, err := exec.LookPath(filepath.Join(dir, name)); err == nil {
			r.inPath[name] = path
			break
		}
	}
	return r.inPath[name]
}

var (
	// launcherQuoted matches what a launcher has in quotes: a path may hold
	// spaces.
	launcherQuoted = regexp.MustCompile(`"[^"\n]+"|'[^'\n]+'`)
	launcherWord   = regexp.MustCompile("[^\\s\"'`;|&()<>{}=$%,@]+")
	// launcherPath matches a whole path, whose folders may be named a@b.
	launcherPath = regexp.MustCompile("(?:[A-Za-z]:)?/[^\\s\"'`;|&()<>{}$]+")
	programName  = regexp.MustCompile(`^[\w.+-]*[A-Za-z][\w.+-]*$`)
	// batchFolder is the batch file's own folder; it ends in a backslash.
	batchFolder = strings.NewReplacer(`%~dp0`, "./", `%dp0%`, "./", `\`, "/")
)

// words checks each file that a word in the launcher at path may mean: one it
// names whole, a program in PATH, or one below the launcher's folder, whatever
// variable holds that. Which of them it runs is not worked out, so a word that
// only looks like one counts too. A file of a project refuses it, and so does a
// program whose own interpreter cannot be told or found. Each program is
// followed once, however deep.
func (r *cacheRuns) words(path, text string) error {
	if len(text) > maxCacheScript {
		return errCacheRuns
	}
	if r.c.goos == "windows" {
		text = batchFolder.Replace(text)
	}
	words := launcherWord.FindAllString(text, -1)
	words = append(words, launcherPath.FindAllString(text, -1)...)
	for _, q := range launcherQuoted.FindAllString(text, -1) {
		words = append(words, q[1:len(q)-1])
	}
	own := []string{filepath.Dir(path)}
	if real, err := filepath.EvalSymlinks(path); err == nil && filepath.Dir(real) != own[0] {
		own = append(own, filepath.Dir(real))
	}
	tried := map[string]bool{}
	for _, w := range words {
		if tried[w] {
			continue
		}
		tried[w] = true
		if r.ctx.Err() != nil {
			return fmt.Errorf("looking at what runs its program gave %w", errGateSlow)
		}
		var may []string
		if filepath.IsAbs(w) {
			may = append(may, w)
		}
		name := w[strings.LastIndexByte(w, '/')+1:]
		_, below, _ := strings.Cut(w, "/") // after a variable
		for _, dir := range own {
			may = append(may, filepath.Join(dir, name), filepath.Join(dir, below), filepath.Join(dir, w))
		}
		if programName.MatchString(name) {
			may = append(may, r.find(name))
		}
		for _, p := range may {
			if err := r.mayUse(p); err != nil {
				return err
			}
		}
	}
	return nil
}

// mayUse checks the file at path, if there is one, which a launcher may run or
// hand to an interpreter.
func (r *cacheRuns) mayUse(path string) error {
	if r.seen[path] {
		return nil
	}
	r.seen[path] = true
	exe, err := exec.LookPath(path)
	if err != nil {
		if fi, err := os.Stat(path); err != nil || !fi.Mode().IsRegular() {
			return nil
		}
		return r.noProject(path) // no stamp: it may be a log, which changes
	}
	if closedProgram(exe) {
		r.stamps = append(r.stamps, fileStamp(exe))
		return r.noProject(exe)
	}
	err = r.use(exe, maxCacheRuns)
	var project errCacheRunsProject
	var unsure errCacheRunsUnsure
	if err == nil || errors.As(err, &project) || errors.As(err, &unsure) || errors.Is(err, errGateSlow) {
		return err
	}
	return errCacheRunsUnsure{exe}
}

// closedProgram reports whether nobody but its owner may read the program at
// path although it is surely no script: some systems keep sudo so. Any other
// that cannot be read may be a script, whose interpreter the system starts.
func closedProgram(path string) bool {
	fi, err := os.Stat(path)
	if err != nil || fi.Mode()&(fs.ModeSetuid|fs.ModeSetgid) == 0 {
		return false
	}
	f, err := os.Open(path)
	if err == nil {
		f.Close()
	}
	return errors.Is(err, fs.ErrPermission)
}
