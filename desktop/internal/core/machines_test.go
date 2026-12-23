package core

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

const (
	fpEd  = "SHA256:" + "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"
	fpRSA = "SHA256:" + "BBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBBB"
)

// fakeMachineCLI answers the machine commands as a target's CLI would.
type fakeMachineCLI struct {
	scan, check, list, userKey string
	addErr                     error
}

func newTestMachines(c *fakeMachineCLI) (*Machines, *fakeRunner) {
	f := &fakeRunner{on: func(argv []string) ([]byte, error) {
		switch {
		case has(argv, "--scan-host-key"):
			return []byte(c.scan), nil
		case has(argv, "--dry-run"):
			return []byte(c.check), nil
		case has(argv, "add"):
			return nil, c.addErr
		case has(argv, "status"):
			return []byte(c.list), nil
		case has(argv, "user-key"):
			if has(argv, "--create") {
				return []byte(`{"found":true,"created":true,"path":"/h/.ssh/id_ed25519.pub","key":"ssh-ed25519 AAAA me@pc"}`), nil
			}
			return []byte(c.userKey), nil
		case has(argv, "remove"):
			return nil, nil
		}
		return nil, errors.New("unexpected")
	}}
	return &Machines{Run: f.run}, f
}

const (
	goodScan  = `{"alias":"box","keys":[{"type":"ssh-ed25519","fingerprint":"` + fpEd + `","known":false},{"type":"ssh-rsa","fingerprint":"` + fpRSA + `","known":true}],"via":"jump"}`
	goodCheck = `{"hostKey":"` + fpEd + `","login":true,"version":"2.0.0","questions":[` +
		`{"flag":"allow-update","value":"2.1.0","text":"Termote on box is 2.0.0, this one 2.1.0. Update it there (its server restarts)?"},` +
		`{"flag":"allow-key","text":"Install a key on box that can only run 'termote bridge'?"}]}`
	goodList = `{"machines":[{"id":"0123456789abcdef","label":"Box","status":"online"}]}`
)

// answers is a confirm that says the next of its answers, recording each
// question; no answer left says no.
func answers(asked *[]MachineConfirm, say ...bool) func(MachineConfirm) bool {
	return func(c MachineConfirm) bool {
		*asked = append(*asked, c)
		if len(say) == 0 {
			return false
		}
		ok := say[0]
		say = say[1:]
		return ok
	}
}

// Nothing runs before the user agreed to connect to the alias, and an alias
// ssh could read as an option never gets that far.
func TestMachineScanAsksFirst(t *testing.T) {
	m, f := newTestMachines(&fakeMachineCLI{scan: goodScan, check: goodCheck})
	tgt := NativeTarget("termote")
	var asked []MachineConfirm
	for _, alias := range []string{"-oProxyCommand=touch /tmp/x", "", "a b", "user@box", strings.Repeat("a", 65)} {
		if _, err := m.Scan(context.Background(), tgt, alias, answers(&asked, true)); !errors.Is(err, errMachineAlias) {
			t.Errorf("%q: %v", alias, err)
		}
	}
	if len(f.ran) != 0 || len(asked) != 0 {
		t.Fatalf("ran %v, asked %v", f.ran, asked)
	}
	c, err := m.Scan(context.Background(), tgt, "box", answers(&asked, false))
	if err != nil || c.Asked || len(f.ran) != 0 || len(asked) != 1 || !strings.Contains(asked[0].Message, "Connect to box") {
		t.Fatalf("no to connect: %+v %v, ran %v", c, err, f.ran)
	}
	// Yes to connect, no to the host key: nothing is kept.
	asked = nil
	c, err = m.Scan(context.Background(), tgt, "box", answers(&asked, true, false))
	if err != nil || c.Asked || len(asked) != 2 || !strings.Contains(asked[1].Message, fpEd) || !strings.Contains(asked[1].Message, "through jump") {
		t.Fatalf("no to the key: %+v %v %v", c, err, asked)
	}
	if _, ok := m.adding(tgt); ok || len(f.ran) != 1 {
		t.Fatalf("kept after a no, ran %v", f.ran)
	}
	if _, err := m.Check(context.Background(), tgt); !errors.Is(err, errMachineNone) {
		t.Fatalf("check without a scan: %v", err)
	}
}

