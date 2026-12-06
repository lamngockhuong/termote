package main

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// Host keys a fake machine offers, by the kind ssh asks for.
var (
	edBlob  = base64.StdEncoding.EncodeToString([]byte("ed25519 host key"))
	rsaBlob = base64.StdEncoding.EncodeToString([]byte("rsa host key"))
	newBlob = base64.StdEncoding.EncodeToString([]byte("a reinstalled host key"))
	edFP    = keyFingerprint(edBlob)
	rsaFP   = keyFingerprint(rsaBlob)
)

// optValue is the value of ssh option name in argv ("" when absent).
func optValue(argv []string, name string) string {
	for i, a := range argv {
		if i > 0 && argv[i-1] == "-o" && strings.HasPrefix(a, name+"=") {
			return strings.Trim(strings.TrimPrefix(a, name+"="), `"`)
		}
	}
	return ""
}

// fakeMachine answers the user's ssh as a machine would.
type fakeMachine struct {
	// hostKey is the blob of the key it offers.
	hostKey string
	// whereami is what whereamiScript prints ("" for a login refused).
	whereami string
	// scans counts the connections that only read the host key.
	scans int
	// commands are the commands run after logging in, but whereami.
	commands []string
}

// pinnedCLI is a machine CLI whose ssh reaches m: a scan writes the key it
// offers into the scan's known_hosts, a pinned ssh compares the key with
// the one its known_hosts holds.
func pinnedCLI(t *testing.T, m *fakeMachine) *testCLI {
	t.Helper()
	tc := machineCLI(t, "", nil)
	base := tc.runner.onOutput
	tc.runner.onOutput = func(argv, env []string) (string, bool) {
		if argv[0] != "ssh" || slices.Contains(argv, "-G") {
			return base(argv, env)
		}
		kh := optValue(argv, "UserKnownHostsFile")
		alias := optValue(argv, "HostKeyAlias")
		if optValue(argv, "StrictHostKeyChecking") == "accept-new" {
			m.scans++
			f, _ := os.OpenFile(kh, os.O_WRONLY|os.O_APPEND, 0o600)
			f.WriteString(alias + " ssh-ed25519 " + m.hostKey + "\n")
			f.Close()
			return "", true
		}
		if optValue(argv, "StrictHostKeyChecking") != "yes" || optValue(argv, "BatchMode") != "yes" {
			t.Errorf("an ssh that may prompt: %v", argv)
		}
		b, _ := os.ReadFile(kh)
		if !strings.Contains(string(b), alias+" ssh-ed25519 "+m.hostKey) {
			return "", false
		}
		cmd := argv[len(argv)-1]
		if cmd != whereamiScript {
			m.commands = append(m.commands, cmd)
			return "", true
		}
		if m.whereami == "" {
			return "", false
		}
		return m.whereami + "\n", true
	}
	return tc
}

// The refusals of a pinned ssh: the fake runner's Output fails with no
// output, as ssh does with what it said on stderr.
type deniedRunner struct {
	*fakeRunner
	msg string
}

func (d deniedRunner) Output(dir string, env []string, name string, args ...string) ([]byte, error) {
	if name == "ssh" && optValue(args, "StrictHostKeyChecking") == "yes" {
		d.record(name, args)
		return nil, errors.New(d.msg)
	}
	return d.fakeRunner.Output(dir, env, name, args...)
}

func TestMachineAddFlagsRefused(t *testing.T) {
	tc := machineCLI(t, "", nil)
	for _, args := range [][]string{
		{"box", "--scan-host-key", "--yes"},
		{"box", "--scan-host-key", "--host-key", edFP},
		{"box", "--json"},
		{"box", "--dry-run"},
		{"box", "--allow-key"},
		{"box", "--host-key", edFP, "--yes"},
		{"box", "--host-key", edFP, "--print-key"},
		{"box", "--host-key", edFP, "--remote-exe", "/usr/bin/termote"},
		{"box", "--host-key", "MD5:aa"},
		{"box", "--host-key", edFP, "--allow-install", "soon"},
		{"box", "--host-key", edFP, "--allow-update", "latest"},
	} {
		if err := tc.cmdMachine(append([]string{"add"}, args...)); err == nil || !strings.Contains(err.Error(), "--") {
			t.Errorf("%v: %v", args, err)
		}
	}
	if tc.runner.called("ssh ") {
		t.Errorf("ssh ran: %v", tc.runner.calls)
	}
}

