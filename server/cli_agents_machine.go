package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// termote agents --machine <label | id>: every agents command but ask and
// automation runs on one of this server's machines (termote machine add), through this
// server's proxy to it (/api/machines/<id>/mux/..., machine_proxy.go) on the
// local socket: nothing new reaches this server from the machine. The pane
// this command runs in is always this server's (selfPaneIn), never one of
// the machine's, whatever its ids; the machine keeps the jobs started from
// here under this server's origin key (originKey), and this server keeps
// which of its panes started each (remote_jobs.go), the one source of
// --mine for a machine's jobs.

// agentsTarget is the machine a command reaches; the zero value is this
// server.
type agentsTarget struct {
	id    string
	label string
	// ref names the machine in the commands this one prints: its label
	// when only it has it and it is a plain word, else its id.
	ref  string
	port int
	// self: this server's pane this command runs in, read once.
	self *originSelf
	// index: this server's index of the jobs on its machines, read once.
	index []remoteJob
	read  bool
}

// machineName names the machine an answer is of, in --json.
type machineName struct {
	ID    string `json:"id"`
	Label string `json:"label"`
}

// agentsJSON writes v, naming the machine reached (--machine) in a machine
// field of an object.
func (c *cli) agentsJSON(v any) error {
	if c.machine.id == "" {
		return writeJSON(c.out, v)
	}
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	var obj map[string]any
	if json.Unmarshal(b, &obj) != nil || obj == nil {
		return writeJSON(c.out, v)
	}
	obj["machine"] = machineName{ID: c.machine.id, Label: c.machine.label}
	return writeJSON(c.out, obj)
}

// originSelf is the pane this command runs in on this server.
type originSelf struct {
	pane string // "" when not known for sure
	key  string // its activity key
	// instance: this server's instance id (originKey).
	instance string
}

// machineSep separates a machine from a pane or a job in a reference that
// names both (<machine>::<pane>@<seq>, --job <machine>::<id>): no backend's
// pane id or job id has it, so a reference without it is this server's.
const machineSep = "::"

// machineRefWordRe is a label a printed command may name a machine by.
var machineRefWordRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)

// localMuxPaths stay on this server under --machine: its machines, its index
// of their jobs, and the orchestrator's questions to the user.
var localMuxPaths = []string{"/api/mux/machines", remoteJobsRoute, "/api/mux/asks"}

// machineAPIPath is path on machine id through this server's proxy: every
// /api/mux/ route but localMuxPaths.
func machineAPIPath(id, path string) string {
	rest, ok := strings.CutPrefix(path, "/api/mux/")
	if id == "" || !ok {
		return path
	}
	for _, p := range localMuxPaths {
		if path == p || strings.HasPrefix(path, p+"/") || strings.HasPrefix(path, p+"?") {
			return path
		}
	}
	return "/api/machines/" + id + "/mux/" + rest
}

// splitMachineFlag takes --machine <m> (or --machine=<m>) out of args.
func splitMachineFlag(args []string) (string, []string, bool, error) {
	var rest []string
	machine, set := "", false
	for i := 0; i < len(args); i++ {
		a := args[i]
		name, value, hasValue := strings.Cut(a, "=")
		if name != "--machine" && name != "-machine" {
			rest = append(rest, a)
			continue
		}
		if set {
			return "", nil, false, usageError("--machine is given twice\n%s", agentsUsage)
		}
		if !hasValue {
			if i+1 >= len(args) {
				return "", nil, false, usageError("--machine takes a machine's label or id (see: termote machine list)\n%s", agentsUsage)
			}
			i++
			value = args[i]
		}
		if value == "" {
			return "", nil, false, usageError("--machine takes a machine's label or id (see: termote machine list)")
		}
		machine, set = value, true
	}
	return machine, rest, set, nil
}

// machinesGet lists this server's machines.
func (c *cli) machinesGet(port int) ([]MachineInfo, error) {
	var out struct {
		Machines []MachineInfo `json:"machines"`
	}
	r, err := c.agentsCallOn(port, "", http.MethodGet, "/api/mux/machines", nil, agentsReadTimeout)
	if err != nil {
		return nil, err
	}
	if r.status != http.StatusOK {
		return nil, agentsRefusal(r)
	}
	if err := json.Unmarshal(r.body, &out); err != nil {
		return nil, fmt.Errorf("unexpected answer from the server: %v", err)
	}
	return out.Machines, nil
}