// The wizard: scan, check, then the add with the flags of the questions
// agreed to, never --yes.
func TestMachineAddWizard(t *testing.T) {
	m, f := newTestMachines(&fakeMachineCLI{scan: goodScan, check: goodCheck, list: goodList})
	tgt := NativeTarget("termote")
	var asked []MachineConfirm
	c, err := m.Scan(context.Background(), tgt, "box", answers(&asked, true, true))
	if err != nil || !c.Asked || !c.Login || c.Alias != "box" || len(c.Questions) != 2 {
		t.Fatalf("scan: %+v %v", c, err)
	}
	if want := []string{"termote", "machine", "add", "box", "--host-key=" + fpEd, "--host-key=" + fpRSA, "--dry-run", "--json"}; !slices.Equal(f.ran[1], want) {
		t.Errorf("check argv %q", f.ran[1])
	}
	if l, _ := m.List(context.Background(), tgt); l.Adding != "box" || len(l.Machines) != 1 {
		t.Errorf("list %+v", l)
	}
	// A no to the update stops the add before it runs.
	asked = nil
	if a, err := m.Add(context.Background(), tgt, "Box", answers(&asked, false)); err != nil || a.Added || len(asked) != 1 {
		t.Fatalf("no: %+v %v", a, err)
	}
	asked = nil
	a, err := m.Add(context.Background(), tgt, "Box", answers(&asked, true, true))
	if err != nil || !a.Added || a.Label != "Box" || len(asked) != 2 || asked[1].Yes != "Install the key" {
		t.Fatalf("add: %+v %v %+v", a, err, asked)
	}
	last := f.ran[len(f.ran)-1]
	want := []string{"termote", "machine", "add", "box", "--label=Box", "--host-key=" + fpEd, "--host-key=" + fpRSA, "--allow-update=2.1.0", "--allow-key"}
	if !slices.Equal(last, want) {
		t.Errorf("add argv %q", last)
	}
	for _, argv := range f.ran {
		if has(argv, "--yes") {
			t.Errorf("--yes: %q", argv)
		}
	}
	if _, ok := m.adding(tgt); ok {
		t.Error("still adding after the add")
	}
	if _, err := m.Add(context.Background(), tgt, "", answers(&asked, true)); !errors.Is(err, errMachineNone) {
		t.Errorf("a second add: %v", err)
	}
	if _, err := m.Add(context.Background(), tgt, " bad", answers(&asked, true)); !errors.Is(err, errMachineLabel) {
		t.Errorf("label: %v", err)
	}
}