// A scan reads the key with one connection, says whether the user's
// known_hosts holds it, and writes nothing of Termote's.
func TestMachineScanHostKey(t *testing.T) {
	m := &fakeMachine{hostKey: edBlob}
	tc := pinnedCLI(t, m)
	known := filepath.Join(t.TempDir(), "known_hosts")
	os.WriteFile(known, []byte("x\n"), 0o600)
	base := tc.runner.onOutput
	tc.runner.onOutput = func(argv, env []string) (string, bool) {
		switch {
		case slices.Contains(argv, "-G"):
			return "hostname box\nproxyjump jump\nuserknownhostsfile " + known + "\n", true
		case argv[0] == "ssh-keygen" && slices.Contains(argv, "-F"):
			return "box ssh-ed25519 " + edBlob + "\n", true
		}
		return base(argv, env)
	}
	if err := tc.cmdMachine([]string{"add", "box", "--scan-host-key", "--json"}); err != nil {
		t.Fatalf("%v\n%s", err, tc.stderr)
	}
	var got hostKeyScan
	if err := json.Unmarshal(tc.stdout.Bytes(), &got); err != nil {
		t.Fatalf("%v: %s", err, tc.stdout)
	}
	want := hostKeyScan{Alias: "box", Via: "jump", Keys: []scannedKey{{Type: "ssh-ed25519", Fingerprint: edFP, Known: true}}}
	if got.Alias != want.Alias || got.Via != want.Via || !slices.Equal(got.Keys, want.Keys) {
		t.Errorf("scan %+v, want %+v", got, want)
	}
	if m.scans != 1 {
		t.Errorf("%d scans", m.scans)
	}
	if fileExists(tc.machineSSHDir()) || fileExists(tc.machinesFile()) {
		t.Error("a scan wrote Termote's files")
	}
	// Every scan logs in by no means at all.
	for _, c := range tc.runner.calls {
		if strings.HasPrefix(c, "ssh -o BatchMode=yes -o StrictHostKeyChecking=accept-new") &&
			(!strings.Contains(c, "PubkeyAuthentication=no") || !strings.Contains(c, "PasswordAuthentication=no") || !strings.Contains(c, "-- box exit")) {
			t.Errorf("scan %s", c)
		}
	}

	// The text output names each fingerprint.
	tc.stdout.Reset()
	if err := tc.cmdMachine([]string{"add", "box", "--scan-host-key"}); err != nil || !strings.Contains(tc.stdout.String(), edFP+"  (in your known_hosts)") {
		t.Fatalf("%v\n%s", err, tc.stdout)
	}

	// A key the user's known_hosts revoked is refused.
	tc.runner.onOutput = func(argv, env []string) (string, bool) {
		switch {
		case slices.Contains(argv, "-G"):
			return "hostname box\nproxycommand nc %h %p\nuserknownhostsfile " + known + "\n", true
		case argv[0] == "ssh-keygen" && slices.Contains(argv, "-F"):
			return "@revoked box ssh-ed25519 " + edBlob + "\n", true
		}
		return base(argv, env)
	}
	if err := tc.cmdMachine([]string{"add", "box", "--scan-host-key"}); err == nil || !strings.Contains(err.Error(), "revoked") {
		t.Fatalf("revoked: %v", err)
	}

	// A machine that offers no key.
	tc = machineCLI(t, "", nil)
	if err := tc.cmdMachine([]string{"add", "box", "--scan-host-key"}); err == nil || !strings.Contains(err.Error(), "gave no host key") {
		t.Fatalf("no key: %v", err)
	}
}

func machineDryRun(t *testing.T, tc *testCLI, fps ...string) (machineCheck, error) {
	t.Helper()
	tc.stdout.Reset()
	args := []string{"add", "box", "--dry-run", "--json"}
	for _, fp := range fps {
		args = append(args, "--host-key", fp)
	}
	if err := tc.cmdMachine(args); err != nil {
		return machineCheck{}, err
	}
	var res machineCheck
	if err := json.Unmarshal(tc.stdout.Bytes(), &res); err != nil {
		t.Fatalf("%v: %s", err, tc.stdout)
	}
	return res, nil
}

func flags(qs []machineQuestion) []string {
	var out []string
	for _, q := range qs {
		out = append(out, q.arg())
	}
	return out
}

