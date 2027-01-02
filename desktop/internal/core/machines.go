package core

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"
)

// Machines: Settings > Machines lists the machines the target's Termote
// reaches over SSH, adds one and removes one, each by running the target's
// own CLI as the user would (`termote machine`, cli_machine_consent.go on
// the server). Adding is a wizard the app drives, never the page:
//
//  1. The page sends an alias only. A native dialog names it before
//     anything reaches the network ("Connect to <alias>?").
//  2. `machine add <alias> --scan-host-key --json` reads its host keys with
//     the user's own ssh, without logging in; a native dialog shows their
//     fingerprints ("Is this machine <alias>?"). The keys the user accepted
//     stay in the app, with the alias (pending), never in the page.
//  3. `machine add <alias> --host-key=<fp>... --dry-run --json` logs in with
//     the user's key and lists the questions the add would ask. A machine
//     that only takes a password says so (login false): the page shows the
//     user's own public key (`machine user-key --json`, made after a native
//     dialog with --create) to put on the machine, then checks again.
//  4. Add: the questions are read again, each asked in a native dialog, and
//     `machine add <alias> --label=<l> --host-key=<fp>... --allow-...` runs
//     with only the flags of the questions the user agreed to: never --yes,
//     and the CLI refuses a question that came up since.
//
// Removing asks in a native dialog whether to take Termote's key off the
// machine too: `machine remove <id> --yes` or `--keep-remote-key`. The page
// sends a machine's id, never an argv; every value goes in one argument.
//
// Disabling (`machine disable <id>`) and enabling again ask nothing: the
// machine, its key and its host key stay as the user added them.

const (
	// machinesBodyMax bounds a request's body.
	machinesBodyMax = 4 << 10
	// machinePendingTTL is how long the keys accepted in step 2 wait for the
	// add.
	machinePendingTTL = 30 * time.Minute
	// machineScanTimeout bounds a scan or a check (each runs ssh, through a
	// jump host maybe); machineAddTimeout an add, which may install or
	// update Termote on the machine.
	machineScanTimeout = 2 * time.Minute
	machineAddTimeout  = 15 * time.Minute
	// machineTextMax bounds a question's text shown in a dialog.
	machineTextMax = 400
)

// machineAliasRe is the CLI's aliasRe: it starts with a letter or digit, so
// ssh never reads it as an option.
var machineAliasRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$`)

var (
	machineFingerprintRe = regexp.MustCompile(`^SHA256:[A-Za-z0-9+/]{43}$`)
	machineVersionRe     = regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.-]+)?$`)
)

// The refusals of the machine routes.
var (
	errMachineAlias   = phoneErr(http.StatusBadRequest, "bad_alias", "use a Host of ~/.ssh/config or a host name: letters, digits, '.', '_', '-', at most 64")
	errMachineLabel   = phoneErr(http.StatusBadRequest, "bad_label", "a name of 1 to 64 printable characters, without spaces around it")
	errMachineID      = phoneErr(http.StatusBadRequest, "bad_request", "not a machine id")
	errMachineNone    = phoneErr(http.StatusConflict, "no_pending", "no machine is being added: start again")
	errMachineNoLogin = phoneErr(http.StatusConflict, "no_login", "your ssh cannot log in to the machine without a password yet")
	errMachineNoKey   = phoneErr(http.StatusBadGateway, "no_host_key", "the machine offered no host key")
	errMachinesOld    = phoneErr(http.StatusUpgradeRequired, "old", "this Termote is too old to add machines from the app; update it, then try again")
	errMachineOffOld  = phoneErr(http.StatusUpgradeRequired, "old", "this Termote is too old to disable a machine; update it, then try again")
	errMachineUnknown = phoneErr(http.StatusNotFound, "not_found", "no such machine")
)

// MachineStatus is one machine as Settings lists it: never its alias.
type MachineStatus struct {
	ID     string `json:"id"`
	Label  string `json:"label"`
	Status string `json:"status"`
}

// MachineList is what GET /desktop/machines answers.
type MachineList struct {
	Machines []MachineStatus `json:"machines"`
	// Adding is the alias being added (steps 2 to 4), "" when none.
	Adding string `json:"adding,omitempty"`
}

