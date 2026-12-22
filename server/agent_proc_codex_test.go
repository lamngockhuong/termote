package main

import (
	"bytes"
	"context"
	"encoding/binary"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestCodexHomeFromEnv(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Unix paths: Codex is only looked up on Linux and macOS")
	}
	for _, c := range []struct {
		env  []string
		want string
		ok   bool
	}{
		{[]string{"CODEX_HOME=/x/codex", "HOME=/home/u"}, "/x/codex", true},
		{[]string{"CODEX_HOME=", "HOME=/home/u"}, "/home/u/.codex", true},
		{[]string{"CODEX_HOME=rel"}, "rel", false},
		{[]string{"HOME=rel"}, "", false},
		{nil, "", false},
	} {
		got, ok := codexHomeFromEnv(envGetter(c.env))
		if got != c.want || ok != c.ok {
			t.Errorf("%v: %q, %v", c.env, got, ok)
		}
	}
}

func TestCodexUserThread(t *testing.T) {
	home := t.TempDir()
	write := func(content string) string { return writeRollout(t, home, testCodexID, content) }
	meta := `{"type":"session_meta","payload":{"id":"` + testCodexID + `","thread_source":"user"}}` + "\n"
	if !codexUserThread(write(meta), testCodexID, "") {
		t.Error("user thread refused")
	}
	for name, content := range map[string]string{
		"sub-agent":     strings.Replace(meta, `"user"`, `"subagent"`, 1),
		"other id":      strings.Replace(meta, testCodexID, testCodexSubID, 1),
		"not meta":      strings.Replace(meta, "session_meta", "event_msg", 1),
		"no newline":    strings.TrimSuffix(meta, "\n"),
		"broken":        "{\n",
		"line too long": `{"type":"session_meta","x":"` + strings.Repeat("a", codexMetaMax) + "\"}\n",
	} {
		if codexUserThread(write(content), testCodexID, "") {
			t.Errorf("%s accepted", name)
		}
	}
	if codexUserThread(filepath.Join(home, "missing"), testCodexID, "") {
		t.Error("missing file accepted")
	}
}

// procArgs2Buf builds a kern.procargs2 buffer.
func procArgs2Buf(exec string, args, env []string) []byte {
	b := make([]byte, 4)
	binary.LittleEndian.PutUint32(b, uint32(len(args)))
	b = append(b, exec...)
	b = append(b, 0, 0, 0)
	for _, s := range append(append([]string{}, args...), env...) {
		b = append(append(b, s...), 0)
	}
	return append(b, 0, 0)
}

func TestParseProcArgs2(t *testing.T) {
	exec, args, env, ok := parseProcArgs2(procArgs2Buf("/opt/homebrew/bin/codex", []string{"codex", "--no-daemon"}, []string{"HOME=/Users/u", "CODEX_HOME=/c"}))
	if !ok || exec != "/opt/homebrew/bin/codex" || strings.Join(args, " ") != "codex --no-daemon" || strings.Join(env, " ") != "HOME=/Users/u CODEX_HOME=/c" {
		t.Errorf("parse = %q %q %q %v", exec, args, env, ok)
	}
	if get := envGetter(env); get("CODEX_HOME") != "/c" || get("NOPE") != "" {
		t.Error("envGetter")
	}
	if _, _, _, ok := parseProcArgs2([]byte{1, 0}); ok {
		t.Error("short buffer accepted")
	}
	// argc larger than the arguments present: no environment.
	if _, args, env, ok := parseProcArgs2(procArgs2Buf("/x", []string{"x"}, nil)[:0+4+3+2]); !ok || len(args) != 0 || len(env) != 0 {
		t.Errorf("truncated = %q %q", args, env)
	}
}