// The dry run lists the questions the add would ask, each with its flag,
// and writes nothing.
func TestMachineAddDryRun(t *testing.T) {
	m := &fakeMachine{hostKey: edBlob, whereami: testWhereami}
	tc := pinnedCLI(t, m)
	tc.version = "2.0.0"
	res, err := machineDryRun(t, tc, rsaFP, edFP)
	if err != nil || !res.Login || res.HostKey != edFP || res.Version != "2.0.0" || !slices.Equal(flags(res.Questions), []string{"--allow-key"}) {
		t.Fatalf("%+v %v", res, err)
	}
	tc.version = "2.1.0"
	res, _ = machineDryRun(t, tc, edFP)
	if !slices.Equal(flags(res.Questions), []string{"--allow-update=2.1.0", "--allow-key"}) {
		t.Errorf("older: %+v", res.Questions)
	}
	m.whereami = "TERMOTE-NOT-FOUND"
	res, _ = machineDryRun(t, tc, edFP)
	if !slices.Equal(flags(res.Questions), []string{"--allow-install=2.1.0", "--allow-key"}) ||
		res.Questions[0].Text != "Termote was not found on box. Install Termote 2.1.0 there and start it?" {
		t.Errorf("not found: %+v", res.Questions)
	}
	tc.version = "dev"
	res, _ = machineDryRun(t, tc, edFP)
	if !slices.Equal(flags(res.Questions), []string{"--allow-install=latest", "--allow-key"}) {
		t.Errorf("not found, dev: %+v", res.Questions)
	}
	if _, err := machineDryRun(t, tc, edFP); err != nil {
		t.Fatal(err)
	}
	m.whereami = "TERMOTE-OLD\nexe=/usr/bin/termote\nTermote v0.9.0"
	if _, err := machineDryRun(t, tc, edFP); err == nil || !strings.Contains(err.Error(), "too old") {
		t.Errorf("too old, dev: %v", err)
	}
	tc.version = "2.1.0"
	res, _ = machineDryRun(t, tc, edFP)
	if !slices.Equal(flags(res.Questions), []string{"--allow-update=2.1.0", "--allow-key"}) || !strings.Contains(res.Questions[0].Text, "0.9.0, too old") {
		t.Errorf("too old: %+v", res.Questions)
	}
	m.whereami = `{"exe":"C:/Users/u/termote.exe","os":"windows","version":"2.1.0","apiVersion":3,"native":true}`
	if _, err := machineDryRun(t, tc, edFP); !errors.Is(err, errWindowsPinned) {
		t.Errorf("windows: %v", err)
	}
	if fileExists(tc.machineSSHDir()) || fileExists(tc.machinesFile()) {
		t.Error("a dry run wrote Termote's files")
	}

	// Another key than the one accepted: refused before logging in.
	m.whereami = testWhereami
	if _, err := machineDryRun(t, tc, rsaFP); !errors.Is(err, errHostKeyChanged) {
		t.Errorf("another key: %v", err)
	}

	// A login the machine refuses: the user's key goes there first.
	for msg, want := range map[string]error{
		"u@box: Permission denied (publickey,password).":       nil,
		"Host key verification failed.":                        errHostKeyChanged,
		"ssh: connect to host box port 22: Connection refused": errors.New("ssh box failed: ssh: connect to host box port 22: Connection refused"),
	} {
		tc.run = deniedRunner{tc.runner, msg}
		res, err := machineDryRun(t, tc, edFP)
		switch {
		case want == nil:
			if err != nil || res.Login || res.Message != msg || len(res.Questions) != 0 {
				t.Errorf("%s: %+v %v", msg, res, err)
			}
		case errors.Is(want, errHostKeyChanged):
			if !errors.Is(err, errHostKeyChanged) {
				t.Errorf("%s: %v", msg, err)
			}
		case err == nil || err.Error() != want.Error():
			t.Errorf("%s: %v", msg, err)
		}
	}
	tc.run = deniedRunner{tc.runner, "u@box: Permission denied (publickey)."}
	tc.stdout.Reset()
	if err := tc.cmdMachine([]string{"add", "box", "--dry-run", "--host-key", edFP}); err != nil || !strings.Contains(tc.stdout.String(), "machine user-key") {
		t.Errorf("text: %v\n%s", err, tc.stdout)
	}
	tc.run = tc.runner
	tc.stdout.Reset()
	if err := tc.cmdMachine([]string{"add", "box", "--dry-run", "--host-key", edFP}); err != nil || !strings.Contains(tc.stdout.String(), "(--allow-update=2.1.0)") {
		t.Errorf("text: %v\n%s", err, tc.stdout)
	}
}

