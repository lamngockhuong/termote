package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
)

// The server reaches each machine of machines.json through one ssh master
// (Unix) and, for every HTTP connection its http.Transport opens, one ssh
// on that master running the machine's `termote bridge`. Windows has no
// ControlMaster: each connection is its own ssh. Every ssh is tracked and
// stopped with the server; a master is never left running by
// ControlPersist.

// machineDialer opens a bridge connection to a machine. The SSH one is the
// default; tests and the E2E suite join a bridge socket directly.
type machineDialer interface {
	dial(ctx context.Context, m machineRecord) (net.Conn, string, error)
	// idle stops what keeps a machine reachable without a client (a
	// master); forget stops it for a record removed or replaced. Neither
	// stops what a newer record of the same machine started.
	idle(m machineRecord)
	forget(m machineRecord)
	stop()
}

// Machine statuses beside machineStatus's: before the first connection, and
// a machine the user disabled, which has no link.
const (
	machineConnecting = "connecting"
	machineDisabled   = "disabled"
)

// machineBackoffMin and machineBackoffMax bound the wait after a failure
// before a machine is tried again; requests meanwhile fail at once.
var (
	machineBackoffMin = 5 * time.Second
	machineBackoffMax = 5 * time.Minute
)

// machineRepeatLogEvery bounds how often a machine that keeps failing with
// the same status writes why to the log: a change of status is always
// written, and so is the first failure after retryNow.
var machineRepeatLogEvery = 10 * time.Minute

// machineMaxConns bounds the connections (ssh processes) open to a machine.
const machineMaxConns = 16

// machineResponseHeaderWait bounds the wait for a machine's answer to a
// request, so one that never answers does not hold the connections; what a
// machine does for a request is bounded below it, the longest a write to an
// agent (agentRequestMost: the wait for the pane's lock, then at most an
// agent message, five images and 16 KB pasted slowly, about 7 minutes),
// then a worktree change (worktreeLockWait + worktreeTimeout). A test checks
// both.
var machineResponseHeaderWait = 8 * time.Minute

// machineFinishWait is machineResponseHeaderWait for a job's finish (and
// its confirm from the PWA): the repository's teardown runs first, up to
// maxTeardownTimeout, then the finish itself (agentsFinishTimeout). A test
// checks it.
var machineFinishWait = time.Duration(maxTeardownTimeout)*time.Minute + machineResponseHeaderWait

// headerWaitKey carries, in a request's context, how long its link waits
// for the machine's answer, when not machineResponseHeaderWait.
type headerWaitKey struct{}

func withHeaderWait(ctx context.Context, d time.Duration) context.Context {
	return context.WithValue(ctx, headerWaitKey{}, d)
}

// errMachineHeaderWait: the machine sent no answer in time.
var errMachineHeaderWait = errors.New("the machine did not answer in time")

// linkTransport bounds the wait for a machine's answer per request
// (http.Transport's ResponseHeaderTimeout is one for all), so a finish can
// wait out a teardown while any other request still frees its connection
// after machineResponseHeaderWait.
type linkTransport struct{ *http.Transport }

func (t linkTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	wait := machineResponseHeaderWait
	if d, ok := req.Context().Value(headerWaitKey{}).(time.Duration); ok {
		wait = d
	}
	ctx, cancel := context.WithCancelCause(req.Context())
	timer := time.AfterFunc(wait, func() { cancel(errMachineHeaderWait) })
	resp, err := t.Transport.RoundTrip(req.WithContext(ctx))
	if !timer.Stop() {
		if resp != nil {
			resp.Body.Close()
		}
		cancel(nil)
		return nil, errMachineHeaderWait
	}
	if err != nil {
		cancel(nil)
		return nil, err
	}
	// The context lives as long as the body: closing it frees both.
	if rw, ok := resp.Body.(io.ReadWriteCloser); ok && resp.StatusCode == http.StatusSwitchingProtocols {
		resp.Body = &cancelRWBody{ReadWriteCloser: rw, cancel: cancel}
	} else {
		resp.Body = &cancelBody{ReadCloser: resp.Body, cancel: cancel}
	}
	return resp, nil
}