// MachineHostKey is one host key a scan read.
type MachineHostKey struct {
	Type        string `json:"type"`
	Fingerprint string `json:"fingerprint"`
	Known       bool   `json:"known"`
}

// MachineScan is what --scan-host-key prints.
type MachineScan struct {
	Alias string           `json:"alias"`
	Keys  []MachineHostKey `json:"keys"`
	Via   string           `json:"via"`
}

// MachineQuestion is one question of the add, as --dry-run prints it.
type MachineQuestion struct {
	Flag  string `json:"flag"`
	Value string `json:"value,omitempty"`
	Text  string `json:"text"`
}

// arg is the flag that agrees to q, after checkQuestion.
func (q MachineQuestion) arg() string {
	if q.Value == "" {
		return "--" + q.Flag
	}
	return "--" + q.Flag + "=" + q.Value
}

// MachineCheck is what --dry-run prints, and the check the page shows.
type MachineCheck struct {
	// Asked: false when the user said no to a dialog (nothing else is set).
	Asked     bool              `json:"asked"`
	Alias     string            `json:"alias,omitempty"`
	HostKey   string            `json:"hostKey,omitempty"`
	Login     bool              `json:"login"`
	Version   string            `json:"version,omitempty"`
	Questions []MachineQuestion `json:"questions"`
	Message   string            `json:"message,omitempty"`
}

// MachineAdded is what the add answers: Added false when the user said no
// to a question.
type MachineAdded struct {
	Added bool   `json:"added"`
	Label string `json:"label,omitempty"`
}

// MachineRemoved is what the removal answers: Removed false after Cancel.
type MachineRemoved struct {
	Removed bool `json:"removed"`
	// KeyKept: Termote's key stays on the machine.
	KeyKept bool `json:"keyKept"`
}

// MachineEnabled is what disabling or enabling a machine answers.
type MachineEnabled struct {
	Enabled bool `json:"enabled"`
}

// UserKey is the user's own public SSH key on the target (`machine user-key
// --json`), for a machine that only takes a password.
type UserKey struct {
	Found       bool   `json:"found"`
	Created     bool   `json:"created"`
	Path        string `json:"path"`
	Key         string `json:"key,omitempty"`
	Type        string `json:"type,omitempty"`
	Fingerprint string `json:"fingerprint,omitempty"`
	// Asked: false when the user said no to creating one.
	Asked bool `json:"asked"`
}

// MachineConfirm is a native dialog's question: Risky makes Cancel the
// default button.
type MachineConfirm struct {
	Title, Message, Yes string
	Risky               bool
}

// MachineRemoveChoice is the removal's dialog: 0 removes the key from the
// machine too, 1 keeps it there, -1 cancels.
type MachineRemoveChoice struct {
	Title, Message string
	// Choices are the buttons, in that order: with the key, keeping it.
	Choices []string
}

// machinePending is an add between its host key and its end.
type machinePending struct {
	alias string
	fps   []string
	at    time.Time
}

// Machines runs the machine commands of the targets.
type Machines struct {
	Run Runner
	// Lang is the language of the dialogs (English when nil).
	Lang func() string
	now  func() time.Time

	mu      sync.Mutex
	asking  map[string]bool
	pending map[string]machinePending
}

// NewMachines returns the machines of the targets, run with their CLI.
func NewMachines() *Machines { return &Machines{Run: RunCommand} }

func (m *Machines) clock() time.Time {
	if m.now != nil {
		return m.now()
	}
	return time.Now()
}

// begin marks t's dialog or command running; end ends it.
func (m *Machines) begin(t Target) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.asking[t.ID] {
		return errPhoneBusy
	}
	if m.asking == nil {
		m.asking = map[string]bool{}
	}
	m.asking[t.ID] = true
	return nil
}

func (m *Machines) end(t Target) {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.asking, t.ID)
}

// adding is t's add between its host key and its end, if not too old.
func (m *Machines) adding(t Target) (machinePending, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	p, ok := m.pending[t.ID]
	if ok && m.clock().Sub(p.at) > machinePendingTTL {
		delete(m.pending, t.ID)
		return machinePending{}, false
	}
	return p, ok
}

