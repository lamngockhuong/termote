package main

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
)

const testWhereamiNew = `{"exe":"/home/u/.local/share/termote/current/bin/termote","socketDir":"/home/u/.local/state/termote/run","os":"linux","version":"2.1.0","apiVersion":3,"native":true}`

// updateCLI is a machine CLI with machine box added and a terminal; the
// user's ssh answers whereami from whereamis in turn and records every other
// command.
func updateCLI(t *testing.T, input string, check error, whereamis ...string) (*testCLI, *[]string) {
	t.Helper()
	tc := machineCLI(t, input, check)
	tc.interactive = true
	rec := testMachine("0123456789abcdef", "Box", "box")
	if err := saveMachines(tc.machinesFile(), []machineRecord{rec}); err != nil {
		t.Fatal(err)
	}
	var cmds []string
	tc.run = &scriptedInteract{fakeRunner: tc.runner, whereamis: whereamis,
		fn: func(c string) error { cmds = append(cmds, c); return nil }}
	return tc, &cmds
}

const testExe = "/home/u/.local/share/termote/current/bin/termote"

func TestMachineUpdateRuns(t *testing.T) {
	for _, tt := range []struct {
		name  string
		input string
		flags []string
		want  string
	}{
		{"latest after a yes", "y\n", nil, remoteExeScript(testExe, "update")},
		{"--yes", "", []string{"--yes"}, remoteExeScript(testExe, "update")},
		{"pinned", "", []string{"--version", "2.40.0", "--yes"}, remoteExeScript(testExe, "update", "--version", "2.40.0")},
	} {
		t.Run(tt.name, func(t *testing.T) {
			tc, cmds := updateCLI(t, tt.input, nil, testWhereami, testWhereamiNew)
			if err := tc.cmdMachine(append([]string{"update", "Box"}, tt.flags...)); err != nil {
				t.Fatalf("%v\n%s%s", err, tc.stdout, tc.stderr)
			}
			if !slices.Equal(*cmds, []string{tt.want}) {
				t.Errorf("commands %q, want %q", *cmds, tt.want)
			}
			out := tc.stdout.String() + tc.stderr.String()
			if !strings.Contains(out, "Box: 2.0.0 -> 2.1.0") || !strings.Contains(out, "Box answers") {
				t.Errorf("output:\n%s", out)
			}
		})
	}
}

func TestMachineUpdateRefuses(t *testing.T) {
	noUpdate := strings.Replace(testWhereami, `"native":true`, `"native":true,"noUpdate":true`, 1)
	for _, tt := range []struct {
		name, input string
		args        []string
		whereamis   []string
		windows     bool
		noTerminal  bool
		want        string
	}{
		{"unknown machine", "", []string{"nope"}, nil, false, false, "termote machine list"},
		{"no machine named", "", nil, nil, false, false, "usage: termote machine update"},
		{"bad version", "", []string{"Box", "--version", "latest"}, nil, false, false, "invalid --version"},
		{"windows", "", []string{"Box", "--yes"}, nil, true, false, "Windows machine: update it there"},
		{"no terminal", "", []string{"Box"}, nil, false, true, "add --yes"},
		{"homebrew or checkout", "", []string{"Box", "--yes"}, []string{noUpdate}, false, false, "brew upgrade termote && termote restart"},
		{"not found", "", []string{"Box", "--yes"}, []string{"TERMOTE-NOT-FOUND"}, false, false, "was not found"},
		{"declined", "n\n", []string{"Box"}, []string{testWhereami}, false, false, "not updated"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			tc, cmds := updateCLI(t, tt.input, nil, tt.whereamis...)
			tc.interactive = !tt.noTerminal
			if tt.windows {
				rec := testMachine("0123456789abcdef", "Box", "box")
				rec.RemoteOS, rec.RemoteExe, rec.SocketDir = "windows", "C:/Users/u/termote.exe", ""
				if err := saveMachines(tc.machinesFile(), []machineRecord{rec}); err != nil {
					t.Fatal(err)
				}
			}
			err := tc.cmdMachine(append([]string{"update"}, tt.args...))
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("error %v, want %q", err, tt.want)
			}
			if len(*cmds) != 0 {
				t.Errorf("ran %q", *cmds)
			}
		})
	}
}