func TestParseLsofWriteFiles(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Unix paths: Codex is only looked up on Linux and macOS")
	}
	name := "rollout-2026-10-02T08-36-50-" + testCodexID + ".jsonl"
	out := strings.Join([]string{
		"p123\x00",
		"fcwd\x00ar\x00n/Users/u/proj\x00",
		"f3\x00aw\x00n/Users/u/.codex/sessions/" + name + "\x00",
		"f4\x00au\x00n/Users/u/.codex/sessions/b-" + name + "\x00",
		"f5\x00ar\x00n/Users/u/.codex/sessions/r-" + name + "\x00",
		"f6\x00aw\x00nrelative/" + name + "\x00",
		"f7\x00aw\x00n/Users/u/x\x01/" + name + "\x00",
		"f8\x00aw\x00n/Users/u/other.log\x00",
		"",
	}, "\n")
	files := parseLsofWriteFiles([]byte(out), func(n string) bool { return strings.HasSuffix(n, name) })
	if len(files) != 2 || files[0].path != "/Users/u/.codex/sessions/"+name || files[1].path != "/Users/u/.codex/sessions/b-"+name || files[0].id != "" ||
		files[0].handle != "3" || files[1].handle != "4" {
		t.Errorf("files = %+v", files)
	}
	// Any mode: the file only read is kept too.
	all := parseLsofFiles([]byte(out), func(n string) bool { return strings.HasSuffix(n, name) }, false)
	if len(all) != 3 || all[2].path != "/Users/u/.codex/sessions/r-"+name || all[2].handle != "5" {
		t.Errorf("all = %+v", all)
	}
}

// A Codex holding a rollout of its CODEX_HOME open, even only to read it, is
// not one starting without a rollout; a file elsewhere does not count.
func TestCodexHoldsRollout(t *testing.T) {
	home := t.TempDir()
	sessions := filepath.Join(home, "sessions", "2026", "11", "30")
	os.MkdirAll(sessions, 0o755)
	inside := filepath.Join(sessions, "rollout-2026-11-30T08-00-00-"+testCodexID+".jsonl")
	os.WriteFile(inside, nil, 0o644)
	outside := filepath.Join(t.TempDir(), filepath.Base(inside))
	os.WriteFile(outside, nil, 0o644)
	held := ""
	orig := procOpenFilesFn
	procOpenFilesFn = func(_ int, match func(string) bool) []procFile {
		if held == "" || !match(filepath.Base(held)) {
			return nil
		}
		return []procFile{{path: held, handle: "4"}}
	}
	t.Cleanup(func() { procOpenFilesFn = orig })
	p := claudeProc{agent: "codex", pid: 1 << 30, codexHome: home}
	for _, tc := range []struct {
		held     string
		holds    bool
		starting bool
	}{{"", false, true}, {inside, true, false}, {outside, false, true}} {
		held = tc.held
		if got := codexHoldsRollout(p); got != tc.holds {
			t.Errorf("holds %q = %v", tc.held, got)
		}
		if _, ok := startingOfProc(p); ok != tc.starting {
			t.Errorf("starting while holding %q = %v", tc.held, ok)
		}
	}
	if codexHoldsRollout(claudeProc{agent: "codex", codexHome: filepath.Join(home, "none")}) {
		t.Error("holds a rollout with no sessions dir")
	}
}