type cancelBody struct {
	io.ReadCloser
	cancel context.CancelCauseFunc
}

func (b *cancelBody) Close() error {
	err := b.ReadCloser.Close()
	b.cancel(nil)
	return err
}

// cancelRWBody is cancelBody for a WebSocket upgrade, whose body the proxy
// also writes to.
type cancelRWBody struct {
	io.ReadWriteCloser
	cancel context.CancelCauseFunc
}

func (b *cancelRWBody) Close() error {
	err := b.ReadWriteCloser.Close()
	b.cancel(nil)
	return err
}

// machineLink is one machine: its record, status and HTTP transport.
type machineLink struct {
	rec       machineRecord
	dialer    machineDialer
	transport linkTransport

	mu     sync.Mutex
	status string
	err    error
	// version is the release the machine's server runs, from its health:
	// never the bridge's greeting, whose binary may be another install than
	// the server's. "" while it is not online, so a stale one never shows.
	version string
	// versionOld: a connection was made since version was read, so the
	// server may have restarted on another release; the poller reads it
	// again (refreshVersion).
	versionOld bool
	backoff    time.Duration
	nextTry    time.Time
	checked    bool // health compared since the last failure
	// retired: its record was removed or replaced; it connects no more,
	// and a connection made meanwhile is closed (reload's closeAll).
	retired bool
	// life ends when the link retires (endLife): a dial in flight,
	// waiting for the bridge's greeting, ends with it.
	life    context.Context
	endLife context.CancelFunc
	// logged is when the last failure was written to the log; logNext
	// writes the next one whatever its status (a retry asked for).
	logged   time.Time
	logNext  bool
	lastUsed time.Time
	// active counts the requests and streams forwarded to the machine now:
	// a machine in use is never idle, even on pooled connections.
	active int
	// conns are the bridge connections open now (in use or idle): closed
	// when the machine is removed, a forwarded stream with them, also
	// where no master's exit would end them (Windows).
	conns map[*linkConn]struct{}
}

// linkConn is a bridge connection its link keeps track of.
type linkConn struct {
	net.Conn
	l    *machineLink
	once sync.Once
}

func (c *linkConn) Close() error {
	c.once.Do(func() {
		c.l.mu.Lock()
		delete(c.l.conns, c)
		c.l.mu.Unlock()
	})
	return c.Conn.Close()
}

// retire marks the link's record removed or replaced, before closeAll.
func (l *machineLink) retire() {
	l.mu.Lock()
	l.retired = true
	l.mu.Unlock()
	l.endLife()
}

// isRetired reports whether the link retired.
func (l *machineLink) isRetired() bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.retired
}

// closeAll closes every connection open to the machine.
func (l *machineLink) closeAll() {
	l.transport.CloseIdleConnections()
	l.mu.Lock()
	open := make([]*linkConn, 0, len(l.conns))
	for c := range l.conns {
		open = append(open, c)
	}
	l.mu.Unlock()
	for _, c := range open {
		c.Close()
	}
}

// idle reports whether no request used the link for machineIdleStop.
func (l *machineLink) idle() bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.idleLocked()
}

func (l *machineLink) idleLocked() bool {
	return l.active == 0 && !l.lastUsed.IsZero() && time.Since(l.lastUsed) > machineIdleStop
}

// begin and end bracket a request (or stream) forwarded to the machine.
func (l *machineLink) begin() {
	l.mu.Lock()
	l.active++
	l.lastUsed = time.Now()
	l.mu.Unlock()
}

func (l *machineLink) end() {
	l.mu.Lock()
	l.active--
	l.lastUsed = time.Now()
	l.mu.Unlock()
}

func newMachineLink(rec machineRecord, d machineDialer) *machineLink {
	l := &machineLink{rec: rec, dialer: d, status: machineConnecting, conns: map[*linkConn]struct{}{}}
	l.life, l.endLife = context.WithCancel(context.Background())
	l.transport = linkTransport{&http.Transport{
		DialContext:         func(ctx context.Context, _, _ string) (net.Conn, error) { return l.dial(ctx) },
		MaxConnsPerHost:     machineMaxConns,
		MaxIdleConnsPerHost: 4,
		IdleConnTimeout:     90 * time.Second,
		DisableCompression:  true,
	}}
	return l
}