// findMachineInfo is the machine named key, its id before a label, as
// termote machine does (findMachine); one of several with that label is
// named by its id only.
func findMachineInfo(list []MachineInfo, key string) (MachineInfo, error) {
	for _, m := range list {
		if m.ID == key {
			return m, nil
		}
	}
	var found []MachineInfo
	for _, m := range list {
		if m.Label == key {
			found = append(found, m)
		}
	}
	switch {
	case len(found) == 1 && strings.Contains(key, machineSep):
		return MachineInfo{}, usageError("the label of machine %s holds %q: name it by its id", found[0].ID, machineSep)
	case len(found) == 1:
		return found[0], nil
	case len(found) > 1:
		ids := make([]string, len(found))
		for i, m := range found {
			ids[i] = m.ID
		}
		return MachineInfo{}, usageError("%d machines are labeled %q; name one by its id: %s", len(found), plainText(key), strings.Join(ids, ", "))
	}
	return MachineInfo{}, usageError("no machine is named %q; see: termote machine list", plainText(key))
}

// machineRefFor is how printed commands name m among list.
func machineRefFor(list []MachineInfo, m MachineInfo) string {
	if !machineRefWordRe.MatchString(m.Label) || m.Label == m.ID {
		return m.ID
	}
	for _, o := range list {
		if o.ID != m.ID && (o.Label == m.Label || o.ID == m.Label) {
			return m.ID
		}
	}
	return m.Label
}

// resolveMachine makes key the target of this command.
func (c *cli) resolveMachine(key string) error {
	port, err := c.agentsPort()
	if err != nil {
		return err
	}
	list, err := c.machinesGet(port)
	if err != nil {
		return err
	}
	m, err := findMachineInfo(list, key)
	if err != nil {
		return err
	}
	c.machine = agentsTarget{id: m.ID, label: m.Label, ref: machineRefFor(list, m), port: port}
	return nil
}

// agentsOnMachine runs an agents command on machine key: what it prints
// names the machine, and every command it prints reaches the machine too.
func (c *cli) agentsOnMachine(key string, args []string) error {
	if args[0] == "ask" {
		return usageError("the questions for the user are this server's: termote agents ask runs without --machine (ask add --job <machine>::<id> names a machine's job)")
	}
	if args[0] == "automation" {
		return usageError("Automation is turned off where it runs: termote agents automation off on that machine, or in the PWA's Settings > Automation with the machine open")
	}
	// A scope choice, not a guard: machineHintWriter rewrites the command
	// lines a prompt holds, and the file moves as a file.
	if args[0] == "job" && len(args) > 1 && (args[1] == "export" || args[1] == "import") {
		return usageError("job export and job import run on this machine only: copy the file")
	}
	if err := c.resolveMachine(key); err != nil {
		return err
	}
	defer func() { c.machine = agentsTarget{} }()
	out, errOut := c.out, c.errOut
	c.out, c.errOut = &machineHintWriter{w: out, ref: c.machine.ref}, &machineHintWriter{w: errOut, ref: c.machine.ref}
	defer func() { c.out, c.errOut = out, errOut }()
	if machineHeaderCommand(args) {
		fmt.Fprintf(c.out, "Machine %s (%s)\n\n", plainText(c.machine.label), c.machine.id)
	}
	return machineHintError(c.agentsDispatch(args), c.machine.ref)
}

// machineHeaderCommand: args print the agents or jobs of the machine as text,
// headed by its name (with --json, a machine field names it).
func machineHeaderCommand(args []string) bool {
	asJSON := false
	for _, a := range args {
		// As the flag package reads a boolean: one dash or two, any value
		// strconv.ParseBool takes, the last one given.
		name, value, given := strings.Cut(a, "=")
		if name != "--json" && name != "-json" {
			continue
		}
		if !given {
			value = "true"
		}
		if on, err := strconv.ParseBool(value); err == nil {
			asJSON = on
		}
	}
	if asJSON {
		return false
	}
	switch args[0] {
	case "list", "ls", "read", "jobs":
		return true
	case "job":
		return len(args) > 1 && args[1] == "show"
	case "schedule", "trigger":
		return len(args) > 1 && (args[1] == "list" || args[1] == "ls")
	}
	return false
}

