package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf16"
)

const gateUsage = `usage: termote gate [options] -- <command> [arguments]
       termote gate status [--fresh] [--caches] [--json] | --machine <label|id> [--json] | --all-machines [--json]
       termote gate watch [--interval <5s>] [--detach] [--notify] [--caches] [--idle-exit <30m>] | --stop
       termote gate caches [--json] | clean [<name>...]
       termote gate advise [--json]
       termote gate config [list | get <key> | set <key> <value> | unset <key>] [--project] [--json]
(see: termote help)`

// cmdGate runs a command once the machine has room for it. The command begins
// at the first --, before any flag is read: its own flags are never the gate's.
func (c *cli) cmdGate(args []string) error {
	if len(args) == 0 || args[0] != "status" && args[0] != "guard" {
		if err := refuseGateMachine(args); err != nil {
			return err
		}
	}
	if len(args) > 0 {
		switch args[0] {
		case "config":
			return c.cmdGateConfig(args[1:])
		case "status":
			return c.cmdGateStatus(args[1:])
		case "advise":
			return c.cmdGateAdvise(args[1:])
		case "watch":
			return c.cmdGateWatch(args[1:])
		case "caches":
			return c.cmdGateCaches(args[1:])
		case "guard", "held":
			// What the gate starts to run and watch the command; never by hand.
			run := runGateGuard
			if args[0] == "held" {
				run = runGateHeld
			}
			if code := run(args[1:]); code != 0 {
				return &exitError{code: code}
			}
			return nil
		}
	}
	i := slices.Index(args, "--")
	own := args
	var argv []string
	if i >= 0 {
		own, argv = args[:i], args[i+1:]
	}
	flags := map[string]string{}
	fs := c.newFlagSet("gate")
	for _, key := range []string{"maxWait", "runAnyway", "lowPriority", "pauseOnHold", "maxPause", "minFree"} {
		s, _ := gateSettingNamed(key)
		fs.Var(gateFlag{flags, key}, gateFlagName(key), s.help)
	}
	label := fs.String("label", "", "a name for the command")
	slots := fs.String("slots", "", "")
	if err := fs.Parse(own); err != nil {
		return flagErr(err)
	}
	if *slots != "" {
		return usageError("the number of slots is one for every command: termote gate config set slots <n>")
	}
	if fs.NArg() > 0 || len(argv) == 0 {
		return usageError("%s", gateUsage)
	}
	return c.runGate(argv, flags, gateGivenLabel(*label))
}

// gateFlag collects a flag's text for resolveGate, which checks it.
type gateFlag struct {
	into map[string]string
	key  string
}

func (f gateFlag) String() string     { return "" }
func (f gateFlag) Set(v string) error { f.into[f.key] = v; return nil }

// IsBoolFlag lets --run-anyway stand alone.
func (f gateFlag) IsBoolFlag() bool {
	return f.key == "runAnyway" || f.key == "lowPriority" || f.key == "pauseOnHold"
}

var _ flag.Value = gateFlag{}

func (c *cli) runGate(argv []string, flags map[string]string, label string) error {
	path, err := findGateCommand(argv[0])
	if err != nil {
		return err
	}
	if c.gateNested() {
		err := runNested(gateSpec{path: path, argv: argv, vars: os.Environ()})
		if ee := (*exitError)(nil); errors.As(err, &ee) {
			return err
		}
		_, err = gateStartError(argv[0], err)
		return err
	}
	dir, err := os.Getwd()
	if err != nil {
		return err
	}
	set, err := c.resolveGate(dir, flags)
	if err != nil {
		return err
	}
	c.gateNotes(set)
	if line := c.gateDir().takeNotice(context.Background(), gateWorktree(dir), time.Now()); line != "" {
		c.gatef("%s.", line)
	}
	code, err := c.newGateRun(set, path, argv, label, dir).run()
	if err != nil {
		return err
	}
	if code != 0 {
		return &exitError{code: code}
	}
	return nil
}

