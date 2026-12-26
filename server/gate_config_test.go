package main

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"time"
)

// gateRepo is a repository with a project settings file, "" for none.
func gateRepo(t *testing.T, settings string) string {
	t.Helper()
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, ".git"), 0o700); err != nil {
		t.Fatal(err)
	}
	if settings != "" {
		writeRepoGate(t, root, settings)
	}
	return root
}

func writeRepoGate(t *testing.T, root, settings string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(root, gateProjectDir), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, gateProjectDir, gateConfigName), []byte(settings), 0o644); err != nil {
		t.Fatal(err)
	}
}

// gateSamples gives each key three values from loose to tight, all allowed in
// a project, and one that is not valid.
var gateSamples = map[string][4]string{
	"slots":             {"5", "4", "3", "17"},
	"maxWait":           {"50m", "40m", "30m", "-1s"},
	"runAnyway":         {"true", "false", "true", "maybe"},
	"lowPriority":       {"off", "auto", "on", "low"},
	"pauseOnHold":       {"false", "false", "true", "2"},
	"maxPause":          {"1m", "2m", "3m", "0s"},
	"cpuThrottle":       {"90", "80", "70", "0"},
	"cpuHold":           {"99", "98", "97", "101"},
	"memoryThrottle":    {"90", "80", "70", "x"},
	"memoryHold":        {"99", "98", "97", "NaN"},
	"diskThrottle":      {"89", "80", "70", "-5"},
	"diskHold":          {"99", "98", "97", "1e9"},
	"latencyThrottle":   {"90", "80", "70", "0"},
	"latencyHold":       {"900", "800", "700", "0"},
	"psiMemoryThrottle": {"5", "4", "3", "0"},
	"psiMemoryHold":     {"50", "40", "30", "0"},
	"psiIoThrottle":     {"50", "40", "20", "0"},
	"psiIoHold":         {"90", "80", "70", "0"},
	"psiCpuThrottle":    {"90", "80", "70", "0"},
	"minFree":           {"1GB", "2GB", "3GB", "lots"},
	"hardFree":          {"1GB", "1.5GB", "1.75GB", "-1GB"},
}

func TestGateSettingPrecedence(t *testing.T) {
	for _, s := range gateSettings {
		if s.name == "volumes" {
			continue
		}
		x, ok := gateSamples[s.name]
		if !ok {
			t.Errorf("no sample for %s", s.name)
			continue
		}
		loose, mid, tight, bad := x[0], x[1], x[2], x[3]
		run := func(user, project, env string, flags map[string]string) (string, string, gateResolved) {
			t.Helper()
			h := newGateHome(t)
			if user != "" {
				h.config(`{"` + s.name + `": "` + user + `"}`)
			}
			root := ""
			if project != "" {
				root = gateRepo(t, `{"`+s.name+`": "`+project+`"}`)
			}
			if env != "" {
				h.vars = append(h.vars, gateEnvName(s.name)+"="+env)
			}
			c, _, _ := h.cli()
			r, err := c.resolveGate(root, flags)
			if err != nil {
				t.Fatalf("%s: %v", s.name, err)
			}
			return formatGateValue(r.values[s.name]), r.source[s.name], r
		}
		is := func(what, want, src, got, gotSrc string) {
			t.Helper()
			if v, _ := s.parse(want); got != formatGateValue(v) || gotSrc != src {
				t.Errorf("%s, %s: %s from %s, want %s from %s", s.name, what, got, gotSrc, want, src)
			}
		}
		got, src, _ := run("", "", "", nil)
		is("nothing set", formatGateValue(s.initial()), "default", got, src)
		got, src, _ = run(loose, "", "", nil)
		is("user", loose, "user", got, src)
		if s.userOnly {
			got, src, r := run(mid, tight, "", nil)
			is("a project may not", mid, "user", got, src)
			if len(r.warnings) != 1 || !strings.Contains(r.warnings[0], "only your own settings") {
				t.Errorf("%s: warnings %q", s.name, r.warnings)
			}
		} else {
			got, src, r := run(mid, tight, "", nil)
			is("a tighter project", tight, "project", got, src)
			if len(r.tightened) != 1 {
				t.Errorf("%s: tightened = %q", s.name, r.tightened)
			}
			if loose != mid {
				got, src, r = run(mid, loose, "", nil)
				is("a looser project", mid, "user", got, src)
				if len(r.tightened) != 0 {
					t.Errorf("%s: tightened = %q", s.name, r.tightened)
				}
			}
			got, src, r = run(mid, bad, "", nil)
			is("a damaged project", mid, "user", got, src)
			if len(r.warnings) != 1 || strings.Contains(r.warnings[0], bad+" ") {
				t.Errorf("%s: warnings %q", s.name, r.warnings)
			}
		}
		if s.name == "slots" {
			got, src, r := run(mid, "", tight, nil)
			is("no variable for slots", mid, "user", got, src)
			if len(r.warnings) != 1 {
				t.Errorf("slots: warnings %q", r.warnings)
			}
			continue
		}
		got, src, _ = run(tight, "", loose, nil)
		is("variable", loose, "env", got, src)
		got, src, r := run(tight, "", bad, nil)
		is("a damaged variable", tight, "user", got, src)
		if len(r.warnings) != 1 || !strings.HasPrefix(r.warnings[0], gateEnvName(s.name)+":") {
			t.Errorf("%s: warnings %q", s.name, r.warnings)
		}
		got, src, _ = run(tight, "", tight, map[string]string{s.name: loose})
		is("flag", loose, "flag", got, src)
		c, _, _ := newGateHome(t).cli()
		if _, err := c.resolveGate("", map[string]string{s.name: bad}); err == nil || !strings.Contains(err.Error(), "--"+gateFlagName(s.name)) {
			t.Errorf("%s: a bad flag = %v", s.name, err)
		}
	}
}