// agentsCommandRe is a command line this CLI prints, up to its subcommand:
// under --machine it names the machine too. ask stays this server's.
var agentsCommandRe = regexp.MustCompile(`termote agents (list|ls|read|send|wait|answer|stop|diff|start|jobs|job|schedule|trigger)\b`)

func machineHint(s, ref string) string {
	return agentsCommandRe.ReplaceAllString(s, "termote agents --machine "+ref+" $1")
}

// machineHintWriter names the machine in every command line written.
type machineHintWriter struct {
	w   io.Writer
	ref string
}

func (m *machineHintWriter) Write(p []byte) (int, error) {
	if _, err := io.WriteString(m.w, machineHint(string(p), m.ref)); err != nil {
		return 0, err
	}
	return len(p), nil
}

// unhinted is w without the machine named in its commands: for what a
// machine sent (a prompt, a title), written as it is.
func unhinted(w io.Writer) io.Writer {
	if m, ok := w.(*machineHintWriter); ok {
		return m.w
	}
	return w
}

// hintedError is err with the machine named in its commands; its status
// stays err's.
type hintedError struct {
	err error
	msg string
}

func (e *hintedError) Error() string { return e.msg }
func (e *hintedError) Unwrap() error { return e.err }

func machineHintError(err error, ref string) error {
	if err == nil {
		return nil
	}
	var ee *exitError
	if errors.As(err, &ee) && ee == err {
		return &exitError{code: ee.code, msg: machineHint(ee.msg, ref)}
	}
	return &hintedError{err: err, msg: machineHint(err.Error(), ref)}
}

// machineReplyError words a refusal of this server's proxy to the machine;
// nil for any other answer.
func (c *cli) machineReplyError(r agentsReply) error {
	if c.machine.id == "" {
		return nil
	}
	return machineReplyErrorOf(c.machine.id, c.machine.label, r)
}

// machineReplyErrorOf is machineReplyError for the machine with this id.
func machineReplyErrorOf(id, label string, r agentsReply) error {
	if r.status != http.StatusBadGateway && r.status != http.StatusNotFound {
		return nil
	}
	name := plainText(label)
	code := r.failure().Code
	var err error
	switch code {
	case "machine_maybe_sent":
		return fmt.Errorf("%w (machine %s did not answer after it was sent)", errAgentsMaybeSent, name)
	case "machine_offline":
		err = fmt.Errorf("machine %s does not answer; check it: termote machine status", name)
	case "machine_unauthorized":
		err = fmt.Errorf("machine %s refused this server's connection; check it: termote machine status", name)
	case "machine_incompatible":
		err = fmt.Errorf("machine %s runs another Termote release; update both to the same one (termote machine status)", name)
	case "machine_unknown":
		err = fmt.Errorf("machine %s was removed; see: termote machine list", name)
	case "machine_disabled":
		err = fmt.Errorf("machine %s is disabled; the user enables it: termote machine enable %s", name, id)
	case "machine_route_forbidden":
		return fmt.Errorf("this is not available on another machine")
	default:
		return nil
	}
	return &machineCallError{code: code, err: err}
}

// machineCallError: this server's proxy could not reach the machine (code:
// machine_offline, machine_unauthorized, machine_incompatible,
// machine_disabled or machine_unknown); nothing was sent to it.
type machineCallError struct {
	code string
	err  error
}

func (e *machineCallError) Error() string { return e.err.Error() }

// machineCallCode is the code of a machineCallError in err's chain, or "".
func machineCallCode(err error) string {
	var me *machineCallError
	if errors.As(err, &me) {
		return me.code
	}
	return ""
}

// originSelfInfo is the pane this command runs in on this server, read
// from this server's snapshot once.
func (c *cli) originSelfInfo() originSelf {
	if c.machine.self != nil {
		return *c.machine.self
	}
	var o originSelf
	var s Snapshot
	if r, err := c.agentsCallOn(c.machine.port, "", http.MethodGet, "/api/mux/snapshot", nil, agentsReadTimeout); err == nil && r.status == http.StatusOK &&
		json.Unmarshal(r.body, &s) == nil {
		o.instance = s.InstanceID
		if o.pane = c.selfPaneIn(s); o.pane != "" {
			if p, ok := findAgentPane(s, o.pane); ok {
				o.key = p.key()
			}
		}
	}
	c.machine.self = &o
	return o
}

