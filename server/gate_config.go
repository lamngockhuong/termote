package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
)

// The gate's settings. A flag comes first, then a TERMOTE_GATE_* variable;
// under them, the tighter of the user's file (<config dir>/gate.json, else the
// default) and the project's (.termote/gate.json in the nearest parent that
// holds a .git). A project file is somebody else's input: it can only make its
// own commands wait more carefully, never less, and nothing it writes is
// printed but values Termote parsed.

// gateSize is a byte count, written 10GB (1 GB = 1024 MB).
type gateSize uint64

// gateVolumeFloor is a free-space floor for the filesystem holding Path.
type gateVolumeFloor struct {
	Path    string
	MinFree gateSize
	// Project: a project's file named it, so it only raises a floor.
	Project bool
}

type gateConfig struct {
	Slots                            int
	MaxWait, MaxPause                time.Duration
	RunAnyway, PauseOnHold           bool
	LowPriority                      string // auto, on, off
	CPUThrottle, CPUHold             float64
	MemoryThrottle, MemoryHold       float64
	DiskThrottle, DiskHold           float64
	LatencyThrottle, LatencyHold     float64 // milliseconds
	PSIMemoryThrottle, PSIMemoryHold float64
	PSIIOThrottle, PSIIOHold         float64
	PSICPUThrottle                   float64
	MinFree, HardFree                gateSize
	Volumes                          []gateVolumeFloor
}

const (
	gateMaxSlots      = 16
	gateMaxFile       = 64 << 10
	gateEnvPrefix     = "TERMOTE_GATE_"
	gateProjectDir    = ".termote"
	gateConfigName    = "gate.json"
	gateProjectConfig = gateProjectDir + "/" + gateConfigName
)

// gateSetting describes one key. parse returns the checked value; tighter
// picks the more careful of two; project refuses a value a project file may
// not set (nil: any). own is the default of one that follows the machine.
type gateSetting struct {
	name, def, help string
	own             func() any
	userOnly        bool
	parse           func(string) (any, error)
	format          func(any) string
	tighter         func(a, b any) any
	project         func(any) error
	set             func(*gateConfig, any)
}