// A pinned add asks nothing: it runs what its flags agree to, with the key
// pinned under the machine's own name.
func TestMachineAddPinned(t *testing.T) {
	m := &fakeMachine{hostKey: edBlob, whereami: testWhereami}
	tc := pinnedCLI(t, m)
	tc.version = "2.0.0"
	if err := tc.cmdMachine([]string{"add", "box", "--label=Box", "--host-key", edFP, "--allow-key"}); err != nil {
		t.Fatalf("%v\n%s", err, tc.stderr)
	}
	list, _ := loadMachines(tc.machinesFile())
	if len(list) != 1 || list[0].Label != "Box" {
		t.Fatalf("saved %+v", list)
	}
	b, _ := os.ReadFile(tc.machineSSHPaths().KnownHosts)
	if string(b) != "termote-"+list[0].ID+" ssh-ed25519 "+edBlob+"\n" {
		t.Errorf("known_hosts %q", b)
	}
	if !slices.Equal(m.commands, []string{installKeyScript}) || strings.Contains(tc.stdout.String(), "[y/N]") {
		t.Errorf("commands %q, asked:\n%s", m.commands, tc.stdout)
	}

	// Install, then the key, each agreed to.
	m = &fakeMachine{hostKey: edBlob, whereami: "TERMOTE-NOT-FOUND"}
	tc = pinnedCLI(t, m)
	tc.version = "2.0.0"
	base := tc.runner.onOutput
	tc.runner.onOutput = func(argv, env []string) (string, bool) {
		out, ok := base(argv, env)
		if argv[0] == "ssh" && argv[len(argv)-1] == remoteInstallScript("2.0.0") {
			m.whereami = testWhereami
		}
		return out, ok
	}
	if err := tc.cmdMachine([]string{"add", "box", "--host-key", edFP, "--allow-install=2.0.0", "--allow-key"}); err != nil {
		t.Fatalf("%v\n%s", err, tc.stderr)
	}
	if len(m.commands) != 3 || m.commands[0] != remoteInstallScript("2.0.0") || m.commands[2] != installKeyScript {
		t.Errorf("commands %q", m.commands)
	}
}

// What changed on the machine between the dry run and the add is refused:
// nothing is saved, and the pinned key is taken back out.
func TestMachineAddPinnedRefusesChanges(t *testing.T) {
	for _, tt := range []struct {
		name, whereami, version string
		args                    []string
		want                    string
	}{
		{"Termote gone", "TERMOTE-NOT-FOUND", "2.0.0", []string{"--allow-key"}, `(--allow-install=2.0.0)`},
		{"another version", "TERMOTE-NOT-FOUND", "2.1.0", []string{"--allow-install=2.0.0", "--allow-key"}, `(--allow-install=2.1.0)`},
		{"older now", testWhereami, "2.1.0", []string{"--allow-key"}, `(--allow-update=2.1.0)`},
		{"too old now", "TERMOTE-OLD\nexe=/usr/bin/termote", "2.1.0", []string{"--allow-key"}, `(--allow-update=2.1.0)`},
		{"the key", testWhereami, "2.0.0", nil, `(--allow-key)`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			m := &fakeMachine{hostKey: edBlob, whereami: tt.whereami}
			tc := pinnedCLI(t, m)
			tc.version = tt.version
			err := tc.cmdMachine(append([]string{"add", "box", "--host-key", edFP}, tt.args...))
			if err == nil || !strings.Contains(err.Error(), "the machine changed since it was checked") || !strings.Contains(err.Error(), tt.want) {
				t.Fatalf("%v", err)
			}
			if list, _ := loadMachines(tc.machinesFile()); len(list) != 0 || len(m.commands) != 0 {
				t.Errorf("saved %+v, ran %q", list, m.commands)
			}
			if !tc.runner.called("ssh-keygen -R termote-") {
				t.Error("the pinned key stayed")
			}
		})
	}

	// A reinstalled machine (another host key): nothing is written at all.
	m := &fakeMachine{hostKey: newBlob, whereami: testWhereami}
	tc := pinnedCLI(t, m)
	if err := tc.cmdMachine([]string{"add", "box", "--host-key", edFP, "--allow-key"}); !errors.Is(err, errHostKeyChanged) {
		t.Fatalf("%v", err)
	}
	if fileExists(tc.machineSSHPaths().KnownHosts) || fileExists(tc.machineSSHPaths().Key) {
		t.Error("written with another host key")
	}
}