func TestHerdrCodexSession(t *testing.T) {
	f := newFakeHerdr(t)
	m := newTestHerdrMux(t, f)
	ctx := context.Background()
	set := func(agent string, refAgent string) {
		f.mu.Lock()
		f.agent = agent
		f.paneExtra = map[string]any{"agent_status": "working", "agent_session": map[string]any{
			"agent": refAgent, "kind": "id", "value": testCodexID, "source": "herdr:" + refAgent}}
		f.mu.Unlock()
	}
	var asked []string
	held := AgentSession{Agent: "codex", ID: testCodexID, CodexHome: "/h/.codex", Rollout: "/h/.codex/sessions/r", RolloutID: "1:2", PID: 9, ProcStart: "5", Status: "idle"}
	holder := true
	orig := herdrCodexSession
	herdrCodexSession = func(id string) (AgentSession, bool) {
		asked = append(asked, id)
		return held, holder
	}
	t.Cleanup(func() { herdrCodexSession = orig })
	// The Codex under the pane's shell, looked up when herdr names no
	// session it holds.
	var underPID []int
	under, underOK := AgentSession{}, false
	origUnder := herdrPaneCodexSession
	herdrPaneCodexSession = func(key string, pid int) (AgentSession, bool) {
		if key != "wR:p3" {
			t.Errorf("walk keyed %q", key)
		}
		underPID = append(underPID, pid)
		return under, underOK
	}
	t.Cleanup(func() { herdrPaneCodexSession = origUnder })

	set("codex", "codex")
	s, ok, err := m.AgentSession(ctx, "wR:p3")
	if err != nil || !ok || s.Agent != "codex" || s.ID != testCodexID || s.Rollout != held.Rollout || s.PID != 9 ||
		s.Status != "working" || s.Target != "wR:p3" || len(asked) != 1 || asked[0] != testCodexID {
		t.Fatalf("codex = %+v, %v, %v (asked %v)", s, ok, err, asked)
	}
	// No --no-daemon process holds the rollout (the daemon writes it, and
	// herdr's hook may have named another pane's session).
	holder = false
	if s, ok, err := m.AgentSession(ctx, "wR:p3"); ok || err != nil {
		t.Errorf("without a holder = %+v, %v, %v", s, ok, err)
	}
	holder = true
	for name, c := range map[string][2]string{
		"codex with a claude ref": {"codex", "claude"},
		"pi with a codex ref":     {"pi", "codex"},
	} {
		set(c[0], c[1])
		if _, ok, err := m.AgentSession(ctx, "wR:p3"); ok || err != nil {
			t.Errorf("%s: ok=%v err=%v", name, ok, err)
		}
	}
	if len(underPID) != 2 {
		t.Errorf("pane walks = %v, want the unheld ref and the claude ref only (never for pi)", underPID)
	}

	// `codex resume`: herdr reports the agent but no session until the first
	// message; the Codex under the pane's shell holds the rollout.
	resumed := AgentSession{Agent: "codex", ID: testCodexID, CodexHome: "/h/.codex", Rollout: "/h/.codex/sessions/r2", PID: 11}
	under, underOK = resumed, true
	underPID = nil
	asked = nil
	f.mu.Lock()
	f.agent, f.paneExtra = "codex", map[string]any{"agent_status": "idle"}
	f.procs = map[string]any{"wR:p3": fakeProcessInfo("wR:p3", 4242, 4300, fakeProc(4300, "codex", "codex"))}
	f.mu.Unlock()
	s, ok, err = m.AgentSession(ctx, "wR:p3")
	if err != nil || !ok || s.Rollout != resumed.Rollout || s.PID != 11 || s.Status != "idle" || s.Target != "wR:p3" ||
		len(asked) != 0 || len(underPID) != 1 || underPID[0] != 4242 {
		t.Fatalf("resumed = %+v, %v, %v (asked %v, walked %v)", s, ok, err, asked, underPID)
	}
	// A ref no process holds falls back to the pane's own Codex too.
	set("codex", "codex")
	holder = false
	if s, ok, _ := m.AgentSession(ctx, "wR:p3"); !ok || s.Rollout != resumed.Rollout {
		t.Errorf("unheld ref = %+v, %v", s, ok)
	}
	// Nothing under the pane: no session.
	underOK = false
	f.mu.Lock()
	f.paneExtra = map[string]any{"agent_status": "idle"}
	f.mu.Unlock()
	if _, ok, err := m.AgentSession(ctx, "wR:p3"); ok || err != nil {
		t.Errorf("no process: ok=%v err=%v", ok, err)
	}
	// A pane without a shell pid is never walked.
	underOK = true
	f.mu.Lock()
	f.procs["wR:p3"] = fakeProcessInfo("wR:p3", 0, 0)
	f.mu.Unlock()
	underPID = nil
	if _, ok, _ := m.AgentSession(ctx, "wR:p3"); ok || len(underPID) != 0 {
		t.Errorf("no shell pid: ok=%v walked %v", ok, underPID)
	}
}