func (m *Machines) setPending(t Target, p *machinePending) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if p == nil {
		delete(m.pending, t.ID)
		return
	}
	if m.pending == nil {
		m.pending = map[string]machinePending{}
	}
	m.pending[t.ID] = *p
}

// Forget drops t's add in progress (the page's Cancel).
func (m *Machines) Forget(t Target) { m.setPending(t, nil) }

// runFor runs args on t within d.
func (m *Machines) runFor(ctx context.Context, t Target, d time.Duration, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, d)
	defer cancel()
	out, err := m.Run(ctx, t.Command(args...))
	if ctx.Err() != nil {
		return nil, errors.New("termote did not answer in time")
	}
	return out, err
}

// List reads t's machines with their status.
func (m *Machines) List(ctx context.Context, t Target) (MachineList, error) {
	out, err := m.runFor(ctx, t, machineScanTimeout, "machine", "status", "--json")
	if err != nil {
		return MachineList{}, cliRefusal(err)
	}
	var l MachineList
	if json.Unmarshal(out, &l) != nil {
		return MachineList{}, errors.New("termote gave no answer to read")
	}
	if l.Machines == nil {
		l.Machines = []MachineStatus{}
	}
	if p, ok := m.adding(t); ok {
		l.Adding = p.alias
	}
	return l, nil
}

// MachineConnectText is the dialog, in lang, before anything reaches alias.
func MachineConnectText(lang, target, alias string) MachineConfirm {
	return MachineConfirm{Title: NativeText(lang, "machine.connectTitle"), Yes: NativeText(lang, "machine.connectYes"),
		Message: NativeText(lang, "machine.connect", alias, target)}
}

// MachineHostKeyText is the dialog, in lang, that shows the keys a scan read.
func MachineHostKeyText(lang string, s MachineScan) MachineConfirm {
	var b strings.Builder
	b.WriteString(NativeText(lang, "machine.keyHead", s.Alias) + "\n")
	known := false
	for _, k := range s.Keys {
		fmt.Fprintf(&b, "  %s %s", k.Type, k.Fingerprint)
		if k.Known {
			b.WriteString(strings.Repeat(marksOf(lang).sentenceGap, 2) + NativeText(lang, "machine.keyKnown"))
			known = true
		}
		b.WriteString("\n")
	}
	if s.Via != "" {
		b.WriteString("\n" + NativeText(lang, "machine.keyVia", s.Via) + "\n")
	}
	if known {
		b.WriteString("\n" + NativeText(lang, "machine.keyTrusted"))
	} else {
		b.WriteString("\n" + NativeText(lang, "machine.keyCompare"))
	}
	b.WriteString(marksOf(lang).sentenceGap + NativeText(lang, "machine.keyOnly"))
	return MachineConfirm{Title: NativeText(lang, "machine.keyTitle", s.Alias), Yes: NativeText(lang, "machine.keyYes", s.Alias),
		Message: b.String(), Risky: !known}
}

// machineFlagTexts are the yes button and the note, in nativeTexts, of each
// question of the add.
var machineFlagTexts = map[string][2]string{
	"allow-key":     {"machine.allowKeyYes", "machine.allowKey"},
	"allow-install": {"machine.allowInstallYes", "machine.allowInstall"},
	"allow-update":  {"machine.allowUpdateYes", "machine.allowUpdate"},
}

// MachineQuestionText is the dialog, in lang, of one of the add's questions;
// the question itself stays as the CLI wrote it.
func MachineQuestionText(lang, alias string, q MachineQuestion) MachineConfirm {
	c := MachineConfirm{Title: NativeText(lang, "machine.addTitle", alias), Message: q.Text, Yes: NativeText(lang, "machine.yes")}
	if t, ok := machineFlagTexts[q.Flag]; ok {
		c.Yes = NativeText(lang, t[0])
		c.Message += "\n\n" + NativeText(lang, t[1])
	}
	return c
}