// state is the machine's status and the error behind it.
func (l *machineLink) state() (string, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.status, l.err
}

// dial opens a bridge connection, or fails at once while the machine waits
// out its backoff. The first connection after a failure also compares the
// machine's apiVersion with this server's (over a connection of its own).
func (l *machineLink) dial(ctx context.Context) (net.Conn, error) {
	l.mu.Lock()
	l.lastUsed = time.Now()
	if l.err != nil && time.Now().Before(l.nextTry) {
		err := l.err
		l.mu.Unlock()
		return nil, err
	}
	l.mu.Unlock()
	return l.connect(ctx, false)
}

// connect opens a bridge connection whatever the backoff, comparing the
// machine's apiVersion first when it was not since the last failure. A
// retry's own (retry) always compares it, whatever another connection
// checked meanwhile, and writes its failure to the log, else fail decides.
func (l *machineLink) connect(ctx context.Context, retry bool) (net.Conn, error) {
	logIt := retry
	l.mu.Lock()
	checked, retired := l.checked && !retry, l.retired
	l.mu.Unlock()
	if retired {
		return nil, errMachineRetired
	}
	// The dials and the health check end when the request does, or when
	// the link retires.
	ctx, cancel := context.WithCancel(ctx)
	stop := context.AfterFunc(l.life, cancel)
	defer func() {
		stop()
		cancel()
	}()
	if !checked {
		var version string
		conn, stderr, err := l.dialer.dial(ctx, l.rec)
		if err == nil {
			// Tracked like any other, so a reload retiring the link
			// closes it during the check too.
			var tc *linkConn
			if tc, err = l.track(conn); err == nil {
				version, err = checkMachineHealth(ctx, tc)
				tc.Close()
			}
		}
		if err != nil {
			return nil, l.connectFailed(err, stderr, logIt)
		}
		l.mu.Lock()
		l.checked, l.version = true, version
		l.mu.Unlock()
	}
	conn, stderr, err := l.dialer.dial(ctx, l.rec)
	if err != nil {
		return nil, l.connectFailed(err, stderr, logIt)
	}
	tc, err := l.track(conn)
	if err != nil {
		return nil, err
	}
	l.succeed(checked)
	return tc, nil
}

// connectFailed records a failed connection and names it: a link retired
// meanwhile (its dial cancelled, or its master stopped) failed for that.
func (l *machineLink) connectFailed(err error, stderr string, logIt bool) error {
	if l.isRetired() {
		return errMachineRetired
	}
	l.failLogged(err, stderr, logIt)
	return err
}

// track adds conn to the link's connections, which reload's closeAll
// closes; a link retired meanwhile closes it at once instead.
func (l *machineLink) track(conn net.Conn) (*linkConn, error) {
	tc := &linkConn{Conn: conn, l: l}
	l.mu.Lock()
	if l.retired {
		l.mu.Unlock()
		conn.Close()
		return nil, errMachineRetired
	}
	l.conns[tc] = struct{}{}
	l.mu.Unlock()
	return tc, nil
}

// fail records a failed connection: the status, ssh's stderr in the log
// (never in a client's answer) and the next try.
func (l *machineLink) fail(err error, stderr string) { l.failLogged(err, stderr, false) }

// failLogged is fail, writing the failure to the log whatever came before
// when logIt.
func (l *machineLink) failLogged(err error, stderr string, logIt bool) {
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) || errors.Is(err, errMachineRetired) {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.retired {
		// A reload stopping its master fails what was in flight: no
		// failure of the machine.
		return
	}
	status := machineStatus(err)
	now := time.Now()
	write := true
	switch {
	case status != l.status:
		log.Printf("machine %s: %s", l.rec.Label, status)
	case logIt || l.logNext || now.Sub(l.logged) >= machineRepeatLogEvery:
		log.Printf("machine %s: still %s", l.rec.Label, status)
	default:
		write = false
	}
	if write {
		logSSHStderr(l.rec.Label, stderr)
		l.logged, l.logNext = now, false
	}
	l.status, l.err, l.checked, l.version = status, err, false, ""
	if l.backoff == 0 {
		l.backoff = machineBackoffMin
	} else {
		l.backoff = min(2*l.backoff, machineBackoffMax)
	}
	l.nextTry = time.Now().Add(l.backoff)
}