func TestGateProjectLimits(t *testing.T) {
	h := newGateHome(t)
	h.config(`{"unknown\u202e": 1, "cpuHold": {}, "volumes": {"relative": "1GB"}}`)
	c, _, _ := h.cli()
	root := gateRepo(t, `{"maxWait": "1s", "cpuHold": 10, "psiIoHold": 1, "nice\nkey": 1, "volumes": {"../x": "1GB"}}`)
	r, err := c.resolveGate(root, nil)
	if err != nil {
		t.Fatal(err)
	}
	all := strings.Join(r.warnings, "\n")
	if len(r.warnings) != 8 || strings.ContainsRune(all, '\u202e') || strings.Contains(all, "nice") || strings.Contains(all, "../x") {
		t.Errorf("warnings = %q", r.warnings)
	}
	if r.cfg.MaxWait != 10*time.Minute || r.cfg.CPUHold != 95 || len(r.tightened) != 0 {
		t.Errorf("a project went past its limits: %+v", r.cfg)
	}
	// A hold under the throttle takes the throttle with it.
	r, _ = c.resolveGate("", map[string]string{"memoryHold": "60"})
	if r.cfg.MemoryThrottle != 60 {
		t.Errorf("throttle = %v over a hold of 60", r.cfg.MemoryThrottle)
	}
}