var gateSettings = []gateSetting{
	{name: "slots", own: func() any { return gateDefaultSlots() }, userOnly: true,
		help:  "commands running at once, 1 to 16; from this machine's CPUs and memory unless set",
		parse: parseGateInt(1, gateMaxSlots), format: formatGateValue,
		set: func(c *gateConfig, v any) { c.Slots = v.(int) }},
	gateDuration("maxWait", "10m", "longest wait for a slot and for the machine", 0, 24*time.Hour, false, time.Minute,
		func(c *gateConfig) *time.Duration { return &c.MaxWait }),
	{name: "runAnyway", def: "false", help: "run once maxWait has passed, over the limit", userOnly: true,
		parse: parseGateBool, format: formatGateValue,
		set: func(c *gateConfig, v any) { c.RunAnyway = v.(bool) }},
	{name: "lowPriority", def: "auto", help: "auto, on or off", parse: parseGatePriority, format: formatGateValue,
		tighter: func(a, b any) any {
			order := []string{"off", "auto", "on"}
			if slices.Index(order, a.(string)) >= slices.Index(order, b.(string)) {
				return a
			}
			return b
		},
		set: func(c *gateConfig, v any) { c.LowPriority = v.(string) }},
	{name: "pauseOnHold", def: "false", help: "pause the command while the machine is overloaded",
		parse: parseGateBool, format: formatGateValue,
		tighter: func(a, b any) any { return a.(bool) || b.(bool) },
		set:     func(c *gateConfig, v any) { c.PauseOnHold = v.(bool) }},
	gateDuration("maxPause", "5m", "longest pause", time.Second, time.Hour, true, 0,
		func(c *gateConfig) *time.Duration { return &c.MaxPause }),
	gateLevel("cpuThrottle", "85", "CPU %, low priority", 100, 50, func(c *gateConfig) *float64 { return &c.CPUThrottle }),
	gateLevel("cpuHold", "95", "CPU %, wait", 100, 50, func(c *gateConfig) *float64 { return &c.CPUHold }),
	gateLevel("memoryThrottle", "85", "memory %, low priority", 100, 50, func(c *gateConfig) *float64 { return &c.MemoryThrottle }),
	gateLevel("memoryHold", "92", "memory %, wait", 100, 50, func(c *gateConfig) *float64 { return &c.MemoryHold }),
	gateLevel("diskThrottle", "75", "disk busy %, low priority", 100, 50, func(c *gateConfig) *float64 { return &c.DiskThrottle }),
	gateLevel("diskHold", "90", "disk busy %, wait", 100, 50, func(c *gateConfig) *float64 { return &c.DiskHold }),
	gateLevel("latencyThrottle", "50", "disk latency ms, low priority", 60000, 25, func(c *gateConfig) *float64 { return &c.LatencyThrottle }),
	gateLevel("latencyHold", "100", "disk latency ms, wait", 60000, 50, func(c *gateConfig) *float64 { return &c.LatencyHold }),
	gateLevel("psiMemoryThrottle", "5", "memory stall %, low priority (Linux)", 100, 2.5, func(c *gateConfig) *float64 { return &c.PSIMemoryThrottle }),
	gateLevel("psiMemoryHold", "15", "memory stall %, wait (Linux)", 100, 7.5, func(c *gateConfig) *float64 { return &c.PSIMemoryHold }),
	gateLevel("psiIoThrottle", "30", "I/O stall %, low priority (Linux)", 100, 15, func(c *gateConfig) *float64 { return &c.PSIIOThrottle }),
	gateLevel("psiIoHold", "60", "I/O stall %, wait (Linux)", 100, 30, func(c *gateConfig) *float64 { return &c.PSIIOHold }),
	gateLevel("psiCpuThrottle", "60", "CPU stall %, low priority (Linux)", 100, 30, func(c *gateConfig) *float64 { return &c.PSICPUThrottle }),
	gateBytes("minFree", "10GB", "free space, warn (at most a tenth of the disk)", func(c *gateConfig) *gateSize { return &c.MinFree }),
	gateBytes("hardFree", "2GB", "free space, refuse (at most a fiftieth of the disk)", func(c *gateConfig) *gateSize { return &c.HardFree }),
	{name: "volumes", help: "free space to warn at for other folders: <path>=<size>,...",
		parse: parseGateVolumes, format: formatGateValue,
		tighter: func(a, b any) any {
			return mergeFloors(append(slices.Clone(a.([]gateVolumeFloor)), b.([]gateVolumeFloor)...))
		},
		set: func(c *gateConfig, v any) { c.Volumes = v.([]gateVolumeFloor) }},
}

// gateLevel is a threshold: lower is tighter. A project may not go under
// least, so a strange repository cannot stop every command.
func gateLevel(name, def, help string, most, least float64, field func(*gateConfig) *float64) gateSetting {
	return gateSetting{name: name, def: def, help: help, format: formatGateValue,
		parse: func(s string) (any, error) {
			v, err := strconv.ParseFloat(s, 64)
			if err != nil || !(v > 0 && v <= most) {
				return nil, fmt.Errorf("must be a number over 0, at most %g", most)
			}
			return v, nil
		},
		project: func(v any) error {
			if v.(float64) < least {
				return fmt.Errorf("a project may not set it under %g", least)
			}
			return nil
		},
		tighter: func(a, b any) any { return min(a.(float64), b.(float64)) },
		set:     func(c *gateConfig, v any) { *field(c) = v.(float64) }}
}

