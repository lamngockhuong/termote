package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
	"unicode/utf16"
)

const historySearchPath = "/api/mux/panes/0/agent/history/search"

// claudeSaid is a transcript row of role ("user", "assistant") saying text.
func claudeSaid(role, uuid, text string) string {
	b, _ := json.Marshal(map[string]any{"type": role, "uuid": uuid, "timestamp": "2026-12-25T01:02:03Z",
		"message": map[string]any{"role": role, "content": []any{map[string]any{"type": "text", "text": text}}}})
	return string(b)
}

// claudeRan is a call of Bash and its result.
func claudeRan(id, command, output string) string {
	q := func(s string) string { b, _ := json.Marshal(s); return string(b) }
	return `{"type":"assistant","uuid":"c` + id + `","message":{"content":[{"type":"tool_use","id":"` + id + `","name":"Bash","input":{"command":` + q(command) + `}}]}}` + "\n" +
		`{"type":"user","uuid":"r` + id + `","message":{"content":[{"type":"tool_result","tool_use_id":"` + id + `","content":` + q(output) + `}]}}`
}

// lowerLimit sets one of the search's limits for the test.
func lowerLimit[T any](t *testing.T, p *T, v T) {
	t.Helper()
	old := *p
	*p = v
	t.Cleanup(func() { *p = old })
}

// historyQ is the query of a search for q, with more parameters in pairs.
func historyQ(q string, more ...string) string {
	v := url.Values{"q": {q}}
	for i := 0; i+1 < len(more); i += 2 {
		v.Set(more[i], more[i+1])
	}
	return "?" + v.Encode()
}

func searchHistoryRoute(t *testing.T, h http.Handler, query string) (int, historySearchResponse, map[string]any) {
	t.Helper()
	rec := serve(h, apiRequest("GET", historySearchPath+query, ""))
	var res historySearchResponse
	json.Unmarshal(rec.Body.Bytes(), &res)
	var raw map[string]any
	json.Unmarshal(rec.Body.Bytes(), &raw)
	return rec.Code, res, raw
}

func foundIDs(res historySearchResponse) []string {
	ids := []string{}
	for _, s := range res.Sessions {
		ids = append(ids, s.ID)
	}
	return ids
}

// marked is what a hit's ranges cover.
func marked(h historyHit) []string {
	u := utf16.Encode([]rune(h.Text))
	var out []string
	for _, r := range h.Ranges {
		out = append(out, string(utf16.Decode(u[r[0]:r[1]])))
	}
	return out
}