func (c *cli) gateNotes(set gateResolved) {
	for _, w := range set.warnings {
		c.gatef("%s.", w)
	}
	if len(set.tightened) > 0 {
		c.gatef("This project's %s sets: %s.", gateProjectConfig, strings.Join(set.tightened, ", "))
	}
}

// gateNested reports whether this gate runs inside a command another gate runs
// now. It then only runs its command: the outer one has the slot, and waiting
// for another would wait for itself.
func (c *cli) gateNested() bool {
	mark := c.getenv(gateEnvEntry)
	if pid, ok := strings.CutPrefix(mark, gateDirectMark); ok {
		n, err := strconv.Atoi(pid)
		return err == nil && gateHasAncestor(n)
	}
	if !gateIDForm.MatchString(mark) {
		return false
	}
	e, ok := c.gateDir().readEntry(mark, time.Now())
	return ok && e.hasCommand()
}

// cmdGateConfig shows and changes the settings.
func (c *cli) cmdGateConfig(args []string) error {
	fs := c.newFlagSet("gate config")
	project := fs.Bool("project", false, "the project's file")
	asJSON := fs.Bool("json", false, "print JSON")
	pos, err := parseArgs(fs, args)
	if err != nil {
		return flagErr(err)
	}
	if len(pos) == 0 {
		pos = []string{"list"}
	}
	want := map[string]int{"list": 1, "get": 2, "set": 3, "unset": 2}[pos[0]]
	if want == 0 || len(pos) != want {
		return usageError("%s", gateUsage)
	}
	var s gateSetting
	if want > 1 {
		var ok bool
		if s, ok = gateSettingNamed(pos[1]); !ok {
			return usageError("%s is not a setting (see: termote gate config list)", plainText(pos[1]))
		}
	}
	dir, err := os.Getwd()
	if err != nil {
		return err
	}
	root := ""
	if *project {
		if root = gateProjectRoot(dir); root == "" {
			return errors.New("this directory is not in a git repository")
		}
	}
	switch pos[0] {
	case "set":
		return c.changeGateConfig(root, *asJSON, s, &pos[2])
	case "unset":
		return c.changeGateConfig(root, *asJSON, s, nil)
	}
	return c.showGateConfig(dir, root, s.name, *asJSON)
}

// gateConfigRow is one setting as config list prints it.
type gateConfigRow struct {
	Key    string          `json:"key"`
	Value  json.RawMessage `json:"value"`
	Source string          `json:"source"`
	Help   string          `json:"help"`
	text   string
}

func (c *cli) showGateConfig(dir, root, only string, asJSON bool) error {
	set, err := c.resolveGate(dir, nil)
	if err != nil {
		return err
	}
	c.gateNotes(set)
	var file gateFile
	if root != "" {
		if file, err = readProjectGate(root); err != nil {
			return fmt.Errorf("%s: %w", gateProjectConfig, err)
		}
	}
	rows := []gateConfigRow{}
	for _, s := range gateSettings {
		if only != "" && s.name != only {
			continue
		}
		v, source := set.values[s.name], set.source[s.name]
		if root != "" {
			if _, ok := file[s.name]; !ok || s.userOnly {
				continue
			}
			if v, err = file.value(s); err != nil {
				continue // told above
			}
			if _, err := projectVolumes(root, v); err != nil {
				continue // told above
			}
			source = "project"
		}
		rows = append(rows, gateConfigRow{Key: s.name, Value: rawGateValue(v), Source: source, Help: s.help, text: plainText(formatGateValue(v))})
	}
	switch {
	case asJSON && only != "" && len(rows) == 1:
		return c.printGateJSON(rows[0])
	case asJSON && only == "":
		return c.printGateJSON(map[string]any{"settings": rows, "warnings": append([]string{}, set.warnings...)})
	case only != "" && len(rows) == 0:
		return fmt.Errorf("%s is not set in %s", only, gateProjectConfig)
	case only != "":
		fmt.Fprintln(c.out, rows[0].text)
		return nil
	}
	for _, r := range rows {
		fmt.Fprintf(c.out, "%-18s %-8s %-8s %s\n", r.Key, r.text, r.Source, r.Help)
	}
	return nil
}