// The CLI's refusal (the machine changed), a question the app does not
// know, a login that needs the user's key first.
func TestMachineAddRefusals(t *testing.T) {
	cli := &fakeMachineCLI{scan: goodScan, check: goodCheck, addErr: &CommandError{Message: "x",
		Stderr: "[ERROR] not added: the machine changed since it was checked\n"}}
	m, _ := newTestMachines(cli)
	tgt := NativeTarget("termote")
	var asked []MachineConfirm
	if _, err := m.Scan(context.Background(), tgt, "box", answers(&asked, true, true)); err != nil {
		t.Fatal(err)
	}
	if _, err := m.Add(context.Background(), tgt, "", answers(&asked, true, true)); !IsCLIRefusal(err) || !strings.Contains(err.Error(), "changed") {
		t.Fatalf("changed: %v", err)
	}
	if _, ok := m.adding(tgt); !ok {
		t.Error("forgotten after a failed add")
	}
	for _, q := range []string{`{"flag":"yes","text":"?"}`, `{"flag":"allow-update","value":"--yes","text":"?"}`,
		`{"flag":"allow-install","value":"","text":"?"}`, `{"flag":"allow-key","value":"1","text":"?"}`, `{"flag":"allow-key","text":" "}`} {
		cli.check = `{"login":true,"questions":[` + q + `]}`
		if _, err := m.Check(context.Background(), tgt); err == nil || !strings.Contains(err.Error(), "does not know") {
			t.Errorf("%s: %v", q, err)
		}
	}
	cli.check = `{"login":false,"message":"u@box: Permission denied (publickey,password).\u001b[0m"}`
	c, err := m.Check(context.Background(), tgt)
	if err != nil || c.Login || c.Message != "u@box: Permission denied (publickey,password).[0m" || len(c.Questions) != 0 {
		t.Fatalf("no login: %+v %v", c, err)
	}
	if _, err := m.Add(context.Background(), tgt, "", answers(&asked, true)); !errors.Is(err, errMachineNoLogin) {
		t.Fatalf("add without login: %v", err)
	}
	cli.check = `not json`
	if _, err := m.Check(context.Background(), tgt); err == nil {
		t.Error("garbage read")
	}
	m.Forget(tgt)
	if _, ok := m.adding(tgt); ok {
		t.Error("not forgotten")
	}

	// A scan with no key, a broken fingerprint, garbage; an old Termote.
	for scan, want := range map[string]string{
		`{"alias":"box","keys":[]}`: "no host key",
		`{"alias":"box","keys":[{"type":"ssh-ed25519","fingerprint":"MD5:aa"}]}`: "cannot read",
		`nope`: "no answer",
	} {
		cli.scan = scan
		if _, err := m.Scan(context.Background(), tgt, "box", answers(&asked, true, true)); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v", scan, err)
		}
	}
	old, _ := newTestMachines(&fakeMachineCLI{})
	old.Run = func(context.Context, []string) ([]byte, error) {
		return nil, &CommandError{Message: "flag provided but not defined: -scan-host-key"}
	}
	if _, err := old.Scan(context.Background(), tgt, "box", answers(&asked, true)); !errors.Is(err, errMachinesOld) {
		t.Errorf("old: %v", err)
	}
	old.Run = func(context.Context, []string) ([]byte, error) {
		return nil, &CommandError{Message: "unknown machine command: user-key (use: add)"}
	}
	if _, err := old.UserKey(context.Background(), tgt, false, answers(&asked)); !errors.Is(err, errMachinesOld) {
		t.Errorf("old user-key: %v", err)
	}
}

// The pending add ends after machinePendingTTL; one dialog at a time.
func TestMachinePendingExpires(t *testing.T) {
	m, _ := newTestMachines(&fakeMachineCLI{scan: goodScan, check: goodCheck})
	now := time.Now()
	m.now = func() time.Time { return now }
	tgt := NativeTarget("termote")
	var asked []MachineConfirm
	if _, err := m.Scan(context.Background(), tgt, "box", answers(&asked, true, true)); err != nil {
		t.Fatal(err)
	}
	now = now.Add(machinePendingTTL + time.Second)
	if _, err := m.Check(context.Background(), tgt); !errors.Is(err, errMachineNone) {
		t.Fatalf("expired: %v", err)
	}
	if err := m.begin(tgt); err != nil {
		t.Fatal(err)
	}
	if _, err := m.Scan(context.Background(), tgt, "box", answers(&asked, true)); !errors.Is(err, errPhoneBusy) {
		t.Fatalf("busy: %v", err)
	}
	if _, err := m.Check(context.Background(), tgt); !errors.Is(err, errPhoneBusy) {
		t.Fatalf("busy check: %v", err)
	}
	if _, err := m.Add(context.Background(), tgt, "", answers(&asked, true)); !errors.Is(err, errPhoneBusy) {
		t.Fatalf("busy add: %v", err)
	}
	if _, err := m.Remove(context.Background(), tgt, "0123456789abcdef", func(MachineRemoveChoice) int { return 0 }); !errors.Is(err, errPhoneBusy) {
		t.Fatalf("busy remove: %v", err)
	}
	m.end(tgt)
}