func TestHistorySearchRoute(t *testing.T) {
	fx := newHistoryFixture(t)
	gitInit(t, fx.root)
	now := time.Now()
	writeClaudeSession(t, fx.claude, fx.root, histID1, claudeRows(fx.root, "main", "first",
		claudeSaid("user", "u2", "Sửa LỖI đăng nhập\ngiúp tôi 😀 lỗi đăng nhập"),
		claudeRan("t1", "print ledger", "TOOL_OUTPUT only here"),
		claudeSaid("assistant", "a2", "Đã sửa lỗi **đăng nhập** trong [tài liệu](https://example.com/hidden) này")), now.Add(-time.Minute))
	writeHistoryRollout(t, fx.codex, histID2, fx.root, "codex lỗi đăng nhập", now)
	// Another directory's session is never searched.
	writeClaudeSession(t, fx.claude, fx.root, histID3, claudeRows("/somewhere/else", "main", "lỗi đăng nhập"), now)
	h := historyServer(t, fx, newHistoryMux(t, fx.root))

	code, res, raw := searchHistoryRoute(t, h, historyQ("lỗi đăng nhập"))
	if code != 200 || !slices.Equal(foundIDs(res), []string{histID2, histID1}) || res.Searched != 2 || res.Next != "" || res.TitlesOnly != nil {
		t.Fatalf("search = %d %v", code, raw)
	}
	s := res.Sessions[1]
	if s.Matches != 2 || len(s.Hits) != 2 || s.Hits[0].Role != "assistant" || s.Hits[1].Role != "user" || s.Hits[1].TS != "2026-12-25T01:02:03Z" {
		t.Fatalf("hits = %+v", s)
	}
	if got := marked(s.Hits[1]); !slices.Equal(got, []string{"LỖI đăng nhập", "lỗi đăng nhập"}) {
		t.Errorf("marked = %q in %q", got, s.Hits[1].Text)
	}
	if got := s.Hits[0].Text; got != "Đã sửa lỗi đăng nhập trong tài liệu này" {
		t.Errorf("a phrase across marks = %q", got)
	}
	if strings.Contains(fmt.Sprint(raw), fx.root) || strings.Contains(fmt.Sprint(raw), fx.claude) || strings.Contains(fmt.Sprint(raw), fx.codex) {
		t.Errorf("an absolute path was sent: %v", raw)
	}
	for q, want := range map[string][]string{
		historyQ("LỖI đăng", "case", "1"):      {histID1},
		historyQ("lỗi đăng", "agent", "codex"): {histID2},
		historyQ("TOOL_OUTPUT"):                {},
		historyQ("print ledger"):               {},
		historyQ("example.com/hidden"):         {histID1}, // one word: as written
		historyQ("tài liệu này"):               {histID1},
		historyQ("no such words"):              {},
	} {
		if code, res, _ := searchHistoryRoute(t, h, q); code != 200 || !slices.Equal(foundIDs(res), want) {
			t.Errorf("%s = %d %v, want %v", q, code, foundIDs(res), want)
		}
	}
	if _, res, _ := searchHistoryRoute(t, h, historyQ("main")); len(res.Sessions) != 1 || res.Sessions[0].Matches != 0 || res.Sessions[0].Hits == nil {
		t.Errorf("found by its branch = %+v", res.Sessions)
	}
	for q, want := range map[string]string{
		"":                                 "invalid_request",
		historyQ("a"):                      "invalid_request",
		historyQ(" a "):                    "invalid_request",
		historyQ(strings.Repeat("x", 257)): "invalid_request",
		historyQ("ab", "agent", "gemini"):  "invalid_request",
		historyQ("ab", "cursor", "junk"):   "invalid_request",
		historyQ("ab", "cursor", encodeHistoryCursor(historyCursor{})):             "invalid_request",
		historyQ("ab", "cursor", encodeSearchCursor(historyCursor{}, "another's")): "invalid_request",
		historyQ("ab\xff"): "invalid_regex",
	} {
		if code, _, raw := searchHistoryRoute(t, h, q); code != 400 || raw["code"] != want {
			t.Errorf("%q = %d %v, want %s", q, code, raw, want)
		}
	}
	req := apiRequest("GET", historySearchPath+historyQ("first"), "")
	req.Header.Set("Sec-Fetch-Site", "cross-site")
	if rec := serve(h, req); rec.Code != 403 {
		t.Errorf("cross-site = %d", rec.Code)
	}
	if rec := serve(h, apiRequest("POST", historySearchPath, "{}")); rec.Code != 405 {
		t.Errorf("POST = %d", rec.Code)
	}
	if rec := serve(h, apiRequest("GET", historySearchPath+historyQ("first"), "")); rec.Header().Get("Cache-Control") != "no-store" {
		t.Errorf("Cache-Control = %q", rec.Header().Get("Cache-Control"))
	}
	if code, _, _ := searchHistoryRoute(t, historyServer(t, fx, &fakeLocator{}), historyQ("first")); code != http.StatusNotImplemented {
		t.Errorf("no files = %d", code)
	}
}