// succeed records a connection made; versionOld when the machine's health
// was not read just before it.
func (l *machineLink) succeed(versionOld bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.status != "online" {
		log.Printf("machine %s: online", l.rec.Label)
	}
	l.status, l.err, l.backoff, l.nextTry, l.versionOld = "online", nil, 0, time.Time{}, versionOld
}

// onlineVersion is the machine's release while it is online, else "".
func (l *machineLink) onlineVersion() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.status != "online" {
		return ""
	}
	return l.version
}

// refreshVersion reads the server's release again when a connection was made
// since it was last read. A failed read keeps what was known, for the next
// poll to try.
func (l *machineLink) refreshVersion(ctx context.Context) {
	l.mu.Lock()
	old := l.versionOld && l.status == "online"
	l.mu.Unlock()
	if !old {
		return
	}
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, "http://"+localSocketHost+"/api/mux/health", nil)
	req.Header.Set(bridgeRoleHeader, string(roleView))
	resp, err := l.transport.RoundTrip(req)
	if err != nil {
		return
	}
	defer resp.Body.Close()
	version, _, ok := readMachineHealth(resp)
	if !ok {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.status == "online" {
		l.version, l.versionOld = version, false
	}
}

// retry tries the machine once now, as a user asked: whatever the backoff,
// even one a failure of another request set meanwhile, its apiVersion
// compared again and its failure written to the log. The answer is this
// try's own: nil once a connection was made (closed again at once).
func (l *machineLink) retry(ctx context.Context) error {
	// In use meanwhile: the janitor stops no master it starts.
	l.begin()
	defer l.end()
	l.mu.Lock()
	l.nextTry = time.Time{}
	l.mu.Unlock()
	c, err := l.connect(ctx, true)
	if err == nil {
		c.Close()
	}
	return err
}

// retryNow drops the backoff, so the next request tries again, and has its
// failure written to the log.
func (l *machineLink) retryNow() {
	l.mu.Lock()
	l.nextTry = time.Time{}
	l.logNext = true
	l.mu.Unlock()
}

// logSSHStderr writes a few lines of ssh's stderr to the log, without
// control characters: the machine writes some of it, and a \r or an escape
// sequence would rewrite the log in a terminal.
func logSSHStderr(label, stderr string) {
	lines := strings.Split(strings.TrimSpace(stderr), "\n")
	for i, line := range lines {
		if line = strings.TrimSpace(stripUnsafeRunes(line)); line == "" {
			continue
		}
		if i == 5 {
			log.Printf("machine %s: ssh: (%d more lines)", label, len(lines)-i)
			return
		}
		log.Printf("machine %s: ssh: %.200s", label, line)
	}
}

// machineManager holds the links of every stored machine.
type machineManager struct {
	storePath string
	// fixed replaces the store (the E2E suite's bridges).
	fixed  []machineRecord
	dialer machineDialer
	// keepUp reports whether each machine's master stays up without a
	// client: Web Push has a subscription, so every machine is polled. nil:
	// never.
	keepUp func() bool

	// reloading holds one whole reload: the newest read of the store is
	// published last, and a machine enabled again gets its link only once
	// the ssh of the one disabled before is stopped.
	reloading sync.Mutex

	mu    sync.Mutex
	links map[string]*machineLink
	// disabled are the machines kept without a link: nothing connects to
	// them, polls them or forwards to them.
	disabled map[string]machineRecord
	order    []string
	done     chan struct{}
	once     sync.Once
}

// machineJanitorEvery is how often idle masters are looked for.
var machineJanitorEvery = time.Minute

// machineIdleStop is how long a master without a client stays up when
// nothing polls it.
var machineIdleStop = 10 * time.Minute

func newMachineManager(storePath string, d machineDialer) *machineManager {
	mm := &machineManager{storePath: storePath, dialer: d, links: map[string]*machineLink{}, done: make(chan struct{})}
	if err := mm.reload(); err != nil {
		log.Printf("machines: %v", err)
	}
	go mm.janitor(machineJanitorEvery)
	return mm
}