func (c *cli) printGateJSON(v any) error {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	fmt.Fprintln(c.out, escapeHidden(string(b)))
	return nil
}

// escapeHidden writes the characters of a JSON text that a terminal hides or
// obeys as escapes: a folder's name is the repository's to choose.
func escapeHidden(text string) string {
	var out strings.Builder
	for _, r := range text {
		if r == '\n' || plainText(string(r)) == string(r) {
			out.WriteRune(r)
			continue
		}
		for _, u := range utf16.Encode([]rune{r}) {
			fmt.Fprintf(&out, `\u%04x`, u)
		}
	}
	return out.String()
}

// changeGateConfig sets s to value, or removes it without one, in the
// project's file (root) or the user's.
func (c *cli) changeGateConfig(root string, asJSON bool, s gateSetting, value *string) error {
	if root != "" && s.userOnly {
		return usageError("%s is yours only: a project may not set it", s.name)
	}
	var raw json.RawMessage
	if value != nil {
		v, err := s.parse(*value)
		if err == nil && root == "" {
			err = userVolumes(v)
		}
		if err == nil && root != "" && s.project != nil {
			err = s.project(v)
		}
		if err == nil && root != "" {
			_, err = projectVolumes(root, v)
		}
		if err != nil {
			return usageError("%s %v", s.name, err)
		}
		raw = rawGateValue(v)
	}
	where, _, err := c.saveGateSetting(root, s, raw)
	if err != nil {
		return err
	}
	if asJSON {
		return c.printGateJSON(map[string]any{"key": s.name, "value": raw, "file": where})
	}
	if raw == nil {
		c.infof("Removed %s from %s", s.name, where)
	} else {
		c.infof("Set %s to %s in %s", s.name, plainText(*value), where)
		if root != "" {
			if now, err := c.resolveGate(root, nil); err == nil && now.source[s.name] != "project" {
				c.infof("For you it stays %s: a project's setting counts only where it is the more careful one", plainText(formatGateValue(now.values[s.name])))
			}
		}
	}
	return nil
}

// gateFileError is a settings file that could not be read; it was left as it is.
type gateFileError struct {
	where string
	err   error
}

func (e *gateFileError) Error() string { return e.where + ": " + e.err.Error() }
func (e *gateFileError) Unwrap() error { return e.err }

// saveGateSetting writes the checked value raw of s, or removes it when nil,
// into the project's file (root) or the user's, and leaves every other key as
// it is. The lock keeps two writers, the CLI and the server too, from losing
// each other's change. where is the file, was what it held of s before.
func (c *cli) saveGateSetting(root string, s gateSetting, raw json.RawMessage) (where string, was json.RawMessage, err error) {
	where, read, write := c.gateConfigFile(), c.readUserGate, c.writeUserGate
	if root != "" {
		where = filepath.Join(root, filepath.FromSlash(gateProjectConfig))
		read = func() (gateFile, error) { return readProjectGate(root) }
		write = func(f gateFile) error { return writeProjectGate(root, f) }
	}
	if err := os.MkdirAll(c.configDir(), 0o700); err != nil {
		return where, nil, err
	}
	unlock, err := lockStateFile(filepath.Join(c.configDir(), "gate.lock"), 5*time.Second)
	if err != nil {
		return where, nil, err
	}
	defer unlock()
	file, err := read()
	if err != nil {
		return where, nil, &gateFileError{where, err}
	}
	if file == nil {
		file = gateFile{}
	}
	was = file[s.name]
	if raw == nil {
		delete(file, s.name)
	} else {
		file[s.name] = raw
	}
	// A larger one would be refused, whole, at every read.
	if len(encodeGateFile(file)) > gateMaxFile {
		return where, was, fmt.Errorf("%s: not changed, as it would be larger than 64 KB", where)
	}
	if err := write(file); err != nil {
		return where, was, fmt.Errorf("%s: %w", where, err)
	}
	return where, was, nil
}