func TestFindCodexUnderSkipsClaude(t *testing.T) {
	if !agentProcSupported {
		t.Skip("no process walk on this OS")
	}
	if _, ok := findCodexUnder("k", 0); ok {
		t.Error("pid 0 walked")
	}
	// A Claude Code found under the pane is not a Codex session.
	agentTrees.do("codex-under-test|5", func() (claudeProcResult, error) {
		return claudeProcResult{claudeProc{agent: "claude", pid: 5, claudeDir: "/x"}, true}, nil
	})
	t.Cleanup(func() { agentTrees.forgetFunc(func(k string) bool { return k == "codex-under-test|5" }) })
	if _, ok := findCodexUnder("codex-under-test", 5); ok {
		t.Error("claude process taken for codex")
	}
}

func TestCodexRolloutChecksTheOpenFile(t *testing.T) {
	home := t.TempDir()
	meta := `{"type":"session_meta","payload":{"id":"` + testCodexID + `","thread_source":"user"}}` + "\n"
	p := writeRollout(t, home, testCodexID, meta)
	id := rolloutIdentity(p, nil, mustStat(t, p))
	orig := procWriteFilesFn
	t.Cleanup(func() { procWriteFilesFn = orig })
	for name, c := range map[string]struct {
		file procFile
		ok   bool
	}{
		"same file":          {procFile{path: p, id: id}, true},
		"identity unknown":   {procFile{path: p}, true},
		"path names another": {procFile{path: p, id: "0:0"}, false},
	} {
		procWriteFilesFn = func(int, func(string) bool) []procFile { return []procFile{c.file} }
		if _, _, _, ok := codexRollout(claudeProc{pid: 1, codexHome: home}, ""); ok != c.ok && (id != "" || c.file.id == "") {
			t.Errorf("%s: ok = %v", name, ok)
		}
	}
}

func TestCodexRolloutSameFileTwice(t *testing.T) {
	home := t.TempDir()
	meta := `{"type":"session_meta","payload":{"id":"` + testCodexID + `","thread_source":"user"}}` + "\n"
	p := writeRollout(t, home, testCodexID, meta)
	orig := procWriteFilesFn
	t.Cleanup(func() { procWriteFilesFn = orig })
	// One file on two fds (a dup) is one rollout.
	procWriteFilesFn = func(int, func(string) bool) []procFile { return []procFile{{path: p}, {path: p}} }
	if _, id, _, ok := codexRollout(claudeProc{pid: 1, codexHome: home}, ""); !ok || id != testCodexID {
		t.Errorf("same file twice = %q, %v", id, ok)
	}
	// session_meta is remembered per file.
	fid := rolloutIdentity(p, nil, mustStat(t, p))
	if fid == "" {
		t.Skip("no file identity on this OS")
	}
	if !codexUserThreadCached(p, testCodexID, fid) {
		t.Fatal("user thread refused")
	}
	os.WriteFile(p, []byte("{}\n"), 0o600) // same inode, rewritten
	if !codexUserThreadCached(p, testCodexID, fid) {
		t.Error("cached answer not used")
	}
	codexMetas.Lock()
	for i := len(codexMetas.m); i < codexScansMax; i++ {
		codexMetas.m[strings.Repeat("k", i)] = true
	}
	codexMetas.Unlock()
	if codexUserThreadCached(p, testCodexID, fid+"x") {
		t.Error("rewritten file accepted under a new identity")
	}
	codexMetas.Lock()
	n := len(codexMetas.m)
	codexMetas.Unlock()
	if n != 1 {
		t.Errorf("cache holds %d entries after the cap", n)
	}
}