// MachineRemoveText is the removal's dialog, in lang.
func MachineRemoveText(lang, target, label string) MachineRemoveChoice {
	return MachineRemoveChoice{Title: NativeText(lang, "machine.removeTitle", label),
		Message: NativeText(lang, "machine.remove", label, target),
		Choices: []string{NativeText(lang, "machine.removeWithKey"), NativeText(lang, "machine.removeKeepKey")}}
}

// UserKeyCreateText is the dialog, in lang, before ssh-keygen makes the user
// a key.
func UserKeyCreateText(lang, target string) MachineConfirm {
	return MachineConfirm{Title: NativeText(lang, "machine.userKeyTitle"), Yes: NativeText(lang, "machine.userKeyYes"), Risky: true,
		Message: NativeText(lang, "machine.userKey", target)}
}

// cleanText is s for a dialog: one paragraph, no control characters,
// bounded.
func cleanText(s string) string {
	s = strings.Map(func(r rune) rune {
		if r == '\n' || r == '\t' {
			return ' '
		}
		if unicode.IsControl(r) || unicode.In(r, unicode.Cf) {
			return -1
		}
		return r
	}, strings.TrimSpace(s))
	if r := []rune(s); len(r) > machineTextMax {
		s = string(r[:machineTextMax]) + "…"
	}
	return s
}

// checkQuestion refuses a question the app cannot agree to with a flag of
// its own: only these flags, and a version for a value.
func checkQuestion(q MachineQuestion) error {
	ok := false
	switch q.Flag {
	case "allow-key":
		ok = q.Value == ""
	case "allow-install":
		ok = q.Value == "latest" || machineVersionRe.MatchString(q.Value)
	case "allow-update":
		ok = machineVersionRe.MatchString(q.Value)
	}
	if !ok || strings.TrimSpace(q.Text) == "" {
		return fmt.Errorf("termote asked a question the app does not know (%s)", cleanText(q.Flag))
	}
	return nil
}

// machineCommandError is the CLI's line, or errMachinesOld for a Termote
// without the flags the app passes.
func machineCommandError(err error) error {
	for _, f := range []string{"scan-host-key", "host-key", "allow-key", "dry-run", "json", "create"} {
		if optionFlagRefused(err, f) {
			return errMachinesOld
		}
	}
	var ce *CommandError
	if errors.As(err, &ce) && strings.Contains(ce.Message, "unknown machine command: user-key") {
		return errMachinesOld
	}
	return cliRefusal(err)
}

// Scan asks the user to connect to alias (confirm), reads its host keys,
// asks whether they are the machine's, and on yes keeps them with the alias
// and checks the machine (Check).
func (m *Machines) Scan(ctx context.Context, t Target, alias string, confirm func(MachineConfirm) bool) (MachineCheck, error) {
	if !machineAliasRe.MatchString(alias) {
		return MachineCheck{}, errMachineAlias
	}
	if err := m.begin(t); err != nil {
		return MachineCheck{}, err
	}
	defer m.end(t)
	m.setPending(t, nil)
	if !confirm(MachineConnectText(langOf(m.Lang), t.Label, alias)) {
		return MachineCheck{}, nil
	}
	ctx = context.WithoutCancel(ctx)
	out, err := m.runFor(ctx, t, machineScanTimeout, "machine", "add", alias, "--scan-host-key", "--json")
	if err != nil {
		return MachineCheck{}, machineCommandError(err)
	}
	var s MachineScan
	if json.Unmarshal(out, &s) != nil {
		return MachineCheck{}, errors.New("termote gave no answer to read")
	}
	s.Alias, s.Via = alias, cleanText(s.Via)
	var fps []string
	for i, k := range s.Keys {
		if !machineFingerprintRe.MatchString(k.Fingerprint) {
			return MachineCheck{}, errors.New("termote gave a host key the app cannot read")
		}
		s.Keys[i].Type = cleanText(k.Type)
		fps = append(fps, k.Fingerprint)
	}
	if len(fps) == 0 {
		return MachineCheck{}, errMachineNoKey
	}
	if !confirm(MachineHostKeyText(langOf(m.Lang), s)) {
		return MachineCheck{}, nil
	}
	m.setPending(t, &machinePending{alias: alias, fps: fps, at: m.clock()})
	return m.check(ctx, t)
}