// A view-only client is refused in a repo whose history it may list, here and
// through another Termote, before anything else is looked at.
func TestHistorySearchViewOnly(t *testing.T) {
	fx := newHistoryFixture(t)
	gitInit(t, fx.root)
	writeClaudeSession(t, fx.claude, fx.root, histID1, claudeRows(fx.root, "main", "first"), time.Now())
	h := historyServer(t, fx, newHistoryMux(t, fx.root))
	assertViewOnly(t, "search", serve(h, viewRequest("GET", historySearchPath+historyQ("first"), "")))
	assertViewOnly(t, "bad search", serve(h, viewRequest("GET", historySearchPath, "")))

	if !machineRouteRe.MatchString("panes/0/agent/history/search") {
		t.Fatal("not forwarded to a machine")
	}
	bridge, err := newServeHandler(testConfig(t), newHistoryMux(t, fx.root))
	if err != nil {
		t.Fatal(err)
	}
	ask := func(role string) *http.Request {
		return withBridgeRole(onBridge(apiRequest("GET", historySearchPath+historyQ("first"), "")), role)
	}
	assertViewOnly(t, "over the bridge", serve(bridge, ask("view")))
	if rec := serve(bridge, ask("full")); rec.Code != 200 || !strings.Contains(rec.Body.String(), histID1) {
		t.Errorf("full over the bridge = %d %s", rec.Code, rec.Body)
	}
}

func TestHistorySearchOpencodeByTitle(t *testing.T) {
	fx := newOpencodeHistoryFixture(t)
	code, res, _ := searchHistoryRoute(t, fx.h, historyQ("the LOGIN"))
	if code != 200 || !slices.Contains(foundIDs(res), "sesRoot") || !slices.Equal(res.TitlesOnly, []string{"opencode"}) {
		t.Errorf("by title = %d %+v", code, res)
	}
	if _, res, _ := searchHistoryRoute(t, fx.h, historyQ("login", "agent", "claude")); res.TitlesOnly != nil {
		t.Errorf("Claude Code only = %+v", res)
	}
}

func TestHistorySearchBusyAndGone(t *testing.T) {
	fx := newHistoryFixture(t)
	writeClaudeSession(t, fx.claude, fx.root, histID1, claudeRows(fx.root, "main", "first"), time.Now())
	m := newHistoryMux(t, fx.root)
	mux := http.NewServeMux()
	a := registerMuxRoutes(mux, m, newStreamTokenStore(), nil, nil)
	f := registerFilesRoutes(mux, m, parseAllowedHosts("", false), nil)
	a.registerCommandsRoute(mux, f, parseAllowedHosts("", false))
	h := a.history
	h.dirs = func() historyDirs { return historyDirs{claude: fx.claude, codex: fx.codex} }

	lowerLimit(t, &historySearchWait, time.Millisecond)
	h.searching <- struct{}{}
	rec := serve(mux, apiRequest("GET", historySearchPath+historyQ("first"), ""))
	<-h.searching
	if rec.Code != http.StatusTooManyRequests || !strings.Contains(rec.Body.String(), `"busy"`) {
		t.Errorf("a second search = %d %s", rec.Code, rec.Body)
	}

	// The client leaves while the search runs: no reply, the slot is free.
	gone, leave := context.WithCancel(t.Context())
	h.dirs = func() historyDirs { leave(); return historyDirs{claude: fx.claude, codex: fx.codex} }
	rec = serve(mux, apiRequest("GET", historySearchPath+historyQ("first"), "").WithContext(gone))
	if rec.Body.Len() != 0 || len(h.searching) != 0 {
		t.Errorf("client gone = %s, slots %d", rec.Body, len(h.searching))
	}
}

// searchAll runs v to its end, one reply after another.
func searchAll(t *testing.T, fx *historyFixture, v url.Values) (ids []string, replies int) {
	t.Helper()
	a := &agentAPI{history: fx.h}
	for {
		in, err := parseHistoryQuery(v)
		if err != nil {
			t.Fatal(err)
		}
		res := a.searchHistory(t.Context(), fx.h.scan(fx.root), in)
		ids = append(ids, foundIDs(res)...)
		if replies++; res.Next == "" {
			return ids, replies
		}
		if replies > 500 {
			t.Fatal("the search does not end")
		}
		v.Set("cursor", res.Next)
	}
}

