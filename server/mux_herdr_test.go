package main

import (
	"bufio"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"math/rand"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/coder/websocket"
)

// fakeHerdr is a herdr server on a temporary Unix socket (a named pipe on
// Windows, see listenHerdrTest). Replies follow the
// shapes recorded from herdr 0.9.1 (protocol 22).
type fakeHerdr struct {
	t       *testing.T
	path    string
	ln      net.Listener
	stopped atomic.Bool // close was called; the accept loop ends

	mu        sync.Mutex
	snapshot  map[string]any // session.snapshot result.snapshot
	protocol  int
	calls     map[string]int
	params    map[string][]json.RawMessage
	texts     []string
	inFlight  int
	maxFlight int
	sendDelay bool
	// sendFail: the next pane.send_text calls fail with these codes, one
	// per call ("" succeeds)
	sendFail  []string
	hang      bool
	snapDelay time.Duration // session.snapshot replies this late, with the state from before
	failCode  string        // next tab.* or pane.close call fails with this error code
	subs      []net.Conn
	subTypes  [][]string // each subscription's types, in the order of subs
	scroll    int        // pane.get offset_from_bottom; pane.scroll sets it, clamped to scrollMax
	scrollMax int
	agent     string         // pane.get agent
	paneExtra map[string]any // more pane.get fields (agent_session, agent_status)
	readText  string         // pane.read text
	readFail  string         // pane.read fails with this code when set
	getFail   string         // pane.get fails with this code when set
	// agents: each pane's agent fields, listed by agent.list (after
	// listDelay; unknown_method when nil or listRefused) and answered by
	// pane.get; unlisted panes are left out of the list.
	agents      map[string]map[string]any
	unlisted    map[string]bool
	listDelay   time.Duration
	listRefused bool
	createID    string // workspace.create workspace_id, "wNEW" when empty
	// noRootPane: tab.create's reply has no root_pane (it always has one
	// from Herdr 0.9.3 on)
	noRootPane bool
	// pane.process_info: the process_info per pane (a bash shell when
	// missing), a delay per pane, and an error code for every call.
	procs     map[string]any
	procDelay map[string]time.Duration
	procFail  string
	// procSeq: process_info replies per pane, one per call, the last one
	// repeated (ahead of procs).
	procSeq map[string][]any
	version string // ping version, "0.9.1" when empty
	// log: every method in call order, pane.send_text with its text.
	log []string
	// agent.start fails with the next of startFail's codes (with
	// startMessage), or hangs past the caller's deadline; agent.get of an
	// alias answers agentGet's AgentInfo, or fails with agentGetFail; of a
	// pane id, paneAgent's, or agent_not_found without one.
	startFail    []string
	startMessage string
	startHang    bool
	agentGet     map[string]any
	agentGetFail string
	paneAgent    map[string]any
	// worktree.list answers wtList (one linked worktree of wR when nil);
	// a worktree.* method fails once with wtFail's code for it (with
	// wtMessage), and every worktree.* call waits wtDelay first.
	wtList    map[string]any
	wtFail    map[string]string
	wtMessage string
	wtDelay   time.Duration
	// wtGone: worktree.* calls naming a workspace fail as git does in a
	// folder renamed since; wtCwdFail is the code of those naming a cwd.
	wtGone    bool
	wtCwdFail string
	// pane.split, pane.zoom, pane.swap, pane.resize, pane.layout and
	// pane.rename answer
	// layoutReply's result for the method (a default shape when missing),
	// or fail with layoutFail's code (and layoutMessage).
	layoutReply   map[string]any
	layoutFail    map[string]string
	layoutMessage string
}

func fakeSocketPath(t *testing.T) string {
	t.Helper()
	// Unix socket paths are limited to ~104 bytes; t.TempDir can be longer.
	dir, err := os.MkdirTemp("", "herdr")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	return filepath.Join(dir, "herdr.sock")
}

func newFakeHerdr(t *testing.T) *fakeHerdr {
	t.Helper()
	f := &fakeHerdr{t: t, protocol: herdrProtocol, calls: map[string]int{}, params: map[string][]json.RawMessage{}}
	f.snapshot = loadHerdrFixture(t)
	f.listen(fakeSocketPath(t))
	return f
}

func loadHerdrFixture(t *testing.T) map[string]any {
	t.Helper()
	b, err := os.ReadFile("testdata/herdr-snapshot.json")
	if err != nil {
		t.Fatal(err)
	}
	var reply struct {
		Result struct {
			Snapshot map[string]any `json:"snapshot"`
		} `json:"result"`
	}
	if err := json.Unmarshal(b, &reply); err != nil {
		t.Fatal(err)
	}
	return reply.Result.Snapshot
}

func (f *fakeHerdr) listen(path string) {
	ln := listenHerdrTest(f.t, path)
	f.path, f.ln = path, ln
	f.t.Cleanup(f.close)
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				// A named pipe can fail one accept (a client that left while
				// connecting) without the listener being closed.
				if f.stopped.Load() {
					return
				}
				time.Sleep(10 * time.Millisecond)
				continue
			}
			go f.handle(c)
		}
	}()
}

func (f *fakeHerdr) close() {
	f.stopped.Store(true)
	f.ln.Close()
	f.mu.Lock()
	for _, c := range f.subs {
		c.Close()
	}
	f.subs, f.subTypes = nil, nil
	f.mu.Unlock()
}

func (f *fakeHerdr) handle(c net.Conn) {
	line, err := bufio.NewReader(c).ReadBytes('\n')
	if err != nil {
		c.Close()
		return
	}
	var req struct {
		ID     string          `json:"id"`
		Method string          `json:"method"`
		Params json.RawMessage `json:"params"`
	}
	if err := json.Unmarshal(line, &req); err != nil {
		c.Close()
		return
	}
	f.mu.Lock()
	f.calls[req.Method]++
	f.params[req.Method] = append(f.params[req.Method], req.Params)
	entry := req.Method
	if req.Method == "pane.send_text" {
		var tp struct{ Text string }
		json.Unmarshal(req.Params, &tp)
		entry += " " + tp.Text
	}
	f.log = append(f.log, entry)
	hang, failCode := f.hang, f.failCode
	if strings.HasPrefix(req.Method, "tab.") || strings.HasPrefix(req.Method, "workspace.") || req.Method == "pane.close" {
		f.failCode = ""
	}
	f.mu.Unlock()

	reply := func(result any) {
		b, _ := json.Marshal(map[string]any{"id": req.ID, "result": result})
		c.Write(append(b, '\n'))
		c.Close()
	}
	fail := func(code string) {
		b, _ := json.Marshal(map[string]any{"id": req.ID, "error": map[string]string{"code": code, "message": code}})
		c.Write(append(b, '\n'))
		c.Close()
	}
	var p map[string]any
	json.Unmarshal(req.Params, &p)

	switch req.Method {
	case "ping":
		f.mu.Lock()
		proto, version := f.protocol, cmp.Or(f.version, "0.9.1")
		f.mu.Unlock()
		reply(map[string]any{"type": "pong", "version": version, "protocol": proto})
	case "session.snapshot":
		if hang {
			time.Sleep(2 * time.Second)
			c.Close()
			return
		}
		f.mu.Lock()
		snap, _ := json.Marshal(f.snapshot)
		delay := f.snapDelay
		f.mu.Unlock()
		time.Sleep(delay)
		reply(map[string]any{"type": "session_snapshot", "snapshot": json.RawMessage(snap)})
	case "events.subscribe":
		var sp struct {
			Subscriptions []struct{ Type string }
		}
		json.Unmarshal(req.Params, &sp)
		var types []string
		for _, s := range sp.Subscriptions {
			types = append(types, s.Type)
		}
		b, _ := json.Marshal(map[string]any{"id": req.ID, "result": map[string]string{"type": "subscription_started"}})
		c.Write(append(b, '\n'))
		f.mu.Lock()
		f.subs = append(f.subs, c)
		f.subTypes = append(f.subTypes, types)
		f.mu.Unlock()
	case "worktree.list", "worktree.create", "worktree.open", "worktree.remove":
		f.mu.Lock()
		delay, code, msg, list := f.wtDelay, f.wtFail[req.Method], f.wtMessage, f.wtList
		delete(f.wtFail, req.Method)
		if f.wtGone && p["workspace_id"] != nil {
			code, msg = map[string]string{"worktree.create": "worktree_create_failed"}[req.Method], "fatal: cannot change to '/old/repo': No such file or directory"
			code = cmp.Or(code, "worktree_list_failed")
		} else if p["cwd"] != nil && f.wtCwdFail != "" {
			code = f.wtCwdFail
		} else if p["path"] != nil {
			f.wtGone = false // Herdr read the folder again
		}
		f.mu.Unlock()
		time.Sleep(delay)
		if code != "" {
			b, _ := json.Marshal(map[string]any{"id": req.ID, "error": map[string]string{"code": code, "message": cmp.Or(msg, code)}})
			c.Write(append(b, '\n'))
			c.Close()
			return
		}
		switch req.Method {
		case "worktree.list":
			if list == nil {
				list = fakeWorktreeList()
			}
			reply(list)
		case "worktree.create", "worktree.open":
			reply(map[string]any{"type": strings.Replace(req.Method, ".", "_", 1) + "d",
				"workspace": map[string]any{"workspace_id": "wWT"}, "already_open": req.Method == "worktree.open"})
		default:
			reply(map[string]any{"type": "worktree_removed", "workspace_id": p["workspace_id"], "path": "/wt/feat-x", "forced": p["force"] == true})
		}
	case "tab.create", "tab.rename", "tab.close", "pane.close":
		if failCode != "" {
			fail(failCode)
			return
		}
		if req.Method == "tab.close" || req.Method == "pane.close" {
			reply(map[string]string{"type": "ok"})
			return
		}
		res := map[string]any{"type": "tab_created", "tab": map[string]any{"tab_id": "wR:tNEW", "workspace_id": "wR"}}
		if !f.noRootPane {
			res["root_pane"] = map[string]any{"pane_id": "wR:pNEW", "tab_id": "wR:tNEW"}
		}
		reply(res)
	case "pane.split", "pane.zoom", "pane.swap", "pane.resize", "pane.layout", "pane.rename":
		f.mu.Lock()
		code, msg, res := f.layoutFail[req.Method], f.layoutMessage, f.layoutReply[req.Method]
		f.mu.Unlock()
		if code != "" {
			b, _ := json.Marshal(map[string]any{"id": req.ID, "error": map[string]string{"code": code, "message": cmp.Or(msg, code)}})
			c.Write(append(b, '\n'))
			c.Close()
			return
		}
		if res == nil {
			res = map[string]any{
				"pane.split":  map[string]any{"type": "pane_info", "pane": map[string]any{"pane_id": "w13:pNEW"}},
				"pane.zoom":   map[string]any{"type": "pane_zoom", "zoom": map[string]any{"changed": true}},
				"pane.swap":   map[string]any{"type": "pane_swap", "swap": map[string]any{"changed": true}},
				"pane.resize": map[string]any{"type": "pane_resize", "resize": map[string]any{"changed": true}},
				"pane.layout": map[string]any{"type": "pane_layout", "layout": map[string]any{"area": map[string]any{"width": 120, "height": 40}}},
				"pane.rename": map[string]any{"type": "pane_info", "pane": map[string]any{"pane_id": "w13:p1"}},
			}[req.Method]
		}
		reply(res)
	case "tab.move", "workspace.move_block":
		if failCode != "" {
			fail(failCode)
			return
		}
		reply(map[string]string{"type": "ok"})
	case "workspace.create", "workspace.rename", "workspace.close":
		if failCode != "" {
			fail(failCode)
			return
		}
		if req.Method != "workspace.create" {
			reply(map[string]string{"type": "ok"})
			return
		}
		f.mu.Lock()
		wid := f.createID
		f.mu.Unlock()
		if wid == "" {
			wid = "wNEW"
		}
		reply(map[string]any{"type": "workspace_created", "workspace": map[string]any{"workspace_id": wid},
			"tab": map[string]any{"tab_id": "wNEW:t1"}, "root_pane": map[string]any{"pane_id": "wNEW:p1"}})
	case "pane.get", "pane.scroll":
		f.mu.Lock()
		if getFail := f.getFail; getFail != "" && req.Method == "pane.get" {
			f.mu.Unlock()
			fail(getFail)
			return
		}
		if req.Method == "pane.scroll" {
			f.scroll = max(0, min(int(p["offset_from_bottom"].(float64)), f.scrollMax))
		}
		scroll := map[string]int{"offset_from_bottom": f.scroll, "max_offset_from_bottom": f.scrollMax, "viewport_rows": 41}
		agent := f.agent
		pane := map[string]any{"pane_id": p["pane_id"], "scroll": scroll}
		for k, v := range f.paneExtra {
			pane[k] = v
		}
		if id, _ := p["pane_id"].(string); f.agents[id] != nil {
			maps.Copy(pane, f.agents[id])
		}
		f.mu.Unlock()
		if agent != "" {
			pane["agent"] = agent
		}
		reply(map[string]any{"type": "pane_info", "pane": pane})
	case "pane.read":
		f.mu.Lock()
		text, readFail := f.readText, f.readFail
		f.mu.Unlock()
		if readFail != "" {
			fail(readFail)
			return
		}
		reply(map[string]any{"type": "pane_read", "read": map[string]any{"pane_id": p["pane_id"], "text": text, "revision": 0}})
	case "pane.send_text":
		f.mu.Lock()
		f.inFlight++
		f.maxFlight = max(f.maxFlight, f.inFlight)
		delay := f.sendDelay
		f.mu.Unlock()
		if delay {
			time.Sleep(time.Duration(rand.Intn(1500)) * time.Microsecond)
		}
		f.mu.Lock()
		f.inFlight--
		code := ""
		if len(f.sendFail) > 0 {
			code, f.sendFail = f.sendFail[0], f.sendFail[1:]
		}
		if code == "" {
			f.texts = append(f.texts, p["text"].(string))
		}
		f.mu.Unlock()
		if code != "" {
			fail(code)
			return
		}
		reply(map[string]string{"type": "ok"})
	case "pane.process_info":
		id, _ := p["pane_id"].(string)
		f.mu.Lock()
		info, ok := f.procs[id]
		if seq := f.procSeq[id]; len(seq) > 0 {
			info, ok = seq[0], true
			if len(seq) > 1 {
				f.procSeq[id] = seq[1:]
			}
		}
		delay, code := f.procDelay[id], f.procFail
		f.mu.Unlock()
		time.Sleep(delay)
		if code != "" {
			fail(code)
			return
		}
		if !ok {
			info = fakeProcessInfo(id, 100, 100, fakeProc(100, "bash", "/bin/bash"))
		}
		reply(map[string]any{"type": "pane_process_info", "process_info": info})
	case "agent.start":
		f.mu.Lock()
		hang, code, msg := f.startHang, "", f.startMessage
		if len(f.startFail) > 0 {
			code, f.startFail = f.startFail[0], f.startFail[1:]
		}
		f.mu.Unlock()
		if hang {
			time.Sleep(2 * time.Second)
			c.Close()
			return
		}
		if code != "" {
			b, _ := json.Marshal(map[string]any{"id": req.ID, "error": map[string]string{"code": code, "message": cmp.Or(msg, code)}})
			c.Write(append(b, '\n'))
			c.Close()
			return
		}
		argv := []any{p["kind"]}
		if args, ok := p["args"].([]any); ok {
			argv = append(argv, args...)
		}
		reply(map[string]any{"type": "agent_started", "argv": argv, "agent": map[string]any{
			"terminal_id": "t1", "agent_status": "unknown", "workspace_id": "wR", "tab_id": "wR:t3",
			"pane_id": p["pane_id"], "focused": false, "revision": 0, "name": p["name"],
			"launch_pending": true, "interactive_ready": false,
		}})
	case "agent.list":
		f.mu.Lock()
		none, delay := f.agents == nil || f.listRefused, f.listDelay
		rows := []any{}
		for id, fields := range f.agents {
			if !f.unlisted[id] {
				row := map[string]any{"pane_id": id}
				maps.Copy(row, fields)
				rows = append(rows, row)
			}
		}
		f.mu.Unlock()
		if none {
			fail("unknown_method")
			return
		}
		time.Sleep(delay)
		reply(map[string]any{"type": "agent_list", "agents": rows})
	case "agent.get":
		f.mu.Lock()
		info, code := f.agentGet, f.agentGetFail
		if target, _ := p["target"].(string); herdrPaneIDRe.MatchString(target) {
			info, code = f.paneAgent, ""
			if info == nil {
				code = "agent_not_found"
			}
		}
		f.mu.Unlock()
		if code != "" {
			fail(code)
			return
		}
		reply(map[string]any{"type": "agent_info", "agent": info})
	default:
		fail("unknown_method")
	}
}