// A Termote too old for whereami is still updated: its exe= line names it.
func TestMachineUpdateTooOld(t *testing.T) {
	tc, cmds := updateCLI(t, "", nil, testWhereamiOld, testWhereami)
	if err := tc.cmdMachine([]string{"update", "Box", "--yes"}); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(*cmds, []string{remoteExeScript("/home/u/.local/bin/termote", "update")}) {
		t.Errorf("commands %q", *cmds)
	}
	if out := tc.stdout.String() + tc.stderr.String(); !strings.Contains(out, "Box: 2.22.0 -> 2.0.0") {
		t.Errorf("output:\n%s", out)
	}
}

// A version the machine reports that is no plain word is never printed, and
// the update still runs; a development build's is printed as it is.
func TestMachineUpdateReportedVersion(t *testing.T) {
	version := func(v string) string {
		b, _ := json.Marshal(v)
		return strings.Replace(testWhereami, `"version":"2.0.0"`, `"version":`+string(b), 1)
	}
	for _, tt := range []struct{ name, before, after, question, result string }{
		{"control characters", "1.0.0\x1b[2K", "2.0.0\x1b]0;x\a", "(now an older version)", "Box: an older version -> an unknown version"},
		{"dev build", "dev", "dev-2", "(now dev)", "Box: dev -> dev-2"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			tc, cmds := updateCLI(t, "y\n", nil, version(tt.before), version(tt.after))
			if err := tc.cmdMachine([]string{"update", "Box"}); err != nil {
				t.Fatal(err)
			}
			out := tc.stdout.String() + tc.stderr.String()
			if strings.ContainsAny(out, "\x1b\a") || !strings.Contains(out, tt.question) || !strings.Contains(out, tt.result+"\n") {
				t.Errorf("output: %q", out)
			}
			if !slices.Equal(*cmds, []string{remoteExeScript(testExe, "update")}) {
				t.Errorf("commands %q", *cmds)
			}
		})
	}
}

// A machine left speaking another API, or newer than this Termote, is a
// warning naming termote update here.
func TestMachineUpdateWarns(t *testing.T) {
	tc, _ := updateCLI(t, "", errMachineIncompatible, testWhereami,
		strings.Replace(testWhereamiNew, `"apiVersion":3`, `"apiVersion":99`, 1))
	if err := tc.cmdMachine([]string{"update", "Box", "--yes"}); err != nil {
		t.Fatal(err)
	}
	out := tc.stdout.String() + tc.stderr.String()
	if !strings.Contains(out, "speaks API 99") || !strings.Contains(out, "newer than this Termote (1.0.0)") {
		t.Errorf("output:\n%s", out)
	}
	// A check that fails for another reason than the API names that reason.
	tc, _ = updateCLI(t, "", errMachineIncompatible, testWhereami, testWhereamiNew)
	if err := tc.cmdMachine([]string{"update", "Box", "--yes"}); err != nil {
		t.Fatal(err)
	}
	if out := tc.stdout.String() + tc.stderr.String(); strings.Contains(out, "speaks API") || !strings.Contains(out, "incompatible:") {
		t.Errorf("output:\n%s", out)
	}
	// The version unread after the update: a warning, and the server still
	// told.
	tc, cmds := updateCLI(t, "", nil, testWhereami)
	if err := tc.cmdMachine([]string{"update", "Box", "--yes"}); err != nil {
		t.Fatalf("a successful update failed: %v", err)
	}
	if out := tc.stdout.String() + tc.stderr.String(); len(*cmds) != 1 || !strings.Contains(out, "Box was updated, but its version could not be read") {
		t.Errorf("commands %q, output:\n%s", *cmds, out)
	}
	// Same version after the run: said, not an error.
	tc, _ = updateCLI(t, "", nil, testWhereami, testWhereami)
	if err := tc.cmdMachine([]string{"update", "Box", "--yes"}); err != nil {
		t.Fatal(err)
	}
	if out := tc.stdout.String() + tc.stderr.String(); !strings.Contains(out, "Box: already on 2.0.0") {
		t.Errorf("output:\n%s", out)
	}
}
