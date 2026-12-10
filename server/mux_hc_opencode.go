package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"log"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
)

// The OpenCode session of an hc pane whose OpenCode TUI runs without
// --session. OpenCode reports each session it works on, or waits in, as an
// OSC 7501 record keyed by the session id; a record exists only while that
// session works or waits. Any program printing in the terminal can report
// one, so an id is only a candidate: it is kept only while a real OpenCode
// TUI without --session runs under the terminal's program (bound to that
// process), and is used only once the user's OpenCode service confirms the
// session and that it runs in the pane's folder. The last session chosen is
// kept in the termote.opencode label, so the Chat view survives a turn's
// end and a restart of Termote.

const (
	hcLabelOpencode = "termote.opencode"
	// hcOpencodeMaxIDs and hcOpencodeLabelMax bound the label.
	hcOpencodeMaxIDs   = 32
	hcOpencodeLabelMax = 1 << 10
	// hcOpencodeLabelForm starts the label's value.
	hcOpencodeLabelForm = "o1"
)

// hcOpencodeQuitRecheck and hcOpencodeQuitTries: OpenCode clears its status as
// it quits, before its process is gone, and no event follows; while a TUI is
// found with no status reported, it is looked for again this often, at most
// this many times.
var hcOpencodeQuitRecheck = time.Second

const hcOpencodeQuitTries = 10

// hcOpencodeRecords are the sessions a terminal's program reports, sorted:
// the keys of its 7501 records that are OpenCode session ids with app
// opencode. Every other record and field is dropped.
type hcOpencodeRecords []string

func (r *hcOpencodeRecords) UnmarshalJSON(b []byte) error {
	var m map[string]struct {
		App string `json:"app"`
	}
	*r = nil
	if json.Unmarshal(b, &m) != nil {
		return nil
	}
	for id, rec := range m {
		if rec.App == "opencode" && isOpencodeSessionID(id) {
			*r = append(*r, id)
		}
	}
	slices.Sort(*r)
	if len(*r) > hcOpencodeMaxIDs {
		*r = (*r)[:hcOpencodeMaxIDs]
	}
	return nil
}

// hcOpencode is what is known of one terminal's OpenCode sessions, for the
// terminal created at created (an address is never reused, but this keeps
// the state of one program from reaching another).
type hcOpencode struct {
	created int64
	// latest: the sessions of the latest report; pending: those reported
	// and not bound yet, in arrival order.
	latest, pending []string
	// owner: the OpenCode TUI the ids were reported under (hcOpencodeOwner);
	// ids: theirs, in arrival order; chosen: the session shown.
	owner  string
	ids    []string
	chosen string
	// label: the value termote.opencode holds as last read or written;
	// shown: one of herdr's terminals, where Termote may write it.
	label string
	shown bool
	// running, again: the terminal's one write queue (opencodeLoop);
	// quitTries: the looks again for a TUI that reports no status.
	running, again bool
	quitTries      int
}

// hcOpencodeLabel is the label's content.
type hcOpencodeLabel struct {
	owner, chosen string
	ids           []string
}

// hcOpencodeOwner names an OpenCode process by its pid and start time.
func hcOpencodeOwner(pid int, procStart string) string {
	sum := sha256.Sum256([]byte(strconv.Itoa(pid) + "\x00" + procStart))
	return hex.EncodeToString(sum[:8])
}

// formatHcOpencodeLabel is l as the label's value, "" when it holds no
// session: "o1 <owner> <chosen or -> <id>...", the oldest ids other than the
// chosen one dropped to fit hcOpencodeLabelMax.
func formatHcOpencodeLabel(l hcOpencodeLabel) string {
	if l.owner == "" || (l.chosen == "" && len(l.ids) == 0) {
		return ""
	}
	chosen := l.chosen
	if chosen == "" {
		chosen = "-"
	}
	ids := l.ids
	for {
		v := strings.Join(append([]string{hcOpencodeLabelForm, l.owner, chosen}, ids...), " ")
		if len(ids) <= hcOpencodeMaxIDs && len(v) <= hcOpencodeLabelMax {
			return v
		}
		i := slices.IndexFunc(ids, func(id string) bool { return id != l.chosen })
		if i < 0 {
			return v
		}
		ids = slices.Delete(slices.Clone(ids), i, i+1)
	}
}

// parseHcOpencodeLabel reads a value formatHcOpencodeLabel made.
func parseHcOpencodeLabel(v string) (hcOpencodeLabel, bool) {
	f := strings.Split(v, " ")
	if len(v) > hcOpencodeLabelMax || len(f) < 3 || len(f) > 3+hcOpencodeMaxIDs || f[0] != hcOpencodeLabelForm {
		return hcOpencodeLabel{}, false
	}
	if _, err := hex.DecodeString(f[1]); err != nil || len(f[1]) != 16 {
		return hcOpencodeLabel{}, false
	}
	l := hcOpencodeLabel{owner: f[1], ids: f[3:]}
	if f[2] != "-" {
		l.chosen = f[2]
		if !isOpencodeSessionID(l.chosen) {
			return hcOpencodeLabel{}, false
		}
	}
	for _, id := range l.ids {
		if !isOpencodeSessionID(id) {
			return hcOpencodeLabel{}, false
		}
	}
	return l, true
}