// Check checks the machine being added again (after the user put their key
// on it).
func (m *Machines) Check(ctx context.Context, t Target) (MachineCheck, error) {
	if err := m.begin(t); err != nil {
		return MachineCheck{}, err
	}
	defer m.end(t)
	return m.check(context.WithoutCancel(ctx), t)
}

func (m *Machines) check(ctx context.Context, t Target) (MachineCheck, error) {
	p, ok := m.adding(t)
	if !ok {
		return MachineCheck{}, errMachineNone
	}
	args := []string{"machine", "add", p.alias}
	for _, fp := range p.fps {
		args = append(args, "--host-key="+fp)
	}
	out, err := m.runFor(ctx, t, machineScanTimeout, append(args, "--dry-run", "--json")...)
	if err != nil {
		return MachineCheck{}, machineCommandError(err)
	}
	var c MachineCheck
	if json.Unmarshal(out, &c) != nil {
		return MachineCheck{}, errors.New("termote gave no answer to read")
	}
	c.Asked, c.Alias, c.Message, c.Version = true, p.alias, cleanText(c.Message), cleanText(c.Version)
	if c.Questions == nil || !c.Login {
		c.Questions = []MachineQuestion{}
	}
	for i, q := range c.Questions {
		if err := checkQuestion(q); err != nil {
			return MachineCheck{}, err
		}
		c.Questions[i].Text = cleanText(q.Text)
	}
	return c, nil
}

// validMachineLabel is the CLI's validLabel.
func validMachineLabel(l string) bool {
	if l == "" || len(l) > 64 || strings.TrimSpace(l) != l {
		return false
	}
	for _, r := range l {
		if !unicode.IsPrint(r) {
			return false
		}
	}
	return true
}

// Add adds the machine being added, named label ("" for its alias): the
// questions are read again and each asked (confirm); the add runs with the
// flags of those the user agreed to.
func (m *Machines) Add(ctx context.Context, t Target, label string, confirm func(MachineConfirm) bool) (MachineAdded, error) {
	if label != "" && !validMachineLabel(label) {
		return MachineAdded{}, errMachineLabel
	}
	if err := m.begin(t); err != nil {
		return MachineAdded{}, err
	}
	defer m.end(t)
	ctx = context.WithoutCancel(ctx)
	c, err := m.check(ctx, t)
	if err != nil {
		return MachineAdded{}, err
	}
	if !c.Login {
		return MachineAdded{}, errMachineNoLogin
	}
	p, _ := m.adding(t)
	args := []string{"machine", "add", p.alias}
	if label != "" {
		args = append(args, "--label="+label)
	}
	for _, fp := range p.fps {
		args = append(args, "--host-key="+fp)
	}
	for _, q := range c.Questions {
		if !confirm(MachineQuestionText(langOf(m.Lang), p.alias, q)) {
			return MachineAdded{}, nil
		}
		args = append(args, q.arg())
	}
	if _, err := m.runFor(ctx, t, machineAddTimeout, args...); err != nil {
		return MachineAdded{}, machineCommandError(err)
	}
	m.setPending(t, nil)
	return MachineAdded{Added: true, Label: cmpOr(label, p.alias)}, nil
}

// Remove removes machine id after the user chose (choose) whether its key
// leaves the machine too.
func (m *Machines) Remove(ctx context.Context, t Target, id string, choose func(MachineRemoveChoice) int) (MachineRemoved, error) {
	if !machineIDRe.MatchString(id) {
		return MachineRemoved{}, errMachineID
	}
	if err := m.begin(t); err != nil {
		return MachineRemoved{}, err
	}
	defer m.end(t)
	l, err := m.List(ctx, t)
	if err != nil {
		return MachineRemoved{}, err
	}
	label := ""
	for _, ms := range l.Machines {
		if ms.ID == id {
			label = cleanText(ms.Label)
		}
	}
	if label == "" {
		return MachineRemoved{}, errMachineUnknown
	}
	flag := ""
	switch choose(MachineRemoveText(langOf(m.Lang), t.Label, label)) {
	case 0:
		flag = "--yes"
	case 1:
		flag = "--keep-remote-key"
	default:
		return MachineRemoved{}, nil
	}
	if _, err := m.runFor(context.WithoutCancel(ctx), t, machineScanTimeout, "machine", "remove", id, flag); err != nil {
		return MachineRemoved{}, cliRefusal(err)
	}
	return MachineRemoved{Removed: true, KeyKept: flag == "--keep-remote-key"}, nil
}

