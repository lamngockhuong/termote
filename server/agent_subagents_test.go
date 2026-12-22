package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// subagentsFixture copies testdata/claude/subagents-session into a new
// Claude dir as the session testSessionID, every file written now, and
// returns the dir and the session's subagents directory.
func subagentsFixture(t *testing.T) (dir, subs string) {
	t.Helper()
	dir = t.TempDir()
	src := "testdata/claude/subagents-session"
	b, err := os.ReadFile(filepath.Join(src, "transcript.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	p := writeTranscript(t, dir, testSessionID, string(b))
	subs = filepath.Join(filepath.Dir(p), testSessionID, "subagents")
	if err := os.MkdirAll(subs, 0o755); err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(filepath.Join(src, "subagents"))
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		b, err := os.ReadFile(filepath.Join(src, "subagents", e.Name()))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(subs, e.Name()), b, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir, subs
}

func claudeSession(dir string) AgentSession {
	return AgentSession{Agent: "claude", ID: testSessionID, ClaudeDir: dir, Status: "working"}
}

// subagentsServer serves the agent routes for a pane running s, every tree
// read again.
func subagentsServer(t *testing.T, s AgentSession) (*http.ServeMux, *agentAPI) {
	t.Helper()
	mux := http.NewServeMux()
	a := registerMuxRoutes(mux, &fakeLocator{s: s, found: true}, newStreamTokenStore(), nil, nil)
	a.subagents = newTTLCache[subagentsResponse](0)
	a.subagentWrites = newTTLCache[time.Time](0)
	return mux, a
}

func getSubagents(t *testing.T, mux http.Handler) (subagentsResponse, string) {
	t.Helper()
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/mux/panes/p1/agent/subagents", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("subagents = %d %s", rec.Code, rec.Body)
	}
	var res subagentsResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &res); err != nil {
		t.Fatal(err)
	}
	return res, rec.Body.String()
}

func nodeByID(nodes []subagentNode, id string) *subagentNode {
	for i := range nodes {
		if nodes[i].ID == id {
			return &nodes[i]
		}
		if n := nodeByID(nodes[i].Children, id); n != nil {
			return n
		}
	}
	return nil
}

func TestSubagentTree(t *testing.T) {
	dir, _ := subagentsFixture(t)
	mux, _ := subagentsServer(t, claudeSession(dir))
	res, body := getSubagents(t, mux)

	// Three subagents of the session, the nested one under its parent; the
	// broken meta without a file and the odd name are not listed.
	var roots []string
	for _, n := range res.Nodes {
		roots = append(roots, n.ID)
	}
	if strings.Join(roots, ",") != "aaa1,aaa2,aaa3" || res.Truncated {
		t.Fatalf("roots = %v truncated=%v", roots, res.Truncated)
	}
	one := nodeByID(res.Nodes, "aaa1")
	if one.Status != "done" || one.EndTS != "2026-10-13T10:04:00.000Z" || one.StartTS != "2026-10-13T10:00:02.500Z" ||
		one.Type != "code-reviewer" || one.Description != "Review parser" || one.LastTool != "Read" || one.Tokens != 1234 || one.Depth != 1 {
		t.Errorf("aaa1 = %+v", one)
	}
	two := nodeByID(res.Nodes, "aaa2")
	if two.Status != "running" || two.EndTS != "" || two.LastTool != "Agent" || two.Tokens != 0 || two.Description != "Trace the lexer" {
		t.Errorf("aaa2 = %+v", two)
	}
	if len(two.Children) != 1 || two.Children[0].ID != "aaa4" || two.Children[0].Depth != 2 || two.Children[0].Status != "running" {
		t.Errorf("aaa2 children = %+v", two.Children)
	}
	// failed is not completed
	if three := nodeByID(res.Nodes, "aaa3"); three.Status != "error" || three.LastTool != "" {
		t.Errorf("aaa3 = %+v", three)
	}
	if nodeByID(res.Nodes, "bv90bdvih") != nil || nodeByID(res.Nodes, "aaa5") != nil {
		t.Error("a background command or a broken meta was listed")
	}
	// Nothing but names and times: no prompt, tool input or result, no path.
	for _, s := range []string{"SECRET", dir, filepath.ToSlash(dir), "/work", "toolu_", "Never listed"} {
		if strings.Contains(body, s) {
			t.Errorf("response has %q: %s", s, body)
		}
	}
}