// opencodeFor is t's state, made when missing or of another terminal at the
// same address; nil for a terminal Termote does not follow. s.mu is held.
func (s *hcState) opencodeFor(t *hcTerminal) *hcOpencode {
	if t == nil || checkHcTerminal(t.Address) != nil {
		return nil
	}
	st := s.opencode[t.Address]
	if st == nil || st.created != t.CreatedMs {
		st = &hcOpencode{created: t.CreatedMs, label: t.Labels[hcLabelOpencode]}
		if l, ok := parseHcOpencodeLabel(st.label); ok {
			st.owner, st.chosen, st.ids = l.owner, l.chosen, slices.Clone(l.ids)
		}
		s.opencode[t.Address] = st
	}
	st.shown = t.Labels[hcLabelSpace] != ""
	return st
}

// noteOpencode takes t's latest report. With arrived (a report, not a new
// foreground) a session not bound yet waits for the next binding: one
// reported while no OpenCode ran is never taken by the next one. s.mu is
// held. It reports whether the terminal's queue should run.
func (s *hcState) noteOpencode(t *hcTerminal, arrived bool) bool {
	if t == nil || (len(t.Records) == 0 && s.opencode[t.Address] == nil && t.Labels[hcLabelOpencode] == "") {
		return false
	}
	st := s.opencodeFor(t)
	if st == nil {
		return false
	}
	st.latest = slices.Clone(t.Records)
	for _, id := range st.latest {
		if arrived && !slices.Contains(st.ids, id) && !slices.Contains(st.pending, id) {
			st.pending = append(st.pending, id)
		}
	}
	return true
}

// bind applies what the walk found under the terminal's program: the
// OpenCode TUI without --session (ok), and the sessions reported before it.
func (st *hcOpencode) bind(owner string, ok bool, pending []string) {
	if !ok {
		st.owner, st.ids, st.chosen = "", nil, ""
		return
	}
	if owner != st.owner {
		st.owner, st.ids, st.chosen = owner, nil, ""
	}
	for _, id := range pending {
		if !slices.Contains(st.ids, id) {
			st.ids = append(st.ids, id)
		}
	}
	if n := len(st.ids) - hcOpencodeMaxIDs; n > 0 {
		st.ids = slices.Delete(st.ids, 0, n)
	}
	switch {
	case len(st.latest) > 1:
		st.chosen = ""
	case len(st.latest) == 1 && slices.Contains(st.ids, st.latest[0]):
		st.chosen = st.latest[0]
	}
	if st.chosen != "" && !slices.Contains(st.ids, st.chosen) {
		st.chosen = ""
	}
}

// opencodeEvent follows one applied event for the terminal's sessions:
// gone, lost or finished drops its state; restarted starts it again (its
// label is then removed); a report or a new foreground runs its queue.
func (m *hcMux) opencodeEvent(ev hcEvent) {
	s := m.state
	s.mu.Lock()
	run := false
	switch ev.Type {
	case "removed", "lost", "finished":
		delete(s.opencode, ev.Terminal)
	case "restarted":
		delete(s.opencode, ev.Terminal)
		if t := s.terminals[ev.Terminal]; t != nil && t.Labels[hcLabelOpencode] != "" {
			// A new program: what the label says is the old one's.
			if st := s.opencodeFor(t); st != nil {
				st.owner, st.ids, st.chosen = "", nil, ""
				run = true
			}
		}
	case "created", "status", "foreground", "labels":
		t := s.terminals[ev.Terminal]
		if ev.Type == "labels" && t != nil && s.opencode[t.Address] != nil {
			s.opencode[t.Address].shown = t.Labels[hcLabelSpace] != ""
		}
		run = ev.Type != "labels" && s.noteOpencode(t, ev.Type != "foreground")
	}
	s.mu.Unlock()
	if run {
		m.kickOpencode(ev.Terminal)
	}
}

// resetOpencode follows a fresh snapshot: the state of terminals gone is
// dropped, and every terminal with a report or a label is checked again.
func (m *hcMux) resetOpencode() {
	s := m.state
	s.mu.Lock()
	var run []string
	for a, st := range s.opencode {
		if t := s.terminals[a]; t == nil || t.CreatedMs != st.created {
			delete(s.opencode, a)
		}
	}
	for a, t := range s.terminals {
		if s.noteOpencode(t, true) {
			run = append(run, a)
		}
	}
	s.mu.Unlock()
	for _, a := range run {
		m.kickOpencode(a)
	}
}