// reload reads the store again: a new machine gets a link, a removed or
// disabled one's link is stopped, a changed one is replaced.
func (mm *machineManager) reload() error {
	mm.reloading.Lock()
	defer mm.reloading.Unlock()
	list := mm.fixed
	if mm.storePath != "" {
		stored, err := storedMachines(mm.storePath)
		if err != nil {
			return err
		}
		var leftOut []machineRecord
		list, leftOut = splitMachines(stored)
		for _, m := range leftOut {
			log.Printf("machine %s left out: its stored path %v (remove it and add it again)", m.Label, errPathHidden)
		}
	}
	mm.mu.Lock()
	keep := map[string]bool{}
	// kept are tried again after mm.mu: a link's lock is never taken
	// under it (stopIdle holds a link's lock while it stops a master,
	// whose start asks isCurrent, under mm.mu).
	var dropped, kept []*machineLink
	mm.order = mm.order[:0]
	mm.disabled = map[string]machineRecord{}
	for _, rec := range list {
		mm.order = append(mm.order, rec.ID)
		if rec.Disabled {
			mm.disabled[rec.ID] = rec
			continue
		}
		keep[rec.ID] = true
		if l, ok := mm.links[rec.ID]; ok && l.rec == rec {
			kept = append(kept, l)
			continue
		} else if ok {
			dropped = append(dropped, l)
		}
		mm.links[rec.ID] = newMachineLink(rec, mm.dialer)
	}
	for id, l := range mm.links {
		if !keep[id] {
			dropped = append(dropped, l)
			delete(mm.links, id)
		}
	}
	mm.mu.Unlock()
	for _, l := range kept {
		l.retryNow()
	}
	// Stopping an ssh takes up to a second: never while the list is held
	// (the snapshot reads it).
	for _, l := range dropped {
		l.retire()
		l.closeAll()
		mm.dialer.forget(l.rec)
	}
	return nil
}

// isCurrent reports whether rec is the stored record of its machine.
func (mm *machineManager) isCurrent(rec machineRecord) bool {
	mm.mu.Lock()
	defer mm.mu.Unlock()
	l := mm.links[rec.ID]
	return l != nil && l.rec == rec
}

// machineEntry is a stored machine; link is nil for a disabled one.
type machineEntry struct {
	rec  machineRecord
	link *machineLink
}

// entries is every machine, the disabled ones too, in the store's order.
func (mm *machineManager) entries() []machineEntry {
	if mm == nil {
		return nil
	}
	mm.mu.Lock()
	defer mm.mu.Unlock()
	out := make([]machineEntry, 0, len(mm.order))
	for _, id := range mm.order {
		if l := mm.links[id]; l != nil {
			out = append(out, machineEntry{l.rec, l})
		} else {
			out = append(out, machineEntry{rec: mm.disabled[id]})
		}
	}
	return out
}

// label is the label of the machine with id, disabled or not.
func (mm *machineManager) label(id string) (string, bool) {
	if mm == nil {
		return "", false
	}
	mm.mu.Lock()
	defer mm.mu.Unlock()
	if l := mm.links[id]; l != nil {
		return l.rec.Label, true
	}
	rec, ok := mm.disabled[id]
	return rec.Label, ok
}

// noLink is why link gave nil for id: the machine is disabled, or not
// there.
func (mm *machineManager) noLink(id string) *codedError {
	if _, ok := mm.label(id); ok {
		return errMachineDisabled
	}
	return errMachineUnknown
}

// link is the machine with id, or nil: none, or a disabled one (noLink).
func (mm *machineManager) link(id string) *machineLink {
	if mm == nil {
		return nil
	}
	mm.mu.Lock()
	defer mm.mu.Unlock()
	return mm.links[id]
}

// all is every machine this server connects to (not a disabled one), in
// the store's order.
func (mm *machineManager) all() []*machineLink {
	var out []*machineLink
	for _, e := range mm.entries() {
		if e.link != nil {
			out = append(out, e.link)
		}
	}
	return out
}