// callLog returns every method called so far, in order.
func (f *fakeHerdr) callLog() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.log)
}

// fakeProc is one foreground process as pane.process_info reports it, argv
// and cmdline included.
func fakeProc(pid int, name string, argv ...string) map[string]any {
	return map[string]any{"pid": pid, "name": name, "argv": argv, "argv0": argv[0],
		"cmdline": strings.Join(argv, " "), "cwd": "/home/user/project-a"}
}

func fakeProcessInfo(pane string, shellPID, groupID int, procs ...map[string]any) map[string]any {
	return map[string]any{"pane_id": pane, "shell_pid": shellPID, "foreground_process_group_id": groupID,
		"tty": "/dev/pts/3", "foreground_processes": procs}
}

// emit sends one event line to every open subscription that asked for its
// type (layout_updated is the type layout.updated), as Herdr does.
func (f *fakeHerdr) emit(event string, data map[string]any) {
	data["type"] = event
	b, _ := json.Marshal(map[string]any{"event": event, "data": data})
	want := strings.Replace(event, "_", ".", 1)
	f.mu.Lock()
	defer f.mu.Unlock()
	for i, c := range f.subs {
		if slices.Contains(f.subTypes[i], want) {
			c.Write(append(b, '\n'))
		}
	}
}

// subscribedTypes is the types of the latest subscription.
func (f *fakeHerdr) subscribedTypes() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.subTypes) == 0 {
		return nil
	}
	return slices.Clone(f.subTypes[len(f.subTypes)-1])
}

// fakeWorktreeList is worktree.list of a repo whose own checkout is wR and
// whose linked worktree feat/x is open in w13.
func fakeWorktreeList() map[string]any {
	return map[string]any{"type": "worktree_list",
		"source": map[string]any{"repo_key": "/repo/gitdir", "repo_name": "repo", "repo_root": "/repo",
			"source_checkout_path": "/repo", "source_workspace_id": "wR"},
		"worktrees": []any{
			map[string]any{"path": "/repo", "branch": "main", "is_bare": false, "is_detached": false,
				"is_prunable": false, "is_linked_worktree": false, "open_workspace_id": "wR", "label": "repo"},
			map[string]any{"path": "/wt/feat-x", "branch": "feat/x", "is_bare": false, "is_detached": false,
				"is_prunable": false, "is_linked_worktree": true, "open_workspace_id": "w13", "label": "repo"},
		}}
}

// emitLayout reports pane's rect as width x height, as layout_updated does.
func (f *fakeHerdr) emitLayout(pane string, width, height int) {
	f.emit("layout_updated", map[string]any{"layout": map[string]any{
		"tab_id": "wR:t3",
		"panes":  []any{map[string]any{"pane_id": pane, "rect": map[string]int{"x": 0, "y": 0, "width": width, "height": height}}},
	}})
}

func (f *fakeHerdr) count(method string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.calls[method]
}

func (f *fakeHerdr) lastParams(t *testing.T, method string) map[string]any {
	t.Helper()
	f.mu.Lock()
	defer f.mu.Unlock()
	ps := f.params[method]
	if len(ps) == 0 {
		t.Fatalf("%s never called", method)
	}
	var p map[string]any
	json.Unmarshal(ps[len(ps)-1], &p)
	return p
}

// newTestHerdrMux connects to f and waits until the event subscription is up.
func newTestHerdrMux(t *testing.T, f *fakeHerdr) *herdrMux {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	m, err := newHerdrMux(ctx, f.path)
	if err != nil {
		t.Fatal(err)
	}
	waitUntil(t, "herdr subscription", func() bool {
		m.mu.Lock()
		defer m.mu.Unlock()
		return m.connected
	})
	// A snapshot leaves its process names reading in the background: let
	// them end before the fake Herdr closes.
	t.Cleanup(m.procs.settle)
	return m
}

func waitUntil(t *testing.T, what string, cond func() bool) {
	t.Helper()
	// Only a failing test waits this long: a loaded Windows machine needs more
	// than a few seconds for the git calls of one check.
	deadline := time.Now().Add(time.Minute)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestHerdrRPC(t *testing.T) {
	f := newFakeHerdr(t)
	c := &herdrRPC{socket: f.path}

	p, err := c.ping(context.Background())
	if err != nil || p.Protocol != herdrProtocol || p.Version != "0.9.1" {
		t.Fatalf("ping = %+v, %v", p, err)
	}

	var he *herdrError
	if err := c.call(context.Background(), "no.such.method", nil, nil); !errors.As(err, &he) || he.Code != "unknown_method" {
		t.Errorf("unknown method error = %v, want herdrError unknown_method", err)
	}

	f.hang = true
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	start := time.Now()
	if err := c.call(ctx, "session.snapshot", nil, nil); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("hung call error = %v, want deadline exceeded", err)
	}
	if d := time.Since(start); d > time.Second {
		t.Errorf("hung call took %s", d)
	}

	missing := &herdrRPC{socket: filepath.Join(filepath.Dir(f.path), "missing.sock")}
	if _, err := missing.ping(context.Background()); err == nil {
		t.Error("ping on a missing socket should fail")
	}

	// A request over herdr's limit is refused before it is sent.
	big := strings.Repeat("a", herdrMaxRequest)
	if err := c.call(context.Background(), "pane.send_text", map[string]string{"text": big}, nil); err == nil || !strings.Contains(err.Error(), "too large") {
		t.Errorf("oversized request error = %v", err)
	}
}

func TestHerdrReadError(t *testing.T) {
	ctx := context.Background()
	if err := herdrReadError(ctx, "ping", os.ErrDeadlineExceeded); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("socket deadline: %v, want context.DeadlineExceeded", err)
	}
	if err := herdrReadError(ctx, "ping", io.EOF); !errors.Is(err, io.EOF) || errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("EOF: %v", err)
	}
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if err := herdrReadError(canceled, "ping", io.EOF); !errors.Is(err, context.Canceled) {
		t.Errorf("canceled: %v, want context.Canceled", err)
	}
}

func TestReadHerdrReplyRejectsBadLines(t *testing.T) {
	for _, line := range []string{"not json\n", `{"id":"1"}` + "\n", ""} {
		if _, err := readHerdrReply(bufio.NewReader(strings.NewReader(line))); err == nil {
			t.Errorf("readHerdrReply(%q) should fail", line)
		}
	}
}

// A line longer than the cap fails once it passes the cap, without reading
// (or buffering) the rest; lines within it come back without the newline.
func TestReadHerdrLineBounded(t *testing.T) {
	r := bufio.NewReaderSize(strings.NewReader("short\n"+strings.Repeat("x", 300)+"\nnext\n"), 16)
	if line, err := readHerdrLine(r, 100); err != nil || string(line) != "short" {
		t.Fatalf("short line = %q, %v", line, err)
	}
	if _, err := readHerdrLine(r, 100); !errors.Is(err, errHerdrLineTooLong) {
		t.Fatalf("long line: %v", err)
	}
	endless := bufio.NewReaderSize(io.MultiReader(strings.NewReader("{"), neverEnding('x')), 16)
	if _, err := readHerdrLine(endless, 1<<10); !errors.Is(err, errHerdrLineTooLong) {
		t.Fatalf("endless line: %v", err)
	}
}

// neverEnding is an endless stream of one byte.
type neverEnding byte

func (b neverEnding) Read(p []byte) (int, error) {
	for i := range p {
		p[i] = byte(b)
	}
	return len(p), nil
}

func TestCappedBuffer(t *testing.T) {
	b := &cappedBuffer{max: 5}
	for _, s := range []string{"abc", "defgh", "ij"} {
		if n, err := b.Write([]byte(s)); n != len(s) || err != nil {
			t.Fatalf("Write(%q) = %d, %v", s, n, err)
		}
	}
	if b.String() != "abcde" {
		t.Errorf("kept %q, want the first 5 bytes", b.String())
	}
	// As a process's stderr: os/exec copies through io.Copy, which must not
	// find a ReadFrom that bypasses the cap.
	if _, ok := any(b).(io.ReaderFrom); ok {
		t.Fatal("cappedBuffer is an io.ReaderFrom: io.Copy would skip the cap")
	}
	if runtime.GOOS != "windows" {
		big := &cappedBuffer{max: 1024}
		cmd := exec.Command("sh", "-c", "head -c 1000000 /dev/zero >&2")
		cmd.Stderr = big
		if err := cmd.Run(); err != nil {
			t.Fatal(err)
		}
		if n := len(big.String()); n != 1024 {
			t.Errorf("kept %d bytes of a process's stderr, want 1024", n)
		}
	}
}