func TestCodexStatusNow(t *testing.T) {
	p := writeRollout(t, t.TempDir(), testCodexID, codexEvent(map[string]any{"type": "task_started"}))
	fid := rolloutIdentity(p, nil, mustStat(t, p))
	if got := codexStatusNow(p+".gone", "", time.Time{}); got != "unknown" {
		t.Errorf("missing = %q", got)
	}
	if fid != "" {
		if got := codexStatusNow(p, "0:0", time.Time{}); got != "unknown" {
			t.Errorf("another file = %q", got)
		}
	}
	// The first scan runs in the background; once done, the status is read.
	codexStatusNow(p, fid, time.Time{})
	waitFor(t, func() bool { return codexStatusNow(p, fid, time.Time{}) == "working" })
}

func TestFindCodexSessionUnsupportedOrBadID(t *testing.T) {
	if _, ok := findCodexSession("../x"); ok {
		t.Error("bad id accepted")
	}
	if !codexProcSupported {
		if _, ok := findCodexSession(testCodexID); ok {
			t.Error("found where codex is not supported")
		}
		if _, ok := codexProcOf(os.Getpid()); ok {
			t.Error("codexProcOf where not supported")
		}
	}
}

func TestCodexSessionOfLogsMissOnce(t *testing.T) {
	orig := procWriteFilesFn
	t.Cleanup(func() { procWriteFilesFn = orig; codexMissOnce = sync.Once{} })
	procWriteFilesFn = func(int, func(string) bool) []procFile { return nil }
	var buf bytes.Buffer
	log.SetOutput(&buf)
	t.Cleanup(func() { log.SetOutput(os.Stderr) })
	codexMissOnce = sync.Once{}
	p := claudeProc{agent: "codex", pid: 1, codexHome: t.TempDir()}
	os.Mkdir(filepath.Join(p.codexHome, "sessions"), 0o700)
	// herdr's lookup by id is not a pane's Codex: not logged
	if _, ok := codexSessionOf(p, testCodexID, false); ok {
		t.Fatal("found a rollout that is not open")
	}
	if buf.Len() != 0 {
		t.Errorf("lookup by id logged %q", buf.String())
	}
	for range 2 {
		if _, ok := codexSessionOf(p, "", true); ok {
			t.Fatal("found a rollout that is not open")
		}
	}
	if n := strings.Count(buf.String(), "holds no rollout of its own"); n != 1 {
		t.Errorf("logged %d times: %q", n, buf.String())
	}
}

// helperCodexRollout stands in for a Codex TUI: it holds each rollout of
// $FAKE_ROLLOUT (an OS path list) open append-only, as Codex does, prints
// READY, then waits.
func helperCodexRollout() {
	var held []*os.File
	for _, p := range filepath.SplitList(os.Getenv("FAKE_ROLLOUT")) {
		f, err := os.OpenFile(p, os.O_APPEND|os.O_WRONLY, 0)
		if err != nil {
			fmt.Println("ERR", err)
			os.Exit(1)
		}
		held = append(held, f)
	}
	fmt.Println("READY")
	time.Sleep(5 * time.Minute)
	runtime.KeepAlive(held)
}

const testCodexID2 = "01a0fbc2-4df0-7f32-864d-eb33100e552e"

// codexMeta is the session_meta row of a user thread.
func codexMeta(id string) string {
	return `{"type":"session_meta","payload":{"id":"` + id + `","thread_source":"user"}}` + "\n"
}