// SetEnabled disables machine id, or enables it again.
func (m *Machines) SetEnabled(ctx context.Context, t Target, id string, on bool) (MachineEnabled, error) {
	if !machineIDRe.MatchString(id) {
		return MachineEnabled{}, errMachineID
	}
	if err := m.begin(t); err != nil {
		return MachineEnabled{}, err
	}
	defer m.end(t)
	cmd := "disable"
	if on {
		cmd = "enable"
	}
	if _, err := m.runFor(context.WithoutCancel(ctx), t, machineScanTimeout, "machine", cmd, id); err != nil {
		var ce *CommandError
		if errors.As(err, &ce) && strings.Contains(ce.Message, "unknown machine command: "+cmd) {
			return MachineEnabled{}, errMachineOffOld
		}
		return MachineEnabled{}, cliRefusal(err)
	}
	return MachineEnabled{Enabled: on}, nil
}

// MachineHosts is what GET /desktop/machines/hosts answers: the Host names
// of the target's ~/.ssh/config not added yet (`machine ssh-hosts --json`),
// for the page to offer as an alias. Names only, never a block's other
// lines; a Termote without the command answers none.
type MachineHosts struct {
	Hosts []string `json:"hosts"`
}

// machineHostsMax bounds the names kept, machineHostsOutMax the CLI's answer.
const (
	machineHostsMax    = 200
	machineHostsOutMax = 64 << 10
)

// Hosts reads t's ssh config Host names: each one an alias Scan would take,
// at most machineHostsMax.
func (m *Machines) Hosts(ctx context.Context, t Target) (MachineHosts, error) {
	none := MachineHosts{Hosts: []string{}}
	out, err := m.runFor(ctx, t, machineScanTimeout, "machine", "ssh-hosts", "--json")
	if err != nil {
		var ce *CommandError
		if errors.As(err, &ce) && strings.Contains(ce.Message, "unknown machine command: ssh-hosts") {
			return none, nil
		}
		return none, cliRefusal(err)
	}
	var h MachineHosts
	if len(out) > machineHostsOutMax || json.Unmarshal(out, &h) != nil {
		return none, errors.New("termote gave no answer to read")
	}
	for _, a := range h.Hosts {
		if len(none.Hosts) < machineHostsMax && machineAliasRe.MatchString(a) && !slices.Contains(none.Hosts, a) {
			none.Hosts = append(none.Hosts, a)
		}
	}
	return none, nil
}

// UserKey reads the user's public key on t; create makes one after the
// user said yes (confirm) when they have none.
func (m *Machines) UserKey(ctx context.Context, t Target, create bool, confirm func(MachineConfirm) bool) (UserKey, error) {
	read := func(args ...string) (UserKey, error) {
		out, err := m.runFor(context.WithoutCancel(ctx), t, machineScanTimeout, append([]string{"machine", "user-key", "--json"}, args...)...)
		if err != nil {
			return UserKey{}, machineCommandError(err)
		}
		var k UserKey
		if len(out) > autoPairMaxOut || json.Unmarshal(out, &k) != nil {
			return UserKey{}, errors.New("termote gave no answer to read")
		}
		k.Asked = true
		return k, nil
	}
	k, err := read()
	if err != nil || k.Found || !create {
		return k, err
	}
	if err := m.begin(t); err != nil {
		return UserKey{}, err
	}
	defer m.end(t)
	if !confirm(UserKeyCreateText(langOf(m.Lang), t.Label)) {
		return UserKey{Path: k.Path}, nil
	}
	return read("--create")
}