// kickOpencode runs addr's queue, or has it run once more when it runs.
func (m *hcMux) kickOpencode(addr string) {
	s := m.state
	s.mu.Lock()
	st := s.opencode[addr]
	if st == nil || st.running {
		if st != nil {
			st.again = true
		}
		s.mu.Unlock()
		return
	}
	st.running = true
	s.mu.Unlock()
	go m.opencodeLoop(addr, st)
}

// opencodeLoop is addr's write queue, off the event loop: it binds the
// reported sessions to the OpenCode TUI the walk finds, and writes the label
// when it changed. A failed write is logged and tried again at the next
// change; it never holds up the stream.
func (m *hcMux) opencodeLoop(addr string, st *hcOpencode) {
	s := m.state
	for {
		s.mu.Lock()
		t := s.terminals[addr]
		if s.opencode[addr] != st || t == nil || m.ctx.Err() != nil {
			st.running = false
			s.mu.Unlock()
			return
		}
		pid := 0
		if t.Pid != nil {
			pid = *t.Pid
		}
		pending := st.pending
		st.pending, st.again = nil, false
		s.mu.Unlock()

		owner, ok := "", false
		if pid > 0 {
			if p, found := hcAgentFinders.opencodeTUI(pid); found {
				owner, ok = hcOpencodeOwner(p.pid, p.procStart), true
			}
		}

		s.mu.Lock()
		if s.opencode[addr] != st {
			st.running = false
			s.mu.Unlock()
			return
		}
		st.bind(owner, ok, pending)
		want := formatHcOpencodeLabel(hcOpencodeLabel{owner: st.owner, chosen: st.chosen, ids: st.ids})
		write := st.shown && want != st.label
		recheck := false
		if t := s.terminals[addr]; ok && t != nil && t.Status == nil {
			recheck = st.quitTries < hcOpencodeQuitTries
			st.quitTries++
		} else {
			st.quitTries = 0
		}
		s.mu.Unlock()

		if write {
			m.writeOpencodeLabel(addr, st, want)
		}
		if recheck {
			time.AfterFunc(hcOpencodeQuitRecheck, func() { m.kickOpencode(addr) })
		}
		s.mu.Lock()
		if !st.again || s.opencode[addr] != st {
			st.running = false
			s.mu.Unlock()
			return
		}
		s.mu.Unlock()
	}
}

func (m *hcMux) writeOpencodeLabel(addr string, st *hcOpencode, value string) {
	ctx, cancel := context.WithTimeout(m.ctx, muxTimeout)
	defer cancel()
	conn, err := m.conn(ctx)
	if err == nil {
		err = conn.call(ctx, hcLabelParams{Terminal: addr, Opencode: &value}, nil)
	}
	if err != nil {
		if m.ctx.Err() == nil {
			log.Printf("hc termote.opencode %s: %v", addr, err)
		}
		return
	}
	m.state.mu.Lock()
	st.label = value
	m.state.mu.Unlock()
}

// opencodeSession gives s, the OpenCode TUI without --session found under
// t's program, the session chosen for it: only one bound to that very
// process, while the latest report names at most one, and only once the
// service confirms it runs in the pane's folder.
func (m *hcMux) opencodeSession(t hcTerminal, s *AgentSession) {
	m.state.mu.Lock()
	st := m.state.opencode[t.Address]
	id := ""
	if st != nil && st.created == t.CreatedMs && len(st.latest) <= 1 &&
		st.owner != "" && st.owner == hcOpencodeOwner(s.PID, s.ProcStart) {
		id = st.chosen
	}
	m.state.mu.Unlock()
	if id == "" {
		return
	}
	if status, ok := hcAgentFinders.opencodeConfirm(id, hcLiveFolder(&t)); ok {
		s.ID, s.Status = id, status
	}
}

// confirmOpencode asks the user's OpenCode service for session id: it must
// exist and run in dir, compared as long paths (a Windows 8.3 short name on
// either side). It returns the session's status.
func confirmOpencode(id, dir string) (string, bool) {
	c, err := opencodeConnect()
	if err != nil || dir == "" {
		return "", false
	}
	got, err := opencodeDirs.do(id, func() (string, error) {
		ctx, cancel := context.WithTimeout(context.Background(), opencodeTimeout)
		defer cancel()
		return c.directory(ctx, id)
	})
	if err != nil {
		opencodeDirs.forgetPrefix(id)
		return "", false
	}
	if got == "" || !sameLongPath(got, dir) {
		return "", false
	}
	return opencodeStatus(c, id), true
}

// sameLongPath compares two absolute folders by their long, clean form.
func sameLongPath(a, b string) bool {
	return samePath(filepath.Clean(hcLongPath(a)), filepath.Clean(hcLongPath(b)))
}