func gateDuration(name, def, help string, least, most time.Duration, longer bool, projectLeast time.Duration, field func(*gateConfig) *time.Duration) gateSetting {
	return gateSetting{name: name, def: def, help: help, format: formatGateValue,
		parse: func(s string) (any, error) {
			d, err := time.ParseDuration(s)
			if err != nil || d < least || d > most {
				return nil, fmt.Errorf("must be a duration from %s to %s", formatGateValue(least), formatGateValue(most))
			}
			return d, nil
		},
		// A wait of 0 skips the look at the machine: a project may not ask it.
		project: func(v any) error {
			if v.(time.Duration) < projectLeast {
				return fmt.Errorf("a project may not set it under %s", formatGateValue(projectLeast))
			}
			return nil
		},
		tighter: func(a, b any) any {
			if longer {
				return max(a.(time.Duration), b.(time.Duration))
			}
			return min(a.(time.Duration), b.(time.Duration))
		},
		set: func(c *gateConfig, v any) { *field(c) = v.(time.Duration) }}
}

func gateBytes(name, def, help string, field func(*gateConfig) *gateSize) gateSetting {
	return gateSetting{name: name, def: def, help: help, format: formatGateValue,
		parse:   func(s string) (any, error) { return parseGateSize(s) },
		tighter: func(a, b any) any { return max(a.(gateSize), b.(gateSize)) },
		set:     func(c *gateConfig, v any) { *field(c) = v.(gateSize) }}
}

func parseGateInt(least, most int) func(string) (any, error) {
	return func(s string) (any, error) {
		n, err := strconv.Atoi(s)
		if err != nil || n < least || n > most {
			return nil, fmt.Errorf("must be a whole number from %d to %d", least, most)
		}
		return n, nil
	}
}

func parseGateBool(s string) (any, error) {
	b, err := strconv.ParseBool(s)
	if err != nil {
		return nil, errors.New("must be true or false")
	}
	return b, nil
}

func parseGatePriority(s string) (any, error) {
	switch s {
	case "auto", "on", "off":
		return s, nil
	case "true":
		return "on", nil
	case "false":
		return "off", nil
	}
	return nil, errors.New("must be auto, on or off")
}

var gateUnits = []struct {
	name string
	size float64
}{{"TB", 1 << 40}, {"GB", 1 << 30}, {"MB", 1 << 20}, {"KB", 1 << 10}, {"B", 1}}

func parseGateSize(s string) (gateSize, error) {
	bad := errors.New("must be a size such as 10GB or 500MB")
	num, unit := strings.ToUpper(strings.TrimSpace(s)), 1.0
	for _, u := range gateUnits {
		if n, ok := strings.CutSuffix(num, u.name); ok {
			num, unit = strings.TrimSpace(n), u.size
			break
		}
	}
	v, err := strconv.ParseFloat(num, 64)
	if err != nil || !(v >= 0 && v*unit <= 1<<50) {
		return 0, bad
	}
	return gateSize(math.Round(v * unit)), nil
}

func (n gateSize) String() string {
	for _, u := range gateUnits {
		if v := float64(n) / u.size; v >= 1 {
			return strconv.FormatFloat(round1(v), 'f', -1, 64) + u.name
		}
	}
	return "0B"
}

// exact is the size as a setting is saved: String may round.
func (n gateSize) exact() string {
	if v, err := parseGateSize(n.String()); err == nil && v == n {
		return n.String()
	}
	return strconv.FormatUint(uint64(n), 10) + "B"
}

// parseGateVolumes reads "<path>=<size>,...". A path cannot hold a comma here;
// one that does goes into the file by hand.
func parseGateVolumes(s string) (any, error) {
	out := []gateVolumeFloor{}
	for _, part := range strings.Split(s, ",") {
		if part = strings.TrimSpace(part); part == "" {
			continue
		}
		i := strings.LastIndex(part, "=")
		if i < 1 {
			return nil, errors.New("must be <path>=<size>,...")
		}
		size, err := parseGateSize(part[i+1:])
		if err != nil {
			return nil, err
		}
		out = append(out, gateVolumeFloor{Path: part[:i], MinFree: size})
	}
	return mergeFloors(out), nil
}