func TestPickCodexRollout(t *testing.T) {
	c := func(key string, mtime int64, opens ...string) codexCand {
		return codexCand{key: key, mtime: mtime, size: 10, opens: opens}
	}
	seen := func(pick string, opens map[string]int64) codexSeen {
		s := codexSeen{pick: pick, opens: map[string][2]int64{}}
		for k, m := range opens {
			s.opens[k] = [2]int64{m, 10}
		}
		return s
	}
	a, b := c("A", 1, "3"), c("B", 2, "4")
	for name, tc := range map[string]struct {
		cands []codexCand
		prev  codexSeen
		had   bool
		want  string // "" for none
	}{
		"none":                         {nil, codexSeen{}, false, ""},
		"one":                          {[]codexCand{a}, codexSeen{}, false, "A"},
		"first lookup: no telling":     {[]codexCand{a, b}, codexSeen{}, false, ""},
		"new thread after /new":        {[]codexCand{a, b}, seen("A", map[string]int64{"3\x00A": 1}), true, "B"},
		"resumed on a new fd":          {[]codexCand{c("A", 1, "5"), b}, seen("B", map[string]int64{"3\x00A": 1, "4\x00B": 2}), true, "A"},
		"resumed, old fd still open":   {[]codexCand{c("A", 1, "3", "5"), b}, seen("B", map[string]int64{"3\x00A": 1, "4\x00B": 2}), true, "A"},
		"written since":                {[]codexCand{c("A", 3, "3"), b}, seen("B", map[string]int64{"3\x00A": 1, "4\x00B": 2}), true, "A"},
		"grown, same time":             {[]codexCand{{key: "A", mtime: 1, size: 11, opens: []string{"3"}}, b}, seen("B", map[string]int64{"3\x00A": 1, "4\x00B": 2}), true, "A"},
		"nothing changed: the pick":    {[]codexCand{a, b}, seen("A", map[string]int64{"3\x00A": 1, "4\x00B": 2}), true, "A"},
		"pick closed":                  {[]codexCand{a, b}, seen("C", map[string]int64{"3\x00A": 1, "4\x00B": 2}), true, ""},
		"refused before":               {[]codexCand{a, b}, seen("", map[string]int64{"3\x00A": 1, "4\x00B": 2}), true, ""},
		"two new":                      {[]codexCand{c("A", 1, "5"), c("B", 1, "6")}, seen("A", map[string]int64{"3\x00A": 1, "4\x00B": 1}), true, ""},
		"/new and /resume, no lookup":  {[]codexCand{c("A", 1, "5"), b}, seen("A", map[string]int64{"3\x00A": 1}), true, ""},
		"two written, a tie: the pick": {[]codexCand{c("A", 5, "3"), c("B", 5, "4")}, seen("B", map[string]int64{"3\x00A": 1, "4\x00B": 2}), true, "B"},
		"two written, a tie, no pick":  {[]codexCand{c("A", 5, "3"), c("B", 5, "4")}, seen("", map[string]int64{"3\x00A": 1, "4\x00B": 2}), true, ""},
		"two written: the latest":      {[]codexCand{c("A", 5, "3"), c("B", 4, "4")}, seen("B", map[string]int64{"3\x00A": 1, "4\x00B": 2}), true, "A"},
		"a fd reused for another file": {[]codexCand{c("B", 1, "3"), c("C", 2, "4")}, seen("C", map[string]int64{"3\x00A": 1, "4\x00C": 2}), true, "B"},
	} {
		i, ok := pickCodexRollout(tc.cands, tc.prev, tc.had)
		got := ""
		if ok {
			got = tc.cands[i].key
		}
		if got != tc.want {
			t.Errorf("%s: picked %q, want %q", name, got, tc.want)
		}
	}
}

