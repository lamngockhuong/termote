package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// gateCacheRow is one cache as `gate caches` prints it.
type gateCacheRow struct {
	Name string `json:"name"`
	// Path is the folder, or the address of a container engine.
	Path string `json:"path"`
	// Size is null when it is not known, and Missing says why. AtLeast: not
	// all was measured.
	Size    *uint64 `json:"size"`
	Missing string  `json:"missing,omitempty"`
	AtLeast bool    `json:"atLeast"`
	// Command cleans it; empty for one Termote only measures.
	Command string `json:"command"`
	// CanClean: `gate caches clean` offers it. Why says why not.
	CanClean bool   `json:"canClean"`
	Why      string `json:"why,omitempty"`
	Note     string `json:"note,omitempty"`
}

func cacheRow(f foundCache) gateCacheRow {
	r := gateCacheRow{Name: f.name, Path: plainText(f.place()), Command: plainText(f.command()), CanClean: f.can, Why: plainText(f.why), Note: f.note}
	if f.unsized != nil {
		r.Missing = gateMissCode(f.unsized)
	} else {
		r.Size, r.AtLeast = &f.size.bytes, f.size.atLeast
	}
	return r
}

func cacheRows(list []foundCache) []gateCacheRow {
	out := []gateCacheRow{}
	for _, f := range list {
		out = append(out, cacheRow(f))
	}
	return out
}

func (r gateCacheRow) sizeText() string {
	switch {
	case r.Size == nil:
		return "size " + gateMissing(r.Missing)
	case r.AtLeast:
		return "at least " + gateSize(*r.Size).String()
	}
	return gateSize(*r.Size).String()
}

// cacheLine is a row in one line.
func cacheLine(r gateCacheRow) string {
	text := fmt.Sprintf("%-10s  %-16s", r.Name, r.sizeText())
	if r.Path != "" {
		text += "  " + r.Path
	}
	if r.Command != "" {
		text += "  (" + r.Command + ")"
	}
	return plainText(strings.TrimRight(text, " "))
}

// cmdGateCaches shows the caches, or cleans the ones the user agrees to.
func (c *cli) cmdGateCaches(args []string) error {
	fs := c.newFlagSet("gate caches")
	asJSON := fs.Bool("json", false, "print JSON")
	pos, err := parseArgs(fs, args)
	if err != nil {
		return flagErr(err)
	}
	if len(pos) > 0 && pos[0] == "clean" && !*asJSON {
		return c.cleanCaches(pos[1:])
	}
	if len(pos) > 0 {
		return usageError("%s", gateUsage)
	}
	found := c.findCaches(context.Background(), gateCaches)
	rows := cacheRows(found)
	if *asJSON {
		return c.printGateJSON(map[string]any{"caches": rows})
	}
	if len(rows) == 0 {
		c.infof("No cache of a known tool was found")
		return nil
	}
	can := false
	for _, r := range rows {
		fmt.Fprintln(c.out, cacheLine(r))
		if r.Why != "" {
			fmt.Fprintf(c.out, "%12s%s\n", "", plainText(r.Why))
		}
		can = can || r.CanClean
	}
	if can {
		c.infof("To clean them, one question for each: termote gate caches clean [<name>...]")
	}
	return nil
}