// mergeFloors keeps one floor for each folder, the strictest. It stays the
// user's own when the user named the folder too, unless with 0, which sets none:
// a project's floor would else replace the user's general one.
func mergeFloors(list []gateVolumeFloor) []gateVolumeFloor {
	out, at := []gateVolumeFloor{}, map[string]int{}
	for _, e := range list {
		i, ok := at[e.Path]
		if !ok {
			at[e.Path] = len(out)
			out = append(out, e)
			continue
		}
		raises := func(v gateVolumeFloor) bool { return v.Project || v.MinFree == 0 }
		out[i].Project = raises(out[i]) && raises(e)
		out[i].MinFree = max(out[i].MinFree, e.MinFree)
	}
	return out
}

func formatGateValue(v any) string {
	switch v := v.(type) {
	case time.Duration:
		s := v.String()
		if strings.HasSuffix(s, "m0s") {
			s = strings.TrimSuffix(s, "0s")
		}
		if strings.HasSuffix(s, "h0m") {
			s = strings.TrimSuffix(s, "0m")
		}
		return s
	case float64:
		return strconv.FormatFloat(v, 'f', -1, 64)
	case gateSize:
		return v.exact()
	case []gateVolumeFloor:
		var parts []string
		for _, x := range v {
			parts = append(parts, x.Path+"="+x.MinFree.exact())
		}
		return strings.Join(parts, ",")
	}
	return fmt.Sprint(v)
}

// initial is the value of a setting nobody set.
func (s gateSetting) initial() any {
	switch {
	case s.own != nil:
		return s.own()
	case s.def == "":
		return []gateVolumeFloor{}
	}
	v, _ := s.parse(s.def)
	return v
}

func gateSettingNamed(name string) (gateSetting, bool) {
	i := slices.IndexFunc(gateSettings, func(s gateSetting) bool { return s.name == name })
	if i < 0 {
		return gateSetting{}, false
	}
	return gateSettings[i], true
}

// gateEnvName is the variable of a setting: maxWait is TERMOTE_GATE_MAX_WAIT.
func gateEnvName(key string) string {
	var b strings.Builder
	b.WriteString(gateEnvPrefix)
	for _, r := range key {
		if unicode.IsUpper(r) {
			b.WriteByte('_')
		}
		b.WriteRune(unicode.ToUpper(r))
	}
	return b.String()
}

// gateFile is a settings file as written: raw values by key.
type gateFile map[string]json.RawMessage

func decodeGateFile(b []byte) (gateFile, error) {
	if len(b) > gateMaxFile {
		return nil, errors.New("larger than 64 KB")
	}
	var f gateFile
	d := json.NewDecoder(bytes.NewReader(b))
	if err := d.Decode(&f); err != nil {
		return nil, errors.New("not a JSON object of settings")
	}
	if _, err := d.Token(); !errors.Is(err, io.EOF) {
		return nil, errors.New("holds more than one JSON value")
	}
	return f, nil
}

// value parses the file's value of a setting: a string, a number or a boolean,
// or for volumes an object of sizes by path.
func (f gateFile) value(s gateSetting) (any, error) {
	raw := bytes.TrimSpace(f[s.name])
	if s.name == "volumes" {
		var m map[string]string
		if json.Unmarshal(raw, &m) != nil {
			return nil, errors.New(`must be {"<path>": "<size>"}`)
		}
		out := []gateVolumeFloor{}
		for path, size := range m {
			n, err := parseGateSize(size)
			if err != nil {
				return nil, err
			}
			out = append(out, gateVolumeFloor{Path: path, MinFree: n})
		}
		slices.SortFunc(out, func(a, b gateVolumeFloor) int { return strings.Compare(a.Path, b.Path) })
		return out, nil
	}
	var text string
	if json.Unmarshal(raw, &text) != nil {
		text = string(raw)
	}
	return s.parse(text)
}

// rawGateValue is a parsed value as the file holds it.
func rawGateValue(v any) json.RawMessage {
	var x any = formatGateValue(v)
	switch v := v.(type) {
	case int, bool, float64:
		x = v
	case []gateVolumeFloor:
		m := map[string]string{}
		for _, e := range v {
			m[e.Path] = e.MinFree.exact()
		}
		x = m
	}
	b, _ := json.Marshal(x)
	return b
}