func TestHistorySearchGoesOn(t *testing.T) {
	fx := newHistoryFixture(t)
	now := time.Now().Truncate(time.Second)
	var want []string
	for i := range 5 {
		id := fmt.Sprintf("aaaaaaaa-0000-4000-8000-00000000001%d", i)
		writeClaudeSession(t, fx.claude, fx.root, id, claudeRows(fx.root, "main", "needle", claudeSaid("user", "u2", strings.Repeat("filler ", 40))), now.Add(-time.Duration(i)*time.Minute))
		want = append(want, id)
	}
	lowerLimit(t, &historySearchSessions, 2)
	if ids, n := searchAll(t, fx, url.Values{"q": {"needle"}}); !slices.Equal(ids, want) || n != 3 {
		t.Errorf("two a reply = %v in %d", ids, n)
	}
	// Out of time at once, a few bytes at a time: a session longer than one
	// reply gets through is still read to its end, and each found once.
	fx.h.texts.drop()
	lowerLimit(t, &historySearchTime, 0)
	lowerLimit(t, &historyTextChunk, 16)
	lowerLimit(t, &historyTextMax, 1)
	ids, n := searchAll(t, fx, url.Values{"q": {"needle"}})
	if !slices.Equal(ids, want) || n <= 5 {
		t.Errorf("no time = %v in %d", ids, n)
	}
	if len(fx.h.texts.texts) != 1 {
		t.Errorf("%d texts kept past the limit", len(fx.h.texts.texts))
	}
}

// Past the limit the least recently searched go, no more than needed.
func TestHistoryTextsTrim(t *testing.T) {
	x := newHistoryTexts()
	for _, k := range []string{"a", "b", "c"} {
		x.take(k).cost = 10
	}
	x.take("a")
	lowerLimit(t, &historyTextMax, 20)
	x.trim()
	if x.texts["a"] == nil || x.texts["b"] != nil || x.texts["c"] == nil {
		t.Errorf("kept %v", x.texts)
	}
}

func readWords(t *testing.T, fx *historyFixture, id string, updated time.Time) *historyText {
	t.Helper()
	p := filepath.Join(fx.claude, "projects", claudeProjectName(fx.root), id+".jsonl")
	text, whole := fx.h.texts.read(t.Context(), t.Context(), AgentSession{Agent: "claude", ID: id, ClaudeDir: fx.claude, Transcript: p}, updated)
	if !whole {
		t.Fatal("not read whole")
	}
	return text
}

func said(text *historyText) []string {
	var out []string
	for _, m := range text.messages {
		out = append(out, m.text)
	}
	return out
}