// janitor stops the master of a machine nothing used for machineIdleStop,
// unless keepUp.
func (mm *machineManager) janitor(every time.Duration) {
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		select {
		case <-mm.done:
			return
		case <-t.C:
			mm.stopIdle()
		}
	}
}

func (mm *machineManager) stopIdle() {
	if mm.keptUp() {
		return
	}
	for _, l := range mm.all() {
		if !l.idle() {
			continue
		}
		// Its pooled connections first: closing one takes the link's lock.
		l.transport.CloseIdleConnections()
		// Decided again and stopped under the link's lock: a request that
		// begins meanwhile waits for the stop, then starts its own master.
		l.mu.Lock()
		if l.idleLocked() {
			mm.dialer.idle(l.rec)
		}
		l.mu.Unlock()
	}
}

// keptUp reports whether every machine stays up and polled (keepUp).
func (mm *machineManager) keptUp() bool { return mm.keepUp != nil && mm.keepUp() }

// stop closes every connection and stops every ssh.
func (mm *machineManager) stop() {
	if mm == nil {
		return
	}
	mm.once.Do(func() {
		close(mm.done)
		for _, l := range mm.all() {
			l.transport.CloseIdleConnections()
		}
		mm.dialer.stop()
	})
}

// sshDialer is the default dialer: OpenSSH, through a master per machine
// when the OS has ControlMaster.
type sshDialer struct {
	paths  sshPaths
	ctlDir string // "" without multiplexing (Windows)

	mu      sync.Mutex
	masters map[string]*sshProc
	// masterRec is the record each master was started for.
	masterRec map[string]machineRecord
	// starting serialises a machine's master start, without holding up
	// the other machines: a one-slot channel, so a wait for it ends with
	// its request.
	starting map[string]chan struct{}
	// current reports whether a record is still the stored one (nil:
	// always). A master is registered only for a current record, checked
	// under mu: reload replaces the link before it forgets the old one's
	// master, so a master started for a record removed or replaced
	// meanwhile is either forgotten by that reload or never registered.
	current func(machineRecord) bool
}

func newSSHDialer(paths sshPaths, ctlDir string) *sshDialer {
	d := &sshDialer{paths: paths, masters: map[string]*sshProc{}, masterRec: map[string]machineRecord{}, starting: map[string]chan struct{}{}}
	if runtime.GOOS != "windows" {
		d.ctlDir = ctlDir
		// macOS has no Pdeathsig: masters a server killed hard left
		// behind (re-parented to launchd) go now.
		reapOrphanTerminals(isMachineSSHCmdline)
	}
	return d
}

// isMachineSSHCmdline matches an ssh this server runs for a machine.
func isMachineSSHCmdline(cmdline string) bool {
	return strings.HasPrefix(cmdline, "ssh ") && strings.Contains(cmdline, "HostKeyAlias=termote-")
}

// maxControlPath is the longest ControlPath: OpenSSH binds
// <path>.<16 random characters> first, then renames it, and the longest
// socket path is maxSocketPath (103).
const maxControlPath = 103 - 17

// controlPath is the master socket of machine id, or "" when no dir gives
// a path short enough (the machine then runs without multiplexing).
func (d *sshDialer) controlPath(id string) string {
	if d.ctlDir == "" {
		return ""
	}
	for _, dir := range []string{d.ctlDir, filepath.Join(os.TempDir(), fmt.Sprintf("termote-%d", os.Getuid()))} {
		p := filepath.Join(dir, id)
		if len(p) > maxControlPath {
			continue
		}
		if err := ensureSocketDir(dir); err != nil {
			log.Printf("machines: control dir %s: %v", dir, err)
			continue
		}
		return p
	}
	return ""
}

// masterWait bounds a master's start: until its socket answers.
var masterWait = 15 * time.Second

func (d *sshDialer) dial(ctx context.Context, m machineRecord) (net.Conn, string, error) {
	ctl := d.controlPath(m.ID)
	if ctl != "" {
		if stderr, err := d.ensureMaster(ctx, m, ctl); err != nil {
			return nil, stderr, err
		}
	} else if !d.isCurrent(m) {
		// Without a master (Windows): no ssh for a retired record.
		return nil, "", errMachineRetired
	}
	return dialMachineSSH(ctx, sshBridgeArgv(d.paths, m, ctl))
}