// gateResolved is the settings a command runs with.
type gateResolved struct {
	cfg    gateConfig
	values map[string]any
	// source of each value: flag, env, project, user or default.
	source map[string]string
	// warnings name a file or a variable and a key; tightened lists what the
	// project's file changed. Both are lines for stderr.
	warnings, tightened []string
	// userErr: the user's own file could not be read, and none of it counts.
	userErr error
}

// gateConfigFile is the user's settings file.
func (c *cli) gateConfigFile() string { return filepath.Join(c.configDir(), gateConfigName) }

// resolveGate works out the settings for a command run in dir. flags holds the
// values given on the command line, by key.
func (c *cli) resolveGate(dir string, flags map[string]string) (gateResolved, error) {
	r := gateResolved{values: map[string]any{}, source: map[string]string{}}
	warn := func(where, key string, err error) {
		if key != "" {
			key = ": " + key
		}
		r.warnings = append(r.warnings, fmt.Sprintf("%s%s: %v; ignored", where, key, err))
	}
	user, err := c.readUserGate()
	if r.userErr = err; err != nil {
		warn(c.gateConfigFile(), "", err)
	}
	for _, key := range gateFileKeys(user) {
		if _, ok := gateSettingNamed(key); !ok {
			warn(c.gateConfigFile(), plainText(key), errors.New("not a setting"))
		}
	}
	root := gateProjectRoot(dir)
	project, err := readProjectGate(root)
	if err != nil {
		warn(gateProjectConfig, "", err)
	}
	for _, key := range gateFileKeys(project) {
		// The name of an unknown key is the repository's own text.
		if s, ok := gateSettingNamed(key); !ok {
			warn(gateProjectConfig, "", errors.New("holds a name that is not a setting"))
		} else if s.userOnly {
			warn(gateProjectConfig, key, errors.New("only your own settings may set it"))
		}
	}
	own := map[string]any{} // each value before the project's
	ownSource := map[string]string{}
	for _, s := range gateSettings {
		v, src := s.initial(), "default"
		if _, ok := user[s.name]; ok {
			if x, err := user.value(s); err != nil {
				warn(c.gateConfigFile(), s.name, err)
			} else if err := userVolumes(x); err != nil {
				warn(c.gateConfigFile(), s.name, err)
			} else {
				v, src = x, "user"
			}
		}
		own[s.name], ownSource[s.name] = v, src
		if _, ok := project[s.name]; ok && !s.userOnly {
			x, err := project.value(s)
			if err == nil && s.project != nil {
				err = s.project(x)
			}
			if err == nil {
				x, err = projectVolumes(root, x)
			}
			if err != nil {
				warn(gateProjectConfig, s.name, err)
			} else if t := s.tighter(v, x); formatGateValue(t) != formatGateValue(v) {
				v, src = t, "project"
			}
		}
		if text := c.getenv(gateEnvName(s.name)); text != "" {
			if s.userOnly && s.name == "slots" {
				warn(gateEnvName(s.name), "", errors.New("the number of slots is one for every command: termote gate config set slots <n>"))
			} else if x, err := s.parse(text); err != nil {
				warn(gateEnvName(s.name), "", err)
			} else if err := userVolumes(x); err != nil {
				warn(gateEnvName(s.name), "", err)
			} else {
				v, src = x, "env"
			}
		}
		if text, ok := flags[s.name]; ok {
			x, err := s.parse(text)
			if err != nil {
				return r, usageError("--%s %v", gateFlagName(s.name), err)
			}
			v, src = x, "flag"
		}
		r.values[s.name], r.source[s.name] = v, src
		s.set(&r.cfg, v)
	}
	// With runAnyway a shorter wait is not more careful: the command would
	// start over the limit sooner.
	if s, _ := gateSettingNamed("maxWait"); r.cfg.RunAnyway && r.source[s.name] == "project" {
		r.values[s.name], r.source[s.name] = own[s.name], ownSource[s.name]
		s.set(&r.cfg, own[s.name])
		warn(gateProjectConfig, s.name, errors.New("it would only start the command sooner with runAnyway"))
	}
	for _, s := range gateSettings {
		if r.source[s.name] == "project" {
			note := s.name
			if s.name != "volumes" {
				note += " " + formatGateValue(r.values[s.name])
			}
			r.tightened = append(r.tightened, note)
		}
	}
	// A throttle above its hold would never be seen.
	g := &r.cfg
	for _, p := range [][2]*float64{{&g.CPUThrottle, &g.CPUHold}, {&g.MemoryThrottle, &g.MemoryHold}, {&g.DiskThrottle, &g.DiskHold},
		{&g.LatencyThrottle, &g.LatencyHold}, {&g.PSIMemoryThrottle, &g.PSIMemoryHold}, {&g.PSIIOThrottle, &g.PSIIOHold}} {
		*p[0] = min(*p[0], *p[1])
	}
	return r, nil
}