func TestHistoryTextsFollowTheFile(t *testing.T) {
	fx := newHistoryFixture(t)
	now := time.Now().Truncate(time.Second)
	body := claudeRows(fx.root, "main", "one")
	p := writeClaudeSession(t, fx.claude, fx.root, histID1, body+`{"type":"user","uuid":"half`, now)
	first := readWords(t, fx, histID1, now)
	if !slices.Equal(said(first), []string{"one", "ok"}) || first.next != int64(len(body)) {
		t.Fatalf("read = %q to %d", said(first), first.next)
	}
	if again := readWords(t, fx, histID1, now); again != first || len(again.messages) != 2 {
		t.Error("an unchanged file was read again")
	}
	// Grown: the line cut short is read once it is whole, and what was read
	// is kept (one message is changed here, to see that it is).
	first.messages[0].text = "kept"
	grown := body + claudeSaid("user", "u9", "half no more") + "\n"
	writeFile(t, p, grown)
	if got := said(readWords(t, fx, histID1, now.Add(time.Second))); !slices.Equal(got, []string{"kept", "ok", "half no more"}) {
		t.Errorf("grown = %q", got)
	}
	// The same size at another time, a longer file with another start, a
	// shorter one: read from the start.
	for i, b := range []string{
		strings.Replace(grown, `"one"`, `"two"`, 1),
		claudeRows(fx.root, "main", "two", claudeSaid("user", "u3", strings.Repeat("longer ", 100))),
		claudeRows(fx.root, "main", "two"),
	} {
		writeFile(t, p, b)
		if got := said(readWords(t, fx, histID1, now.Add(time.Duration(2+i)*time.Second))); got[0] != "two" {
			t.Errorf("replaced %d = %q", i, got)
		}
	}
	if _, ok := historyTailSum(strings.NewReader("short"), 100); ok {
		t.Error("a tail past the end")
	}
	// Another file than the one found, gone since, or of an agent without a
	// reader: no words.
	rollout := writeHistoryRollout(t, fx.codex, histID2, fx.root, "codex", now)
	real, _ := filepath.EvalSymlinks(p)
	os.Remove(p)
	for _, s := range []AgentSession{
		{Agent: "claude", ID: histID1, ClaudeDir: fx.claude, Transcript: p},
		{Agent: "codex", ID: histID1, CodexHome: fx.codex, Rollout: real},
		{Agent: "codex", ID: histID2, CodexHome: fx.codex, Rollout: rollout, RolloutID: "another"},
		{Agent: "other", ID: histID1},
	} {
		if text, whole := fx.h.texts.read(t.Context(), t.Context(), s, now); !whole || len(text.messages) != 0 {
			t.Errorf("%s = %+v", s.Agent, text)
		}
	}
}

// Only what the user and the agent said is kept, cleaned of what does not
// show.
func TestHistoryTextWords(t *testing.T) {
	fx := newHistoryFixture(t)
	now := time.Now()
	writeClaudeSession(t, fx.claude, fx.root, histID1, claudeRows(fx.root, "main", "one",
		`{"type":"assistant","uuid":"t","message":{"content":[{"type":"thinking","thinking":"a thought"}]}}`,
		`{"type":"user","uuid":"n","message":{"content":"<local-command-stdout>printed</local-command-stdout>"}}`,
		`{"type":"user","uuid":"s","isCompactSummary":true,"message":{"content":"a summary"}}`,
		claudeRan("t1", "ls", "listed"),
		claudeSaid("user", "u3", "a\u200b\tb\x07"),
		claudeSaid("user", "u4", "big "+strings.Repeat("x", agentMaxLine))), now)
	text := readWords(t, fx, histID1, now)
	got := said(text)
	if len(got) != 4 || got[0] != "one" || got[1] != "ok" || got[2] != "a b" || !strings.HasPrefix(got[3], "big x") || len(got[3]) > claudeMaxText+8 {
		t.Errorf("words = %d %.80q", len(got), got)
	}
	n := len(text.offs)
	text.add([]TranscriptEntry{{Role: "note", off: 1}})
	if len(text.offs) != n {
		t.Error("offsets out of order")
	}
}