func TestCodexRolloutPicksTheActiveThread(t *testing.T) {
	home := t.TempDir()
	pa := writeRollout(t, home, testCodexID, codexMeta(testCodexID))
	pb := writeRollout(t, home, testCodexID2, codexMeta(testCodexID2))
	setTime := func(p string, sec int64) {
		t.Helper()
		tm := time.Unix(1_700_000_000+sec, 0)
		if err := os.Chtimes(p, tm, tm); err != nil {
			t.Fatal(err)
		}
	}
	orig := procWriteFilesFn
	t.Cleanup(func() { procWriteFilesFn = orig })
	var held []procFile
	procWriteFilesFn = func(int, func(string) bool) []procFile { return held }
	proc := claudeProc{agent: "codex", pid: 2, procStart: t.Name(), codexHome: home}
	lookup := func() string {
		t.Helper()
		_, id, _, ok := codexRollout(proc, "")
		if !ok {
			return ""
		}
		return id
	}

	// Before /new only A; /new opens B at its first message.
	setTime(pa, 1)
	held = []procFile{{path: pa, handle: "3"}}
	if got := lookup(); got != testCodexID {
		t.Fatalf("one thread = %q", got)
	}
	setTime(pb, 2)
	held = []procFile{{path: pa, handle: "3"}, {path: pb, handle: "4"}}
	if got := lookup(); got != testCodexID2 {
		t.Errorf("after /new = %q", got)
	}
	// /resume A opens it again on a new fd, writing nothing.
	held = []procFile{{path: pb, handle: "4"}, {path: pa, handle: "5"}}
	if got := lookup(); got != testCodexID {
		t.Errorf("after /resume = %q", got)
	}
	if got := lookup(); got != testCodexID {
		t.Errorf("resumed, next lookup = %q", got)
	}
	// B is written again (a /resume of B that reused fd 4 would only show
	// here): B.
	setTime(pb, 3)
	if got := lookup(); got != testCodexID2 {
		t.Errorf("B written = %q", got)
	}
	// A lookup by id answers for that id and leaves the pick alone.
	if _, id, _, ok := codexRollout(proc, testCodexID); !ok || id != testCodexID {
		t.Errorf("by id = %q, %v", id, ok)
	}
	if got := lookup(); got != testCodexID2 {
		t.Errorf("after a lookup by id = %q", got)
	}

	// Another process whose two threads were written at the same time: no
	// guess.
	setTime(pa, 4)
	setTime(pb, 4)
	other := claudeProc{agent: "codex", pid: 3, procStart: t.Name(), codexHome: home}
	if _, id, _, ok := codexRollout(other, ""); ok {
		t.Errorf("a tie picked %q", id)
	}
}

func TestCodexPicksCap(t *testing.T) {
	cands := []codexCand{{key: "A", opens: []string{"3"}, mtime: 1}}
	pick := func(pid int) {
		t.Helper()
		if i, ok := codexPickActive(claudeProc{pid: pid, procStart: t.Name()}, cands); !ok || i != 0 {
			t.Fatalf("picked %d, %v", i, ok)
		}
	}
	size := func() int {
		codexPicks.Lock()
		defer codexPicks.Unlock()
		return len(codexPicks.m)
	}
	// Only gone processes are forgotten when the cache is full.
	self, _ := procStartTime(os.Getpid())
	codexPicks.Lock()
	clear(codexPicks.m)
	codexPicks.m["self"] = codexSeen{pid: os.Getpid(), start: self}
	for i := len(codexPicks.m); i < codexScansMax; i++ {
		codexPicks.m[strings.Repeat("k", i)] = codexSeen{pid: -1}
	}
	codexPicks.Unlock()
	pick(4)
	if n := size(); self != "" && n != 2 {
		t.Errorf("cache holds %d entries after the cap", n)
	}
	// None gone: all of them.
	codexPicks.Lock()
	clear(codexPicks.m)
	for i := range codexScansMax {
		codexPicks.m[strings.Repeat("j", i)] = codexSeen{pid: os.Getpid(), start: self}
	}
	codexPicks.Unlock()
	pick(5)
	if n := size(); n != 1 && self != "" {
		t.Errorf("cache holds %d entries after a full cap", n)
	}
}