// gateFlagName is a setting's flag: maxWait is --max-wait.
func gateFlagName(key string) string {
	return strings.ToLower(strings.ReplaceAll(strings.TrimPrefix(gateEnvName(key), gateEnvPrefix), "_", "-"))
}

func gateFileKeys(f gateFile) []string {
	out := make([]string, 0, len(f))
	for k := range f {
		out = append(out, k)
	}
	slices.Sort(out)
	return out
}

// userVolumes checks the folders of a value that lists some.
func userVolumes(v any) error {
	list, _ := v.([]gateVolumeFloor)
	for _, e := range list {
		if !filepath.IsAbs(e.Path) {
			return errors.New("a folder must be an absolute path")
		}
	}
	return nil
}

// projectVolumes resolves the folders a project file lists, which must be
// inside the project once links are followed and on a disk of this machine: a
// path elsewhere, or a dead network mount, could hang or slow every command.
//
// One may be on a mount in the project that does not answer, so this is a look
// with a limit too.
func projectVolumes(root string, v any) (any, error) {
	list, ok := v.([]gateVolumeFloor)
	if !ok {
		return v, nil
	}
	resolve := resolveVolumes
	return gateTry(context.Background(), machineLooks, "folders of "+root, func() (any, error) { return resolve(root, list) })
}

// A variable for tests.
var resolveVolumes = resolveProjectVolumes

func resolveProjectVolumes(root string, list []gateVolumeFloor) (any, error) {
	bad := errors.New("a folder must be inside the project, on a local disk")
	top, err := filepath.EvalSymlinks(root)
	if err != nil {
		return nil, bad
	}
	dir, err := os.OpenRoot(top)
	if err != nil {
		return nil, bad
	}
	defer dir.Close()
	out := []gateVolumeFloor{}
	for _, e := range list {
		// Asked through the root, which follows no link out of the project: to
		// resolve one first would already visit where it leads.
		if _, err := dir.Stat(filepath.FromSlash(e.Path)); err != nil {
			return nil, bad
		}
		path, err := filepath.EvalSymlinks(filepath.Join(top, e.Path))
		if err != nil || !underDir(top, path) || !gateLocalFS(path) {
			return nil, bad
		}
		out = append(out, gateVolumeFloor{Path: path, MinFree: e.MinFree, Project: true})
	}
	return out, nil
}

// gateUnreadableError says no more than that; the system's own error is for a log.
type gateUnreadableError struct{ cause error }

func (*gateUnreadableError) Error() string { return "cannot be read" }

// readUserGate reads the user's file; none is no settings.
func (c *cli) readUserGate() (gateFile, error) {
	b, err := readStateFile(c.gateConfigFile())
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, &gateUnreadableError{err}
	}
	return decodeGateFile(b)
}

// gateDefaults are the settings of a user who has set none.
func gateDefaults() (cfg gateConfig) {
	for _, s := range gateSettings {
		s.set(&cfg, s.initial())
	}
	return cfg
}

// gateProjectRoot is the nearest parent of dir (or dir) that holds a .git, ""
// without one.
func gateProjectRoot(dir string) string {
	for dir != "" {
		if _, err := os.Lstat(filepath.Join(dir, ".git")); err == nil {
			return dir
		}
		up := filepath.Dir(dir)
		if up == dir {
			break
		}
		dir = up
	}
	return ""
}