func TestHistoryTextsIdle(t *testing.T) {
	x := newHistoryTexts()
	x.take("a")
	x.end(time.Hour)
	x.begin()
	if x.idle.Stop() {
		t.Error("the texts could go during a search")
	}
	x.end(time.Millisecond)
	for range 500 {
		x.mu.Lock()
		n := len(x.texts)
		x.mu.Unlock()
		if n == 0 {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Error("the texts stayed")
}

// The place a hit opens at shows it, whatever follows it.
func TestHistorySearchOpens(t *testing.T) {
	fx := newHistoryFixture(t)
	gitInit(t, fx.root)
	rows := []string{claudeSaid("user", "early", "the needle")}
	for i := range 150 {
		rows = append(rows, claudeRan(fmt.Sprint(i), "ls", "out"))
	}
	rows = append(rows, claudeSaid("user", "late", "a needle too"))
	writeClaudeSession(t, fx.claude, fx.root, histID1, claudeRows(fx.root, "main", "first", rows...), time.Now())
	h := historyServer(t, fx, newHistoryMux(t, fx.root))
	_, res, _ := searchHistoryRoute(t, h, historyQ("needle"))
	if len(res.Sessions) != 1 || len(res.Sessions[0].Hits) != 2 {
		t.Fatalf("found = %+v", res)
	}
	late, early := res.Sessions[0].Hits[0], res.Sessions[0].Hits[1]
	if late.ID != "late" || early.ID != "early" {
		t.Errorf("ids = %q %q", late.ID, early.ID)
	}
	if late.Open != "" || early.Open == "" {
		t.Fatalf("open = %q %q", late.Open, early.Open)
	}
	rec := serve(h, apiRequest("GET", "/api/mux/panes/0/agent/history/"+histID1+"/transcript?agent=claude&before="+url.QueryEscape(early.Open), ""))
	var page transcriptResponse
	json.Unmarshal(rec.Body.Bytes(), &page)
	at := slices.IndexFunc(page.Entries, func(e TranscriptEntry) bool { return e.ID == "early" })
	// A call and its result are one entry once folded
	if rec.Code != 200 || page.Reset || at < 0 || len(page.Entries)-at < historyOpenAfter/2 {
		t.Errorf("opened = %d reset %v, the match at %d of %d", rec.Code, page.Reset, at, len(page.Entries))
	}
}

// Of many matches in a session the newest are sent, all are counted.
func TestHistorySearchCapsHits(t *testing.T) {
	text := &historyText{}
	for i := range 5 {
		text.add([]TranscriptEntry{{Role: "user", off: int64(i), Parts: []TranscriptPart{{Kind: "text", Text: fmt.Sprintf("needle %d", i)}}}})
	}
	in, err := parseHistoryQuery(url.Values{"q": {"needle"}})
	if err != nil {
		t.Fatal(err)
	}
	n, hits := text.search(in, histID1)
	if n != 5 || len(hits) != historySearchHits || hits[0].Text != "needle 4" {
		t.Errorf("search = %d %+v", n, hits)
	}
}

func TestHistoryOpenAt(t *testing.T) {
	far := int64(historyOpenBytes)
	many := make([]int64, 80)
	for i := range many {
		many[i] = int64(i) * 10
	}
	for name, tc := range map[string]struct {
		offs     []int64
		size, of int64
		at       int64
		ok       bool
	}{
		"near the end":          {[]int64{0, 10, 20}, 30, 0, 0, false},
		"many after":            {many, 800, 100, 100 + 10*(historyOpenAfter+1), true},
		"the end is far":        {[]int64{0, 10, far + 20}, far + 30, 0, 10, true},
		"the next is far":       {[]int64{0, far + 20}, far + 30, 0, far + 20, true},
		"the last, a long line": {[]int64{0, 10}, far + 30, 10, far + 25, true},
	} {
		text := historyText{offs: tc.offs, size: tc.size, next: tc.size - 5}
		if at, ok := text.openAt(tc.of); at != tc.at || ok != tc.ok {
			t.Errorf("%s = %d %v, want %d %v", name, at, ok, tc.at, tc.ok)
		}
	}
}

// A Codex fork's conversation starts with its parent's: both are searched,
// and a hit's place is one in the whole of it.
func TestHistorySearchCodexFork(t *testing.T) {
	resetCodexForks(t)
	fx := newHistoryFixture(t)
	const parent, fork = "aaaaaaaa-0000-7000-8000-00000000000a", "aaaaaaaa-0000-7000-8000-00000000000b"
	row := func(ts, id, from string) string {
		cwd, _ := json.Marshal(fx.root)
		return strings.Replace(codexMetaRow(ts, id, "user", from), `"/work"`, string(cwd), 1)
	}
	writeRolloutOn(t, fx.codex, "2026/08/10", parent,
		row("2026-08-10T08:00:00.000Z", parent, "")+codexSaid("2026-08-10T08:01:00.000Z", "needle before")+codexSaid("2026-08-10T10:00:00.000Z", "needle elsewhere"))
	writeRolloutOn(t, fx.codex, "2026/08/11", fork,
		row("2026-08-10T09:00:00.000Z", fork, parent)+codexSaid("2026-08-11T08:01:00.000Z", "needle after"))
	in, err := parseHistoryQuery(url.Values{"q": {"needle"}})
	if err != nil {
		t.Fatal(err)
	}
	res := (&agentAPI{history: fx.h}).searchHistory(t.Context(), fx.h.scan(fx.root), in)
	for _, s := range res.Sessions {
		var got []string
		for _, h := range s.Hits {
			got = append(got, h.Text)
		}
		want := map[string][]string{parent: {"needle elsewhere", "needle before"}, fork: {"needle after", "needle before"}}[s.ID]
		if !slices.Equal(got, want) {
			t.Errorf("%s = %q, want %q", s.ID, got, want)
		}
	}
	if len(res.Sessions) != 2 {
		t.Errorf("found %v", foundIDs(res))
	}
}

func TestWithoutMarks(t *testing.T) {
	for in, want := range map[string]string{
		"Call `foo_bar` is **next**, snake_case _too_": "Call foo_bar is next, snake_case too",
		"``a ` b`` and `a * b`":                        "a ` b and a * b",
		"so 2 * 3 is ~~five~~ six ~ `odd":              "so 2 * 3 is five six ~ odd",
		"see [the `docs`](https://a.test/x) arr[0]":    "see the docs arr[0]",
		"__đậm__ và *":                                 "đậm và *",
	} {
		if got := withoutMarks(in); got != want {
			t.Errorf("%q = %q, want %q", in, got, want)
		}
	}
	find := func(role, q, text string) string {
		in, err := parseHistoryQuery(url.Values{"q": {q}})
		if err != nil {
			t.Fatal(err)
		}
		read, at := in.find(role, text)
		if at == nil {
			return ""
		}
		return read[at[0]:at[1]]
	}
	if got := find("assistant", "foo_bar is next", "Call `foo_bar` is **next**"); got != "foo_bar is next" {
		t.Errorf("a phrase with a mark = %q", got)
	}
	if got := find("assistant", "is **next**", "Call `foo_bar` is **next**"); got != "is **next**" {
		t.Errorf("a phrase as written = %q", got)
	}
	if got := find("assistant", "alpha beta", "alpha [](/x) beta"); got != "alpha beta" {
		t.Errorf("a phrase across an empty link = %q", got)
	}
	// The user's own words are drawn as written
	if got := find("user", "foo_bar is next", "Call `foo_bar` is **next**"); got != "" {
		t.Errorf("a phrase across the user's marks = %q", got)
	}
}

// A run of blanks is one, in what was said and in what is looked for.
func TestHistorySearchBlanks(t *testing.T) {
	text := &historyText{}
	text.add([]TranscriptEntry{{ID: "a", Role: "user", Parts: []TranscriptPart{{Kind: "text", Text: "run git  status\n\n\tnow\u200b"}}}})
	for _, q := range []string{"git status now", " git \t status "} {
		in, err := parseHistoryQuery(url.Values{"q": {q}})
		if err != nil {
			t.Fatal(err)
		}
		n, hits := text.search(in, histID1)
		if n != 1 || hits[0].Text != "run git status now" || marked(hits[0])[0] != strings.Join(strings.Fields(q), " ") {
			t.Errorf("%q = %d %+v", q, n, hits)
		}
	}
}

func TestFoldCase(t *testing.T) {
	for _, p := range [][2]string{{"Lỗi Đăng", "LỖI đĂNG"}, {"task", "TA\u017f\u212a"}, {"σς", "ΣΣ"}} {
		if foldCase(p[0]) != foldCase(p[1]) {
			t.Errorf("%q and %q fold apart", p[0], p[1])
		}
	}
	if foldCase("a1é") == foldCase("a1e") {
		t.Error("accents are not case")
	}
}