func TestMachineSetEnabled(t *testing.T) {
	m, _ := newTestMachines(&fakeMachineCLI{list: goodList})
	tgt := NativeTarget("termote")
	const id = "0123456789abcdef"
	if _, err := m.SetEnabled(context.Background(), tgt, "--yes", true); !errors.Is(err, errMachineID) {
		t.Fatalf("bad id: %v", err)
	}
	m.begin(tgt)
	if _, err := m.SetEnabled(context.Background(), tgt, id, true); !errors.Is(err, errPhoneBusy) {
		t.Fatalf("busy: %v", err)
	}
	m.end(tgt)
	for on, cmd := range map[bool]string{true: "enable", false: "disable"} {
		var ran []string
		m.Run = func(_ context.Context, argv []string) ([]byte, error) { ran = argv; return nil, nil }
		r, err := m.SetEnabled(context.Background(), tgt, id, on)
		if err != nil || r.Enabled != on || !slices.Equal(ran, []string{"termote", "machine", cmd, id}) {
			t.Errorf("%s: %+v %v, ran %q", cmd, r, err, ran)
		}
		m.Run = func(context.Context, []string) ([]byte, error) {
			return nil, &CommandError{Message: "[ERROR] unknown machine command: " + cmd + " (use: add)"}
		}
		if _, err := m.SetEnabled(context.Background(), tgt, id, on); !errors.Is(err, errMachineOffOld) {
			t.Errorf("%s on an old Termote: %v", cmd, err)
		}
	}
	m.Run = func(context.Context, []string) ([]byte, error) {
		return nil, &CommandError{Message: "[ERROR] no machine"}
	}
	if _, err := m.SetEnabled(context.Background(), tgt, id, true); !IsCLIRefusal(err) {
		t.Errorf("refused: %v", err)
	}
}

func TestMachineRemove(t *testing.T) {
	m, f := newTestMachines(&fakeMachineCLI{list: goodList})
	tgt := NativeTarget("termote")
	if _, err := m.Remove(context.Background(), tgt, "--yes", nil); !errors.Is(err, errMachineID) {
		t.Fatalf("bad id: %v", err)
	}
	if _, err := m.Remove(context.Background(), tgt, "fedcba9876543210", nil); !errors.Is(err, errMachineUnknown) {
		t.Fatalf("unknown: %v", err)
	}
	var shown MachineRemoveChoice
	for choice, want := range map[int]string{0: "--yes", 1: "--keep-remote-key", -1: ""} {
		f.ran = nil
		r, err := m.Remove(context.Background(), tgt, "0123456789abcdef", func(c MachineRemoveChoice) int { shown = c; return choice })
		if err != nil || r.Removed != (want != "") || r.KeyKept != (choice == 1) {
			t.Fatalf("%d: %+v %v", choice, r, err)
		}
		last := f.ran[len(f.ran)-1]
		if want == "" && has(last, "remove") || want != "" && !slices.Equal(last, []string{"termote", "machine", "remove", "0123456789abcdef", want}) {
			t.Errorf("%d: ran %q", choice, last)
		}
	}
	if !strings.Contains(shown.Message, "Remove Box from Termote on") {
		t.Errorf("dialog %+v", shown)
	}
	m.Run = func(_ context.Context, argv []string) ([]byte, error) {
		if has(argv, "remove") {
			return nil, &CommandError{Message: "[ERROR] cannot write"}
		}
		return []byte(goodList), nil
	}
	if _, err := m.Remove(context.Background(), tgt, "0123456789abcdef", func(MachineRemoveChoice) int { return 1 }); !IsCLIRefusal(err) {
		t.Errorf("refused: %v", err)
	}
	m.Run = func(context.Context, []string) ([]byte, error) { return []byte("nope"), nil }
	if _, err := m.Remove(context.Background(), tgt, "0123456789abcdef", nil); err == nil {
		t.Error("garbage list")
	}
	m.Run = func(context.Context, []string) ([]byte, error) {
		return nil, &CommandError{Message: "[ERROR] no config"}
	}
	if _, err := m.List(context.Background(), tgt); !IsCLIRefusal(err) {
		t.Errorf("list refused: %v", err)
	}
	m.Run = func(context.Context, []string) ([]byte, error) { return []byte(`{}`), nil }
	if l, err := m.List(context.Background(), tgt); err != nil || l.Machines == nil || len(l.Machines) != 0 {
		t.Errorf("empty list: %+v %v", l, err)
	}
	m.Run = func(ctx context.Context, _ []string) ([]byte, error) { <-ctx.Done(); return nil, ctx.Err() }
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := m.runFor(ctx, tgt, time.Millisecond, "machine"); err == nil || !strings.Contains(err.Error(), "in time") {
		t.Errorf("timeout: %v", err)
	}
}