var errGateForeign = errors.New("it, its folder or the repository belongs to another user")

// gateTrusted reports whether path is the user's own, or in a container the
// mounted workspace's, whose files keep the host user's id. A variable for
// tests.
var gateTrusted = func(path string) bool {
	return gateOwnFile(path) || systemScope() == scopeContainer && underDir(containerWorkspace, path)
}

// openProjectGate opens the project's directory after checking that nothing on
// the way to its settings is a link or another user's: a .git somebody left in
// /tmp must not set anything for a command run below it.
func openProjectGate(root string) (*os.Root, error) {
	if fi, err := os.Lstat(filepath.Join(root, ".git")); err != nil || fi.Mode()&fs.ModeSymlink != 0 {
		return nil, errors.New("the repository's .git is a link or cannot be read")
	}
	if !gateTrusted(root) || !gateTrusted(filepath.Join(root, ".git")) {
		return nil, errGateForeign
	}
	return os.OpenRoot(root)
}

// readProjectGate reads root's settings file; none is no settings.
func readProjectGate(root string) (gateFile, error) {
	if root == "" {
		return nil, nil
	}
	// The folder first: looking for the file would follow a folder that is a
	// link, to a network share the repository chose.
	folder := errors.New("its folder is a link or cannot be read")
	if fi, err := os.Lstat(filepath.Join(root, gateProjectDir)); errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	} else if err != nil || !fi.IsDir() {
		return nil, folder
	}
	if _, err := os.Lstat(filepath.Join(root, gateProjectDir, gateConfigName)); errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	dir, err := openProjectGate(root)
	if err != nil {
		return nil, err
	}
	defer dir.Close()
	if fi, err := dir.Lstat(gateProjectDir); err != nil || !fi.IsDir() {
		return nil, folder
	}
	fi, err := dir.Lstat(gateProjectConfig)
	if err != nil || !fi.Mode().IsRegular() {
		return nil, errors.New("is a link, not a file, or cannot be read")
	}
	if !gateTrusted(filepath.Join(root, gateProjectDir)) || !gateTrusted(filepath.Join(root, gateProjectDir, gateConfigName)) {
		return nil, errGateForeign
	}
	f, err := dir.Open(gateProjectConfig)
	if err != nil {
		return nil, errors.New("cannot be read")
	}
	defer f.Close()
	if now, err := f.Stat(); err != nil || !os.SameFile(fi, now) {
		return nil, errors.New("changed while it was read")
	}
	b, err := io.ReadAll(io.LimitReader(f, gateMaxFile+1))
	if err != nil {
		return nil, errors.New("cannot be read")
	}
	return decodeGateFile(b)
}

func encodeGateFile(f gateFile) []byte {
	b, _ := json.MarshalIndent(f, "", "  ")
	return append(b, '\n')
}

// writeProjectGate saves root's settings file, through the same checks.
func writeProjectGate(root string, f gateFile) error {
	dir, err := openProjectGate(root)
	if err != nil {
		return err
	}
	defer dir.Close()
	if err := dir.Mkdir(gateProjectDir, 0o755); err != nil && !errors.Is(err, fs.ErrExist) {
		return err
	}
	if fi, err := dir.Lstat(gateProjectDir); err != nil || !fi.IsDir() {
		return errors.New(gateProjectDir + " is a link or not a folder")
	}
	part := gateProjectDir + "/." + gateConfigName + "-" + newGateID() + ".part"
	w, err := dir.OpenFile(part, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return err
	}
	_, err = w.Write(encodeGateFile(f))
	if cerr := w.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = dir.Rename(part, gateProjectConfig)
	}
	if err != nil {
		dir.Remove(part)
	}
	return err
}

// writeUserGate saves the user's settings file.
func (c *cli) writeUserGate(f gateFile) error {
	return writeStateFile("gate", c.configDir(), "gate", c.gateConfigFile(), encodeGateFile(f), true)
}