// originOwner is the owner the machine keeps for the jobs this pane makes
// or starts there: this server's origin key, "" when the pane is not known
// for sure (no job of the machine is this pane's then).
func (c *cli) originOwner() string {
	o := c.originSelfInfo()
	if o.key == "" || !machineIDRe.MatchString(o.instance) {
		return ""
	}
	return originKey(o.instance)
}

// remoteIndex is this server's index of the jobs on its machines.
func (c *cli) remoteIndex() []remoteJob {
	if !c.machine.read {
		var out struct {
			Jobs []remoteJob `json:"jobs"`
		}
		if r, err := c.agentsCallOn(c.machine.port, "", http.MethodGet, remoteJobsRoute, nil, agentsReadTimeout); err == nil && r.status == http.StatusOK {
			json.Unmarshal(r.body, &out)
		}
		c.machine.index, c.machine.read = out.Jobs, true
	}
	return c.machine.index
}

// mineJob: this pane made or started j, here, or on the machine reached
// (where the index says it is this pane's, and the machine keeps it as this
// server's).
func (c *cli) mineJob(j jobView, self string) bool {
	if !j.ownedBy(self) {
		return false
	}
	if c.machine.id == "" {
		return true
	}
	return remoteOwner(c.remoteIndex(), c.machine.id, j.ID) == c.originSelfInfo().key
}

// recordRemoteJob notes that this pane made or started job id on the
// machine reached; any failure is a warning: the job is there.
func (c *cli) recordRemoteJob(id string) {
	key := c.originSelfInfo().key
	if c.machine.id == "" || key == "" || !validTemplateID(id) {
		return
	}
	body := map[string]any{"machine": c.machine.id, "job": id, "owner": key}
	r, err := c.agentsCallOn(c.machine.port, "", http.MethodPost, remoteJobsRoute, body, agentsReadTimeout)
	if err == nil && r.status != http.StatusOK {
		err = agentsRefusal(r)
	}
	if err != nil {
		fmt.Fprintf(c.errOut, "%s this server did not note job %s as this pane's: %v (jobs --mine will not list it)\n", c.paint(ansiYellow, "[WARN]"), id, err)
		return
	}
	c.machine.read = false
}

// noteRemoteJobs tells this server which of its indexed jobs on the machine
// reached are finished, from what the CLI just read or wrote there: each job
// in seen by its state, and with listing (the machine's whole ledger, or its
// unfinished jobs), an indexed job left out of it as finished too, unless
// indexed at or after since (a start in another pane while the list was
// read). Only a note that changes is sent; a failure is left alone: the next
// read tries again.
func (c *cli) noteRemoteJobs(seen []jobView, listing bool, since time.Time) {
	if c.machine.id == "" {
		return
	}
	state := make(map[string]bool, len(seen))
	for _, j := range seen {
		state[j.ID] = jobFinished(j.State)
	}
	index := c.remoteIndex()
	for i := range index {
		r := &index[i]
		if r.Machine != c.machine.id {
			continue
		}
		finished, ok := state[r.Job]
		if !ok {
			if !listing || !r.Created.Before(since) {
				continue
			}
			finished = true
		}
		if r.Finished == finished {
			continue
		}
		body := map[string]any{"machine": r.Machine, "job": r.Job, "finished": finished}
		if res, err := c.agentsCallOn(c.machine.port, "", http.MethodPatch, remoteJobsRoute, body, agentsReadTimeout); err == nil && res.status == http.StatusOK {
			r.Finished = finished
		}
	}
}

// dropRemoteJob forgets job id of the machine reached.
func (c *cli) dropRemoteJob(id string) {
	if c.machine.id == "" {
		return
	}
	q := url.Values{"machine": {c.machine.id}, "job": {id}}
	c.agentsCallOn(c.machine.port, "", http.MethodDelete, remoteJobsRoute+"?"+q.Encode(), nil, agentsReadTimeout)
	c.machine.read = false
}