func TestMachineUserKey(t *testing.T) {
	m, f := newTestMachines(&fakeMachineCLI{userKey: `{"found":true,"path":"/h/.ssh/id_rsa.pub","key":"ssh-rsa AAAA me@pc","type":"ssh-rsa"}`})
	tgt := NativeTarget("termote")
	var asked []MachineConfirm
	k, err := m.UserKey(context.Background(), tgt, true, answers(&asked, true))
	if err != nil || !k.Found || k.Created || !k.Asked || len(asked) != 0 || len(f.ran) != 1 {
		t.Fatalf("found: %+v %v %v", k, err, asked)
	}
	m, f = newTestMachines(&fakeMachineCLI{userKey: `{"found":false,"path":"/h/.ssh/id_ed25519.pub"}`})
	if k, err := m.UserKey(context.Background(), tgt, false, answers(&asked, true)); err != nil || k.Found || len(asked) != 0 {
		t.Fatalf("read only: %+v %v", k, err)
	}
	k, err = m.UserKey(context.Background(), tgt, true, answers(&asked, false))
	if err != nil || k.Found || k.Asked || k.Path != "/h/.ssh/id_ed25519.pub" || len(asked) != 1 || !asked[0].Risky ||
		!strings.Contains(asked[0].Message, "without a passphrase") || has(f.ran[len(f.ran)-1], "--create") {
		t.Fatalf("no: %+v %v %+v", k, err, asked)
	}
	k, err = m.UserKey(context.Background(), tgt, true, answers(&asked, true))
	if err != nil || !k.Found || !k.Created || !slices.Equal(f.ran[len(f.ran)-1], []string{"termote", "machine", "user-key", "--json", "--create"}) {
		t.Fatalf("created: %+v %v", k, err)
	}
	m.Run = func(context.Context, []string) ([]byte, error) { return []byte("x"), nil }
	if _, err := m.UserKey(context.Background(), tgt, false, nil); err == nil {
		t.Error("garbage")
	}
	if err := m.begin(tgt); err != nil {
		t.Fatal(err)
	}
	m.Run = func(context.Context, []string) ([]byte, error) { return []byte(`{"found":false}`), nil }
	if _, err := m.UserKey(context.Background(), tgt, true, nil); !errors.Is(err, errPhoneBusy) {
		t.Errorf("busy: %v", err)
	}
}