func TestMachineUserKey(t *testing.T) {
	tc := machineCLI(t, "", nil)
	read := func(args ...string) userKey {
		t.Helper()
		tc.stdout.Reset()
		if err := tc.cmdMachine(append([]string{"user-key", "--json"}, args...)); err != nil {
			t.Fatalf("%v", err)
		}
		var k userKey
		if err := json.Unmarshal(tc.stdout.Bytes(), &k); err != nil {
			t.Fatalf("%v: %s", err, tc.stdout)
		}
		return k
	}
	dir := filepath.Join(tc.home, ".ssh")
	if k := read(); k.Found || k.Path != filepath.Join(dir, "id_ed25519.pub") {
		t.Errorf("none: %+v", k)
	}
	tc.stdout.Reset()
	if err := tc.cmdMachine([]string{"user-key"}); err != nil || !strings.Contains(tc.stdout.String(), "--create") {
		t.Errorf("text, none: %v %s", err, tc.stdout)
	}
	// The first key ssh would use; a broken one is skipped.
	writeFile(t, filepath.Join(dir, "id_ecdsa.pub"), "garbage\n")
	writeFile(t, filepath.Join(dir, "id_rsa.pub"), "ssh-rsa "+rsaBlob+" me@pc\n")
	if k := read(); !k.Found || k.Type != "ssh-rsa" || k.Fingerprint != rsaFP || k.Key != "ssh-rsa "+rsaBlob+" me@pc" {
		t.Errorf("rsa: %+v", k)
	}
	// --create keeps a key there.
	if k := read("--create"); !k.Found || k.Created || k.Type != "ssh-rsa" || tc.runner.called("ssh-keygen -q") {
		t.Errorf("create with one: %+v", k)
	}
	tc.stdout.Reset()
	if err := tc.cmdMachine([]string{"user-key"}); err != nil || !strings.Contains(tc.stdout.String(), "ssh-rsa "+rsaBlob) {
		t.Errorf("text: %v %s", err, tc.stdout)
	}

	tc = machineCLI(t, "", nil)
	dir = filepath.Join(tc.home, ".ssh")
	tc.runner.onOutput = func(argv, _ []string) (string, bool) {
		if argv[0] == "ssh-keygen" && slices.Equal(argv[1:6], []string{"-q", "-t", "ed25519", "-N", ""}) {
			key := argv[len(argv)-1]
			os.WriteFile(key, []byte("PRIVATE"), 0o600)
			os.WriteFile(key+".pub", []byte("ssh-ed25519 "+edBlob+" me@pc\n"), 0o644)
			return "", true
		}
		return "", false
	}
	if k := read("--create"); !k.Found || !k.Created || k.Fingerprint != edFP || k.Path != filepath.Join(dir, "id_ed25519.pub") {
		t.Errorf("created: %+v", k)
	}
	if strings.Contains(tc.stdout.String(), "PRIVATE") {
		t.Error("the private key was printed")
	}

	// A private key without its public half is never replaced.
	tc = machineCLI(t, "", nil)
	writeFile(t, filepath.Join(tc.home, ".ssh", "id_ed25519"), "PRIVATE")
	if err := tc.cmdMachine([]string{"user-key", "--create"}); err == nil || !strings.Contains(err.Error(), "without its public key") {
		t.Errorf("private only: %v", err)
	}
	tc = machineCLI(t, "", nil)
	tc.runner.onOutput = func([]string, []string) (string, bool) { return "", false }
	if err := tc.cmdMachine([]string{"user-key", "--create"}); err == nil || !strings.Contains(err.Error(), "ssh-keygen failed") {
		t.Errorf("keygen fails: %v", err)
	}
	tc.runner.onOutput = func([]string, []string) (string, bool) { return "", true }
	if err := tc.cmdMachine([]string{"user-key", "--create"}); err == nil || !strings.Contains(err.Error(), "made no") {
		t.Errorf("keygen writes nothing: %v", err)
	}
	delete(tc.runner.paths, "ssh-keygen")
	if err := tc.cmdMachine([]string{"user-key", "--create"}); err == nil || !strings.Contains(err.Error(), "not found") {
		t.Errorf("no keygen: %v", err)
	}
	if err := tc.cmdMachine([]string{"user-key", "extra"}); err == nil {
		t.Error("an argument was taken")
	}
}