// cleanCaches asks about each cache of names, or about every one that can be
// cleaned, and has its tool clean it at once.
func (c *cli) cleanCaches(names []string) error {
	list := []gateCache{}
	for _, n := range names {
		g, ok := gateCacheNamed(n)
		if !ok {
			var known []string
			for _, g := range gateCaches {
				known = append(known, g.name)
			}
			return usageError("%s is not a cache Termote knows: %s", plainText(n), strings.Join(known, ", "))
		}
		if !slices.ContainsFunc(list, func(x gateCache) bool { return x.name == n }) {
			list = append(list, g)
		}
	}
	if len(list) == 0 {
		list = gateCaches
	}
	ctx := context.Background()
	// Whoever answers must see the question. There is no option instead: an
	// agent has the user run it, also one that has a terminal of its own.
	agent := gateAgent(c.getenv) != ""
	if !c.interactive || !c.outTTY || agent {
		for _, f := range c.findCaches(ctx, list) {
			if r := cacheRow(f); r.CanClean {
				fmt.Fprintln(c.out, cacheLine(r))
			}
		}
		if agent {
			return usageError("this shell belongs to a coding agent, and only its user may answer; nothing was cleaned. Run it in a terminal of your own, or the command shown beside a cache")
		}
		return usageError("cleaning asks before each cache, so it needs a terminal; nothing was cleaned. Run it yourself in one, or the command shown beside a cache")
	}
	if err := c.gateFree(); err != nil {
		return err
	}
	c.infof("Measuring the caches...")
	found := c.findCaches(ctx, list)
	failed, asked := false, false
	for _, n := range names {
		if !slices.ContainsFunc(found, func(f foundCache) bool { return f.name == n }) {
			c.infof("%s: nothing to clean", n)
		}
	}
	for _, f := range found {
		if !f.can {
			if len(names) > 0 {
				failed = true
				c.warnf("%s is not cleaned here: %s", f.name, plainText(f.why))
				if cmd := f.command(); cmd != "" {
					fmt.Fprintf(c.out, "  Its command: %s\n", cmd)
				}
			}
			continue
		}
		asked = true
		yes, err := c.askClean(f)
		if err != nil {
			fmt.Fprintln(c.out)
			return errors.New("no answer: nothing more is cleaned")
		}
		if !yes {
			continue
		}
		if err := c.cleanCache(f); err != nil {
			failed = true
			c.warnf("%s: %s", f.name, plainText(err.Error()))
		}
	}
	if failed {
		return &exitError{code: 1}
	}
	if !asked {
		c.infof("Nothing to clean")
	}
	return nil
}

// askClean shows what would run on what, and asks. An answer cut short is an
// error, whatever it began with.
func (c *cli) askClean(f foundCache) (bool, error) {
	r := cacheRow(f)
	fmt.Fprintf(c.out, "\n%s: %s\n", r.Name, r.sizeText())
	line := func(name, text string) {
		if text != "" {
			fmt.Fprintf(c.out, "  %-9s%s\n", name, plainText(text))
		}
	}
	where := "Folder"
	if f.target.engine != "" {
		where = "Engine"
	}
	line(where, r.Path)
	line("Program", f.exe)
	line("Command", r.Command)
	line("Note", f.note)
	line("Check", "nothing else uses it: only commands in termote gate's queue are seen, not other builds")
	// Typed before this question was there is not its answer, also when it
	// was read together with the last one.
	dropTyped(os.Stdin)
	_, _ = c.in.Discard(c.in.Buffered())
	fmt.Fprint(c.out, "Run it? [y/N]: ")
	answer, err := c.in.ReadString('\n')
	if err != nil {
		return false, err
	}
	answer = strings.ToLower(strings.TrimSpace(answer))
	return answer == "y" || answer == "yes", nil
}

var (
	errCleanWhileUsed = errors.New("a command is running through termote gate, and cleaning a cache can break it; try again when it has ended")
	errCacheChanged   = errors.New("its program or its place is no longer what the question said; nothing was run")
)

// gateFree refuses while a command runs through the gate.
func (c *cli) gateFree() error {
	free, err := c.holdGate()
	if err == nil {
		free()
	}
	return err
}

// holdGate keeps new commands from starting through the gate.
func (c *cli) holdGate() (free func(), err error) {
	d, err := c.makeGateDir()
	if err != nil {
		return nil, fmt.Errorf("cannot use %s: %w", c.gateDir(), err)
	}
	at, _ := gateTry(context.Background(), machineLooks, "this directory", func() (string, error) {
		dir, err := os.Getwd()
		return gateWorktree(dir), err
	})
	free, err = d.takeAll("cache cleanup", at, "")
	if errors.Is(err, errGateInUse) {
		return nil, errCleanWhileUsed
	}
	return free, err
}