func TestMachineTexts(t *testing.T) {
	c := MachineConnectText("en", "this computer", "box")
	if !strings.Contains(c.Message, "Connect to box to add it to Termote on this computer?") || c.Risky {
		t.Errorf("connect %+v", c)
	}
	k := MachineHostKeyText("en", MachineScan{Alias: "box", Keys: []MachineHostKey{{Type: "ssh-ed25519", Fingerprint: fpEd}}})
	if !k.Risky || !strings.Contains(k.Message, "ssh-keygen -lf") || strings.Contains(k.Message, "reached through") {
		t.Errorf("unknown key %+v", k)
	}
	k = MachineHostKeyText("en", MachineScan{Alias: "box", Keys: []MachineHostKey{{Type: "ssh-ed25519", Fingerprint: fpEd, Known: true}}})
	if k.Risky || !strings.Contains(k.Message, "(in your known_hosts)") {
		t.Errorf("known key %+v", k)
	}
	for flag, yes := range map[string]string{"allow-key": "Install the key", "allow-install": "Install", "allow-update": "Update", "other": "Yes"} {
		if q := MachineQuestionText("en", "box", MachineQuestion{Flag: flag, Text: "Q?"}); q.Yes != yes || !strings.HasPrefix(q.Message, "Q?") {
			t.Errorf("%s: %+v", flag, q)
		}
	}
	if got := cleanText("a\nb\tc​d\x1b"); got != "a b cd" {
		t.Errorf("clean %q", got)
	}
	if got := cleanText(strings.Repeat("é", machineTextMax+1)); len([]rune(got)) != machineTextMax+1 || !strings.HasSuffix(got, "…") {
		t.Errorf("bounded %d", len([]rune(got)))
	}
	if !validMachineLabel("Box 1") || validMachineLabel("") || validMachineLabel("a\x00") || validMachineLabel(strings.Repeat("a", 65)) {
		t.Error("labels")
	}
}

// Only names an alias could be come through, each once, bounded; a Termote
// without the command offers none rather than failing the section.
func TestMachineHosts(t *testing.T) {
	tgt := NativeTarget("termote")
	answer := `{"hosts":["pi","-oProxyCommand=x","a b","pi","box.local","` + strings.Repeat("a", 65) + `"]}`
	var argv []string
	m := &Machines{Run: func(_ context.Context, a []string) ([]byte, error) { argv = a; return []byte(answer), nil }}
	h, err := m.Hosts(context.Background(), tgt)
	if err != nil || !slices.Equal(h.Hosts, []string{"pi", "box.local"}) || !slices.Equal(argv, []string{"termote", "machine", "ssh-hosts", "--json"}) {
		t.Fatalf("%v %v %v", h, err, argv)
	}
	var names []string
	for i := range machineHostsMax + 5 {
		names = append(names, `"h`+strconv.Itoa(i)+`"`)
	}
	answer = `{"hosts":[` + strings.Join(names, ",") + `]}`
	if h, err := m.Hosts(context.Background(), tgt); err != nil || len(h.Hosts) != machineHostsMax || h.Hosts[0] != "h0" {
		t.Errorf("bounded: %d %v", len(h.Hosts), err)
	}
	for _, bad := range []string{"nope", `{"hosts":["` + strings.Repeat("a", machineHostsOutMax) + `"]}`} {
		answer = bad
		if h, err := m.Hosts(context.Background(), tgt); err == nil || h.Hosts == nil || len(h.Hosts) != 0 {
			t.Errorf("%.20s: %v %v", bad, h, err)
		}
	}
	m.Run = func(context.Context, []string) ([]byte, error) {
		return nil, &CommandError{Message: "unknown machine command: ssh-hosts (use: add)"}
	}
	if h, err := m.Hosts(context.Background(), tgt); err != nil || h.Hosts == nil || len(h.Hosts) != 0 {
		t.Errorf("old: %v %v", h, err)
	}
	m.Run = func(context.Context, []string) ([]byte, error) {
		return nil, &CommandError{Message: "broken config dir"}
	}
	if _, err := m.Hosts(context.Background(), tgt); err == nil {
		t.Error("a refusal was dropped")
	}
}