func TestGateVolumeSettings(t *testing.T) {
	h := newGateHome(t)
	root := gateRepo(t, "")
	if err := os.Mkdir(filepath.Join(root, "out"), 0o700); err != nil {
		t.Fatal(err)
	}
	user, _ := json.Marshal(map[string]any{"volumes": map[string]string{h.dir: "3GB"}})
	h.config(string(user))
	writeRepoGate(t, root, `{"volumes": {"out": "2GB"}}`)
	c, _, _ := h.cli()
	r, _ := c.resolveGate(root, nil)
	real, _ := filepath.EvalSymlinks(root)
	want := []gateVolumeFloor{{Path: h.dir, MinFree: 3 << 30}, {Path: filepath.Join(real, "out"), MinFree: 2 << 30, Project: true}}
	if !reflect.DeepEqual(r.cfg.Volumes, want) || !reflect.DeepEqual(r.tightened, []string{"volumes"}) {
		t.Errorf("volumes = %+v, %q, %q", r.cfg.Volumes, r.tightened, r.warnings)
	}
	h.vars = append(h.vars, "TERMOTE_GATE_VOLUMES=rel=1GB")
	if r, _ = c.resolveGate("", nil); len(r.warnings) != 1 {
		t.Errorf("a relative folder: %q", r.warnings)
	}
	for _, bad := range []string{`"x"`, `{"a": "lots"}`} {
		if _, err := (gateFile{"volumes": json.RawMessage(bad)}).value(gateSettings[len(gateSettings)-1]); err == nil {
			t.Errorf("%s was read", bad)
		}
	}
	for _, bad := range []string{"x", "=1GB", "/a=lots"} {
		if _, err := parseGateVolumes(bad); err == nil {
			t.Errorf("%q was read", bad)
		}
	}
	if v, err := parseGateVolumes(" /a=b=1GB , "); err != nil || formatGateValue(v) != "/a=b=1GB" || string(rawGateValue(v)) != `{"/a=b":"1GB"}` {
		t.Errorf("volumes = %v, %v", v, err)
	}
	if _, err := projectVolumes(filepath.Join(root, "gone"), want); err == nil {
		t.Error("a missing project was taken")
	}
	if runtime.GOOS != "windows" {
		if err := os.Symlink(h.dir, filepath.Join(root, "away")); err != nil {
			t.Fatal(err)
		}
		if _, err := projectVolumes(root, []gateVolumeFloor{{Path: "away", MinFree: 1}}); err == nil {
			t.Error("a link out of the project was taken")
		}
		if err := os.Symlink("out", filepath.Join(root, "in")); err != nil {
			t.Fatal(err)
		}
		if v, err := projectVolumes(root, []gateVolumeFloor{{Path: "in", MinFree: 1}}); err != nil || !reflect.DeepEqual(v, []gateVolumeFloor{{Path: filepath.Join(real, "out"), MinFree: 1, Project: true}}) {
			t.Errorf("a link inside the project = %v, %v", v, err)
		}
	}
}

func TestGateSizes(t *testing.T) {
	for in, want := range map[string]string{"10GB": "10GB", "1.5gb": "1.5GB", "1024MB": "1GB", "0": "0B", "7": "7B", "1.23456GB": "1325598706B", "2 TB": "2TB"} {
		v, err := parseGateSize(in)
		if err != nil || v.exact() != want {
			t.Errorf("%s = %s, %v; want %s", in, v.exact(), err, want)
		}
	}
	for d, want := range map[time.Duration]string{10 * time.Minute: "10m", time.Hour: "1h", 90 * time.Second: "1m30s", 0: "0s"} {
		if got := formatGateValue(d); got != want {
			t.Errorf("%v = %s", d, got)
		}
	}
	for in, want := range map[string]string{"true": "on", "false": "off", "auto": "auto"} {
		if v, err := parseGatePriority(in); err != nil || v != want {
			t.Errorf("priority %s = %v, %v", in, v, err)
		}
	}
	if _, ok := gateSettingNamed("nope"); ok || gateEnvName("psiIoHold") != "TERMOTE_GATE_PSI_IO_HOLD" || gateFlagName("maxWait") != "max-wait" {
		t.Error("names")
	}
}

func TestGateFileForms(t *testing.T) {
	for _, bad := range []string{"", "[]", "{} {}", "{", strings.Repeat(" ", gateMaxFile+1)} {
		if _, err := decodeGateFile([]byte(bad)); err == nil {
			t.Errorf("%.10q was read", bad)
		}
	}
	h := newGateHome(t)
	c, _, _ := h.cli()
	if err := os.MkdirAll(c.gateConfigFile(), 0o700); err != nil {
		t.Fatal(err)
	}
	if _, err := c.readUserGate(); err == nil {
		t.Error("a folder was read as the settings")
	}
	if r, err := c.resolveGate("", nil); err != nil || len(r.warnings) != 1 {
		t.Errorf("unreadable settings = %q, %v", r.warnings, err)
	}
}