func TestSubagentTreeNoLinks(t *testing.T) {
	outside := t.TempDir()
	if err := os.WriteFile(filepath.Join(outside, "meta.json"), []byte(`{"agentType":"linked","description":"Linked"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Run("file", func(t *testing.T) {
		dir, subs := subagentsFixture(t)
		symlinkOrSkip(t, filepath.Join(outside, "meta.json"), filepath.Join(subs, "agent-aaa9.meta.json"))
		mux, _ := subagentsServer(t, claudeSession(dir))
		if res, _ := getSubagents(t, mux); nodeByID(res.Nodes, "aaa9") != nil || len(res.Nodes) != 3 {
			t.Errorf("a linked file was read: %+v", res.Nodes)
		}
	})
	for _, level := range []string{"subagents", "session"} {
		t.Run(level, func(t *testing.T) {
			dir, subs := subagentsFixture(t)
			// The real directory moves out of the Claude dir and a link
			// takes its place.
			from := subs
			if level == "session" {
				from = filepath.Dir(subs)
			}
			moved := filepath.Join(t.TempDir(), "moved")
			if err := os.Rename(from, moved); err != nil {
				t.Fatal(err)
			}
			symlinkOrSkip(t, moved, from)
			mux, _ := subagentsServer(t, claudeSession(dir))
			if res, _ := getSubagents(t, mux); len(res.Nodes) != 0 {
				t.Errorf("a linked %s directory was followed: %+v", level, res.Nodes)
			}
		})
	}
	t.Run("link inside", func(t *testing.T) {
		// Even a link to a directory inside the Claude dir is not followed.
		dir, subs := subagentsFixture(t)
		inside := filepath.Join(dir, "elsewhere")
		if err := os.Rename(subs, inside); err != nil {
			t.Fatal(err)
		}
		symlinkOrSkip(t, inside, subs)
		mux, _ := subagentsServer(t, claudeSession(dir))
		if res, _ := getSubagents(t, mux); len(res.Nodes) != 0 {
			t.Errorf("a link inside the Claude dir was followed: %+v", res.Nodes)
		}
	})
}

func symlinkOrSkip(t *testing.T, target, link string) {
	t.Helper()
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("symlink: %v", err)
	}
}

// setMtime dates every file of subs ago in the past.
func setMtime(t *testing.T, subs string, ago time.Duration) {
	t.Helper()
	at := time.Now().Add(-ago)
	entries, _ := os.ReadDir(subs)
	for _, e := range entries {
		if err := os.Chtimes(filepath.Join(subs, e.Name()), at, at); err != nil {
			t.Fatal(err)
		}
	}
}

func TestSubagentStatusGuessed(t *testing.T) {
	dir, subs := subagentsFixture(t)
	// A transcript format without queue-operation rows: nothing reports an
	// end, so a subagent quiet long enough is taken as done.
	if err := os.WriteFile(filepath.Join(filepath.Dir(filepath.Dir(subs)), testSessionID+".jsonl"), []byte(lines(0, 3)), 0o600); err != nil {
		t.Fatal(err)
	}
	mux, _ := subagentsServer(t, claudeSession(dir))
	res, _ := getSubagents(t, mux)
	if n := nodeByID(res.Nodes, "aaa1"); n.Status != "running" || n.StatusGuessed {
		t.Errorf("a recent subagent = %+v", n)
	}
	setMtime(t, subs, subagentGuessIdle+time.Minute)
	res, _ = getSubagents(t, mux)
	for _, id := range []string{"aaa1", "aaa2", "aaa3", "aaa4"} {
		if n := nodeByID(res.Nodes, id); n.Status != "done" || !n.StatusGuessed || n.EndTS != "" {
			t.Errorf("%s = %+v", id, n)
		}
	}

	// With queue-operation rows read from the start, a quiet subagent is
	// still running: the transcript would have said.
	dir, subs = subagentsFixture(t)
	setMtime(t, subs, subagentGuessIdle+time.Minute)
	mux, _ = subagentsServer(t, claudeSession(dir))
	res, _ = getSubagents(t, mux)
	if n := nodeByID(res.Nodes, "aaa2"); n.Status != "running" || n.StatusGuessed {
		t.Errorf("aaa2 = %+v", n)
	}
}

func TestSubagentEndsReadOnward(t *testing.T) {
	dir, subs := subagentsFixture(t)
	mux, a := subagentsServer(t, claudeSession(dir))
	if res, _ := getSubagents(t, mux); nodeByID(res.Nodes, "aaa2").Status != "running" {
		t.Fatal("aaa2 ended early")
	}
	path := filepath.Join(filepath.Dir(filepath.Dir(subs)), testSessionID+".jsonl")
	ss := a.subagentState.session(testSessionID + "\x00" + dir)
	before := ss.offset
	f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	// The end of aaa2, then a line still being written
	fmt.Fprint(f, `{"type":"queue-operation","operation":"enqueue","timestamp":"2026-10-13T10:09:00Z","content":"<task-notification><task-id>aaa2</task-id><status>stopped</status></task-notification>"}`+"\n")
	fmt.Fprint(f, `{"type":"queue-operation","operation":"enqueue","content":"<task-notification><task-id>aaa4</task-id><status>completed</status>`)
	f.Close()
	res, _ := getSubagents(t, mux)
	if n := nodeByID(res.Nodes, "aaa2"); n.Status != "stopped" || n.EndTS != "2026-10-13T10:09:00.000Z" {
		t.Errorf("aaa2 = %+v", n)
	}
	if n := nodeByID(res.Nodes, "aaa4"); n.Status != "running" {
		t.Errorf("aaa4 ended from a partial line: %+v", n)
	}
	if ss.offset <= before || !ss.covered {
		t.Errorf("offset %d → %d, covered %v", before, ss.offset, ss.covered)
	}

	// A new file (a rewrite, a cleared session) is read again from the end.
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(lines(0, 2)), 0o600); err != nil {
		t.Fatal(err)
	}
	if fileIdentity(mustStat(t, path)) == "" {
		t.Skip("no file identity on this system")
	}
	res, _ = getSubagents(t, mux)
	if n := nodeByID(res.Nodes, "aaa1"); n.Status != "running" {
		t.Errorf("an end from the old file was kept: %+v", n)
	}
}

func TestSubagentScanTail(t *testing.T) {
	// A transcript longer than agentTailMax is read from its last
	// agentTailMax bytes for ends (the part before only for background
	// commands): its start is not covered. A line longer than the read
	// buffer is read from its head, and a read that starts inside a line
	// skips it.
	dir := t.TempDir()
	long := `{"type":"queue-operation","operation":"enqueue","content":"<task-notification><task-id>aaa1</task-id><status>completed</status></task-notification>","pad":"` +
		strings.Repeat("x", 128*1024) + "\"}\n"
	end := `{"type":"queue-operation","operation":"enqueue","timestamp":"2026-10-13T10:00:00Z","content":"<task-notification><task-id>aaa3</task-id><status>completed</status></task-notification>"}` + "\n"
	body := strings.Repeat(`{"type":"queue-operation","operation":"enqueue","content":"<task-notification><task-id>aaa2</task-id><status>completed</status></task-notification>"}`+"\n", agentTailMax/150) +
		long + end
	p := writeTranscript(t, dir, testSessionID, body)
	ss := &subagentSession{ends: map[string]subagentEnd{}, files: map[string]subagentFile{}, metas: map[string]subagentMetaFile{}}
	ss.scan(p)
	if ss.covered || !ss.sawQueue || ss.offset != int64(len(body)) {
		t.Errorf("covered=%v sawQueue=%v offset=%d/%d", ss.covered, ss.sawQueue, ss.offset, len(body))
	}
	f, err := os.Open(p)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if off := ss.scanRange(f, 1, int64(len(body)), false); off != int64(len(body)) {
		t.Errorf("from inside a line: %d/%d", off, len(body))
	}
	// The end row carrying a long report is read from its head.
	if e := ss.ends["aaa1"]; e.status != "completed" {
		t.Errorf("long end row = %+v", e)
	}
	if e := ss.ends["aaa3"]; e.status != "completed" || e.ts != "2026-10-13T10:00:00.000Z" {
		t.Errorf("aaa3 = %+v", e)
	}
	// Rows that are not an enqueue, or name no id or status, add nothing.
	for _, line := range []string{
		`{"type":"queue-operation","operation":"remove","content":"<task-notification><task-id>bbb1</task-id><status>completed</status></task-notification>"}`,
		`{"type":"queue-operation","operation":"enqueue","content":"<task-notification><task-id>bbb2</task-id></task-notification>"}`,
		`{"type":"queue-operation","operation":"enqueue","content":"<task-notification><status>failed</status></task-notification>"}`,
		`{"type":"queue-operation",`,
	} {
		ss.addEnd([]byte(line))
	}
	if len(ss.ends) != 3 {
		t.Errorf("ends = %+v", ss.ends)
	}
	// A missing transcript leaves what was read.
	ss.scan(filepath.Join(dir, "gone.jsonl"))
	if len(ss.ends) != 3 {
		t.Error("a missing transcript cleared the ends")
	}
}

func TestSubagentLimits(t *testing.T) {
	dir, subs := subagentsFixture(t)
	writeMeta := func(id, parent string, start time.Time) {
		meta := fmt.Sprintf(`{"agentType":"general-purpose","description":"%s","parentAgentId":%q}`, id, parent)
		p := filepath.Join(subs, "agent-"+id+".meta.json")
		if err := os.WriteFile(p, []byte(meta), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(p, start, start); err != nil {
			t.Fatal(err)
		}
	}
	// A chain six deep: four levels are shown.
	base := time.Now().Add(-time.Hour)
	parent := ""
	for i := range 6 {
		id := fmt.Sprintf("chain%d", i)
		writeMeta(id, parent, base.Add(time.Duration(i)*time.Second))
		parent = id
	}
	// Two subagents naming each other are never reached from the session.
	writeMeta("loopa", "loopb", base)
	writeMeta("loopb", "loopa", base)
	mux, _ := subagentsServer(t, claudeSession(dir))
	res, _ := getSubagents(t, mux)
	if !res.Truncated || nodeByID(res.Nodes, "chain3") == nil || nodeByID(res.Nodes, "chain4") != nil || nodeByID(res.Nodes, "loopa") != nil {
		t.Errorf("depth: truncated=%v", res.Truncated)
	}
	if n := nodeByID(res.Nodes, "chain3"); n.Depth != 4 || len(n.Children) != 0 {
		t.Errorf("chain3 = %+v", n)
	}

	// More than subagentsMaxNodes: the newest are kept.
	for i := range subagentsMaxNodes + 5 {
		writeMeta(fmt.Sprintf("many%03d", i), "", time.Now().Add(time.Duration(i)*time.Second))
	}
	res, _ = getSubagents(t, mux)
	if !res.Truncated || len(res.Nodes) != subagentsMaxNodes || nodeByID(res.Nodes, "many000") != nil || nodeByID(res.Nodes, "many204") == nil {
		t.Errorf("max nodes: truncated=%v roots=%d", res.Truncated, len(res.Nodes))
	}
}

func TestSubagentsRoute(t *testing.T) {
	dir, _ := subagentsFixture(t)
	for name, s := range map[string]AgentSession{
		"codex":            {Agent: "codex", ID: testSessionID},
		"no transcript":    claudeSession(t.TempDir()),
		"relative dir":     {Agent: "claude", ID: testSessionID, ClaudeDir: "relative"},
		"no subagents dir": claudeSession(func() string { d := t.TempDir(); writeTranscript(t, d, testSessionID, lines(0, 1)); return d }()),
	} {
		mux, _ := subagentsServer(t, s)
		if res, body := getSubagents(t, mux); len(res.Nodes) != 0 || !strings.Contains(body, `"nodes":[]`) {
			t.Errorf("%s = %s", name, body)
		}
	}

	mux, _ := subagentsServer(t, claudeSession(dir))
	serve := func(req *http.Request) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)
		return rec
	}
	if rec := serve(httptest.NewRequest(http.MethodPost, "/api/mux/panes/p1/agent/subagents", nil)); rec.Code != http.StatusMethodNotAllowed {
		t.Errorf("POST = %d", rec.Code)
	}
	req := httptest.NewRequest(http.MethodGet, "/api/mux/panes/p1/agent/subagents", nil)
	req.Header.Set("Sec-Fetch-Site", "cross-site")
	if rec := serve(req); rec.Code != http.StatusForbidden {
		t.Errorf("cross-site = %d", rec.Code)
	}
	// A view-only client reads the tree too, its commands without a title
	// (TestSubagentCommandTitlesHiddenFromView).
	req = httptest.NewRequest(http.MethodGet, "/api/mux/panes/p1/agent/subagents", nil)
	req = req.WithContext(withAuth(req.Context(), authInfo{Kind: authDevice, Role: roleView, DeviceID: "d"}))
	if rec := serve(req); rec.Code != http.StatusOK {
		t.Errorf("view-only = %d", rec.Code)
	}

	none := http.NewServeMux()
	registerMuxRoutes(none, &fakeLocator{}, newStreamTokenStore(), nil, nil)
	rec := httptest.NewRecorder()
	none.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/mux/panes/p1/agent/subagents", nil))
	if rec.Code != http.StatusNotFound {
		t.Errorf("no agent = %d", rec.Code)
	}
}

func TestChatSkipsQueueOperations(t *testing.T) {
	b, err := os.ReadFile("testdata/claude/subagents-session/transcript.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	entries, _ := claudeJournal{}.Parse(strings.NewReader(string(b)), 0)
	for _, e := range foldToolResults(entries) {
		for _, p := range e.Parts {
			if strings.Contains(p.Text, "task-notification") || strings.Contains(p.Text, "SECRET-RESULT") {
				t.Errorf("chat shows %q", p.Text)
			}
		}
	}
	if len(entries) != 4 {
		t.Errorf("entries = %d", len(entries))
	}
}

func TestOverviewLastTSFromSubagents(t *testing.T) {
	dir, subs := subagentsFixture(t)
	_, a := subagentsServer(t, claudeSession(dir))
	a.sessions = newTTLCache[agentLookup](0)
	// The transcript last wrote at 10:06:01; aaa2 and aaa4 still run and
	// wrote later.
	at := time.Date(2026, 10, 13, 11, 0, 0, 0, time.UTC)
	for _, name := range []string{"agent-aaa2.jsonl", "agent-aaa4.jsonl"} {
		if err := os.Chtimes(filepath.Join(subs, name), at, at); err != nil {
			t.Fatal(err)
		}
	}
	sum, err := a.summarizePane("p1")
	if err != nil || sum.lastTS != "2026-10-13T11:00:00.000Z" {
		t.Errorf("lastTs = %q, %v", sum.lastTS, err)
	}
	// An older subagent write leaves the transcript's time.
	old := time.Date(2026, 10, 13, 9, 0, 0, 0, time.UTC)
	for _, name := range []string{"agent-aaa2.jsonl", "agent-aaa4.jsonl"} {
		os.Chtimes(filepath.Join(subs, name), old, old)
	}
	if sum, _ := a.summarizePane("p1"); sum.lastTS != "2026-10-13T10:06:01.000Z" {
		t.Errorf("lastTs = %q", sum.lastTS)
	}
}

func TestSubagentFileReads(t *testing.T) {
	dir := t.TempDir()
	// A first line too long to read: no start time from it.
	p := filepath.Join(dir, "long.jsonl")
	os.WriteFile(p, []byte(`{"timestamp":"2026-10-13T10:00:00Z","x":"`+strings.Repeat("y", subagentHeadMax)+"\"}\n"), 0o600)
	f, _ := os.Open(p)
	if got := firstLineTime(f); !got.IsZero() {
		t.Errorf("long first line = %v", got)
	}
	f.Close()
	for _, body := range []string{"", "not json\n", `{"timestamp":"yesterday"}` + "\n"} {
		os.WriteFile(p, []byte(body), 0o600)
		f, _ := os.Open(p)
		if got := firstLineTime(f); !got.IsZero() {
			t.Errorf("%q = %v", body, got)
		}
		f.Close()
	}

	// The last tool of a file longer than the tail read, its cut first line
	// skipped; a call on the line still being written is not counted.
	call := func(name string) string {
		return `{"type":"assistant","message":{"content":[{"type":"tool_use","name":"` + name + `"}]}}` + "\n"
	}
	body := call("Old") + strings.Repeat(`{"type":"user","message":{"content":"pad"}}`+"\n", subagentTailRead/40) +
		call("Bash") + `{"type":"user","message":{"content":"tool_use"}}` + "\n" + `{"type":"assistant","message":{"content":[{"type":"tool_use","name":"Partial"}`
	os.WriteFile(p, []byte(body), 0o600)
	f, _ = os.Open(p)
	defer f.Close()
	if got := readSubagentTail(f, int64(len(body))); got.lastTool != "Bash" || got.tokens != 0 {
		t.Errorf("last tool = %+v", got)
	}
	// A tail with no line start at all
	os.WriteFile(p, []byte(strings.Repeat("z", subagentTailRead+10)), 0o600)
	f2, _ := os.Open(p)
	defer f2.Close()
	if got := readSubagentTail(f2, subagentTailRead+10); got != (subagentTail{}) {
		t.Errorf("no line = %+v", got)
	}

	// The tokens of the last request: prompt (input, cache read, cache
	// write) and reply. A <synthetic> row, a row of zero usage and a user
	// row naming "assistant" do not count; a text reply does.
	request := func(model string, in, read, write, out int) string {
		return fmt.Sprintf(`{"type":"assistant","message":{"model":%q,"content":[{"type":"text","text":"ok"}],`+
			`"usage":{"input_tokens":%d,"cache_read_input_tokens":%d,"cache_creation_input_tokens":%d,"output_tokens":%d}}}`+"\n",
			model, in, read, write, out)
	}
	body = request("claude-x", 1, 1, 1, 1) + call("Grep") + request("claude-x", 2, 29237, 678, 503) +
		request("<synthetic>", 9, 9, 9, 9) + request("claude-x", 0, 0, 0, 0) +
		`{"type":"user","message":{"content":"assistant"}}` + "\n"
	os.WriteFile(p, []byte(body), 0o600)
	f3, _ := os.Open(p)
	defer f3.Close()
	if got := readSubagentTail(f3, int64(len(body))); got.lastTool != "Grep" || got.tokens != 30420 {
		t.Errorf("tokens = %+v", got)
	}

	// readPlainFile refuses a file over its limit.
	d, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer d.Close()
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		if _, _, ok := readPlainFile(d, e, 10); ok {
			t.Errorf("%s over the limit was read", e.Name())
		}
	}
}

func TestSubagentStoreForgets(t *testing.T) {
	now := time.Now()
	st := newSubagentStore(func() time.Time { return now })
	a := st.session("a")
	st.session("b")
	now = now.Add(subagentsKeep)
	// Asking for a drops b; a stays even though it was asked as long ago.
	if st.session("a") != a {
		t.Error("the session asked for was dropped")
	}
	if _, ok := st.sessions["b"]; ok {
		t.Error("a session not asked for was kept")
	}
}

func TestOpenSubagentsDirErrors(t *testing.T) {
	dir := t.TempDir()
	if _, err := openSubagentsDir(filepath.Join(dir, "missing"), "p", testSessionID); err == nil {
		t.Error("a missing root opened")
	}
	if _, err := openSubagentsDir(dir, "p", testSessionID); !os.IsNotExist(err) {
		t.Errorf("missing projects = %v", err)
	}
	// A file where a directory should be
	os.MkdirAll(filepath.Join(dir, "projects", "p", testSessionID), 0o755)
	os.WriteFile(filepath.Join(dir, "projects", "p", testSessionID, "subagents"), nil, 0o600)
	if _, err := openSubagentsDir(dir, "p", testSessionID); err != errSubagentsLink {
		t.Errorf("file = %v", err)
	}
}

func TestSubagentTreeEdges(t *testing.T) {
	// An empty subagents directory
	dir, subs := subagentsFixture(t)
	entries, _ := os.ReadDir(subs)
	for _, e := range entries {
		os.Remove(filepath.Join(subs, e.Name()))
	}
	mux, a := subagentsServer(t, claudeSession(dir))
	if res, _ := getSubagents(t, mux); len(res.Nodes) != 0 {
		t.Errorf("empty dir = %+v", res.Nodes)
	}

	// A subagent file removed between two reads is forgotten.
	dir, subs = subagentsFixture(t)
	mux, a = subagentsServer(t, claudeSession(dir))
	getSubagents(t, mux)
	ss := a.subagentState.session(testSessionID + "\x00" + dir)
	if _, ok := ss.files["aaa3"]; !ok {
		t.Fatal("aaa3's file was not read")
	}
	os.Remove(filepath.Join(subs, "agent-aaa3.jsonl"))
	res, _ := getSubagents(t, mux)
	if _, ok := ss.files["aaa3"]; ok {
		t.Error("a removed file is still known")
	}
	if n := nodeByID(res.Nodes, "aaa3"); n == nil || n.LastTool != "" {
		t.Errorf("aaa3 from its meta alone = %+v", n)
	}

	// A transcript that is a link to another place in the Claude dir has no
	// subagents directory beside it.
	dir, subs = subagentsFixture(t)
	path := filepath.Join(filepath.Dir(filepath.Dir(subs)), testSessionID+".jsonl")
	other := filepath.Join(dir, "other")
	os.MkdirAll(other, 0o755)
	if err := os.Rename(path, filepath.Join(other, testSessionID+".jsonl")); err != nil {
		t.Fatal(err)
	}
	symlinkOrSkip(t, filepath.Join(other, testSessionID+".jsonl"), path)
	mux, _ = subagentsServer(t, claudeSession(dir))
	if res, _ := getSubagents(t, mux); len(res.Nodes) != 0 {
		t.Errorf("linked transcript = %+v", res.Nodes)
	}
}

func TestSubagentLastWrite(t *testing.T) {
	dir, subs := subagentsFixture(t)
	st := newSubagentStore(time.Now)
	key := testSessionID + "\x00" + dir
	// Ended subagents' writes do not count, only running ones'.
	run := time.Date(2026, 10, 13, 11, 0, 0, 0, time.UTC)
	ended := time.Date(2026, 10, 13, 12, 0, 0, 0, time.UTC)
	os.Chtimes(filepath.Join(subs, "agent-aaa2.jsonl"), run, run)
	os.Chtimes(filepath.Join(subs, "agent-aaa4.jsonl"), run.Add(-time.Minute), run.Add(-time.Minute))
	for _, n := range []string{"agent-aaa1.jsonl", "agent-aaa3.jsonl"} {
		os.Chtimes(filepath.Join(subs, n), ended, ended)
	}
	last, err := st.lastWrite(key, claudeSession(dir))
	if err != nil || !last.Equal(run) {
		t.Errorf("lastWrite = %v, %v", last, err)
	}
	// The background command's end, which names no subagent, is dropped.
	if _, ok := st.session(key).ends["bv90bdvih"]; ok {
		t.Error("a background command's end was kept")
	}
	// Nothing reports ends and the files are quiet: none counts as running.
	if err := os.WriteFile(filepath.Join(filepath.Dir(filepath.Dir(subs)), testSessionID+".jsonl"), []byte(lines(0, 2)), 0o600); err != nil {
		t.Fatal(err)
	}
	if fileIdentity(mustStat(t, filepath.Join(filepath.Dir(filepath.Dir(subs)), testSessionID+".jsonl"))) == "" {
		t.Skip("no file identity on this system")
	}
	setMtime(t, subs, subagentGuessIdle+time.Minute)
	if last, _ := (newSubagentStore(time.Now)).lastWrite(key, claudeSession(dir)); !last.IsZero() {
		t.Errorf("guessed done still running: %v", last)
	}
	// No transcript, another agent: nothing.
	if last, err := st.lastWrite("k", claudeSession(t.TempDir())); err != nil || !last.IsZero() {
		t.Errorf("no transcript = %v, %v", last, err)
	}
	_, a := subagentsServer(t, AgentSession{Agent: "codex"})
	if last, err := a.subagentLastWrite(AgentSession{Agent: "codex"}); err != nil || !last.IsZero() {
		t.Errorf("codex = %v, %v", last, err)
	}
}

func TestSubagentMetaCached(t *testing.T) {
	dir, subs := subagentsFixture(t)
	mux, a := subagentsServer(t, claudeSession(dir))
	getSubagents(t, mux)
	ss := a.subagentState.session(testSessionID + "\x00" + dir)
	if m := ss.metas["aaa1"]; !m.ok || m.m.AgentType != "code-reviewer" {
		t.Fatalf("aaa1 meta = %+v", m)
	}
	// Read again only once it changed
	p := filepath.Join(subs, "agent-aaa1.meta.json")
	os.WriteFile(p, []byte(`{"agentType":"renamed-type","description":"Review parser"}`), 0o600)
	later := time.Now().Add(time.Minute)
	os.Chtimes(p, later, later)
	res, _ := getSubagents(t, mux)
	if n := nodeByID(res.Nodes, "aaa1"); n.Type != "renamed-type" {
		t.Errorf("aaa1 = %+v", n)
	}
	// A broken meta stays known as broken; a removed one is forgotten.
	if m, ok := ss.metas["aaa5"]; !ok || m.ok {
		t.Errorf("aaa5 meta = %+v", m)
	}
	os.Remove(filepath.Join(subs, "agent-aaa5.meta.json"))
	getSubagents(t, mux)
	if _, ok := ss.metas["aaa5"]; ok {
		t.Error("a removed meta is still known")
	}
	// A meta over the size limit is not read.
	os.WriteFile(p, []byte(strings.Repeat(" ", subagentMetaMax+1)), 0o600)
	res, _ = getSubagents(t, mux)
	if n := nodeByID(res.Nodes, "aaa1"); n == nil || n.Type != "agent" {
		t.Errorf("oversized meta = %+v", n)
	}
}

func TestSubagentFileGone(t *testing.T) {
	dir := t.TempDir()
	for _, n := range []string{"gone", "locked"} {
		os.WriteFile(filepath.Join(dir, n), []byte("{}"), 0o600)
	}
	rt, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer rt.Close()
	entries := listSubagentDir(rt)
	os.Remove(filepath.Join(dir, "gone"))
	os.Chmod(filepath.Join(dir, "locked"), 0)
	for _, e := range entries {
		if e.Name() == "locked" && (os.Getuid() == 0 || runtime.GOOS == "windows") {
			continue // root, and Windows, open it anyway
		}
		if f, _, ok := openPlainFile(rt, e); ok {
			f.Close()
			t.Errorf("%s opened", e.Name())
		}
	}
	// An end without a readable time keeps no time.
	ss := &subagentSession{ends: map[string]subagentEnd{}}
	ss.addEnd([]byte(`{"type":"queue-operation","operation":"enqueue","timestamp":"soon","content":"<task-notification><task-id>x1</task-id><status>completed</status></task-notification>"}`))
	if e := ss.ends["x1"]; e.status != "completed" || e.ts != "" {
		t.Errorf("x1 = %+v", e)
	}
}

// stopMeta rewrites id's meta file as Claude Code (2.1.323) does when the
// user stops background agents from the prompt, at stopped, and its
// subagent file last written at changed.
func stopMeta(t *testing.T, subs, id, desc string, stopped, changed time.Time) {
	t.Helper()
	meta := filepath.Join(subs, "agent-"+id+".meta.json")
	b := `{"agentType":"general-purpose","description":"` + desc + `","spawnDepth":1,"requestShape":"background","stoppedByUser":true}`
	if err := os.WriteFile(meta, []byte(b), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(meta, stopped, stopped); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(filepath.Join(subs, "agent-"+id+".jsonl"), changed, changed); err != nil {
		t.Fatal(err)
	}
}

func TestSubagentStoppedByUser(t *testing.T) {
	dir, subs := subagentsFixture(t)
	mux, a := subagentsServer(t, claudeSession(dir))
	key := testSessionID + "\x00" + dir
	stop := time.Now().Add(-time.Hour).Truncate(time.Millisecond)
	// aaa2 stopped while running (its last write is the interruption, just
	// after); aaa4 stopped, then resumed and still writing; aaa1 stopped
	// after its end.
	stopMeta(t, subs, "aaa2", "Trace the lexer", stop, stop.Add(200*time.Millisecond))
	stopMeta(t, subs, "aaa4", "Nested look", stop, stop.Add(2*time.Minute))
	stopMeta(t, subs, "aaa1", "Review parser", stop, stop)
	res, _ := getSubagents(t, mux)
	ts := stop.UTC().Format(activityTimeFormat)
	for _, id := range []string{"aaa1", "aaa2"} {
		if n := nodeByID(res.Nodes, id); n.Status != "stopped" || n.EndTS != ts || n.StatusGuessed {
			t.Errorf("%s = %+v", id, n)
		}
	}
	if n := nodeByID(res.Nodes, "aaa4"); n.Status != "running" || n.EndTS != "" {
		t.Errorf("resumed aaa4 = %+v", n)
	}
	if last, err := a.subagentState.lastWrite(key, claudeSession(dir)); err != nil || !last.Equal(stop.Add(2*time.Minute)) {
		t.Errorf("lastWrite = %v, %v", last, err)
	}

	// An end reported after the stop wins: aaa2 was resumed and finished.
	appendTranscript(t, subs, `{"type":"queue-operation","operation":"enqueue","timestamp":"`+
		stop.Add(time.Minute).UTC().Format(time.RFC3339Nano)+`","content":"<task-notification><task-id>aaa2</task-id><status>completed</status></task-notification>"}`+"\n")
	res, _ = getSubagents(t, mux)
	if n := nodeByID(res.Nodes, "aaa2"); n.Status != "done" {
		t.Errorf("aaa2 ended after its stop = %+v", n)
	}

	// Once aaa4 is quiet too, nothing runs.
	os.Chtimes(filepath.Join(subs, "agent-aaa4.jsonl"), stop, stop)
	if last, err := a.subagentState.lastWrite(key, claudeSession(dir)); err != nil || !last.IsZero() {
		t.Errorf("lastWrite with every subagent stopped = %v, %v", last, err)
	}
	// A meta file gone is forgotten by the overview's read too.
	os.Remove(filepath.Join(subs, "agent-aaa4.meta.json"))
	a.subagentState.lastWrite(key, claudeSession(dir))
	if _, ok := a.subagentState.session(key).metas["aaa4"]; ok {
		t.Error("a removed meta file was kept")
	}
	if userStopped(subagentMeta{StoppedByUser: true}, time.Time{}, subagentEnd{}, false, stop) {
		t.Error("a stop without a time counted")
	}
}

// finishMeta rewrites id's meta file as Claude Code (2.1.332) does when a
// subagent ends, foreground ones included, at finished, and its subagent
// file last written at changed.
func finishMeta(t *testing.T, subs, id string, finished, changed time.Time) {
	t.Helper()
	meta := filepath.Join(subs, "agent-"+id+".meta.json")
	b := `{"agentType":"web-fetch","description":"Read the docs","spawnDepth":1,"requestShape":"foreground","finished":true}`
	if err := os.WriteFile(meta, []byte(b), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(meta, finished, finished); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(filepath.Join(subs, "agent-"+id+".jsonl"), changed, changed); err != nil {
		t.Fatal(err)
	}
}

func TestSubagentFinishedMeta(t *testing.T) {
	dir, subs := subagentsFixture(t)
	mux, a := subagentsServer(t, claudeSession(dir))
	key := testSessionID + "\x00" + dir
	fin := time.Now().Add(-2 * time.Minute).Truncate(time.Millisecond)
	// No task-notification for aaa2 or aaa4 (run in the foreground): the
	// meta file says they finished, the subagent file written just before.
	finishMeta(t, subs, "aaa2", fin, fin.Add(-5*time.Millisecond))
	finishMeta(t, subs, "aaa4", fin, fin)
	res, _ := getSubagents(t, mux)
	ts := fin.UTC().Format(activityTimeFormat)
	for _, id := range []string{"aaa2", "aaa4"} {
		if n := nodeByID(res.Nodes, id); n.Status != "done" || n.EndTS != ts || n.StatusGuessed {
			t.Errorf("%s = %+v", id, n)
		}
	}
	// A task-notification still wins: aaa3 failed.
	finishMeta(t, subs, "aaa3", fin, fin)
	res, _ = getSubagents(t, mux)
	if n := nodeByID(res.Nodes, "aaa3"); n.Status != "error" {
		t.Errorf("aaa3 = %+v", n)
	}
	if last, err := a.subagentState.lastWrite(key, claudeSession(dir)); err != nil || !last.IsZero() {
		t.Errorf("lastWrite with every subagent finished = %v, %v", last, err)
	}

	// aaa4 continued since (written well after its meta file): running again.
	later := fin.Add(time.Minute)
	os.Chtimes(filepath.Join(subs, "agent-aaa4.jsonl"), later, later)
	res, _ = getSubagents(t, mux)
	if n := nodeByID(res.Nodes, "aaa4"); n.Status != "running" || n.EndTS != "" {
		t.Errorf("continued aaa4 = %+v", n)
	}
	if last, err := a.subagentState.lastWrite(key, claudeSession(dir)); err != nil || !last.Equal(later) {
		t.Errorf("lastWrite = %v, %v", last, err)
	}
	if metaFinished(subagentMeta{Finished: true}, time.Time{}, fin) {
		t.Error("a finish without a time counted")
	}
}

func appendTranscript(t *testing.T, subs, text string) {
	t.Helper()
	f, err := os.OpenFile(filepath.Join(filepath.Dir(filepath.Dir(subs)), testSessionID+".jsonl"), os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if _, err := f.WriteString(text); err != nil {
		t.Fatal(err)
	}
}

func TestSubagentEndStatus(t *testing.T) {
	for in, want := range map[string]string{
		"completed": "done", "killed": "stopped", "stopped": "stopped", "failed": "error", "odd": "error",
	} {
		if got := endStatus(in); got != want {
			t.Errorf("endStatus(%q) = %q, want %q", in, got, want)
		}
	}
}

// interruptRowText is the user row Claude Code (2.1.333) writes as the last row
// of a foreground subagent's file when the user interrupts it (Esc).
func interruptRowText(id, ts, content string) string {
	return `{"parentUuid":"z","isSidechain":true,"agentId":"` + id + `","type":"user","timestamp":"` + ts +
		`","message":{"role":"user","content":` + content + `}}` + "\n"
}

func TestSubagentInterrupted(t *testing.T) {
	dir, subs := subagentsFixture(t)
	mux, a := subagentsServer(t, claudeSession(dir))
	key := testSessionID + "\x00" + dir
	// aaa2 and aaa4 run in the foreground and were interrupted: no
	// task-notification, no meta rewrite, only the interruption row last.
	appendFile(t, filepath.Join(subs, "agent-aaa2.jsonl"),
		interruptRowText("aaa2", "2026-10-13T10:07:00.000Z", `[{"type":"text","text":"[Request interrupted by user]"}]`))
	appendFile(t, filepath.Join(subs, "agent-aaa4.jsonl"),
		interruptRowText("aaa4", "2026-10-13T10:08:00.000Z", `"[Request interrupted by user for tool use]"`))
	res, _ := getSubagents(t, mux)
	for id, ts := range map[string]string{"aaa2": "2026-10-13T10:07:00.000Z", "aaa4": "2026-10-13T10:08:00.000Z"} {
		if n := nodeByID(res.Nodes, id); n.Status != "stopped" || n.EndTS != normalizeTS(ts) || n.StatusGuessed {
			t.Errorf("%s = %+v", id, n)
		}
	}
	if last, err := a.subagentState.lastWrite(key, claudeSession(dir)); err != nil || !last.IsZero() {
		t.Errorf("lastWrite with every subagent ended or interrupted = %v, %v", last, err)
	}

	// aaa2 went on after the interruption: running again.
	appendFile(t, filepath.Join(subs, "agent-aaa2.jsonl"),
		`{"parentUuid":"w","isSidechain":true,"agentId":"aaa2","type":"assistant","timestamp":"2026-10-13T10:09:00.000Z","message":{"role":"assistant","content":[{"type":"text","text":"Going on."}]}}`+"\n")
	later := time.Now().Add(time.Minute).Truncate(time.Second)
	os.Chtimes(filepath.Join(subs, "agent-aaa2.jsonl"), later, later)
	res, _ = getSubagents(t, mux)
	if n := nodeByID(res.Nodes, "aaa2"); n.Status != "running" || n.EndTS != "" {
		t.Errorf("continued aaa2 = %+v", n)
	}
	if n := nodeByID(res.Nodes, "aaa4"); n.Status != "stopped" {
		t.Errorf("aaa4 = %+v", n)
	}
	if last, err := a.subagentState.lastWrite(key, claudeSession(dir)); err != nil || !last.Equal(later) {
		t.Errorf("lastWrite = %v, %v", last, err)
	}
}

func TestSubagentInterruptRow(t *testing.T) {
	for _, c := range []struct {
		line string
		want bool
		ts   string
	}{
		{interruptRowText("a", "2026-10-13T10:07:00Z", `"[Request interrupted by user]"`), true, "2026-10-13T10:07:00.000Z"},
		{interruptRowText("a", "bad", `[{"type":"text","text":"[Request interrupted by user for tool use]"}]`), true, ""},
		// The user's own words quoting it, a tool result or an assistant row are not one.
		{interruptRowText("a", "2026-10-13T10:07:00Z", `"why [Request interrupted by user]?"`), false, ""},
		{interruptRowText("a", "2026-10-13T10:07:00Z", `[{"type":"text","text":"[Request interrupted by user]"},{"type":"text","text":"more"}]`), false, ""},
		{interruptRowText("a", "2026-10-13T10:07:00Z", `[{"type":"tool_result","content":"[Request interrupted by user]"}]`), false, ""},
		{`{"type":"assistant","message":{"content":"[Request interrupted by user]"}}`, false, ""},
		{`{"type":"user","message":{"content":"[Request interrupted by user]"`, false, ""},
		{interruptRowText("a", "2026-10-13T10:07:00Z", `"hello"`), false, ""},
	} {
		if got, ts := interruptRow([]byte(c.line)); got != c.want || ts != c.ts {
			t.Errorf("interruptRow(%s) = %v %q", c.line, got, ts)
		}
	}
}

func TestSubagentQueuedPromptStillGuesses(t *testing.T) {
	dir, subs := subagentsFixture(t)
	// A prompt typed while the agent works is queued (enqueue, then
	// dequeue) with no task-notification: it says nothing of subagents, so
	// a quiet one is still guessed done.
	typed := `{"type":"queue-operation","operation":"enqueue","timestamp":"2026-10-13T10:01:00.000Z","sessionId":"` + testSessionID + `","content":"also check the tests"}` + "\n" +
		`{"type":"queue-operation","operation":"dequeue","timestamp":"2026-10-13T10:01:05.000Z","sessionId":"` + testSessionID + `"}` + "\n"
	if err := os.WriteFile(filepath.Join(filepath.Dir(filepath.Dir(subs)), testSessionID+".jsonl"), []byte(lines(0, 2)+typed+lines(2, 3)), 0o600); err != nil {
		t.Fatal(err)
	}
	mux, a := subagentsServer(t, claudeSession(dir))
	res, _ := getSubagents(t, mux)
	if n := nodeByID(res.Nodes, "aaa2"); n.Status != "running" || n.StatusGuessed {
		t.Errorf("a recent subagent = %+v", n)
	}
	if ss := a.subagentState.session(testSessionID + "\x00" + dir); ss.sawQueue {
		t.Error("a typed prompt's queue rows counted as subagent ends")
	}
	setMtime(t, subs, subagentGuessIdle+time.Minute)
	res, _ = getSubagents(t, mux)
	if n := nodeByID(res.Nodes, "aaa2"); n.Status != "done" || !n.StatusGuessed {
		t.Errorf("aaa2 = %+v", n)
	}
}

// The background commands still running are listed with or without a
// subagents directory: a Bash call answered with a backgroundTaskId, a
// Monitor with its taskId and timeoutMs, a Workflow launched; one ends with
// its task-notification or a TaskStop or KillShell answer.
func TestSubagentBackgroundCommands(t *testing.T) {
	ts := `"timestamp":"2026-12-13T01:00:00Z"`
	call := func(id, name, input string) string {
		return `{"type":"assistant",` + ts + `,"message":{"content":[{"type":"tool_use","id":"` + id + `","name":"` + name + `","input":` + input + `}]}}` + "\n"
	}
	answer := func(id, result string, isError bool) string {
		return fmt.Sprintf(`{"type":"user",%s,"message":{"content":[{"type":"tool_result","tool_use_id":"%s","is_error":%v,"content":"ok"}]},"toolUseResult":%s}`, ts, id, isError, result) + "\n"
	}
	end := func(task string) string {
		return `{"type":"queue-operation","operation":"enqueue",` + ts + `,"content":"<task-notification>\n<task-id>` + task + `</task-id>\n<status>completed</status>\n</task-notification>"}` + "\n"
	}
	rows := call("toolu_a", "Bash", `{"command":"pnpm test","description":"Run   the suite","run_in_background":true}`) +
		answer("toolu_a", `{"stdout":"","backgroundTaskId":"bsh1"}`, false) +
		// Moved to the background past its timeout: no description, the
		// command's first line
		call("toolu_b", "Bash", `{"command":"make watch\nmore","timeout":120000}`) +
		answer("toolu_b", `{"stdout":"","backgroundTaskId":"bsh2"}`, false) +
		call("toolu_c", "Monitor", `{"command":"until done; do sleep 5; done","description":"Wait for CI"}`) +
		answer("toolu_c", `{"taskId":"mon1","timeoutMs":300000}`, false) +
		call("toolu_d", "Workflow", `{"name":"review"}`) +
		answer("toolu_d", `{"taskType":"local_workflow","status":"async_launched","taskId":"wf1","workflowName":"review"}`, false) +
		// A failed call, an id that is not one, a subagent's own row, an
		// answer with no call read: none is listed
		answer("toolu_e", `{"backgroundTaskId":"bad1"}`, true) +
		answer("toolu_f", `{"backgroundTaskId":"../x"}`, false) +
		`{"type":"user","isSidechain":true,` + ts + `,"message":{"content":[{"type":"tool_result","tool_use_id":"toolu_g"}]},"toolUseResult":{"backgroundTaskId":"side1"}}` + "\n" +
		answer("toolu_h", `{"backgroundTaskId":"bsh3"}`, false) +
		// bsh1 ends, the Monitor is stopped
		end("bsh1") +
		answer("toolu_i", `{"task_id":"mon1","task_type":"local_bash"}`, false)
	dir := t.TempDir()
	path := writeTranscript(t, dir, testSessionID, rows)
	mux, a := subagentsServer(t, claudeSession(dir))
	res, _ := getSubagents(t, mux)
	want := []bgCommand{
		{ID: "bsh2", Title: "make watch", Kind: "shell", StartTS: "2026-12-13T01:00:00.000Z"},
		{ID: "wf1", Title: "review", Kind: "workflow", StartTS: "2026-12-13T01:00:00.000Z"},
		{ID: "bsh3", Kind: "shell", StartTS: "2026-12-13T01:00:00.000Z"},
	}
	if len(res.Nodes) != 0 || fmt.Sprint(res.Commands) != fmt.Sprint(want) {
		t.Fatalf("commands = %+v", res.Commands)
	}
	at := "2026-12-13T01:00:00.000Z"
	wantEnded := []bgCommand{
		{ID: "mon1", Title: "Wait for CI", Kind: "monitor", StartTS: at, Status: "stopped", EndTS: at},
		{ID: "bsh1", Title: "Run the suite", Kind: "shell", StartTS: at, Status: "done", EndTS: at},
	}
	if fmt.Sprint(res.Ended) != fmt.Sprint(wantEnded) {
		t.Fatalf("ended = %+v", res.Ended)
	}

	// Read onward: KillShell ends bsh2
	f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	// Later: KillShell ends bsh2, the workflow fails; bsh3's notice has no
	// time, so it is listed after those that have one
	fmt.Fprint(f, strings.Replace(answer("toolu_j", `{"shell_id":"bsh2"}`, false), "01:00:00", "01:05:00", 1)+
		`{"type":"queue-operation","operation":"enqueue","timestamp":"2026-12-13T01:03:00Z","content":"<task-notification><task-id>wf1</task-id><status>failed</status></task-notification>"}`+"\n"+
		`{"type":"queue-operation","operation":"enqueue","content":"<task-notification><task-id>bsh3</task-id><status>killed</status></task-notification>"}`+"\n")
	f.Close()
	res, _ = getSubagents(t, mux)
	if len(res.Commands) != 0 {
		t.Errorf("after the ends = %+v", res.Commands)
	}
	var order []string
	for _, c := range res.Ended {
		order = append(order, c.ID+":"+c.Status+"@"+c.EndTS)
	}
	if got := strings.Join(order, " "); got != "bsh2:stopped@2026-12-13T01:05:00.000Z wf1:error@2026-12-13T01:03:00.000Z mon1:stopped@"+at+" bsh1:done@"+at+" bsh3:stopped@" {
		t.Errorf("ended = %s", got)
	}
	// The overview's read is unchanged without a directory
	if last, err := a.subagentState.lastWrite(testSessionID+"\x00"+dir, claudeSession(dir)); err != nil || !last.IsZero() {
		t.Errorf("lastWrite = %v, %v", last, err)
	}
}

// A view-only client reads that background commands run or ended, and of
// which kind, never a title: it comes from the tool call's input. The tree
// is shared by every client through the cache, so what a full client reads
// next is whole. Another Termote's view role over the bridge reads the same.
func TestSubagentCommandTitlesHiddenFromView(t *testing.T) {
	rows := ""
	for i, c := range []struct{ name, input, result string }{
		{"Bash", `{"command":"title-command --flag"}`, `{"backgroundTaskId":"bsh1"}`},
		{"Monitor", `{"command":"true","description":"title-description"}`, `{"taskId":"mon1","timeoutMs":1000}`},
		{"Workflow", `{}`, `{"taskType":"local_workflow","status":"async_launched","taskId":"wf1","workflowName":"title-workflow"}`},
		{"Bash", `{"command":"title-ended"}`, `{"backgroundTaskId":"bsh2"}`},
	} {
		rows += fmt.Sprintf(`{"type":"assistant","timestamp":"2026-12-13T01:00:00Z","message":{"content":[{"type":"tool_use","id":"toolu_%d","name":"%s","input":%s}]}}`+"\n", i, c.name, c.input) +
			fmt.Sprintf(`{"type":"user","timestamp":"2026-12-13T01:00:00Z","message":{"content":[{"type":"tool_result","tool_use_id":"toolu_%d"}]},"toolUseResult":%s}`+"\n", i, c.result)
	}
	rows += `{"type":"queue-operation","operation":"enqueue","timestamp":"2026-12-13T01:03:00Z","content":"<task-notification><task-id>bsh2</task-id><status>completed</status></task-notification>"}` + "\n"
	dir := t.TempDir()
	writeTranscript(t, dir, testSessionID, rows)
	mux, a := subagentsServer(t, claudeSession(dir))
	a.subagents = newTTLCache[subagentsResponse](time.Hour)

	at := "2026-12-13T01:00:00.000Z"
	want := func(running, monitor, workflow, ended string) string {
		return fmt.Sprint([]bgCommand{
			{ID: "bsh1", Title: running, Kind: "shell", StartTS: at},
			{ID: "mon1", Title: monitor, Kind: "monitor", StartTS: at},
			{ID: "wf1", Title: workflow, Kind: "workflow", StartTS: at},
		}, []bgCommand{{ID: "bsh2", Title: ended, Kind: "shell", StartTS: at, Status: "done", EndTS: "2026-12-13T01:03:00.000Z"}})
	}
	whole, bare := want("title-command --flag", "title-description", "title-workflow", "title-ended"), want("", "", "", "")
	get := func(h http.Handler, req *http.Request) string {
		t.Helper()
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		var res subagentsResponse
		if err := json.Unmarshal(rec.Body.Bytes(), &res); err != nil || rec.Code != http.StatusOK {
			t.Fatalf("subagents = %d %s", rec.Code, rec.Body)
		}
		return fmt.Sprint(res.Commands, res.Ended)
	}
	newReq := func() *http.Request {
		return httptest.NewRequest(http.MethodGet, "/api/mux/panes/p1/agent/subagents", nil)
	}
	device := newReq()
	device = device.WithContext(withAuth(device.Context(), authInfo{Kind: authDevice, Role: roleView, DeviceID: "d"}))
	bridge := bridgeAuth(mux, http.NotFoundHandler())
	for _, c := range []struct {
		name string
		h    http.Handler
		req  *http.Request
		want string
	}{
		{"full", mux, newReq(), whole},
		{"view-only device", mux, device, bare},
		{"full after view-only", mux, newReq(), whole},
		{"view role over the bridge", bridge, withBridgeRole(onBridge(newReq()), "view"), bare},
		{"no role over the bridge", bridge, onBridge(newReq()), bare},
		{"full role over the bridge", bridge, withBridgeRole(onBridge(newReq()), "full"), whole},
	} {
		if got := get(c.h, c.req); got != c.want {
			t.Errorf("%s = %s\nwant %s", c.name, got, c.want)
		}
	}
}

// A long transcript is first read from its last agentTailMax bytes; the
// background commands started before those are still read, once, with
// their ends: one still runs, one ended before the tail, one in it. The
// ends of anything else there are not kept, and the queue rows there say
// nothing of how the tail writes them.
func TestSubagentCommandsBeforeTail(t *testing.T) {
	start := func(call, task, desc string) string {
		return `{"type":"assistant","timestamp":"2026-12-13T00:00:00Z","message":{"content":[{"type":"tool_use","id":"` + call + `","name":"Bash","input":{"command":"x","description":"` + desc + `"}}]}}` + "\n" +
			`{"type":"user","timestamp":"2026-12-13T00:00:01Z","message":{"content":[{"type":"tool_result","tool_use_id":"` + call + `"}]},"toolUseResult":{"backgroundTaskId":"` + task + `"}}` + "\n"
	}
	end := func(task, at string) string {
		return `{"type":"queue-operation","operation":"enqueue","timestamp":"` + at + `","content":"<task-notification><task-id>` + task + `</task-id><status>completed</status></task-notification>"}` + "\n"
	}
	filler := `{"type":"user","message":{"content":"` + strings.Repeat("x", 1000) + `"}}` + "\n"
	var b strings.Builder
	b.WriteString(start("toolu_1", "early1", "Serve the app"))
	b.WriteString(start("toolu_2", "early2", "Build once"))
	b.WriteString(start("toolu_3", "early3", "Watch the tests"))
	b.WriteString(end("early2", "2026-12-13T00:05:00Z"))
	b.WriteString(end("agentold", "2026-12-13T00:06:00Z"))
	for b.Len() < agentTailMax+64*1024 {
		b.WriteString(filler)
	}
	b.WriteString(end("early3", "2026-12-13T01:00:00Z"))
	dir := t.TempDir()
	writeTranscript(t, dir, testSessionID, b.String())
	mux, a := subagentsServer(t, claudeSession(dir))
	res, _ := getSubagents(t, mux)
	if len(res.Commands) != 1 || res.Commands[0].ID != "early1" || res.Commands[0].Title != "Serve the app" {
		t.Fatalf("running = %+v", res.Commands)
	}
	var ended []string
	for _, c := range res.Ended {
		ended = append(ended, c.ID+":"+c.EndTS)
	}
	if got := strings.Join(ended, " "); got != "early3:2026-12-13T01:00:00.000Z early2:2026-12-13T00:05:00.000Z" {
		t.Errorf("ended = %s", got)
	}
	ss := a.subagentState.session(testSessionID + "\x00" + dir)
	if _, ok := ss.ends["agentold"]; ok || ss.sawQueue != true {
		t.Errorf("ends = %v, sawQueue = %v", ss.ends, ss.sawQueue)
	}
}

// The overview's read keeps the ends of background commands, which name no
// subagent file.
func TestSubagentCommandEndsKept(t *testing.T) {
	dir, subs := subagentsFixture(t)
	path := filepath.Join(filepath.Dir(filepath.Dir(subs)), testSessionID+".jsonl")
	f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	fmt.Fprint(f, `{"type":"user","timestamp":"2026-10-13T10:06:00Z","message":{"content":[{"type":"tool_result","tool_use_id":"toolu_z"}]},"toolUseResult":{"backgroundTaskId":"bk1"}}`+"\n"+
		`{"type":"queue-operation","operation":"enqueue","timestamp":"2026-10-13T10:07:00Z","content":"<task-notification><task-id>bk1</task-id><status>completed</status></task-notification>"}`+"\n")
	f.Close()
	mux, a := subagentsServer(t, claudeSession(dir))
	if _, err := a.subagentState.lastWrite(testSessionID+"\x00"+dir, claudeSession(dir)); err != nil {
		t.Fatal(err)
	}
	if res, _ := getSubagents(t, mux); len(res.Commands) != 0 {
		t.Errorf("an ended command listed = %+v", res.Commands)
	}
}

// At most bgCommandsMax commands are kept, the newest; bgCommandsListed are
// sent, the newest, and a call not answered is forgotten past bgCallsMax.
func TestBgCommandsLimits(t *testing.T) {
	ss := &subagentSession{ends: map[string]subagentEnd{}}
	for i := range bgCommandsMax + 2 {
		ss.commands.add(bgCommand{ID: fmt.Sprintf("b%d", i)})
	}
	c := ss.commands
	if len(c.order) != bgCommandsMax || c.order[0] != "b2" || len(c.started) != bgCommandsMax {
		t.Errorf("kept %d from %s", len(c.order), c.order[0])
	}
	run := ss.runningCommands()
	if len(run) != bgCommandsListed || run[len(run)-1].ID != fmt.Sprintf("b%d", bgCommandsMax+1) {
		t.Errorf("listed %d, last %+v", len(run), run[len(run)-1])
	}
	// bgEndedListed ended ones are sent, the last to end first
	for i := range bgEndedListed + 2 {
		ss.ends[fmt.Sprintf("b%d", 100+i)] = subagentEnd{status: "completed", ts: fmt.Sprintf("2026-12-13T01:%02d:00.000Z", i)}
	}
	if ended := ss.endedCommands(); len(ended) != bgEndedListed || ended[0].ID != fmt.Sprintf("b%d", 100+bgEndedListed+1) {
		t.Errorf("ended %d, first %+v", len(ended), ended[0])
	}
	for i := range bgCallsMax + 1 {
		ss.addCommandRow([]byte(fmt.Sprintf(`{"type":"assistant","message":{"content":[{"type":"tool_use","id":"c%d","name":"Bash","input":{"command":"x"}}]}}`, i)))
	}
	if len(ss.commands.calls) != 1 {
		t.Errorf("calls = %d", len(ss.commands.calls))
	}
	// Not a row, no content, a block that is not a background call, a
	// system row: nothing
	ss.addCommandRow([]byte(`{`))
	ss.addCommandRow([]byte(`{"type":"assistant","message":{"content":[{"type":"text","text":"Bash"},{"type":"tool_use","id":"r1","name":"Read"}]}}`))
	ss.addCommandRow([]byte(`{"type":"system","message":{"content":[]},"toolUseResult":{"backgroundTaskId":"q1"}}`))
	ss.addCommandRow([]byte(`{"type":"user","message":{"content":"text"},"toolUseResult":{"backgroundTaskId":"q1"}}`))
	ss.addCommandRow([]byte(`{"type":"user","message":{"content":[]},"toolUseResult":"Error: no"}`))
	if _, ok := ss.commands.started["q1"]; ok {
		t.Error("a row without blocks started a command")
	}
	for _, line := range []string{
		`{"type":"user","toolUseResult":{"backgroundTaskId":"x"}}`,
		`{"type":"assistant","message":{"content":[{"type":"tool_use","name":"Monitor"}]}}`,
	} {
		if !bgCommandLine([]byte(line)) {
			t.Errorf("not picked: %s", line)
		}
	}
	if bgCommandLine([]byte(`{"type":"user","toolUseResult":{"stdout":""}}`)) || bgCommandLine([]byte(`{"type":"assistant","message":{"content":[{"type":"tool_use","name":"Read"}]}}`)) {
		t.Error("an unrelated row picked")
	}
}