// cleanCache runs the command the user agreed to, if it would still do what
// the question said.
func (c *cli) cleanCache(f foundCache) error {
	free, err := c.holdGate()
	if err != nil {
		return err
	}
	defer free()
	if err := c.sameProgram(f); err != nil { // measuring an engine's cache runs it
		return err
	}
	// Measured first: between the last look at the place and the command
	// there must be nothing slow.
	before, spaceBefore := c.cleanedSize(f), cacheVolumeFree(f)
	now, _, err := c.lookForCache(context.Background(), f.gateCache)
	if err != nil {
		return lookedAgain(err)
	}
	if !now.can || !now.target.same(f.target) {
		return errCacheChanged
	}
	if err := c.sameProgram(f); err != nil { // it was asked since it was looked at
		return err
	}
	cmd := cacheCommand(context.Background(), f.exe, f.clean, c.home)
	cmd.Env = append(c.cacheEnv(nil), f.target.vars...)
	cmd.Stdout, cmd.Stderr = c.out, c.errOut // no input: the question was asked
	failed := cmd.Run()
	var after *uint64
	text := "how much was freed is not known"
	if f.target.engine != "" && c.sameProgram(f) != nil { // the size is asked of it
		text = "how much was freed was not asked, as its program may be another one now"
	} else {
		after = c.cleanedSize(f)
	}
	spaceAfter := cacheVolumeFree(f)
	freed := func(before, after uint64) string {
		return "about " + gateSize(max(before, after)-after).String()
	}
	switch {
	case before != nil && after != nil:
		text = freed(*before, *after) + " freed"
	case spaceBefore != nil && spaceAfter != nil:
		// Too large to measure whole: other programs count in this one.
		text = "the disk has " + freed(*spaceAfter, *spaceBefore) + " more free space"
	}
	if failed != nil {
		return fmt.Errorf("not cleaned, or only in part: %s ended with an error (%v); %s", f.command(), failed, text)
	}
	c.infof("%s: %s", f.name, text)
	return nil
}

func lookedAgain(err error) error {
	return fmt.Errorf("looking at it again gave %w; nothing was run", err)
}

// sameProgram gives errCacheChanged unless the program of f, with all it runs,
// is the one that the question showed.
func (c *cli) sameProgram(f foundCache) error {
	ctx, cancel := context.WithTimeout(context.Background(), gateCacheWait)
	defer cancel()
	same, err := gateTry(context.Background(), cacheLooks, "program "+f.name, func() (bool, error) {
		exe, stamp, err := c.cacheTool(ctx, f.tools)
		return err == nil && stamp != "" && exe == f.exe && stamp == f.stamp, nil
	})
	if err != nil {
		return lookedAgain(err)
	}
	if !same {
		return errCacheChanged
	}
	return nil
}

// cleanedSize is what deleting everything the command may touch would free,
// nil when that is not known in full.
func (c *cli) cleanedSize(f foundCache) *uint64 {
	ctx, cancel := context.WithTimeout(context.Background(), gateCacheWait)
	defer cancel()
	f.target.dirs = append(slices.Clone(f.target.dirs), f.target.also...)
	size, err := c.cacheSizeOf(ctx, f)
	if err != nil || size.atLeast { // not 0: not known
		return nil
	}
	return &size.sole
}

// cacheVolumeFree is the free space where the cache is.
func cacheVolumeFree(f foundCache) *uint64 {
	if f.target.engine != "" {
		return nil
	}
	for _, dir := range f.target.dirs {
		d, err := gateTry(context.Background(), machineLooks, "volume "+dir, func() (diskStats, error) {
			// The tool may have deleted the folder. One that is a mount
			// point stays, so its parent is on the same filesystem.
			at := dir
			for noFolder(at) && filepath.Dir(at) != at {
				at = filepath.Dir(at)
			}
			return diskStatsOf(at, "")
		})
		if err == nil {
			return &d.Free
		}
	}
	return nil
}