func TestGateProjectFileTrust(t *testing.T) {
	root := gateRepo(t, `{"slots": 1}`)
	if f, err := readProjectGate(root); err != nil || len(f) != 1 {
		t.Fatalf("read = %v, %v", f, err)
	}
	if f, err := readProjectGate(""); f != nil || err != nil {
		t.Errorf("no project = %v, %v", f, err)
	}
	was := gateTrusted
	t.Cleanup(func() { gateTrusted = was })
	for _, foreign := range []string{root, filepath.Join(root, ".git"), filepath.Join(root, ".termote"), filepath.Join(root, ".termote", "gate.json")} {
		gateTrusted = func(p string) bool { return p != foreign }
		if _, err := readProjectGate(root); err != errGateForeign {
			t.Errorf("%s of another user = %v", filepath.Base(foreign), err)
		}
	}
	gateTrusted = func(string) bool { return false }
	if err := writeProjectGate(root, gateFile{}); err != errGateForeign {
		t.Errorf("writing to another user's repository = %v", err)
	}
	gateTrusted = was

	file := filepath.Join(root, ".termote", "gate.json")
	if err := os.WriteFile(file, make([]byte, gateMaxFile+1), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := readProjectGate(root); err == nil {
		t.Error("a large file was read")
	}
	os.Remove(file)
	if err := os.Mkdir(file, 0o700); err != nil {
		t.Fatal(err)
	}
	if _, err := readProjectGate(root); err == nil {
		t.Error("a folder was read")
	}
	if err := writeProjectGate(root, gateFile{}); err == nil {
		t.Error("a folder was written over")
	}
	if left, _ := filepath.Glob(filepath.Join(root, ".termote", ".gate*")); len(left) != 0 {
		t.Errorf("left behind: %v", left)
	}
	if runtime.GOOS == "windows" {
		return
	}
	if os.Geteuid() != 0 {
		// What may not be read, or written beside.
		os.Remove(file)
		if err := os.WriteFile(file, []byte("{}"), 0); err != nil {
			t.Fatal(err)
		}
		if _, err := readProjectGate(root); err == nil {
			t.Error("an unreadable file was read")
		}
		if err := os.Chmod(filepath.Join(root, ".termote"), 0o500); err != nil {
			t.Fatal(err)
		}
		if err := writeProjectGate(root, gateFile{}); err == nil {
			t.Error("written into a read-only folder")
		}
		if err := os.Chmod(filepath.Join(root, ".termote"), 0o700); err != nil {
			t.Fatal(err)
		}
		os.RemoveAll(filepath.Join(root, ".termote"))
		bare := gateRepo(t, "")
		if err := os.Chmod(bare, 0o500); err != nil {
			t.Fatal(err)
		}
		if err := writeProjectGate(bare, gateFile{}); err == nil {
			t.Error("written into a read-only repository")
		}
		_ = os.Chmod(bare, 0o700)
		_ = os.Mkdir(filepath.Join(root, ".termote"), 0o700)
	}
	// Links are never followed, for reading or writing.
	away := gateRepo(t, `{"cpuHold": 60}`)
	os.Remove(file)
	if err := os.Symlink(filepath.Join(away, ".termote", "gate.json"), file); err != nil {
		t.Fatal(err)
	}
	if _, err := readProjectGate(root); err == nil {
		t.Error("a linked file was read")
	}
	os.RemoveAll(filepath.Join(root, ".termote"))
	if err := os.Symlink(filepath.Join(away, ".termote"), filepath.Join(root, ".termote")); err != nil {
		t.Fatal(err)
	}
	if _, err := readProjectGate(root); err == nil {
		t.Error("a linked folder was read")
	}
	if err := writeProjectGate(root, gateFile{}); err == nil {
		t.Error("a linked folder was written to")
	}
}

// A shorter wait is no more careful once the command runs anyway after it.
func TestGateProjectWaitWithRunAnyway(t *testing.T) {
	h := newGateHome(t)
	root := gateRepo(t, `{"maxWait": "2m"}`)
	c, _, _ := h.cli()
	if r, err := c.resolveGate(root, nil); err != nil || r.cfg.MaxWait != 2*time.Minute || r.source["maxWait"] != "project" {
		t.Errorf("alone = %v from %s, %v", r.cfg.MaxWait, r.source["maxWait"], err)
	}
	r, err := c.resolveGate(root, map[string]string{"runAnyway": "true"})
	if err != nil || r.cfg.MaxWait != 10*time.Minute || r.values["maxWait"] != any(10*time.Minute) || r.source["maxWait"] != "default" || len(r.tightened) != 0 || len(r.warnings) != 1 {
		t.Errorf("with runAnyway = %v from %s, %q, %q, %v", r.cfg.MaxWait, r.source["maxWait"], r.tightened, r.warnings, err)
	}
}

// The folder of the settings is looked at before anything in it: a link there
// may lead to a network share.
func TestGateProjectFolderLink(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("making a link needs a right")
	}
	root := gateRepo(t, "")
	if err := os.Symlink(filepath.Join(t.TempDir(), "gone"), filepath.Join(root, gateProjectDir)); err != nil {
		t.Fatal(err)
	}
	if _, err := readProjectGate(root); err == nil {
		t.Error("the link was followed")
	}
	linked := t.TempDir()
	if err := os.Symlink(filepath.Join(root, ".git"), filepath.Join(linked, ".git")); err != nil {
		t.Fatal(err)
	}
	writeRepoGate(t, linked, `{"cpuHold": 60}`)
	if _, err := readProjectGate(linked); err == nil {
		t.Error("a linked .git was followed")
	}
}