func TestMapHerdrSnapshot(t *testing.T) {
	f := newFakeHerdr(t)
	m := newTestHerdrMux(t, f)
	snap, err := m.Snapshot(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(snap.Groups) != 2 || snap.Groups[0].ID != "wR" || snap.Groups[1].ID != "w13" {
		t.Fatalf("groups = %+v, want wR then w13 (herdr number order)", snap.Groups)
	}
	wr := snap.Groups[0]
	if wr.Name != "project-a" {
		t.Errorf("group name = %q", wr.Name)
	}
	var ids []string
	for _, tab := range wr.Tabs {
		ids = append(ids, tab.ID)
		if tab.Active != (tab.ID == "wR:tK") {
			t.Errorf("tab %s active = %v; active_tab_id is wR:tK", tab.ID, tab.Active)
		}
	}
	if got := strings.Join(ids, ","); got != "wR:t3,wR:tK,wR:tP,wR:tV" {
		t.Errorf("tab order = %s", got)
	}
	shell := wr.Tabs[0].Panes[0]
	if shell.Agent != nil || shell.Title != "user@host:~/project-a" || !shell.Active {
		t.Errorf("shell pane = %+v", shell)
	}
	agent := wr.Tabs[1].Panes[0].Agent
	if agent == nil || agent.Name != "claude" || agent.Status != "idle" {
		t.Errorf("agent pane = %+v", agent)
	}

	// Split tab: panes ordered left to right, active one from the layout.
	split := snap.Groups[1].Tabs[0]
	if len(split.Panes) != 2 || split.Panes[0].ID != "w13:p1" || split.Panes[1].ID != "w13:pC" {
		t.Fatalf("split panes = %+v", split.Panes)
	}
	if split.Panes[0].Active || !split.Panes[1].Active {
		t.Errorf("split active = %v,%v; focused_pane_id is w13:pC", split.Panes[0].Active, split.Panes[1].Active)
	}

	v, _ := m.view(context.Background())
	if v.sizes["w13:p1"] != (Size{Cols: 42, Rows: 36}) || v.sizes["wR:p3"] != (Size{Cols: 108, Rows: 36}) {
		t.Errorf("sizes = %v", v.sizes)
	}

	// Each tab carries its layout, panes in the tab's order.
	want := TabLayout{Cols: 108, Rows: 36, Panes: []PaneLayout{
		{ID: "w13:p1", X: 0, Y: 0, Cols: 42, Rows: 36}, {ID: "w13:pC", X: 42, Y: 0, Cols: 66, Rows: 36}}}
	if split.Layout == nil || !reflect.DeepEqual(*split.Layout, want) {
		t.Errorf("split layout = %+v, want %+v", split.Layout, want)
	}
	if l := wr.Tabs[0].Layout; l == nil || len(l.Panes) != 1 || l.Panes[0].ID != "wR:p3" {
		t.Errorf("single pane layout = %+v", l)
	}

	// Filling a copy leaves the cached snapshot alone.
	c := copySnapshot(snap)
	c.Groups[1].Tabs[0].Layout.Panes[0].Cols = 1
	c.Groups[1].Tabs[0].Layout.Cols = 1
	again, _ := m.Snapshot(context.Background())
	if l := again.Groups[1].Tabs[0].Layout; l.Cols != 108 || l.Panes[0].Cols != 42 {
		t.Errorf("a copy's layout changed the cache: %+v", l)
	}
	b, _ := json.Marshal(split)
	if !strings.Contains(string(b), `"layout":{"cols":108,"rows":36,"zoomed":false,"panes":[{"id":"w13:p1","x":0,"y":0,"cols":42,"rows":36}`) {
		t.Errorf("tab JSON %s", b)
	}
	if b, _ := json.Marshal(Tab{}); strings.Contains(string(b), "layout") {
		t.Errorf("a tab without layout has one in JSON: %s", b)
	}
}

// The zoomed pane is observed at the area: a zoomed layout keeps the split's
// rects while the pane's PTY fills the area.
func TestHerdrPaneSizes(t *testing.T) {
	layout := func(js string) herdrLayout {
		t.Helper()
		var l herdrLayout
		if err := json.Unmarshal([]byte(js), &l); err != nil {
			t.Fatal(err)
		}
		return l
	}
	panes := `"panes":[{"pane_id":"a","rect":{"x":0,"y":0,"width":40,"height":24}},{"pane_id":"b","rect":{"x":40,"y":0,"width":94,"height":24}}]`
	for _, tc := range []struct {
		name, js, zoomed string
		a, b             Size
	}{
		{"split", `{"tab_id":"t","zoomed":false,"focused_pane_id":"a","area":{"width":134,"height":24},` + panes + `}`,
			"", Size{Cols: 40, Rows: 24}, Size{Cols: 94, Rows: 24}},
		{"zoomed", `{"tab_id":"t","zoomed":true,"focused_pane_id":"a","area":{"width":134,"height":24},` + panes + `}`,
			"a", Size{Cols: 134, Rows: 24}, Size{Cols: 94, Rows: 24}},
		{"zoomed without area", `{"tab_id":"t","zoomed":true,"focused_pane_id":"a",` + panes + `}`,
			"a", Size{Cols: 40, Rows: 24}, Size{Cols: 94, Rows: 24}},
		{"zoomed with an empty area", `{"tab_id":"t","zoomed":true,"focused_pane_id":"b","area":{"width":134,"height":0},` + panes + `}`,
			"b", Size{Cols: 40, Rows: 24}, Size{Cols: 94, Rows: 24}},
		{"zoomed on a pane not listed", `{"tab_id":"t","zoomed":true,"focused_pane_id":"x","area":{"width":134,"height":24},` + panes + `}`,
			"", Size{Cols: 40, Rows: 24}, Size{Cols: 94, Rows: 24}},
	} {
		l := layout(tc.js)
		if z := herdrZoomedPane(l); z != tc.zoomed {
			t.Errorf("%s: zoomed pane %q, want %q", tc.name, z, tc.zoomed)
		}
		if s := herdrPaneSizes(l); s["a"] != tc.a || s["b"] != tc.b {
			t.Errorf("%s: sizes %v, want a %v, b %v", tc.name, s, tc.a, tc.b)
		}
	}

	var snap herdrSnapshot
	if err := json.Unmarshal([]byte(`{"workspaces":[{"workspace_id":"w","number":1}],
		"tabs":[{"tab_id":"t","workspace_id":"w"}],
		"panes":[{"pane_id":"a","tab_id":"t"},{"pane_id":"b","tab_id":"t"},{"pane_id":"n","tab_id":"t"}]}`), &snap); err != nil {
		t.Fatal(err)
	}
	snap.Layouts = []herdrLayout{
		layout(`{"tab_id":"t","zoomed":true,"focused_pane_id":"b","area":{"width":134,"height":24},` + panes + `}`),
		layout(`{"tab_id":"u","zoomed":false,"focused_pane_id":"c","panes":[{"pane_id":"c","rect":{"width":10,"height":5}}]}`),
	}
	v := mapHerdrSnapshot(snap)
	// Without an area the layout places nothing: no layout. Zoomed on a pane
	// the layout lacks: not zoomed.
	if l := herdrTabLayout(snap.Layouts[1], []Pane{{ID: "c"}}); l != nil {
		t.Errorf("layout without an area: %+v", l)
	}
	if l := herdrTabLayout(layout(`{"tab_id":"t","zoomed":true,"focused_pane_id":"x","area":{"width":134,"height":24},`+panes+`}`), nil); l == nil || l.Zoomed || l.ZoomedPaneID != "" {
		t.Errorf("zoomed on an unlisted pane: %+v", l)
	}
	if v.sizes["b"] != (Size{Cols: 134, Rows: 24}) || v.sizes["a"] != (Size{Cols: 40, Rows: 24}) || v.sizes["c"] != (Size{Cols: 10, Rows: 5}) {
		t.Errorf("snapshot sizes %v", v.sizes)
	}
	if !v.zoomed["t"] || v.zoomed["u"] {
		t.Errorf("zoomed tabs %v, want only t", v.zoomed)
	}
	// The tab's layout names the zoomed pane and keeps the split's rects; a
	// pane the layout does not place (n) is left out.
	tl := v.snap.Groups[0].Tabs[0].Layout
	if tl == nil || !tl.Zoomed || tl.ZoomedPaneID != "b" || tl.Cols != 134 || len(tl.Panes) != 2 || tl.Panes[1] != (PaneLayout{ID: "b", X: 40, Cols: 94, Rows: 24}) {
		t.Errorf("zoomed tab layout %+v", tl)
	}
}

func TestMapHerdrSnapshotUnknownStatus(t *testing.T) {
	var s herdrSnapshot
	json.Unmarshal([]byte(`{
		"workspaces":[{"workspace_id":"w1","number":1,"label":"a","active_tab_id":"w1:t1"}],
		"tabs":[{"tab_id":"w1:t1","workspace_id":"w1","number":1,"label":"t"}],
		"panes":[{"pane_id":"w1:p1","tab_id":"w1:t1","agent":"codex","agent_status":"thinking_hard"},
		         {"pane_id":"w1:p2","tab_id":"w1:t1","agent":"claude","agent_status":"blocked"}],
		"layouts":[]}`), &s)
	v := mapHerdrSnapshot(s)
	panes := v.snap.Groups[0].Tabs[0].Panes
	if panes[0].Agent.Status != "unknown" || panes[1].Agent.Status != "blocked" {
		t.Errorf("statuses = %s, %s", panes[0].Agent.Status, panes[1].Agent.Status)
	}
}

// A pane title its output set and an agent name from the socket are
// cleaned like a name: no line break, bidi or other control rune reaches a
// client.
func TestMapHerdrSnapshotCleansTitleAndAgent(t *testing.T) {
	var s herdrSnapshot
	if err := json.Unmarshal([]byte(`{
		"workspaces":[{"workspace_id":"w1","number":1,"label":"a","active_tab_id":"w1:t1"}],
		"tabs":[{"tab_id":"w1:t1","workspace_id":"w1","number":1,"label":"t"}],
		"panes":[{"pane_id":"w1:p1","tab_id":"w1:t1","terminal_title_stripped":" vim\nok\u202e\u0007 ","agent":"claude\r\u200f","agent_status":"idle"},
		         {"pane_id":"w1:p2","tab_id":"w1:t1","agent":"\u0007"}],
		"layouts":[]}`), &s); err != nil {
		t.Fatal(err)
	}
	panes := mapHerdrSnapshot(s).snap.Groups[0].Tabs[0].Panes
	if p := panes[0]; p.Title != "vimok" || p.Agent == nil || p.Agent.Name != "claude" {
		t.Errorf("pane = title %q agent %+v", p.Title, p.Agent)
	}
	if panes[1].Agent != nil {
		t.Errorf("an agent name of control runes only: %+v", panes[1].Agent)
	}
}

func TestHerdrSnapshotCache(t *testing.T) {
	f := newFakeHerdr(t)
	m := newTestHerdrMux(t, f)
	ctx := context.Background()
	m.Snapshot(ctx)
	base := f.count("session.snapshot")
	for i := 0; i < 5; i++ {
		m.Snapshot(ctx)
	}
	if n := f.count("session.snapshot") - base; n != 0 {
		t.Errorf("cached snapshot refetched %d times", n)
	}

	// An agent status change marks the cache stale; the next request sees it.
	f.mu.Lock()
	f.snapshot["panes"].([]any)[1].(map[string]any)["agent_status"] = "working"
	f.mu.Unlock()
	f.emit("pane_agent_status_changed", map[string]any{"pane_id": "wR:p1V", "agent_status": "working"})
	waitUntil(t, "cache invalidation", func() bool {
		snap, _ := m.Snapshot(ctx)
		return snap.Groups[0].Tabs[1].Panes[0].Agent.Status == "working"
	})

	// Without a live subscription the cache is bypassed.
	f.close()
	waitUntil(t, "subscription drop", func() bool {
		m.mu.Lock()
		defer m.mu.Unlock()
		return !m.connected
	})
	if _, err := m.Snapshot(ctx); err == nil {
		t.Error("snapshot with herdr gone should fail, not serve the cache")
	}
}

// Herdr sends no event when the service's word on a blocked it keeps
// changes (the failed turn's session still listed as running at first), so a
// snapshot that asked the service is read again sooner than one that did
// not.
func TestHerdrSnapshotOpencodeBlockedRechecked(t *testing.T) {
	oc := newFakeOpencode(t)
	const id = "sesFixP1"
	oc.set(func() { oc.active = []string{id} })
	f := newFakeHerdr(t)
	f.mu.Lock()
	p := f.snapshot["panes"].([]any)[1].(map[string]any)
	p["agent"], p["agent_status"] = "opencode", "blocked"
	p["agent_session"] = map[string]any{"source": "herdr:opencode", "agent": "opencode", "kind": "id", "value": id}
	f.mu.Unlock()
	m := newTestHerdrMux(t, f)
	status := func(age time.Duration) string {
		t.Helper()
		m.mu.Lock()
		m.fetched = time.Now().Add(-age)
		m.mu.Unlock()
		snap, err := m.Snapshot(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		return snap.Groups[0].Tabs[1].Panes[0].Agent.Status
	}
	// The subscription's own read is cached before the service changes.
	waitUntil(t, "cached snapshot", func() bool { _, ok := m.fresh(); return ok })
	if s := status(0); s != "working" {
		t.Fatalf("listed as running: %q, want working", s)
	}
	oc.set(func() { oc.active = nil })
	if s := status(herdrServiceMaxAge); s != "idle" {
		t.Errorf("no longer running: %q, want idle", s)
	}
	// Nothing to ask the service: the snapshot is kept as long as any.
	f.mu.Lock()
	p["agent_status"] = "idle"
	f.mu.Unlock()
	m.invalidate()
	status(0)
	base := f.count("session.snapshot")
	status(herdrServiceMaxAge)
	if n := f.count("session.snapshot") - base; n != 0 {
		t.Errorf("snapshot read again %d times", n)
	}
}

// An agent found in a pane, or its status changing there, tells the streams
// of that pane (a layout frame): the client reads the snapshot at once and
// offers or drops the Chat view without waiting for its poll.
func TestHerdrAgentEventsSignalThePaneStreams(t *testing.T) {
	f := newFakeHerdr(t)
	m := newTestHerdrMux(t, f)
	m.Snapshot(context.Background())
	waitUntil(t, "subscription", func() bool {
		m.mu.Lock()
		defer m.mu.Unlock()
		return m.connected
	})
	mine, other := newHerdrWatch(), newHerdrWatch()
	m.watchSize("wR:p1V", mine)
	m.watchSize("w13:p1", other)
	defer m.unwatchSize("wR:p1V", mine)
	defer m.unwatchSize("w13:p1", other)
	for _, ev := range []string{"pane_agent_detected", "pane_agent_status_changed"} {
		f.emit(ev, map[string]any{"pane_id": "wR:p1V"})
		select {
		case <-mine.layout:
		case <-time.After(5 * time.Second):
			t.Fatalf("%s: no signal to the pane's stream", ev)
		}
	}
	select {
	case <-other.layout:
		t.Fatal("another pane's stream was signalled")
	default:
	}
}

func TestHerdrSubscribesAgentStatusPerPane(t *testing.T) {
	f := newFakeHerdr(t)
	m := newTestHerdrMux(t, f)
	subs := func() map[string]bool {
		p := f.lastParams(t, "events.subscribe")
		panes := map[string]bool{}
		types := map[string]bool{}
		for _, s := range p["subscriptions"].([]any) {
			s := s.(map[string]any)
			types[s["type"].(string)] = true
			if s["type"] == "pane.agent_status_changed" {
				panes[s["pane_id"].(string)] = true
			}
		}
		for _, want := range []string{"tab.created", "pane.closed", "layout.updated", "pane.agent_detected"} {
			if !types[want] {
				t.Errorf("not subscribed to %s", want)
			}
		}
		return panes
	}
	if got := subs(); len(got) != 7 || !got["w13:pC"] {
		t.Fatalf("agent_status_changed panes = %v, want all 7", got)
	}

	// A new pane shows up in the next snapshot and triggers a resubscription.
	f.mu.Lock()
	f.snapshot["panes"] = append(f.snapshot["panes"].([]any), map[string]any{"pane_id": "wR:pNEW", "tab_id": "wR:t3", "agent_status": "unknown"})
	layouts := f.snapshot["layouts"].([]any)
	l := layouts[0].(map[string]any)
	l["panes"] = append(l["panes"].([]any), map[string]any{"pane_id": "wR:pNEW", "rect": map[string]int{"x": 0, "y": 20, "width": 108, "height": 16}})
	f.mu.Unlock()
	f.emit("pane_created", map[string]any{})
	// Poll like the PWA: the event reaches the cache asynchronously.
	waitUntil(t, "resubscription", func() bool {
		m.Snapshot(context.Background())
		return f.count("events.subscribe") >= 2 && subs()["wR:pNEW"]
	})
}

func TestHerdrReconnectsWhenSocketAppears(t *testing.T) {
	path := fakeSocketPath(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	m, _ := newHerdrMux(ctx, path)
	if err := m.Health(ctx); err == nil {
		t.Error("health without herdr should be degraded")
	}
	if _, err := m.Snapshot(ctx); err == nil {
		t.Error("snapshot without herdr should fail")
	}
	f := &fakeHerdr{t: t, protocol: herdrProtocol, calls: map[string]int{}, params: map[string][]json.RawMessage{}, snapshot: loadHerdrFixture(t)}
	f.listen(path)
	waitUntil(t, "reconnect", func() bool {
		m.mu.Lock()
		defer m.mu.Unlock()
		return m.connected
	})
	if err := m.Health(ctx); err != nil {
		t.Errorf("health after herdr started: %v", err)
	}
}

func TestHerdrReachable(t *testing.T) {
	f := newFakeHerdr(t)
	t.Setenv("HERDR_SOCKET_PATH", f.path)
	if !herdrReachable() {
		t.Error("herdr not reachable while listening")
	}
	f.close()
	if herdrReachable() {
		t.Error("herdr reachable after it stopped listening")
	}
}

func TestHerdrHealthProtocolMismatch(t *testing.T) {
	f := newFakeHerdr(t)
	f.protocol = herdrProtocol + 1
	m := newTestHerdrMux(t, f)
	if err := m.Health(context.Background()); err == nil || !strings.Contains(err.Error(), "protocol") {
		t.Errorf("health = %v, want protocol mismatch", err)
	}
}

func TestHerdrTabOps(t *testing.T) {
	f := newFakeHerdr(t)
	m := newTestHerdrMux(t, f)
	ctx := context.Background()

	id, err := m.NewTab(ctx, "wR", "notes")
	if err != nil || id != "wR:tNEW" {
		t.Fatalf("NewTab = %q, %v", id, err)
	}
	p := f.lastParams(t, "tab.create")
	if p["workspace_id"] != "wR" || p["label"] != "notes" || p["focus"] != false {
		t.Errorf("tab.create params = %v; must not focus the desktop", p)
	}
	if _, err := m.NewTab(ctx, "", ""); err != nil {
		t.Errorf("NewTab in the focused workspace: %v", err)
	}
	if p := f.lastParams(t, "tab.create"); p["workspace_id"] != nil || p["label"] != nil {
		t.Errorf("empty group/name should be omitted, got %v", p)
	}

	if err := m.RenameTab(ctx, "wR:t3", "shell", ""); err != nil {
		t.Errorf("RenameTab: %v", err)
	}
	if p := f.lastParams(t, "tab.rename"); p["tab_id"] != "wR:t3" || p["label"] != "shell" {
		t.Errorf("tab.rename params = %v", p)
	}
	if err := m.CloseTab(ctx, "wR:t3", ""); err != nil {
		t.Errorf("CloseTab: %v", err)
	}
	if err := m.ClosePane(ctx, "wR:p3"); err != nil {
		t.Errorf("ClosePane: %v", err)
	}
	if p := f.lastParams(t, "pane.close"); p["pane_id"] != "wR:p3" {
		t.Errorf("pane.close params = %v", p)
	}

	var ie inputError
	bad := []struct {
		name string
		err  error
	}{
		{"new tab bad group", func() error { _, err := m.NewTab(ctx, "-w1", ""); return err }()},
		{"new tab unknown group", func() error { _, err := m.NewTab(ctx, "wZZ", ""); return err }()},
		{"new tab control char", func() error { _, err := m.NewTab(ctx, "wR", "a\x1bb"); return err }()},
		{"close bad id", m.CloseTab(ctx, "--help", "")},
		{"close pane id", m.CloseTab(ctx, "wR:p3", "")},
		{"close unknown", m.CloseTab(ctx, "wR:tZZ", "")},
		{"rename empty", m.RenameTab(ctx, "wR:t3", "", "")},
		{"close pane bad id", m.ClosePane(ctx, "--help")},
		{"close pane tab id", m.ClosePane(ctx, "wR:t3")},
		{"close pane unknown", m.ClosePane(ctx, "wR:pZZ")},
		{"send keys bad pane", m.SendKeys(ctx, "wR:p3 x", "a")},
		{"send keys unknown pane", m.SendKeys(ctx, "wR:pZZ", "a")},
	}
	// A bad id is an inputError, an unknown pane errUnknownPane.
	for _, b := range bad {
		if !paneMissing(b.err) {
			t.Errorf("%s: err = %v, want a pane error", b.name, b.err)
		}
	}

	// The tab vanished between the snapshot check and the call.
	f.failCode = "tab_not_found"
	if err := m.CloseTab(ctx, "wR:tK", ""); !errors.As(err, &ie) || err.Error() != "tab not found" {
		t.Errorf("tab_not_found = %v, want inputError", err)
	}
	// A code herdr may add later reads as Termote's own text, never herdr's.
	f.failCode = "session_xyz_not_found"
	if err := m.CloseTab(ctx, "wR:tK", ""); !errors.As(err, &ie) || err.Error() != "not found" {
		t.Errorf("session_xyz_not_found = %v, want inputError \"not found\"", err)
	}
	// Herdr asks the user to confirm closing a workspace's last tab: the
	// close is refused with a code of Termote's, not passed as Herdr's text.
	f.failCode = "confirmation_required"
	if err := m.CloseTab(ctx, "wR:tK", ""); err != errTabConfirmRequired {
		t.Errorf("confirmation_required = %v", err)
	}
	if err := m.RenameTab(ctx, "wR:t3", "shell", ""); errors.Is(err, errTabConfirmRequired) {
		t.Errorf("rename mapped a confirmation: %v", err)
	}
	f.failCode = "pane_not_found"
	if err := m.ClosePane(ctx, "wR:p3"); !errors.Is(err, errUnknownPane) {
		t.Errorf("pane_not_found = %v, want errUnknownPane", err)
	}

	if err := m.SelectTab(ctx, "wR:t3"); !errors.Is(err, errUnsupported) {
		t.Errorf("SelectTab = %v, want errUnsupported", err)
	}
	if f.count("tab.focus") != 0 || f.count("pane.focus") != 0 {
		t.Error("herdr backend must never focus on the desktop")
	}
}

func TestHerdrIDPatterns(t *testing.T) {
	for _, id := range []string{"w1M:p1", "wR:p1V", "w13:pC"} {
		if !herdrPaneIDRe.MatchString(id) {
			t.Errorf("pane %q rejected", id)
		}
	}
	for _, id := range []string{"", "-w1:p1", "w1:p1 --takeover", "w1:t1", "w1:p1\n", "w1:p-1", "x1:p1"} {
		if herdrPaneIDRe.MatchString(id) {
			t.Errorf("pane %q accepted", id)
		}
	}
	if !herdrTabIDRe.MatchString("wR:tK") || herdrTabIDRe.MatchString("wR:pK") {
		t.Error("tab pattern")
	}
}

func TestHerdrSendKeysInOrder(t *testing.T) {
	f := newFakeHerdr(t)
	f.sendDelay = true
	m := newTestHerdrMux(t, f)

	// Stream input: queued without waiting, like keystrokes arriving from
	// the WebSocket.
	var want strings.Builder
	var last <-chan error
	for i := 0; i < 200; i++ {
		s := fmt.Sprintf("ls -la %d\r", i)
		want.WriteString(s)
		ch, err := m.writer("wR:p3").enqueue([]byte(s))
		if err != nil {
			t.Fatal(err)
		}
		last = ch
	}
	if err := <-last; err != nil {
		t.Fatal(err)
	}
	// REST send-keys waits for the ack and joins the same queue.
	if err := m.SendKeys(context.Background(), "wR:p3", "\x1b[A\x03Việt"); err != nil {
		t.Fatal(err)
	}
	want.WriteString("\x1b[A\x03Việt")

	f.mu.Lock()
	defer f.mu.Unlock()
	if got := strings.Join(f.texts, ""); got != want.String() {
		t.Errorf("herdr received input out of order:\n got %q\nwant %q", got, want.String())
	}
	if f.maxFlight != 1 {
		t.Errorf("%d send_text calls in flight at once, want 1", f.maxFlight)
	}
	if len(f.texts) >= 200 {
		t.Errorf("%d send_text calls for 201 inputs: queued input was not merged", len(f.texts))
	}
}

func TestHerdrScroll(t *testing.T) {
	f := newFakeHerdr(t)
	f.scrollMax = 30
	m := newTestHerdrMux(t, f)
	ctx := context.Background()

	for _, step := range []struct{ lines, want int }{
		{5, 5},
		{10, 15},
		{100, 30}, // clamped to the history the pane holds
		{-12, 18},
		{-100, 0}, // back at the live screen
	} {
		if err := m.Scroll(ctx, "wR:p3", step.lines); err != nil {
			t.Fatalf("Scroll(%d): %v", step.lines, err)
		}
		f.mu.Lock()
		got := f.scroll
		f.mu.Unlock()
		if got != step.want {
			t.Errorf("Scroll(%d): offset = %d, want %d", step.lines, got, step.want)
		}
	}
	// Already at the bottom, and a zero delta: nothing to set.
	calls := f.count("pane.scroll")
	if err := m.Scroll(ctx, "wR:p3", -5); err != nil {
		t.Fatal(err)
	}
	if err := m.Scroll(ctx, "wR:p3", 0); err != nil {
		t.Fatal(err)
	}
	if n := f.count("pane.scroll"); n != calls {
		t.Errorf("%d pane.scroll calls for no movement", n-calls)
	}

	var ie inputError
	if err := m.Scroll(ctx, "-bad", 1); !errors.As(err, &ie) {
		t.Errorf("Scroll(invalid id) = %v, want inputError", err)
	}
	if err := m.Scroll(ctx, "wR:nope", 1); !errors.As(err, &ie) {
		t.Errorf("Scroll(unknown pane) = %v, want inputError", err)
	}
}

func TestHerdrScrollAgentGetsWheelReports(t *testing.T) {
	f := newFakeHerdr(t)
	f.agent = "claude" // fullscreen: no history in herdr
	m := newTestHerdrMux(t, f)
	size, err := m.requirePane(context.Background(), "wR:p3")
	if err != nil {
		t.Fatal(err)
	}
	at := fmt.Sprintf(";%d;%dM", size.Cols/2, size.Rows/2)
	if err := m.Scroll(context.Background(), "wR:p3", 2); err != nil {
		t.Fatal(err)
	}
	if err := m.Scroll(context.Background(), "wR:p3", -1000); err != nil {
		t.Fatal(err)
	}
	// Back to the live screen: Claude's own jump key.
	if err := m.Scroll(context.Background(), "wR:p3", -maxScrollLines); err != nil {
		t.Fatal(err)
	}
	f.mu.Lock()
	f.agent = "codex" // no known jump key: wheel reports, capped
	f.mu.Unlock()
	if err := m.Scroll(context.Background(), "wR:p3", -maxScrollLines); err != nil {
		t.Fatal(err)
	}
	f.mu.Lock()
	got := strings.Join(f.texts, "")
	f.agent = "claude"
	f.mu.Unlock()
	down := strings.Repeat("\x1b[<65"+at, maxWheelEvents)
	want := strings.Repeat("\x1b[<64"+at, 2) + down + "\x1b[1;5F" + down
	if got != want {
		t.Errorf("sent %q, want %q", got, want)
	}
	if n := f.count("pane.scroll"); n != 0 {
		t.Errorf("%d pane.scroll calls for a pane without history", n)
	}

	// An agent that does leave history in herdr is scrolled there; a shell
	// without history yet gets nothing typed at its prompt.
	f.mu.Lock()
	f.scrollMax, f.texts = 30, nil
	f.mu.Unlock()
	if err := m.Scroll(context.Background(), "wR:p3", 4); err != nil {
		t.Fatal(err)
	}
	f.mu.Lock()
	if f.scroll != 4 {
		t.Errorf("agent with history: offset %d, want 4", f.scroll)
	}
	f.agent, f.scroll, f.scrollMax = "", 0, 0
	f.mu.Unlock()
	if err := m.Scroll(context.Background(), "wR:p3", 4); err != nil {
		t.Fatal(err)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.texts) != 0 {
		t.Errorf("typed %q into a pane without an agent", f.texts)
	}
}

func TestHerdrScrollConcurrent(t *testing.T) {
	f := newFakeHerdr(t)
	f.scrollMax = 1000
	m := newTestHerdrMux(t, f)
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := m.Scroll(context.Background(), "wR:p3", 3); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.scroll != 60 {
		t.Errorf("offset = %d after 20 concurrent scrolls of 3, want 60 (an update was lost)", f.scroll)
	}
}

// A batch that fails after some of it reached the pane is never reported
// as the refusal of a pane that took nothing: the keys route would answer
// 404 and the PWA would say nothing was typed.
func TestHerdrSendKeysPartialBatch(t *testing.T) {
	f := newFakeHerdr(t)
	m := newTestHerdrMux(t, f)
	big := strings.Repeat("x", herdrTextChunk+10)

	// Refused at the first chunk: nothing was typed, the pane is unknown
	f.sendFail = []string{"pane_not_found"}
	if err := m.SendKeys(context.Background(), "wR:p3", big); !errors.Is(err, errUnknownPane) {
		t.Errorf("first chunk refused = %v, want errUnknownPane", err)
	}
	// Refused at the second: the first is in the pane
	f.sendFail = []string{"", "pane_not_found"}
	err := m.SendKeys(context.Background(), "wR:p3", big)
	if !errors.Is(err, errHerdrInputPartial) {
		t.Fatalf("second chunk refused = %v, want errHerdrInputPartial", err)
	}
	rec := httptest.NewRecorder()
	muxError(rec, m, "send keys", err)
	if rec.Code != http.StatusInternalServerError {
		t.Errorf("partial batch answered %d, want 500 (outcome unknown)", rec.Code)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.texts) != 1 || len(f.texts[0]) != herdrTextChunk {
		t.Errorf("sent %d chunks, want the first one only", len(f.texts))
	}
}

func TestPaneWriterQueueLimit(t *testing.T) {
	w := &paneWriter{rpc: &herdrRPC{socket: "/nonexistent"}, pane: "w1:p1", running: true}
	if _, err := w.enqueue(make([]byte, herdrMaxQueuedInput)); err != nil {
		t.Fatal(err)
	}
	if _, err := w.enqueue([]byte("x")); err == nil {
		t.Error("enqueue past the limit should fail")
	}
}

func TestSplitUTF8(t *testing.T) {
	s := []byte(strings.Repeat("aế", 10)) // ế is 3 bytes
	chunks := splitUTF8(s, 5)
	var joined []byte
	for _, c := range chunks {
		if len(c) > 5 {
			t.Errorf("chunk %q longer than 5", c)
		}
		if !strings.HasPrefix(string(c), "a") && !strings.HasPrefix(string(c), "ế") {
			t.Errorf("chunk %q splits a rune", c)
		}
		joined = append(joined, c...)
	}
	if string(joined) != string(s) {
		t.Error("chunks do not rejoin to the input")
	}
	if got := splitUTF8(nil, 5); len(got) != 0 {
		t.Errorf("splitUTF8(nil) = %v", got)
	}
	// Invalid UTF-8 still makes progress.
	if got := splitUTF8([]byte{0x80, 0x80, 0x80, 0x80}, 2); len(got) != 2 {
		t.Errorf("continuation bytes: %d chunks", len(got))
	}
}

// useFakeObserve makes the herdr CLI this test binary running
// helperHerdrObserve, and returns a function listing the observer pids.
func useFakeObserve(t *testing.T, closeAfterFrame bool) func() []int {
	t.Helper()
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	old := herdrBin
	herdrBin = self
	t.Cleanup(func() { herdrBin = old })
	pidFile := filepath.Join(t.TempDir(), "pids")
	t.Setenv(helperEnv, "herdr-observe")
	t.Setenv(observePIDFileEnv, pidFile)
	if closeAfterFrame {
		t.Setenv(observeCloseEnv, "1")
	}
	return func() []int {
		b, _ := os.ReadFile(pidFile)
		var pids []int
		for _, f := range strings.Fields(string(b)) {
			pid, _ := strconv.Atoi(f)
			pids = append(pids, pid)
		}
		return pids
	}
}

// nextSize takes the next size announcement and acknowledges it.
func nextSize(t *testing.T, ts TermStream) Size {
	t.Helper()
	return nextChange(t, ts).Size
}

func TestHerdrStreamFollowsPaneSize(t *testing.T) {
	pids := useFakeObserve(t, false)
	f := newFakeHerdr(t)
	m := newTestHerdrMux(t, f)

	// The client's size is ignored: observe runs at the pane's 108x36.
	ts, err := m.Attach(context.Background(), "wR:p3", Size{Cols: 40, Rows: 10})
	if err != nil {
		t.Fatal(err)
	}
	defer ts.Close()
	if s := nextSize(t, ts); s != (Size{Cols: 108, Rows: 36}) {
		t.Errorf("announced %v, want the pane's 108x36", s)
	}
	out := newOutputReader(ts)
	out.waitFor(t, `OBSERVE wR:p3 108x36`)
	if err := ts.Resize(Size{Cols: 20, Rows: 5}); err != nil {
		t.Errorf("Resize: %v", err)
	}

	// Another pane of the tab changed: a layout frame, the observer keeps
	// running.
	f.emitLayout("wR:p3", 108, 36)
	nextLayout(t, ts)
	noChange(t, ts, "unchanged pane")
	if n := len(pids()); n != 1 {
		t.Errorf("%d observers, want the first one still running", n)
	}

	// The desktop resized the pane: restart observe at the new size.
	f.emitLayout("wR:p3", 90, 30)
	if s := nextSize(t, ts); s != (Size{Cols: 90, Rows: 30}) {
		t.Errorf("announced %v after resize, want 90x30", s)
	}
	out.waitFor(t, `OBSERVE wR:p3 90x30`)
	first := pids()[0]
	waitDead(t, first, "observer at the old size")

	ts.Close()
	for _, pid := range pids() {
		waitDead(t, pid, "observer")
	}
	m.watchMu.Lock()
	defer m.watchMu.Unlock()
	if len(m.watchers) != 0 {
		t.Errorf("size watchers left after close: %v", m.watchers)
	}
}

func TestHerdrStreamPaneClosed(t *testing.T) {
	useFakeObserve(t, true)
	f := newFakeHerdr(t)
	m := newTestHerdrMux(t, f)
	ts, err := m.Attach(context.Background(), "w13:pC", Size{})
	if err != nil {
		t.Fatal(err)
	}
	nextSize(t, ts)
	out := newOutputReader(ts)
	out.waitFor(t, `OBSERVE w13:pC 66x36`)
	select {
	case <-ts.Done():
	case <-time.After(5 * time.Second):
		t.Fatal("stream did not end when the pane closed")
	}
	if code := ts.ExitCode(); code != 0 {
		t.Errorf("exit code = %d, want 0", code)
	}
	ts.Close()
}

func TestHerdrStreamRejectsUnknownPane(t *testing.T) {
	f := newFakeHerdr(t)
	m := newTestHerdrMux(t, f)
	for _, pane := range []string{"wR:pZZ", "--help", "wR:t3"} {
		if _, err := m.Attach(context.Background(), pane, Size{}); !paneMissing(err) {
			t.Errorf("Attach(%q) = %v, want a pane error", pane, err)
		}
	}
}

// TestHerdrStreamOverWebSocket runs the whole server: the size frame arrives
// before the first output, and input reaches pane.send_text.
func TestHerdrStreamOverWebSocket(t *testing.T) {
	pids := useFakeObserve(t, false)
	f := newFakeHerdr(t)
	m := newTestHerdrMux(t, f)
	h, hub, _, err := buildServer(testConfig(t), m)
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(h)
	defer srv.Close()

	hdr := authHeader()
	hdr.Set("Origin", srv.URL)
	c, _, err := dialStream(t, srv.URL, "token="+fetchToken(t, srv.URL, true)+"&pane="+"wR:p3", hdr)
	if err != nil {
		t.Fatal(err)
	}
	defer c.CloseNow()

	typ, data, err := readFrame(t, c)
	if err != nil || typ != websocket.MessageText {
		t.Fatalf("first frame = %v %q %v, want the size", typ, data, err)
	}
	var ctl streamControl
	json.Unmarshal(data, &ctl)
	if ctl.Type != "size" || ctl.Cols != 108 || ctl.Rows != 36 {
		t.Errorf("size frame = %s", data)
	}
	typ, data, err = readFrame(t, c)
	if err != nil || typ != websocket.MessageBinary || !strings.Contains(string(data), "OBSERVE wR:p3 108x36") {
		t.Fatalf("second frame = %v %q %v", typ, data, err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	c.Write(ctx, websocket.MessageText, []byte(`{"type":"resize","cols":10,"rows":5}`))
	c.Write(ctx, websocket.MessageBinary, []byte("echo hi\r"))
	waitUntil(t, "send_text", func() bool {
		f.mu.Lock()
		defer f.mu.Unlock()
		return strings.Join(f.texts, "") == "echo hi\r"
	})

	// Server shutdown ends the observer.
	if err := hub.shutdown(ctx); err != nil {
		t.Fatal(err)
	}
	for _, pid := range pids() {
		waitDead(t, pid, "observer")
	}
}

func TestIsHerdrStreamCmdline(t *testing.T) {
	size := Size{Cols: 80, Rows: 24}
	for _, argv := range [][]string{herdrObserveArgv("w1:p1", size), herdrControlArgv("w1:p1", size)} {
		if !isHerdrStreamCmdline(strings.Join(argv, " ")) {
			t.Errorf("%q not matched", argv)
		}
	}
	for _, cmdline := range []string{
		"vim herdr terminal session observe x",
		"vim herdr terminal session control x",
		"herdr terminal session list",
		"herdr terminal session controlx w1:p1",
	} {
		if isHerdrStreamCmdline(cmdline) {
			t.Errorf("%q matched", cmdline)
		}
	}
}

// TestHerdrStreamCloseDuringResize: the client stopped reading, the pane is
// resized, then the stream is closed. Close must not wait for the stuck
// output forever.
func TestHerdrStreamCloseDuringResize(t *testing.T) {
	useFakeObserve(t, false)
	f := newFakeHerdr(t)
	m := newTestHerdrMux(t, f)
	ts, err := m.Attach(context.Background(), "wR:p3", Size{})
	if err != nil {
		t.Fatal(err)
	}
	nextSize(t, ts)
	// Nobody reads the output: the first frame stays stuck in the pipe.
	time.Sleep(200 * time.Millisecond)
	f.emitLayout("wR:p3", 90, 30)
	time.Sleep(200 * time.Millisecond)
	closed := make(chan struct{})
	go func() { ts.Close(); close(closed) }()
	select {
	case <-closed:
	case <-time.After(3 * time.Second):
		t.Fatal("Close hung while a resize waited on unread output")
	}
}

// TestHerdrStreamResyncsSizeFromSnapshot: a resize whose layout event was
// missed is picked up by the next fresh snapshot.
func TestHerdrStreamResyncsSizeFromSnapshot(t *testing.T) {
	useFakeObserve(t, false)
	f := newFakeHerdr(t)
	m := newTestHerdrMux(t, f)
	ts, err := m.Attach(context.Background(), "wR:p3", Size{})
	if err != nil {
		t.Fatal(err)
	}
	defer ts.Close()
	nextSize(t, ts)
	out := newOutputReader(ts)
	out.waitFor(t, `OBSERVE wR:p3 108x36`)

	f.mu.Lock()
	rect := f.snapshot["layouts"].([]any)[0].(map[string]any)["panes"].([]any)[0].(map[string]any)["rect"].(map[string]any)
	rect["width"], rect["height"] = 120, 40
	f.mu.Unlock()
	f.emit("pane_updated", map[string]any{}) // invalidates, carries no layout
	// Poll like the PWA until a fresh snapshot carries the new size.
	var got Size
	waitUntil(t, "size from snapshot", func() bool {
		m.Snapshot(context.Background())
		select {
		case c := <-ts.(sizeReporter).Sizes():
			close(c.sent)
			got = c.Size
			return true
		case <-time.After(20 * time.Millisecond):
			return false
		}
	})
	if got != (Size{Cols: 120, Rows: 40}) {
		t.Errorf("announced %v, want 120x40 from the snapshot", got)
	}
	out.waitFor(t, `OBSERVE wR:p3 120x40`)
}

// TestHerdrResubscribeDoesNotLeak: resubscribing while events keep arriving
// leaves no goroutine behind.
func TestHerdrResubscribeDoesNotLeak(t *testing.T) {
	f := newFakeHerdr(t)
	m := newTestHerdrMux(t, f)
	before := runtime.NumGoroutine()
	for i := 0; i < 10; i++ {
		n := f.count("events.subscribe")
		m.resub <- struct{}{}
		for j := 0; j < 3; j++ {
			f.emit("pane_updated", map[string]any{})
			time.Sleep(20 * time.Millisecond)
		}
		waitUntil(t, "resubscription", func() bool {
			m.mu.Lock()
			defer m.mu.Unlock()
			return f.count("events.subscribe") > n && m.connected
		})
	}
	time.Sleep(100 * time.Millisecond)
	if after := runtime.NumGoroutine(); after > before+3 {
		t.Errorf("goroutines grew from %d to %d over 10 resubscriptions", before, after)
	}
}

// TestHerdrServerStopKillsObservers stops a real server on the herdr backend
// while a stream is open; no observer may survive it. A hard kill is covered
// where Pdeathsig (Linux) or the Job Object (Windows) ends the observer; macOS
// relies on the startup reaper.
func TestHerdrServerStopKillsObservers(t *testing.T) {
	for _, hard := range stopModes() {
		name := "graceful"
		if hard {
			name = "hard kill"
		}
		t.Run(name, func(t *testing.T) {
			pids := useFakeObserve(t, false)
			f := newFakeHerdr(t)
			self, _ := os.Executable()
			srv := exec.Command(self)
			srv.Env = append(os.Environ(), helperEnv+"=serve-herdr", herdrSocketEnv+"="+f.path)
			stdout, _ := srv.StdoutPipe()
			srv.Stderr = os.Stderr
			if err := srv.Start(); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { srv.Process.Kill(); srv.Wait() })
			line, err := bufio.NewReader(stdout).ReadString('\n')
			if err != nil || !strings.HasPrefix(line, "ADDR=") {
				t.Fatalf("server did not start: %q %v", line, err)
			}
			base := "http://" + strings.TrimSpace(strings.TrimPrefix(line, "ADDR="))

			c, _, err := dialStream(t, base, "pane=wR:p3&token="+fetchToken(t, base, false), nil)
			if err != nil {
				t.Fatal(err)
			}
			defer c.CloseNow()
			out := newOutputReader(wsReader{c})
			out.waitFor(t, `OBSERVE wR:p3 108x36`)
			observers := pids()
			if len(observers) != 1 {
				t.Fatalf("observers = %v, want 1", observers)
			}
			t.Cleanup(func() { killPID(observers[0]) })

			stopServer(t, srv.Process, hard)
			exited := make(chan struct{})
			go func() { srv.Wait(); close(exited) }()
			select {
			case <-exited:
			case <-time.After(shutdownTimeout + 5*time.Second):
				t.Fatal("server did not exit")
			}
			waitDead(t, observers[0], "observer")
		})
	}
}

// TestHerdrStaleSnapshotKeepsNewerSize: a snapshot taken before a resize, but
// answered after its layout event, must not move the stream back.
func TestHerdrStaleSnapshotKeepsNewerSize(t *testing.T) {
	useFakeObserve(t, false)
	f := newFakeHerdr(t)
	m := newTestHerdrMux(t, f)
	ts, err := m.Attach(context.Background(), "wR:p3", Size{})
	if err != nil {
		t.Fatal(err)
	}
	defer ts.Close()
	nextSize(t, ts)
	out := newOutputReader(ts)
	out.waitFor(t, `OBSERVE wR:p3 108x36`)

	m.invalidate()
	f.mu.Lock()
	f.snapDelay = 300 * time.Millisecond
	f.mu.Unlock()
	before := f.count("session.snapshot")
	fetched := make(chan struct{})
	go func() { m.Snapshot(context.Background()); close(fetched) }()
	waitUntil(t, "snapshot request", func() bool { return f.count("session.snapshot") > before })
	f.emitLayout("wR:p3", 90, 30)
	if s := nextSize(t, ts); s != (Size{Cols: 90, Rows: 30}) {
		t.Fatalf("announced %v, want 90x30", s)
	}
	<-fetched
	noChange(t, ts, "stale snapshot")
}

// stubHerdrClaudeSession replaces the process walk behind a Herdr pane's
// Claude Code config dir for the test.
func stubHerdrClaudeSession(t *testing.T, find func(string, int) (AgentSession, bool)) {
	t.Helper()
	old := herdrClaudeSession
	herdrClaudeSession = find
	t.Cleanup(func() { herdrClaudeSession = old })
}

func TestHerdrAgentSession(t *testing.T) {
	f := newFakeHerdr(t)
	m := newTestHerdrMux(t, f)
	ctx := context.Background()
	t.Setenv("CLAUDE_CONFIG_DIR", "/cfg/claude")
	stubHerdrClaudeSession(t, func(string, int) (AgentSession, bool) { return AgentSession{}, false })
	set := func(agent string, extra map[string]any) {
		f.mu.Lock()
		f.agent, f.paneExtra = agent, extra
		f.mu.Unlock()
	}
	ref := func(agent, kind, value string) map[string]any {
		return map[string]any{"agent_status": "blocked", "agent_session": map[string]any{
			"agent": agent, "kind": kind, "value": value, "source": "herdr:" + agent}}
	}

	set("claude", ref("claude", "id", testSessionID))
	s, ok, err := m.AgentSession(ctx, "wR:p3")
	if err != nil || !ok || s.ID != testSessionID || s.Status != "blocked" || s.ClaudeDir != "/cfg/claude" || s.Target != "wR:p3" {
		t.Fatalf("AgentSession = %+v, %v, %v", s, ok, err)
	}
	if p := f.lastParams(t, "pane.get"); p["pane_id"] != "wR:p3" {
		t.Errorf("pane.get params = %v", p)
	}
	for name, tc := range map[string]struct {
		agent string
		extra map[string]any
	}{
		"no agent":                  {"", nil},
		"agent without session ref": {"claude", map[string]any{}},
		"ref left by another agent": {"pi", ref("claude", "id", testSessionID)},
		"ref of another agent":      {"claude", ref("codex", "id", testSessionID)},
		"path ref":                  {"claude", ref("claude", "path", "/x.jsonl")},
		"not a uuid":                {"claude", ref("claude", "id", "../../x")},
	} {
		set(tc.agent, tc.extra)
		if _, ok, err := m.AgentSession(ctx, "wR:p3"); ok || err != nil {
			t.Errorf("%s: ok=%v err=%v", name, ok, err)
		}
	}
	set("claude", map[string]any{"agent_status": "weird", "agent_session": ref("claude", "id", testSessionID)["agent_session"]})
	if s, _, _ := m.AgentSession(ctx, "wR:p3"); s.Status != "unknown" {
		t.Errorf("unknown status = %q", s.Status)
	}
	var ie inputError
	if _, _, err := m.AgentSession(ctx, "-x"); !errors.As(err, &ie) {
		t.Errorf("bad pane id: %v", err)
	}
	if c := m.Caps(); !c.AgentChat || !c.Files || !c.PaneStream {
		t.Errorf("Caps() = %+v, want AgentChat, Files and PaneStream", c)
	}
}

func TestHerdrAgentSessionClaudeDir(t *testing.T) {
	f := newFakeHerdr(t)
	m := newTestHerdrMux(t, f)
	ctx := context.Background()
	t.Setenv("CLAUDE_CONFIG_DIR", "/cfg/claude")
	f.mu.Lock()
	f.agent, f.paneExtra = "claude", map[string]any{"agent_status": "idle", "agent_session": map[string]any{
		"agent": "claude", "kind": "id", "value": testSessionID, "source": "herdr:claude"}}
	f.procs = map[string]any{"wR:p3": fakeProcessInfo("wR:p3", 4242, 4300, fakeProc(4300, "claude", "claude"))}
	f.mu.Unlock()

	var found AgentSession
	var ok bool
	var gotKey string
	var gotPID int
	stubHerdrClaudeSession(t, func(key string, pid int) (AgentSession, bool) {
		gotKey, gotPID = key, pid
		return found, ok
	})
	dir := func(name string) string {
		t.Helper()
		s, sok, err := m.AgentSession(ctx, "wR:p3")
		if err != nil || !sok || s.ID != testSessionID {
			t.Fatalf("%s: AgentSession = %+v, %v, %v", name, s, sok, err)
		}
		return s.ClaudeDir
	}

	// The pane's own Claude Code, started with CLAUDE_CONFIG_DIR set in it.
	found, ok = AgentSession{Agent: "claude", ID: testSessionID, ClaudeDir: "/home/u/.claude-work"}, true
	if d := dir("own config dir"); d != "/home/u/.claude-work" {
		t.Errorf("own config dir = %q", d)
	}
	// A fork's process names the session it forks; another session's
	// process names nothing.
	const parent = "00000000-0000-4000-8000-000000000001"
	found.ForkOf = parent
	if s, _, _ := m.AgentSession(ctx, "wR:p3"); s.ForkOf != parent {
		t.Errorf("fork: ForkOf = %q, want %q", s.ForkOf, parent)
	}
	found = AgentSession{Agent: "claude", ID: "00000000-0000-4000-8000-000000000002", ClaudeDir: "/x", ForkOf: parent}
	if s, _, _ := m.AgentSession(ctx, "wR:p3"); s.ForkOf != "" {
		t.Errorf("another session's fork: ForkOf = %q", s.ForkOf)
	}
	found = AgentSession{Agent: "claude", ID: testSessionID, ClaudeDir: "/home/u/.claude-work"}
	if gotKey != "wR:p3" || gotPID != 4242 {
		t.Errorf("walk under %q pid %d, want the pane's shell 4242", gotKey, gotPID)
	}
	for name, s := range map[string]AgentSession{
		"another session": {Agent: "claude", ID: "00000000-0000-4000-8000-000000000000", ClaudeDir: "/x"},
		"codex":           {Agent: "codex", ID: testSessionID, CodexHome: "/x"},
		"no config dir":   {Agent: "claude", ID: testSessionID},
	} {
		found, ok = s, true
		if d := dir(name); d != "/cfg/claude" {
			t.Errorf("%s: config dir = %q, want the default", name, d)
		}
	}
	found, ok = AgentSession{}, false
	if d := dir("no process"); d != "/cfg/claude" {
		t.Errorf("no process: config dir = %q", d)
	}

	// A pane without a shell pid is never walked.
	f.mu.Lock()
	f.procs["wR:p3"] = fakeProcessInfo("wR:p3", 0, 0)
	f.mu.Unlock()
	gotPID = -1
	found, ok = AgentSession{Agent: "claude", ID: testSessionID, ClaudeDir: "/x"}, true
	if d := dir("no shell pid"); d != "/cfg/claude" || gotPID != -1 {
		t.Errorf("no shell pid: config dir = %q, walked pid %d", d, gotPID)
	}

	// A Herdr without pane.process_info: the default, and no more calls
	// while lookups are paused.
	f.mu.Lock()
	f.procFail = "invalid_request"
	f.mu.Unlock()
	before := f.count("pane.process_info")
	for range 3 {
		if d := dir("no process_info"); d != "/cfg/claude" {
			t.Errorf("no process_info: config dir = %q", d)
		}
	}
	if n := f.count("pane.process_info") - before; n != 1 {
		t.Errorf("pane.process_info called %d times, want 1 before the pause", n)
	}
}

func TestHerdrAgentWriter(t *testing.T) {
	f := newFakeHerdr(t)
	m := newTestHerdrMux(t, f)
	ctx := context.Background()
	f.mu.Lock()
	f.readText = "\x1b[2mfaint\x1b[0m"
	f.mu.Unlock()
	if s, err := m.Capture(ctx, "wR:p3"); err != nil || s != "\x1b[2mfaint\x1b[0m" {
		t.Errorf("Capture = %q, %v", s, err)
	}
	if p := f.lastParams(t, "pane.read"); p["format"] != "ansi" || p["source"] != "visible" || p["pane_id"] != "wR:p3" {
		t.Errorf("pane.read params = %v", p)
	}
	if err := m.Paste(ctx, "wR:p3", "a\nb"); err != nil {
		t.Fatal(err)
	}
	if err := m.SendKeySequence(ctx, "wR:p3", []string{"2", "Enter", "Escape", "C-c"}); err != nil {
		t.Fatal(err)
	}
	f.mu.Lock()
	texts := append([]string(nil), f.texts...)
	f.mu.Unlock()
	// The paste is one input; nothing can land inside the brackets.
	if len(texts) != 2 || texts[0] != "\x1b[200~a\nb\x1b[201~" || texts[1] != "2\r\x1b\x03" {
		t.Errorf("sent %q", texts)
	}
	for name, err := range map[string]error{
		"bad key":        m.SendKeySequence(ctx, "wR:p3", []string{"C-d"}),
		"no keys":        m.SendKeySequence(ctx, "wR:p3", nil),
		"bad pane":       m.SendKeySequence(ctx, "-x", []string{"1"}),
		"capture bad id": func() error { _, err := m.Capture(ctx, "x"); return err }(),
		"paste bad pane": m.Paste(ctx, "wR:pNOPE", "x"),
	} {
		if !paneMissing(err) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, ok, err := m.AgentSessionNow(ctx, "wR:p3"); ok || err != nil {
		t.Errorf("AgentSessionNow without agent = %v %v", ok, err)
	}
}

func TestHerdrGroupOps(t *testing.T) {
	f := newFakeHerdr(t)
	m := newTestHerdrMux(t, f)
	ctx := context.Background()

	id, err := m.NewGroup(ctx, "api", "/srv/api")
	if err != nil || id != "wNEW" {
		t.Fatalf("NewGroup = %q, %v", id, err)
	}
	if p := f.lastParams(t, "workspace.create"); p["label"] != "api" || p["cwd"] != "/srv/api" || p["focus"] != false {
		t.Errorf("workspace.create params = %v; must not focus the desktop", p)
	}
	if err := m.RenameGroup(ctx, "wR", "web"); err != nil {
		t.Errorf("RenameGroup: %v", err)
	}
	if p := f.lastParams(t, "workspace.rename"); p["workspace_id"] != "wR" || p["label"] != "web" {
		t.Errorf("workspace.rename params = %v", p)
	}
	if err := m.CloseGroup(ctx, "wR"); err != nil {
		t.Errorf("CloseGroup: %v", err)
	}
	if p := f.lastParams(t, "workspace.close"); p["workspace_id"] != "wR" || p["close_group"] != nil {
		t.Errorf("workspace.close params = %v; must never close a group", p)
	}
	if !m.Caps().Groups {
		t.Error("Caps().Groups = false")
	}

	// Refused before any call.
	before := f.count("workspace.close") + f.count("workspace.rename") + f.count("workspace.create")
	for name, c := range map[string]struct {
		err  error
		want error
	}{
		"create bad name": {func() error { _, err := m.NewGroup(ctx, "", ""); return err }(), errInvalidGroupName},
		"rename bad name": {m.RenameGroup(ctx, "wR", "a\x1bb"), errInvalidGroupName},
		"close bad id":    {m.CloseGroup(ctx, "--help"), errInvalidGroupID},
		"close tab id":    {m.CloseGroup(ctx, "wR:t3"), errInvalidGroupID},
		"close unknown":   {m.CloseGroup(ctx, "wZZ"), errUnknownGroup},
		"rename unknown":  {m.RenameGroup(ctx, "wZZ", "x"), errUnknownGroup},
	} {
		if !errors.Is(c.err, c.want) {
			t.Errorf("%s = %v, want %v", name, c.err, c.want)
		}
	}
	if after := f.count("workspace.close") + f.count("workspace.rename") + f.count("workspace.create"); after != before {
		t.Errorf("workspace calls made for refused requests: %d", after-before)
	}

	// Herdr's own refusals.
	for code, want := range map[string]error{
		"workspace_not_found":            errUnknownGroup,
		"workspace_group_close_required": errHasWorktrees,
		"unknown_method":                 errUnsupported,
	} {
		f.failCode = code
		if err := m.CloseGroup(ctx, "wR"); !errors.Is(err, want) {
			t.Errorf("close with %s = %v, want %v", code, err, want)
		}
	}
	f.failCode = "unknown_method"
	if _, err := m.NewGroup(ctx, "x", ""); !errors.Is(err, errUnsupported) {
		t.Errorf("create on an old Herdr = %v", err)
	}
	if p := f.lastParams(t, "workspace.create"); p["cwd"] != nil {
		t.Errorf("empty cwd should be omitted, got %v", p)
	}
	f.createID = "../x"
	if id, err := m.NewGroup(ctx, "x", ""); err == nil {
		t.Errorf("NewGroup accepted workspace id %q", id)
	}
	f.failCode = "label_too_long"
	var ie inputError
	if err := m.RenameGroup(ctx, "wR", "x"); err == nil || errors.As(err, &ie) {
		t.Errorf("other Herdr error = %v", err)
	}
}

// reorderHerdr is a fake Herdr new enough to reorder, with workspaces
// given as id → worktree (nil: none) in order, each with one tab.
func reorderHerdr(t *testing.T, workspaces ...[2]any) (*fakeHerdr, *herdrMux) {
	t.Helper()
	// The moves, not the Windows gate (TestHerdrReorderCaps)
	goos := herdrStartGOOS
	herdrStartGOOS = "linux"
	t.Cleanup(func() { herdrStartGOOS = goos })
	f := newFakeHerdr(t)
	f.version = "0.9.3"
	if len(workspaces) > 0 {
		var wss, tabs []any
		for i, w := range workspaces {
			ws := map[string]any{"workspace_id": w[0], "number": i + 1, "label": w[0], "active_tab_id": w[0].(string) + ":t1"}
			if w[1] != nil {
				ws["worktree"] = w[1]
			}
			wss = append(wss, ws)
			tabs = append(tabs, map[string]any{"tab_id": w[0].(string) + ":t1", "workspace_id": w[0], "number": 1, "label": "x"})
		}
		f.snapshot["workspaces"], f.snapshot["tabs"] = wss, tabs
		f.snapshot["panes"], f.snapshot["layouts"] = []any{}, []any{}
	}
	m := newTestHerdrMux(t, f)
	waitUntil(t, "herdr version", func() bool { return m.Caps().ReorderTabs })
	return f, m
}

func wt(repo string, linked bool) map[string]any {
	return map[string]any{"repo_key": repo, "is_linked_worktree": linked}
}

// A tab's number is its creation number: a moved tab keeps it, so the
// snapshot lists tabs as Herdr does, never by number.
func TestHerdrSnapshotKeepsTabOrder(t *testing.T) {
	f := newFakeHerdr(t)
	tabs := f.snapshot["tabs"].([]any)
	tabs[0], tabs[2] = tabs[2], tabs[0]
	m := newTestHerdrMux(t, f)
	snap, err := m.Snapshot(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, tab := range snap.Groups[0].Tabs {
		ids = append(ids, tab.ID)
		if tab.Key != tab.ID {
			t.Errorf("tab %s key = %q, want its id", tab.ID, tab.Key)
		}
	}
	if got := strings.Join(ids, ","); got != "wR:tP,wR:tK,wR:t3,wR:tV" {
		t.Errorf("tab order = %s", got)
	}
}

// Linked worktrees follow their repository's checkout, as Herdr's sidebar
// draws them (under the first checkout of a repository with two); with no
// checkout open they stay together where the first is.
// A move still reads Herdr's own order.
func TestHerdrSnapshotNestsWorktrees(t *testing.T) {
	_, m := reorderHerdr(t,
		[2]any{"wA", wt("a", false)}, [2]any{"wX", nil}, [2]any{"wO1", wt("c", true)},
		[2]any{"wB", wt("b", false)}, [2]any{"wL1", wt("a", true)}, [2]any{"wY", nil},
		[2]any{"wL2", wt("b", true)}, [2]any{"wO2", wt("c", true)}, [2]any{"wL3", wt("a", true)},
		// A worktree listed before its checkout, and a second checkout of a
		[2]any{"wD1", wt("d", true)}, [2]any{"wD", wt("d", false)}, [2]any{"wA2", wt("a", false)})
	snap, err := m.Snapshot(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, g := range snap.Groups {
		s := g.ID
		if g.Worktree != nil && g.Worktree.Parent != "" {
			s += "<" + g.Worktree.Parent
		}
		got = append(got, s)
	}
	if want := "wA,wL1<wA,wL3<wA,wX,wO1,wO2,wB,wL2<wB,wY,wD,wD1<wD,wA2"; strings.Join(got, ",") != want {
		t.Errorf("groups = %s, want %s", strings.Join(got, ","), want)
	}
	v, err := m.view(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if g := v.snap.Groups[1]; g.ID != "wX" || g.Worktree != nil {
		t.Errorf("view reordered: second group %s", g.ID)
	}
}

func TestHerdrReorderCaps(t *testing.T) {
	for _, c := range []struct {
		v, goos string
		want    bool
	}{
		{"0.7.2", "linux", false}, {"0.8.0", "linux", true}, {"0.9.3", "darwin", true},
		{"0.8.0", "windows", false}, {"", "linux", false}, {"junk", "linux", false},
	} {
		if got := herdrCanReorder(c.v, c.goos); got != c.want {
			t.Errorf("herdrCanReorder(%q, %q) = %v", c.v, c.goos, got)
		}
	}
	f := newFakeHerdr(t)
	f.version = "0.7.2"
	m := newTestHerdrMux(t, f)
	waitUntil(t, "herdr version", func() bool { v, _ := m.version.Load().(string); return v == "0.7.2" })
	if c := m.Caps(); c.ReorderTabs || c.ReorderGroups {
		t.Errorf("caps on 0.7.2 = %+v", c)
	}
	if _, err := m.MoveTab(context.Background(), "wR:t3", 1); !errors.Is(err, errUnsupported) {
		t.Errorf("MoveTab on 0.7.2 = %v", err)
	}
	if err := m.MoveGroup(context.Background(), "wR", 1); !errors.Is(err, errUnsupported) {
		t.Errorf("MoveGroup on 0.7.2 = %v", err)
	}
	if f.count("tab.move")+f.count("workspace.move_block") != 0 {
		t.Error("a move reached Herdr")
	}
}

// insert_index is a gap in the list before the tab is taken out: moving
// down lands one past the index asked for.
func TestHerdrMoveTab(t *testing.T) {
	f, m := reorderHerdr(t)
	ctx := context.Background()
	for _, c := range []struct {
		id         string
		index      int
		wantInsert float64
	}{
		{"wR:t3", 2, 3}, {"wR:tP", 0, 0}, {"wR:t3", 3, 4}, {"wR:tV", 1, 1},
	} {
		id, err := m.MoveTab(ctx, c.id, c.index)
		if err != nil || id != c.id {
			t.Fatalf("MoveTab(%s, %d) = %q, %v", c.id, c.index, id, err)
		}
		if p := f.lastParams(t, "tab.move"); p["tab_id"] != c.id || p["insert_index"] != c.wantInsert {
			t.Errorf("MoveTab(%s, %d) params = %v, want insert_index %v", c.id, c.index, p, c.wantInsert)
		}
	}
	before := f.count("tab.move")
	if id, err := m.MoveTab(ctx, "wR:tK", 1); err != nil || id != "wR:tK" {
		t.Errorf("move to its own place = %q, %v", id, err)
	}
	for _, c := range []struct {
		id    string
		index int
		want  error
	}{
		{"wR:t3", 4, errInvalidIndex}, {"w13:t1", 2, errInvalidIndex}, {"wR:tZZ", 0, errUnknownTab},
		{"w5:2", 0, errInvalidTabID}, {"t_w5_2", 0, errInvalidTabID}, {"--help", 0, errInvalidTabID},
	} {
		if _, err := m.MoveTab(ctx, c.id, c.index); err != c.want {
			t.Errorf("MoveTab(%s, %d) = %v, want %v", c.id, c.index, err, c.want)
		}
	}
	if f.count("tab.move") != before {
		t.Error("a refused move reached Herdr")
	}
	for code, want := range map[string]error{"tab_not_found": errUnknownTab, "tab_move_failed": errInvalidIndex,
		"unknown_method": errUnsupported} {
		f.failCode = code
		if _, err := m.MoveTab(ctx, "wR:t3", 1); err != want {
			t.Errorf("%s: err = %v, want %v", code, err, want)
		}
	}
	f.failCode = "internal"
	if _, err := m.MoveTab(ctx, "wR:t3", 1); err == nil || errors.Is(err, errUnsupported) {
		t.Errorf("internal: err = %v", err)
	}
}

// The order a move reads is fresh: a view cached before another client's
// move is not used.
func TestHerdrMoveReadsFreshOrder(t *testing.T) {
	f, m := reorderHerdr(t)
	ctx := context.Background()
	if _, err := m.Snapshot(ctx); err != nil {
		t.Fatal(err)
	}
	f.mu.Lock()
	tabs := f.snapshot["tabs"].([]any)
	tabs[0], tabs[3] = tabs[3], tabs[0] // wR:tV, wR:tK, wR:tP, wR:t3
	f.mu.Unlock()
	if _, err := m.MoveTab(ctx, "wR:t3", 0); err != nil {
		t.Fatal(err)
	}
	if p := f.lastParams(t, "tab.move"); p["insert_index"] != float64(0) {
		t.Errorf("params = %v", p)
	}
	before := f.count("tab.move")
	if _, err := m.MoveTab(ctx, "wR:tV", 0); err != nil || f.count("tab.move") != before {
		t.Errorf("wR:tV is first now: err %v, calls %d → %d", err, before, f.count("tab.move"))
	}
}

func TestHerdrMoveGroup(t *testing.T) {
	// a, then repo r: its checkout wP with linked m1 and m2 placed apart,
	// then b.
	f, m := reorderHerdr(t,
		[2]any{"wA", nil}, [2]any{"wP", wt("r", false)}, [2]any{"wM1", wt("r", true)},
		[2]any{"wB", nil}, [2]any{"wM2", wt("r", true)}, [2]any{"wC", nil})
	ctx := context.Background()
	// Movable: wA, wP, wB, wC.
	for _, c := range []struct {
		id     string
		index  int
		block  string
		before any
	}{
		{"wP", 0, "wP,wM1,wM2", "wA"},
		{"wP", 3, "wP,wM1,wM2", nil},
		{"wP", 2, "wP,wM1,wM2", "wC"},
		{"wA", 3, "wA", nil},
		{"wC", 0, "wC", "wA"},
		// Its own place, but the block is scattered: sent, so it packs.
		{"wP", 1, "wP,wM1,wM2", "wB"},
	} {
		if err := m.MoveGroup(ctx, c.id, c.index); err != nil {
			t.Fatalf("MoveGroup(%s, %d) = %v", c.id, c.index, err)
		}
		p := f.lastParams(t, "workspace.move_block")
		var ids []string
		for _, id := range p["workspace_ids"].([]any) {
			ids = append(ids, id.(string))
		}
		if strings.Join(ids, ",") != c.block || p["before_workspace_id"] != c.before {
			t.Errorf("MoveGroup(%s, %d) params = %v, want %s before %v", c.id, c.index, p, c.block, c.before)
		}
	}
	before := f.count("workspace.move_block")
	if err := m.MoveGroup(ctx, "wB", 2); err != nil {
		t.Errorf("wB at its own place = %v", err)
	}
	for _, c := range []struct {
		id    string
		index int
		want  error
	}{
		{"wM1", 0, errLinkedWorktree}, {"wA", 4, errInvalidIndex}, {"wZ", 0, errUnknownGroup}, {"x:y", 0, errInvalidGroupID},
	} {
		if err := m.MoveGroup(ctx, c.id, c.index); err != c.want {
			t.Errorf("MoveGroup(%s, %d) = %v, want %v", c.id, c.index, err, c.want)
		}
	}
	if f.count("workspace.move_block") != before {
		t.Error("a refused or no-op move reached Herdr")
	}
	for code, want := range map[string]error{"workspace_not_found": errInvalidIndex, "unknown_method": errUnsupported} {
		f.failCode = code
		if err := m.MoveGroup(ctx, "wA", 2); err != want {
			t.Errorf("%s: err = %v, want %v", code, err, want)
		}
	}
	f.failCode = "workspace_move_block_failed"
	if err := m.MoveGroup(ctx, "wA", 2); err == nil || errors.Is(err, errInvalidIndex) {
		t.Errorf("workspace_move_block_failed: err = %v", err)
	}
}

// Two workspaces on one repository that are not linked (two checkouts) move
// together, as Herdr's own drag sends: the workspace, then every other one
// with the same repository.
func TestHerdrMoveGroupTwoCheckouts(t *testing.T) {
	f, m := reorderHerdr(t, [2]any{"wA", nil}, [2]any{"wP", wt("r", false)}, [2]any{"wQ", wt("r", false)}, [2]any{"wB", nil})
	if err := m.MoveGroup(context.Background(), "wQ", 0); err != nil {
		t.Fatal(err)
	}
	if p := f.lastParams(t, "workspace.move_block"); fmt.Sprint(p["workspace_ids"]) != "[wQ wP]" || p["before_workspace_id"] != "wA" {
		t.Errorf("params = %v", p)
	}
	// Movable: wA, wP, wQ, wB; the last place puts the block at the end.
	if err := m.MoveGroup(context.Background(), "wP", 3); err != nil {
		t.Fatal(err)
	}
	if p := f.lastParams(t, "workspace.move_block"); fmt.Sprint(p["workspace_ids"]) != "[wP wQ]" || p["before_workspace_id"] != nil {
		t.Errorf("params = %v", p)
	}
}

// A Herdr tab id never changes, so it is its own key: another key is a
// client mistaking one tab for another.
func TestHerdrTabKey(t *testing.T) {
	f := newFakeHerdr(t)
	m := newTestHerdrMux(t, f)
	ctx := context.Background()
	if err := m.CloseTab(ctx, "wR:t3", "wR:tK"); err != errTabChanged {
		t.Errorf("close with another key = %v", err)
	}
	if err := m.RenameTab(ctx, "wR:t3", "x", "wR:tK"); err != errTabChanged {
		t.Errorf("rename with another key = %v", err)
	}
	if f.count("tab.close")+f.count("tab.rename") != 0 {
		t.Error("a stale close or rename reached Herdr")
	}
	if err := m.RenameTab(ctx, "wR:t3", "x", "wR:t3"); err != nil {
		t.Errorf("rename with its key = %v", err)
	}
	if err := m.CloseTab(ctx, "wR:t3", "wR:t3"); err != nil {
		t.Errorf("close with its key = %v", err)
	}
}

// Herdr names Claude Code or Codex in a pane before any session of it is
// known: that pane has an agent starting, and only then.
func TestHerdrStartingAgent(t *testing.T) {
	f := newFakeHerdr(t)
	m := newTestHerdrMux(t, f)
	ctx := context.Background()
	t.Setenv("CLAUDE_CONFIG_DIR", "/cfg/claude")
	stubHerdrClaudeSession(t, func(string, int) (AgentSession, bool) { return AgentSession{}, false })
	set := func(agent string, extra map[string]any) {
		f.mu.Lock()
		f.agent, f.paneExtra = agent, extra
		f.mu.Unlock()
	}
	set("claude", map[string]any{"agent_status": "blocked"})
	s, ok, err := m.StartingAgentNow(ctx, "wR:p3")
	if err != nil || !ok || !s.Starting || s.Agent != "claude" || s.ID != "" || s.Status != "blocked" || s.Target != "wR:p3" {
		t.Fatalf("starting = %+v %v %v", s, ok, err)
	}
	set("claude", map[string]any{"agent_status": "weird"})
	if s, _, _ := m.StartingAgent(ctx, "wR:p3"); s.Status != "unknown" {
		t.Errorf("status = %q", s.Status)
	}
	// A session known, another agent, or none: not starting.
	for name, tc := range map[string]struct {
		agent string
		extra map[string]any
	}{
		"session known": {"claude", map[string]any{"agent_session": map[string]any{
			"agent": "claude", "kind": "id", "value": testSessionID, "source": "herdr:claude"}}},
		"opencode": {"opencode", map[string]any{}},
		"no agent": {"", nil},
	} {
		set(tc.agent, tc.extra)
		if s, ok, err := m.StartingAgent(ctx, "wR:p3"); ok || err != nil {
			t.Errorf("%s: starting = %+v %v %v", name, s, ok, err)
		}
	}
	if _, _, err := m.StartingAgent(ctx, "bad id"); err == nil {
		t.Error("an invalid pane id")
	}
}

// The label of a tab Herdr names itself is its position in the workspace, not
// the number it got when created: they differ once a tab before it was closed
// or moved. A name before it counts as a position, and each workspace counts
// from 1.
func TestHerdrAutoNamedTabsByPosition(t *testing.T) {
	var s herdrSnapshot
	if err := json.Unmarshal([]byte(`{
		"workspaces":[{"workspace_id":"w1","number":1},{"workspace_id":"w2","number":2}],
		"tabs":[{"tab_id":"w1:tA","workspace_id":"w1","number":552,"label":"1"},
		        {"tab_id":"w2:tA","workspace_id":"w2","number":145,"label":"1"},
		        {"tab_id":"w1:tB","workspace_id":"w1","number":2,"label":"api"},
		        {"tab_id":"w1:tC","workspace_id":"w1","number":653,"label":"3"},
		        {"tab_id":"w1:tD","workspace_id":"w1","number":656,"label":"656"},
		        {"tab_id":"w1:tE","workspace_id":"w1","number":657,"label":""}]}`), &s); err != nil {
		t.Fatal(err)
	}
	want := map[string]bool{"w1:tA": true, "w2:tA": true, "w1:tB": false, "w1:tC": true, "w1:tD": false, "w1:tE": true}
	seen := 0
	for _, g := range mapHerdrSnapshot(s).snap.Groups {
		for _, tab := range g.Tabs {
			seen++
			if tab.AutoNamed != want[tab.ID] {
				t.Errorf("tab %s (%q) autoNamed = %v, want %v", tab.ID, tab.Name, tab.AutoNamed, want[tab.ID])
			}
		}
	}
	if seen != len(want) {
		t.Errorf("saw %d of %d tabs", seen, len(want))
	}
}

// A tab Herdr still names itself has its position as label (Herdr 0.9.5)
// or, renamed to nothing, an empty one; any other label is a name, digits too.
func TestHerdrSnapshotAutoNamedTabs(t *testing.T) {
	f := newFakeHerdr(t)
	for _, tab := range f.snapshot["tabs"].([]any) {
		if m := tab.(map[string]any); m["tab_id"] == "wR:tV" {
			m["label"] = " "
		}
	}
	m := newTestHerdrMux(t, f)
	snap, err := m.Snapshot(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]bool{"wR:t3": false, "wR:tK": false, "wR:tP": false, "wR:tV": true, "w13:t1": true, "w13:t3": false}
	seen := 0
	for _, g := range snap.Groups {
		for _, tab := range g.Tabs {
			if w, ok := want[tab.ID]; ok {
				seen++
				if tab.AutoNamed != w {
					t.Errorf("tab %s (%q) autoNamed = %v, want %v", tab.ID, tab.Name, tab.AutoNamed, w)
				}
			}
		}
	}
	if seen != len(want) {
		t.Errorf("saw %d of %d tabs", seen, len(want))
	}
}