// ensureMaster starts the master of m at ctl unless it runs: a master left
// at ctl by an earlier server is asked to exit, its socket removed.
func (d *sshDialer) ensureMaster(ctx context.Context, m machineRecord, ctl string) (string, error) {
	d.mu.Lock()
	start := d.starting[m.ID]
	if start == nil {
		start = make(chan struct{}, 1)
		d.starting[m.ID] = start
	}
	d.mu.Unlock()
	select {
	case start <- struct{}{}:
	case <-ctx.Done():
		return "", ctx.Err()
	}
	defer func() { <-start }()
	if err := ctx.Err(); err != nil {
		return "", err
	}
	d.mu.Lock()
	if d.current != nil && !d.current(m) {
		d.mu.Unlock()
		return "", errMachineRetired
	}
	p, rec := d.masters[m.ID], d.masterRec[m.ID]
	d.mu.Unlock()
	if p != nil {
		// Reused for its own record only: another one's (a record this one
		// replaced) is stopped, as reload's forget of it would.
		if rec == m && !p.exited(0) && socketAnswers(ctl) {
			return "", nil
		}
		d.stopMaster(m.ID)
	}
	if fileExists(ctl) {
		exit := sshMasterExitArgv(d.paths, m, ctl)
		if p, err := startSSH(exit); err == nil {
			if !p.exited(2 * time.Second) {
				p.stop()
			}
		}
		os.Remove(ctl)
	}
	p, err := startSSH(sshMasterArgv(d.paths, m, ctl))
	if err != nil {
		return err.Error(), errMachineOffline
	}
	deadline := time.Now().Add(masterWait)
	for !socketAnswers(ctl) {
		if p.exited(50 * time.Millisecond) {
			stderr := p.stderr.String()
			p.stop()
			return stderr, classifySSHError(stderr)
		}
		if time.Now().After(deadline) || ctx.Err() != nil {
			stderr := p.stderr.String()
			p.stop()
			if ctx.Err() != nil {
				return "", ctx.Err()
			}
			return "the master did not start in time\n" + stderr, errMachineOffline
		}
	}
	d.mu.Lock()
	if d.current != nil && !d.current(m) {
		d.mu.Unlock()
		p.stop()
		return "", errMachineRetired
	}
	d.masters[m.ID], d.masterRec[m.ID] = p, m
	d.mu.Unlock()
	return "", nil
}

// isCurrent reports whether m is still the stored record (always without
// current).
func (d *sshDialer) isCurrent(m machineRecord) bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.current == nil || d.current(m)
}

// socketAnswers reports whether a Unix socket at path takes a connection.
func socketAnswers(path string) bool {
	c, err := net.DialTimeout("unix", path, 200*time.Millisecond)
	if err != nil {
		return false
	}
	c.Close()
	return true
}

func (d *sshDialer) idle(m machineRecord) { d.stopMasterOf(m.ID, &m) }

// forget stops the master of record m: one a newer record of the machine
// started is not its to stop.
func (d *sshDialer) forget(m machineRecord) { d.stopMasterOf(m.ID, &m) }

// stopMaster stops the master of machine id, whatever its record.
func (d *sshDialer) stopMaster(id string) { d.stopMasterOf(id, nil) }

// stopMasterOf stops the master of id, when rec is nil or the record it was
// started for, in one hold of mu.
func (d *sshDialer) stopMasterOf(id string, rec *machineRecord) {
	d.mu.Lock()
	if rec != nil {
		if r, ok := d.masterRec[id]; ok && r != *rec {
			d.mu.Unlock()
			return
		}
	}
	p := d.masters[id]
	delete(d.masters, id)
	delete(d.masterRec, id)
	d.mu.Unlock()
	if p != nil {
		p.stop()
	}
}

func (d *sshDialer) stop() {
	d.mu.Lock()
	ids := make([]string, 0, len(d.masters))
	for id := range d.masters {
		ids = append(ids, id)
	}
	d.mu.Unlock()
	for _, id := range ids {
		d.stopMaster(id)
	}
}