// A folder the user and the project both name has one floor, the stricter, in
// the settings shown too.
func TestGateVolumeTwice(t *testing.T) {
	h := newGateHome(t)
	root, err := filepath.EvalSymlinks(gateRepo(t, `{"volumes": {".": "1GB"}}`))
	if err != nil {
		t.Fatal(err)
	}
	c, _, _ := h.cli()
	for user, want := range map[string]string{"5GB": "5GB", "512MB": "1GB"} {
		b, _ := json.Marshal(map[string]any{"volumes": map[string]string{root: user}})
		h.config(string(b))
		r, err := c.resolveGate(root, nil)
		size, _ := parseGateSize(want)
		if err != nil || !reflect.DeepEqual(r.cfg.Volumes, []gateVolumeFloor{{Path: root, MinFree: size}}) {
			t.Errorf("%s over a project's 1GB = %+v, %v", user, r.cfg.Volumes, err)
		}
		if shown := string(rawGateValue(r.values["volumes"])); !strings.Contains(shown, `"`+want+`"`) {
			t.Errorf("shown as %s, want %s", shown, want)
		}
		if tightened := len(r.tightened) == 1; tightened != (user != want) {
			t.Errorf("%s: tightened = %q", user, r.tightened)
		}
	}
	if v, err := parseGateVolumes("/a=5GB,/b=1GB,/a=2GB"); err != nil || formatGateValue(v) != "/a=5GB,/b=1GB" {
		t.Errorf("named twice = %v, %v", v, err)
	}
}

// A 0 of the user's is no floor: the general one holds, which a project's floor
// for the folder only raises.
func TestGateVolumeZero(t *testing.T) {
	h := newGateHome(t)
	root, err := filepath.EvalSymlinks(gateRepo(t, `{"volumes": {".": "1GB"}}`))
	if err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(map[string]any{"volumes": map[string]string{root: "0B"}})
	h.config(string(b))
	c, _, _ := h.cli()
	r, err := c.resolveGate(root, nil)
	if err != nil || len(r.cfg.Volumes) != 1 {
		t.Fatalf("volumes = %+v, %v", r.cfg.Volumes, err)
	}
	vols := gateVolumes(context.Background(), root, root, "", r.cfg.Volumes)
	if len(vols) == 0 {
		t.Fatal("nothing measured")
	}
	vols[0].Total = 1 << 40
	if warn, _ := gateFloors(vols[0], r.cfg); warn != uint64(r.cfg.MinFree) {
		t.Errorf("the floor is %d, want the general %d", warn, r.cfg.MinFree)
	}
}

// A folder of the project's on a mount that does not answer costs one wait, and
// only that setting.
func TestGateProjectVolumeHangs(t *testing.T) {
	h := newGateHome(t)
	root := gateRepo(t, `{"volumes": {".": "1GB"}, "memoryHold": 80}`)
	looks, resolve := machineLooks, resolveVolumes
	hold := make(chan struct{})
	t.Cleanup(func() { close(hold); machineLooks, resolveVolumes = looks, resolve })
	machineLooks = newGateLooks(20 * time.Millisecond)
	resolveVolumes = func(string, []gateVolumeFloor) (any, error) { <-hold; return nil, nil }
	c, _, _ := h.cli()
	came := make(chan gateResolved, 1)
	go func() { r, _ := c.resolveGate(root, nil); came <- r }()
	select {
	case r := <-came:
		if len(r.cfg.Volumes) != 0 || r.cfg.MemoryHold != 80 || !strings.Contains(strings.Join(r.warnings, "|"), "volumes: "+errGateSlow.Error()) {
			t.Errorf("settings = %+v, warnings %q", r.cfg, r.warnings)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the settings wait for the folder")
	}
}
