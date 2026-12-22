package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"
)

const claudeFixture = "testdata/claude/transcript-2.1.285.jsonl"

func parseFixture(t *testing.T) ([]TranscriptEntry, int64, []byte) {
	t.Helper()
	b, err := os.ReadFile(claudeFixture)
	if err != nil {
		t.Fatal(err)
	}
	entries, end := claudeJournal{}.Parse(bytes.NewReader(b), 0)
	return foldToolResults(entries), end, b
}

func TestClaudeParseFixture(t *testing.T) {
	entries, end, raw := parseFixture(t)
	// The last line has no '\n' yet: it is not consumed.
	if want := int64(bytes.LastIndexByte(raw, '\n') + 1); end != want {
		t.Errorf("end = %d, want %d (after the last complete line)", end, want)
	}
	type want struct {
		role  string
		parts string // kind[:text] per part, joined by '|'
	}
	describe := func(e TranscriptEntry) want {
		var ps []string
		for _, p := range e.Parts {
			s := p.Kind
			switch {
			case p.Kind == "tool":
				s += ":" + p.Tool + "(" + p.Input + ")=" + p.Result
				if p.IsError {
					s += "!"
				}
				if p.Orphan {
					s += "~orphan"
				}
			case p.Text != "":
				s += ":" + p.Text
			}
			ps = append(ps, s)
		}
		return want{e.Role, strings.Join(ps, "|")}
	}
	wants := []want{
		{"user", "text:Fix the build please"},
		{"user", "text:/model opus"},
		{"note", "text:Set model to opus"},
		{"note", "text:Agent finished"},
		{"user", "text:What is in this screenshot?|image"},
		{"assistant", "thinking:Let me look."},
		{"assistant", "text:Running the tests.|tool:Bash(npm test -- --run)=1 failed!"},
		{"user", "tool:result()=older call output~orphan"},
		{"summary", "text:This session is being continued. Summary: fixed build."},
		{"assistant", "tool:Grep(TODO)="},
		{"assistant", "text:Done."},
	}
	if len(entries) != len(wants) {
		for _, e := range entries {
			t.Logf("%+v", describe(e))
		}
		t.Fatalf("got %d entries, want %d", len(entries), len(wants))
	}
	for i, w := range wants {
		if got := describe(entries[i]); got != w {
			t.Errorf("entry %d = %+v, want %+v", i, got, w)
		}
	}
	if entries[0].ID != "00000000-0000-4000-8000-000000000001" || entries[0].TS != "2026-10-01T00:00:01Z" {
		t.Errorf("entry 0 id/ts = %q %q", entries[0].ID, entries[0].TS)
	}
	// The tool result folded onto its call keeps the call's id.
	if p := entries[6].Parts[1]; p.ToolID != "toolu_1" {
		t.Errorf("tool id = %q", p.ToolID)
	}
	if p := entries[7].Parts[0]; p.ToolID != "toolu_gone" {
		t.Errorf("orphan tool id = %q", p.ToolID)
	}
	// Nothing of an image's base64 reaches the reply.
	out, _ := json.Marshal(entries)
	if bytes.Contains(out, []byte("AAAA")) || bytes.Contains(out, []byte("BBBB")) {
		t.Error("image data leaked into the entries")
	}
}

func TestClaudeParseStartOffsetAndOffsets(t *testing.T) {
	_, _, raw := parseFixture(t)
	// Start at the line of entry "Running the tests.": its result folds in,
	// and offsets count from the given start.
	i := bytes.Index(raw, []byte(`{"type": "assistant", "uuid": "00000000-0000-4000-8000-000000000009"`))
	if i < 0 {
		t.Fatal("fixture line not found")
	}
	entries, _ := claudeJournal{}.Parse(bytes.NewReader(raw[i:]), int64(i))
	entries = foldToolResults(entries)
	if len(entries) == 0 || entries[0].off != int64(i) {
		t.Fatalf("first entry off = %v, want %d", entries, i)
	}
	if entries[0].Parts[1].Result != "1 failed" {
		t.Errorf("result not folded: %+v", entries[0].Parts[1])
	}
}

func TestClaudeParseResultInLaterRead(t *testing.T) {
	use := `{"type":"assistant","uuid":"a","message":{"content":[{"type":"tool_use","id":"t9","name":"Read","input":{"file_path":"/x/y.go"}}]}}` + "\n"
	res := `{"type":"user","uuid":"b","message":{"content":[{"type":"tool_result","tool_use_id":"t9","content":"package main"}]}}` + "\n"
	both, _ := claudeJournal{}.Parse(strings.NewReader(use+res), 0)
	if f := foldToolResults(both); len(f) != 1 || f[0].Parts[0].Result != "package main" || f[0].Parts[0].Orphan {
		t.Fatalf("folded = %+v", f)
	}
	if both[1].Parts[0].Result != "package main" || !both[1].Parts[0].Orphan || both[0].Parts[0].Result != "" {
		t.Fatal("foldToolResults changed its input")
	}
	first, _ := claudeJournal{}.Parse(strings.NewReader(use), 0)
	if len(first) != 1 || first[0].Parts[0].Input != "/x/y.go" || first[0].Parts[0].Result != "" {
		t.Fatalf("first read = %+v", first)
	}
	// The next poll only has the result: an orphan the client attaches by id.
	second, _ := claudeJournal{}.Parse(strings.NewReader(res), int64(len(use)))
	if len(second) != 1 || !second[0].Parts[0].Orphan || second[0].Parts[0].ToolID != "t9" {
		t.Fatalf("second read = %+v", second)
	}
}

func TestClaudeParseArtifactRef(t *testing.T) {
	use := `{"type":"assistant","uuid":"a","message":{"content":[{"type":"tool_use","id":"t1","name":"Artifact","input":{"file_path":"/tmp/s/scratchpad/design/a.html"}}]}}` + "\n"
	row := func(tur string) string {
		return `{"type":"user","uuid":"b","message":{"content":[{"type":"tool_result","tool_use_id":"t1","content":"Updated the Artifact"}]},"toolUseResult":` + tur + `}` + "\n"
	}
	cases := []struct {
		name, tur string
		want      *ArtifactRef
	}{
		{"updated", `{"url":"https://claude.ai/artifact/Hrrhu_d-7","updated":true,"seq":7}`,
			&ArtifactRef{URL: "https://claude.ai/artifact/Hrrhu_d-7", Action: "updated", Version: 7}},
		{"first publish", `{"url":"https://claude.ai/code/artifact/0b1c-2d","updated":false,"seq":1}`,
			&ArtifactRef{URL: "https://claude.ai/code/artifact/0b1c-2d", Action: "created", Version: 1}},
		{"from a type", `{"created_from_type":true,"url":"https://claude.ai/artifact/X1","version":"1795-c89a"}`,
			&ArtifactRef{URL: "https://claude.ai/artifact/X1", Action: "created"}},
		// A read or a quickstart has no publish record
		{"quickstart", `{"quickstart":{"intent":"design"}}`, nil},
		{"no action", `{"url":"https://claude.ai/artifact/X1"}`, nil},
		// Only a claude.ai Artifact page is linked
		{"other host", `{"url":"https://evil.example/artifact/X1","updated":true}`, nil},
		{"lookalike host", `{"url":"https://claude.ai.evil.example/artifact/X1","updated":true}`, nil},
		{"extra path", `{"url":"https://claude.ai/artifact/X1/../../x","updated":true}`, nil},
		{"javascript", `{"url":"javascript:alert(1)","updated":true}`, nil},
		{"string record", `"Error: refused"`, nil},
	}
	for _, c := range cases {
		entries, _ := claudeJournal{}.Parse(strings.NewReader(use+row(c.tur)), 0)
		f := foldToolResults(entries)
		if len(f) != 1 {
			t.Fatalf("%s: folded = %+v", c.name, f)
		}
		if got := f[0].Parts[0].Artifact; !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: artifact = %+v, want %+v", c.name, got, c.want)
		}
	}
	// A failed call links nothing, nor a row of several results, whose
	// record names only one of them
	failed := `{"type":"user","uuid":"b","message":{"content":[{"type":"tool_result","tool_use_id":"t1","is_error":true,"content":"x"}]},"toolUseResult":{"url":"https://claude.ai/artifact/X1","updated":true}}` + "\n"
	two := `{"type":"user","uuid":"b","message":{"content":[{"type":"tool_result","tool_use_id":"t1","content":"x"},{"type":"tool_result","tool_use_id":"t2","content":"y"}]},"toolUseResult":{"url":"https://claude.ai/artifact/X1","updated":true}}` + "\n"
	for name, res := range map[string]string{"failed": failed, "two results": two} {
		entries, _ := claudeJournal{}.Parse(strings.NewReader(use+res), 0)
		for _, e := range entries {
			for _, p := range e.Parts {
				if p.Artifact != nil {
					t.Errorf("%s: artifact = %+v, want none", name, p.Artifact)
				}
			}
		}
	}
	// A result read alone keeps it, for the client to attach by id
	alone, _ := claudeJournal{}.Parse(strings.NewReader(row(`{"url":"https://claude.ai/artifact/X1","updated":true,"seq":2}`)), 0)
	if len(alone) != 1 || !alone[0].Parts[0].Orphan || alone[0].Parts[0].Artifact == nil {
		t.Fatalf("orphan = %+v", alone)
	}
}

func TestClaudeParseKeepsImagesOfALongLine(t *testing.T) {
	// Claude Code writes each image's base64 into the message's row, so four
	// photos make a line far past agentMaxLine.
	img := map[string]any{"type": "image", "source": map[string]any{
		"type": "base64", "media_type": "image/png", "data": strings.Repeat("QUJD", 1<<18),
	}}
	line, _ := json.Marshal(map[string]any{"type": "user", "uuid": "u4", "message": map[string]any{
		"content": []any{img, img, img, img, map[string]any{"type": "text", "text": "four images"}},
	}})
	if len(line) <= agentMaxLine {
		t.Fatalf("line is %d bytes, want past agentMaxLine", len(line))
	}
	entries, end := claudeJournal{}.Parse(bytes.NewReader(append(line, '\n')), 0)
	if end != int64(len(line)+1) || len(entries) != 1 {
		t.Fatalf("end = %d, entries = %+v", end, entries)
	}
	e := entries[0]
	if e.ID != "u4" || e.Role != "user" || len(e.Parts) != 5 {
		t.Fatalf("entry = %+v", e)
	}
	for _, p := range e.Parts[:4] {
		if p.Kind != "image" {
			t.Errorf("part = %+v, want image", p)
		}
	}
	if e.Parts[4].Text != "four images" {
		t.Errorf("text = %+v", e.Parts[4])
	}
}

func TestLongLineClipperCutsOnlyWholeEscapes(t *testing.T) {
	// A string of escapes cut anywhere must still decode, and decode past
	// claudeMaxText so the text is reported clipped.
	for _, unit := range []string{`\u00e9`, `\"`, "é", `\uD83D\uDE00`} {
		text := strings.Repeat(unit, 3*longLineKeep/len(unit))
		line := []byte(`{"type":"assistant","uuid":"a","message":{"content":[{"type":"text","text":"` + text + `"}]}}` + "\n")
		var c longLineClipper
		for i := 0; i < len(line); i += 4096 {
			c.write(line[i:min(i+4096, len(line))])
		}
		e, ok := parseClaudeRow(c.out, 0)
		if c.overflow || !ok || !e.Parts[0].Clipped {
			t.Errorf("%s: overflow=%v ok=%v entry=%+v", unit, c.overflow, ok, e)
		}
	}
}

func TestLongLineClipperOverflow(t *testing.T) {
	// Short strings are never cut, so a line of many still does not fit.
	var b strings.Builder
	b.WriteString(`{"type":"user","uuid":"m","message":{"content":[`)
	for b.Len() < agentMaxLine+1024 {
		b.WriteString(`{"type":"text","text":"x"},`)
	}
	b.WriteString(`{"type":"text","text":"x"}]}}` + "\n")
	entries, _ := claudeJournal{}.Parse(strings.NewReader(b.String()), 0)
	if len(entries) != 1 || entries[0].Role != "note" || !entries[0].Parts[0].Clipped {
		t.Fatalf("entries = %+v", entries)
	}
}

func TestClaudeParseClipsLongLineWithoutHoldingIt(t *testing.T) {
	head := `{"type":"user","uuid":"u1","message":{"content":"hi"}}` + "\n"
	long := `{"type":"user","uuid":"big","message":{"content":"` + strings.Repeat("x", 3<<20) + `"}}` + "\n"
	tail := `{"type":"assistant","uuid":"a1","message":{"content":[{"type":"text","text":"after"}]}}` + "\n"
	data := []byte(head + long + tail)

	// Warm the reader pool so its buffer is not counted.
	claudeJournal{}.Parse(strings.NewReader(head), 0)
	var before, after runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&before)
	entries, end := claudeJournal{}.Parse(bytes.NewReader(data), 0)
	runtime.ReadMemStats(&after)

	if end != int64(len(data)) {
		t.Errorf("end = %d, want %d", end, len(data))
	}
	if len(entries) != 3 || entries[1].ID != "big" || entries[1].Role != "user" || !entries[1].Parts[0].Clipped || entries[1].off != int64(len(head)) {
		t.Fatalf("entries = %+v", entries)
	}
	if entries[2].Parts[0].Text != "after" {
		t.Errorf("line after the long one = %+v", entries[2])
	}
	if grew := after.TotalAlloc - before.TotalAlloc; grew > 4<<20 {
		t.Errorf("parsing a 3 MB line allocated %d bytes, want <= 4 MB", grew)
	}

	// A long line still being written is left for the next read.
	partial := []byte(head + long[:len(long)-1])
	if _, end := (claudeJournal{}).Parse(bytes.NewReader(partial), 0); end != int64(len(head)) {
		t.Errorf("end with partial long line = %d, want %d", end, len(head))
	}
}

func TestClaudeParseClampsText(t *testing.T) {
	text := strings.Repeat("é", claudeMaxText) // 2 bytes each
	line, _ := json.Marshal(map[string]any{"type": "assistant", "uuid": "a", "message": map[string]any{
		"content": []any{map[string]any{"type": "text", "text": text}},
	}})
	entries, _ := claudeJournal{}.Parse(bytes.NewReader(append(line, '\n')), 0)
	p := entries[0].Parts[0]
	if !p.Clipped || len(p.Text) > claudeMaxText || !strings.HasPrefix(text, p.Text) {
		t.Errorf("clipped=%v len=%d", p.Clipped, len(p.Text))
	}
}

func TestSummarizeToolInput(t *testing.T) {
	tests := []struct{ in, want string }{
		{`{"file_path":"/a/b.ts","old_string":"x"}`, "/a/b.ts"},
		{`{"path":"src","pattern":"TODO"}`, "TODO"},
		{`{"command":["bash","-lc","ls -la"]}`, "bash -lc ls -la"},
		{`{"zeta":"z","alpha":"first"}`, "first"},
		{`{"n":1}`, ""},
		{`"not an object"`, ""},
		{`{"command":"` + strings.Repeat("a", 300) + `"}`, strings.Repeat("a", 200) + "…"},
	}
	for _, tt := range tests {
		var in map[string]any
		json.Unmarshal([]byte(tt.in), &in)
		if got := summarizeToolInput(in); got != tt.want {
			t.Errorf("summarizeToolInput(%s) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

func TestIsSessionID(t *testing.T) {
	for s, want := range map[string]bool{
		"797c4168-8e43-4af6-b6f6-4038c7adbf6f": true,
		"797C4168-8E43-4AF6-B6F6-4038C7ADBF6F": false,
		"../../etc/passwd":                     false,
		"797c4168-8e43-4af6-b6f6-4038c7adbf6":  false,
		"*":                                    false,
		"":                                     false,
	} {
		if got := isSessionID(s); got != want {
			t.Errorf("isSessionID(%q) = %v", s, got)
		}
	}
}

const testSessionID = "11111111-2222-4333-8444-555555555555"

// writeTranscript creates <dir>/projects/<project>/<id>.jsonl.
func writeTranscript(t *testing.T, dir, id, content string) string {
	t.Helper()
	p := filepath.Join(dir, "projects", "-home-u-proj", id+".jsonl")
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestClaudeLocate(t *testing.T) {
	dir := t.TempDir()
	p := writeTranscript(t, dir, testSessionID, "")
	got, err := claudeJournal{}.Locate(AgentSession{ID: testSessionID, ClaudeDir: dir})
	want, _ := filepath.EvalSymlinks(p)
	if err != nil || got != want {
		t.Fatalf("Locate = %q, %v; want %q", got, err, want)
	}
	for name, s := range map[string]AgentSession{
		"not a uuid":   {ID: "../x", ClaudeDir: dir},
		"glob pattern": {ID: "*", ClaudeDir: dir},
		"relative dir": {ID: testSessionID, ClaudeDir: "rel"},
		"no dir":       {ID: testSessionID},
		"missing dir":  {ID: testSessionID, ClaudeDir: filepath.Join(dir, "gone")},
	} {
		if _, err := (claudeJournal{}).Locate(s); err != errNoTranscript {
			t.Errorf("%s: err = %v, want errNoTranscript", name, err)
		}
	}
	// A session whose first message has not been sent has no file yet.
	if _, err := (claudeJournal{}).Locate(AgentSession{ID: "99999999-2222-4333-8444-555555555555", ClaudeDir: dir}); err != errTranscriptNotWritten {
		t.Errorf("not written yet: err = %v, want errTranscriptNotWritten", err)
	}
}

func TestClaudeLocateFork(t *testing.T) {
	dir := t.TempDir()
	const fork = "99999999-2222-4333-8444-555555555555"
	parent := writeTranscript(t, dir, testSessionID, "")
	want, _ := filepath.EvalSymlinks(parent)
	s := AgentSession{ID: fork, ClaudeDir: dir, ForkOf: testSessionID}
	// Before its first message a fork is the conversation it forked.
	if got, err := (claudeJournal{}).Locate(s); err != nil || got != want {
		t.Fatalf("unwritten fork: Locate = %q, %v; want %q", got, err, want)
	}
	for name, forkOf := range map[string]string{
		"parent not written": "88888888-2222-4333-8444-555555555555",
		"not a uuid":         "../x",
		"itself":             fork,
	} {
		s := AgentSession{ID: fork, ClaudeDir: dir, ForkOf: forkOf}
		if _, err := (claudeJournal{}).Locate(s); err != errTranscriptNotWritten {
			t.Errorf("%s: err = %v, want errTranscriptNotWritten", name, err)
		}
	}
	// Once the fork wrote its own file, that file is its transcript.
	own, _ := filepath.EvalSymlinks(writeTranscript(t, dir, fork, ""))
	if got, err := (claudeJournal{}).Locate(s); err != nil || got != own {
		t.Errorf("written fork: Locate = %q, %v; want %q", got, err, own)
	}
}

func TestClaudeLocateRejectsSymlinkOutside(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlinks need privileges on Windows")
	}
	dir, outside := t.TempDir(), t.TempDir()
	secret := filepath.Join(outside, "secret.jsonl")
	os.WriteFile(secret, []byte("{}\n"), 0o600)
	proj := filepath.Join(dir, "projects", "p")
	os.MkdirAll(proj, 0o755)
	if err := os.Symlink(secret, filepath.Join(proj, testSessionID+".jsonl")); err != nil {
		t.Fatal(err)
	}
	if _, err := (claudeJournal{}).Locate(AgentSession{ID: testSessionID, ClaudeDir: dir}); err != errNoTranscript {
		t.Errorf("symlink outside claudeDir: err = %v, want errNoTranscript", err)
	}
	// A symlinked project dir inside claudeDir is fine.
	inside := filepath.Join(dir, "real")
	os.MkdirAll(inside, 0o755)
	os.WriteFile(filepath.Join(inside, testSessionID+".jsonl"), nil, 0o600)
	os.Remove(filepath.Join(proj, testSessionID+".jsonl"))
	os.Remove(proj)
	os.Symlink(inside, proj)
	if _, err := (claudeJournal{}).Locate(AgentSession{ID: testSessionID, ClaudeDir: dir}); err != nil {
		t.Errorf("symlink inside claudeDir: %v", err)
	}
}

func TestPathWithin(t *testing.T) {
	sep := string(filepath.Separator)
	dir := sep + "a" + sep + "b"
	for p, want := range map[string]bool{
		dir + sep + "c":                     true,
		dir:                                 false,
		sep + "a":                           false,
		sep + "a" + sep + "bc":              false,
		dir + sep + ".." + sep + "x":        false,
		dir + sep + "..x" + sep + "f.jsonl": true,
	} {
		if got := pathWithin(dir, filepath.Clean(p)); got != want {
			t.Errorf("pathWithin(%q) = %v, want %v", p, got, want)
		}
	}
}

func TestReadClaudeSessionFile(t *testing.T) {
	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, "sessions"), 0o755)
	write := func(pid int, body string) {
		os.WriteFile(filepath.Join(dir, "sessions", strconv.Itoa(pid)+".json"), []byte(body), 0o600)
	}
	write(10, `{"pid":10,"sessionId":"`+testSessionID+`","status":"busy","procStart":"123","pidDomain":"d"}`)
	write(11, `{"pid":12,"sessionId":"x"}`) // pid does not match the file name
	write(13, `not json`)
	write(14, `{"pid":14,"procStart":"1","procStartFt":"133000000000000000"}`)

	f, ok := readClaudeSessionFile(dir, 10)
	if !ok || f.SessionID != testSessionID || f.procStart() != "123" || claudeStatus(f.Status) != "working" {
		t.Errorf("pid 10 = %+v, %v", f, ok)
	}
	for _, pid := range []int{11, 13, 99} {
		if _, ok := readClaudeSessionFile(dir, pid); ok {
			t.Errorf("pid %d accepted", pid)
		}
	}
	if f, _ := readClaudeSessionFile(dir, 14); f.procStart() != "133000000000000000" {
		t.Errorf("procStartFt not preferred: %q", f.procStart())
	}
}

func TestClaudeStatus(t *testing.T) {
	for in, want := range map[string]string{"busy": "working", "idle": "idle", "shell": "idle", "waiting": "blocked", "": "unknown", "blocked": "unknown"} {
		if got := claudeStatus(in); got != want {
			t.Errorf("claudeStatus(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestClassifyClaudeUserText(t *testing.T) {
	if _, _, ok := classifyClaudeUserText("  \n "); ok {
		t.Error("blank text accepted")
	}
	if _, _, ok := classifyClaudeUserText("<command-name></command-name>"); ok {
		t.Error("empty command accepted")
	}
	// Claude Code 2.1.28x writes the message tag first.
	if role, s, ok := classifyClaudeUserText("<command-message>atk:review</command-message>\n<command-name>/atk:review</command-name>\n<command-args>12</command-args>"); !ok || role != "user" || s != "/atk:review 12" {
		t.Errorf("command-message first = %q %q %v", role, s, ok)
	}
	if _, s, _ := classifyClaudeUserText("\n\n<pasted_content id=\"5edd\">\nCount these\nrow 1\n</pasted_content id=\"5edd\">\n"); s != "Count these\nrow 1" {
		t.Errorf("pasted content = %q", s)
	}
	if role, s, ok := classifyClaudeUserText("<bash-input>rm -rf build</bash-input>"); !ok || role != "user" || s != "! rm -rf build" {
		t.Errorf("bash input = %q %q %v", role, s, ok)
	}
	if role, s, ok := classifyClaudeUserText("<bash-stdout>(Bash completed with no output)</bash-stdout><bash-stderr></bash-stderr>"); !ok || role != "note" || s != "(Bash completed with no output)" {
		t.Errorf("bash stdout = %q %q %v", role, s, ok)
	}
	if role, s, ok := classifyClaudeUserText("<bash-stdout></bash-stdout><bash-stderr>ls: no such file</bash-stderr>"); !ok || role != "note" || s != "ls: no such file" {
		t.Errorf("bash stderr = %q %q %v", role, s, ok)
	}
	if _, _, ok := classifyClaudeUserText("<bash-input></bash-input>"); ok {
		t.Error("empty bash input accepted")
	}
	if role, s, ok := classifyClaudeUserText("see <system-reminder> in prose"); !ok || role != "user" || s == "" {
		t.Error("a tag inside prose is speech")
	}
}

// The envelopes the VS Code extension's chat recognises, as Claude Code
// 2.1.292 writes them.
func TestClassifyClaudeUserTextEnvelopes(t *testing.T) {
	for _, c := range []struct{ in, role, out string }{
		{"<local-command-stdout></local-command-stdout><local-command-stderr>Unknown skill: x</local-command-stderr>", "note", "Unknown skill: x"},
		{"<local-command-stderr>boom</local-command-stderr>", "note", "boom"},
		{"<bash-stdout>a &lt;b&gt; &amp;amp;</bash-stdout><bash-stderr></bash-stderr>", "note", "a <b> &amp;"},
		{"<bash-stdout>out</bash-stdout><bash-stderr>err</bash-stderr><bash-exit-code>2</bash-exit-code>", "note", "out\nerr\nExit code 2"},
		{"<bash-stdout>out</bash-stdout><bash-stderr></bash-stderr><bash-exit-code>0</bash-exit-code>", "note", "out"},
		{"<task-notification>\n<summary>Background command \"a 2&gt;&amp;1\" completed</summary>\n</task-notification>", "note", `Background command "a 2>&1" completed`},
		{"<teammate-message teammate_id=\"r1\">Done with phase 2</teammate-message>", "note", "Teammate message: Done with phase 2"},
		{"<tick>12:00</tick>", "note", "Autonomous prompt: 12:00"},
		{"<mcp-resource-update server=\"x\"></mcp-resource-update>", "note", "MCP resource update"},
		{"<channel source=\"slack\">ship it</channel>", "note", "Channel message: ship it"},
		{"<artifact-file-content path=\"a.html\"><html></html></artifact-file-content>", "note", "Artifact file"},
		{"[Request interrupted by user]", "note", "Interrupted"},
		{"[Request interrupted by user for tool use]\n", "note", "Tool interrupted"},
		// An envelope not in the list, closed by its own end tag, is a note
		{"<unknown-tag>hi</unknown-tag>", "note", "<unknown-tag>hi</unknown-tag>"},
		{"<command-names>x</command-names>\n", "note", "<command-names>x</command-names>"},
		{"<b>bold</b> and more", "user", "<b>bold</b> and more"},
		{"<3 you", "user", "<3 you"},
	} {
		if role, s, ok := classifyClaudeUserText(c.in); !ok || role != c.role || s != c.out {
			t.Errorf("%q = %q %q %v, want %q %q", c.in, role, s, ok, c.role, c.out)
		}
	}
	if _, _, ok := classifyClaudeUserText("<local-command-stdout></local-command-stdout><local-command-stderr></local-command-stderr>"); ok {
		t.Error("empty command output accepted")
	}
	if got := xmlInner(`<a-b>x</a-b><a x="1">y</a>`, "a"); got != "y" {
		t.Errorf("xmlInner skipped a longer tag wrongly: %q", got)
	}
	for _, s := range []string{"<a", `<a x="1"`} {
		if got := xmlInner(s, "a"); got != "" {
			t.Errorf("unclosed tag %q = %q", s, got)
		}
	}
}

// The model's own words are shown as written, even when they look like an
// envelope.
func TestParseClaudeRowAssistantStringKept(t *testing.T) {
	for _, text := range []string{"<tick>12:00</tick>", "[Request interrupted by user]", "<system-reminder>x</system-reminder>"} {
		b, _ := json.Marshal(map[string]any{"type": "assistant", "uuid": "a1", "message": map[string]any{"role": "assistant", "content": text}})
		if e, ok := parseClaudeRow(b, 0); !ok || e.Role != "assistant" || e.Parts[0].Text != text {
			t.Errorf("%q = %+v %v", text, e, ok)
		}
	}
	b, _ := json.Marshal(map[string]any{"type": "assistant", "uuid": "a2", "message": map[string]any{"role": "assistant", "content": " "}})
	if _, ok := parseClaudeRow(b, 0); ok {
		t.Error("blank assistant text accepted")
	}
}

// A progress update is written as a thinking block with text on a row of
// thinkingDisplay "updates"; the terminal draws it as a reply, so it is text.
// Thinking itself stays thinking, and is dropped when its text is withheld.
func TestParseClaudeRowProgressUpdate(t *testing.T) {
	for name, tc := range map[string]struct {
		display, text, kind string
	}{
		"update":              {`"updates"`, "Checking the docs.\n\n", "text"},
		"withheld thinking":   {`"updates"`, "", ""},
		"summarized thinking": {`"summarized"`, "I'm wondering", "thinking"},
		"older release":       {`null`, "Let me look.", "thinking"},
	} {
		text, _ := json.Marshal(tc.text)
		line := []byte(`{"type":"assistant","uuid":"a1","thinkingDisplay":` + tc.display +
			`,"message":{"role":"assistant","content":[{"type":"thinking","thinking":` + string(text) + `,"signature":"x"}]}}`)
		e, ok := parseClaudeRow(line, 0)
		if tc.kind == "" {
			if ok {
				t.Errorf("%s: kept as %+v", name, e)
			}
			continue
		}
		if !ok || len(e.Parts) != 1 || e.Parts[0].Kind != tc.kind || strings.TrimSpace(e.Parts[0].Text) != strings.TrimSpace(tc.text) {
			t.Errorf("%s: entry = %+v %v, want kind %q", name, e, ok, tc.kind)
		}
	}
}

// An interruption is written as a block list holding one text block.
func TestParseClaudeRowInterruptBlock(t *testing.T) {
	line := []byte(`{"type":"user","uuid":"u1","message":{"role":"user","content":[{"type":"text","text":"[Request interrupted by user for tool use]"}]}}`)
	e, ok := parseClaudeRow(line, 0)
	if !ok || e.Role != "note" || len(e.Parts) != 1 || e.Parts[0].Text != "Tool interrupted" {
		t.Fatalf("entry = %+v %v", e, ok)
	}
	line = []byte(`{"type":"user","uuid":"u2","message":{"role":"user","content":[{"type":"text","text":"<system-reminder>x</system-reminder>"},{"type":"text","text":"hello"}]}}`)
	if e, ok := parseClaudeRow(line, 0); !ok || e.Role != "user" || len(e.Parts) != 1 || e.Parts[0].Text != "hello" {
		t.Fatalf("reminder block kept: %+v %v", e, ok)
	}
}

// TestClaudeTranscriptEnvelopes reads real transcripts and fails on any
// envelope that would show raw as the user's speech. It runs only with
// TERMOTE_CLAUDE_PROJECTS set to a Claude Code projects directory, for
// example after a Claude Code update: scripts/claude-chat-tags.sh runs it.
func TestClaudeTranscriptEnvelopes(t *testing.T) {
	dir := os.Getenv("TERMOTE_CLAUDE_PROJECTS")
	if dir == "" {
		t.Skip("TERMOTE_CLAUDE_PROJECTS not set")
	}
	raw := map[string]int{}
	var rows int
	check := func(text string) {
		tag := claudeEnvelope(strings.TrimLeft(text, " \t\r\n"))
		if tag == "" {
			return
		}
		if role, s, _ := classifyClaudeUserText(text); role == "user" && strings.HasPrefix(strings.TrimSpace(s), "<"+tag) {
			raw[tag]++
		}
	}
	forEachJSONL(t, dir, func(data []byte) {
		for _, line := range bytes.Split(data, []byte("\n")) {
			var row claudeRow
			if json.Unmarshal(line, &row) != nil || row.Type != "user" || row.Message == nil || row.IsMeta || row.IsSidechain {
				continue
			}
			rows++
			switch c := row.Message.Content.(type) {
			case string:
				check(c)
			case []any:
				for _, item := range c {
					if b, _ := item.(map[string]any); jsonStr(b["type"]) == "text" {
						check(jsonStr(b["text"]))
					}
				}
			}
		}
	})
	t.Logf("%d user rows read", rows)
	for tag, n := range raw {
		t.Errorf("<%s> shows raw in %d rows: add it to classifyClaudeUserText", tag, n)
	}
}

// forEachJSONL calls fn with each .jsonl file under dir, for the tests that
// read this machine's transcripts.
func forEachJSONL(t *testing.T, dir string, fn func(data []byte)) {
	t.Helper()
	err := filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() || filepath.Ext(path) != ".jsonl" {
			return err
		}
		data, err := os.ReadFile(path)
		if err == nil {
			fn(data)
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
}

// A message sent with images is a list of blocks; its text block carries
// the same paste tags as a plain string message.
func TestParseClaudeRowPastedWithImages(t *testing.T) {
	line := []byte(`{"type":"user","uuid":"u1","message":{"role":"user","content":[` +
		`{"type":"text","text":"[Image #8] [Image #9]\n\n<pasted_content id=\"aa38\">\n- one\n- two\n</pasted_content id=\"aa38\">\n"},` +
		`{"type":"image","source":{"type":"base64","media_type":"image/png","data":""}}]}}`)
	e, ok := parseClaudeRow(line, 0)
	if !ok || len(e.Parts) != 2 {
		t.Fatalf("parts = %+v %v", e.Parts, ok)
	}
	if got := e.Parts[0].Text; got != "[Image #8] [Image #9]\n\n- one\n- two" {
		t.Errorf("text = %q", got)
	}
	if e.Parts[1].Kind != "image" {
		t.Errorf("second part = %+v", e.Parts[1])
	}
}

func TestDefaultClaudeDir(t *testing.T) {
	t.Setenv("CLAUDE_CONFIG_DIR", "/custom/claude")
	if got := defaultClaudeDir(); got != "/custom/claude" {
		t.Errorf("with CLAUDE_CONFIG_DIR = %q", got)
	}
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	home, _ := os.UserHomeDir()
	if got := defaultClaudeDir(); got != filepath.Join(home, ".claude") {
		t.Errorf("default = %q", got)
	}
}

func writeSessionFile(t *testing.T, dir string, pid int, procStart, domain, status string) {
	t.Helper()
	os.MkdirAll(filepath.Join(dir, "sessions"), 0o755)
	body := fmt.Sprintf(`{"pid":%d,"sessionId":%q,"status":%q,"procStart":%q,"pidDomain":%q}`,
		pid, testSessionID, status, procStart, domain)
	if err := os.WriteFile(filepath.Join(dir, "sessions", strconv.Itoa(pid)+".json"), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestReadClaudeSessionFileRejectsNonRegular(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("no FIFOs")
	}
	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, "sessions"), 0o755)
	big := `{"pid":5,"x":"` + strings.Repeat("a", 70*1024) + `"}`
	os.WriteFile(filepath.Join(dir, "sessions", "5.json"), []byte(big), 0o600)
	if _, ok := readClaudeSessionFile(dir, 5); ok {
		t.Error("oversized file accepted")
	}
	if err := os.Symlink("/dev/zero", filepath.Join(dir, "sessions", "6.json")); err != nil {
		t.Fatal(err)
	}
	done := make(chan bool, 1)
	go func() { _, ok := readClaudeSessionFile(dir, 6); done <- ok }()
	select {
	case ok := <-done:
		if ok {
			t.Error("device accepted")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("reading a link to /dev/zero did not return")
	}
	// A FIFO with no writer: opening it must not wait for one.
	fifo := filepath.Join(dir, "sessions", "7.json")
	if err := exec.Command("mkfifo", fifo).Run(); err != nil {
		t.Skip("needs mkfifo")
	}
	go func() { _, ok := readClaudeSessionFile(dir, 7); done <- ok }()
	select {
	case ok := <-done:
		if ok {
			t.Error("FIFO accepted")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("reading a FIFO without a writer did not return")
	}
}

func TestClaudeToolInput(t *testing.T) {
	in := map[string]any{"skill": "ak-cook", "args": "Make the Stop button stand out"}
	if got := claudeToolInput("Skill", in); got != "ak-cook" {
		t.Errorf("Skill: got %q", got)
	}
	// Another tool, a Codex or OpenCode one too, keeps the shared summary
	if got := claudeToolInput("mcp", in); got != "Make the Stop button stand out" {
		t.Errorf("other tool: got %q", got)
	}
	if got := claudeToolInput("Skill", map[string]any{"args": "x"}); got != "x" {
		t.Errorf("Skill without a name: got %q", got)
	}
}

func TestClaudeToolDetail(t *testing.T) {
	parse := func(s string) map[string]any {
		var in map[string]any
		if err := json.Unmarshal([]byte(s), &in); err != nil {
			t.Fatal(err)
		}
		return in
	}
	tests := []struct {
		name, tool, in string
		want           *ToolDetail
	}{
		{"bash", "Bash", `{"command":"ls -la\nwc -l","description":"List  files"}`,
			&ToolDetail{Description: "List files", Command: "ls -la\nwc -l"}},
		{"edit", "Edit", `{"file_path":"/r/a.go","old_string":"a","new_string":"b"}`,
			&ToolDetail{Edits: []ToolEdit{{Old: "a", New: "b"}}}},
		{"multi edit, empty one dropped", "MultiEdit", `{"file_path":"/r/a.go","edits":[{"old_string":"a","new_string":"b"},{"old_string":"","new_string":""},"x"]}`,
			&ToolDetail{Edits: []ToolEdit{{Old: "a", New: "b"}}}},
		{"write", "Write", `{"file_path":"/r/new.md","content":"# hi\n"}`,
			&ToolDetail{Edits: []ToolEdit{{New: "# hi\n"}}}},
		{"sensitive edit hidden", "Edit", `{"file_path":"/r/.env","old_string":"K=1","new_string":"K=2"}`,
			&ToolDetail{Hidden: true}},
		{"task description", "Task", `{"description":"Scout files","prompt":"long"}`,
			&ToolDetail{Description: "Scout files"}},
		{"skill args", "Skill", `{"skill":"ak-cook","args":"Make  it  stand out"}`,
			&ToolDetail{Description: "Make it stand out"}},
		{"skill without args", "Skill", `{"skill":"ak-cook"}`, nil},
		{"args of another tool ignored", "Grep", `{"args":"x","pattern":"y"}`, nil},
		{"command of another tool ignored", "Grep", `{"command":"x","pattern":"y"}`, nil},
		{"nothing", "Read", `{"file_path":"/r/a.go"}`, nil},
	}
	for _, tt := range tests {
		got := claudeToolDetail(tt.tool, parse(tt.in))
		if !reflect.DeepEqual(got, tt.want) {
			t.Errorf("%s: got %+v, want %+v", tt.name, got, tt.want)
		}
	}
}

func TestClaudeToolDetailClamps(t *testing.T) {
	long := strings.Repeat("é", claudeMaxCommand)
	d := claudeToolDetail("Bash", map[string]any{"command": long})
	if !d.Clipped || len(d.Command) > claudeMaxCommand || !strings.HasPrefix(long, d.Command) {
		t.Errorf("command clipped=%v len=%d", d.Clipped, len(d.Command))
	}
	half := strings.Repeat("x", claudeMaxEdits/2)
	edits := []any{
		map[string]any{"old_string": half, "new_string": "y"},
		map[string]any{"old_string": half, "new_string": "z"},
		map[string]any{"old_string": "never", "new_string": "kept"},
	}
	d = claudeToolDetail("MultiEdit", map[string]any{"file_path": "/r/a", "edits": edits})
	if !d.Clipped || len(d.Edits) != 2 {
		t.Fatalf("edits clipped=%v n=%d", d.Clipped, len(d.Edits))
	}
	total := 0
	for _, e := range d.Edits {
		total += len(e.Old) + len(e.New)
	}
	if total > claudeMaxEdits {
		t.Errorf("edits total %d over %d", total, claudeMaxEdits)
	}
}

// A message the user sends while Claude Code works is absorbed into the
// running turn and written only as a queued_command attachment: it shows
// as the user's message, as the terminal shows it. A queued task
// notification or a subagent's hand-back stays out.
func TestClaudeParseQueuedPrompt(t *testing.T) {
	rows := `{"type":"user","uuid":"u1","timestamp":"2026-11-28T04:29:00Z","message":{"role":"user","content":"first"}}` + "\n" +
		`{"type":"queue-operation","operation":"enqueue","content":"while working"}` + "\n" +
		`{"parentUuid":"u1","isSidechain":false,"attachment":{"type":"queued_command","prompt":"while working","commandMode":"prompt","origin":{"kind":"human"},"humanTurn":true},"type":"attachment","uuid":"q1","timestamp":"2026-11-28T04:29:52Z","rendered":[{"content":"<system-reminder>\nThe user sent a new message while you were working:\nwhile working\n</system-reminder>"}]}` + "\n" +
		`{"attachment":{"type":"queued_command","prompt":"<task-notification><task-id>a1</task-id><summary>done</summary></task-notification>","commandMode":"task-notification","origin":{"kind":"task-notification"}},"type":"attachment","uuid":"q2"}` + "\n" +
		`{"attachment":{"type":"queued_command","prompt":"[Subagent hand-back] report","commandMode":"prompt","origin":{"kind":"peer"}},"type":"attachment","uuid":"q3"}` + "\n" +
		`{"attachment":{"type":"queued_command","prompt":"no origin"},"type":"attachment","uuid":"q4"}` + "\n" +
		`{"attachment":{"type":"queued_command","prompt":"in a subagent","commandMode":"prompt","origin":{"kind":"human"}},"type":"attachment","uuid":"q5","isSidechain":true}` + "\n" +
		`{"attachment":{"type":"queued_command","prompt":[{"type":"text","text":"[Image #2] see"},{"type":"image","source":{"type":"base64","media_type":"image/png","data":""}}],"commandMode":"prompt","origin":{"kind":"human"}},"type":"attachment","uuid":"q6"}` + "\n"
	entries, _ := claudeJournal{}.Parse(strings.NewReader(rows), 0)
	if len(entries) != 3 {
		t.Fatalf("entries = %+v", entries)
	}
	q := entries[1]
	if q.ID != "q1" || q.Role != "user" || q.TS != "2026-11-28T04:29:52Z" || len(q.Parts) != 1 || q.Parts[0].Text != "while working" {
		t.Errorf("queued = %+v", q)
	}
	img := entries[2]
	if img.ID != "q6" || len(img.Parts) != 2 || img.Parts[0].Text != "[Image #2] see" || img.Parts[1].Kind != "image" {
		t.Errorf("queued with image = %+v", img)
	}
}

// Once found, a transcript is located again without listing the project
// dirs: with the projects dir unreadable the search would find nothing.
func TestClaudeLocateKeepsFoundPath(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("directory permissions differ on Windows")
	}
	dir := t.TempDir()
	want, _ := filepath.EvalSymlinks(writeTranscript(t, dir, testSessionID, ""))
	s := AgentSession{ID: testSessionID, ClaudeDir: dir}
	if got, err := (claudeJournal{}).Locate(s); err != nil || got != want {
		t.Fatalf("first: %q, %v", got, err)
	}
	projects := filepath.Join(dir, "projects")
	if err := os.Chmod(projects, 0o311); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(projects, 0o755) })
	if _, err := os.ReadDir(projects); err == nil {
		t.Skip("the projects dir stays readable (running as root)")
	}
	if got, err := (claudeJournal{}).Locate(s); err != nil || got != want {
		t.Errorf("again, the dir unreadable: %q, %v", got, err)
	}
}

// A kept path is checked again each time: a transcript that moved is searched
// for anew, and one turned into a link out of the Claude dir is refused.
func TestClaudeLocateChecksKeptPath(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlinks need privileges on Windows")
	}
	dir, outside := t.TempDir(), t.TempDir()
	first := writeTranscript(t, dir, testSessionID, "")
	s := AgentSession{ID: testSessionID, ClaudeDir: dir}
	if _, err := (claudeJournal{}).Locate(s); err != nil {
		t.Fatal(err)
	}
	moved := filepath.Join(dir, "projects", "-home-u-other", testSessionID+".jsonl")
	os.MkdirAll(filepath.Dir(moved), 0o755)
	if err := os.Rename(first, moved); err != nil {
		t.Fatal(err)
	}
	want, _ := filepath.EvalSymlinks(moved)
	if got, err := (claudeJournal{}).Locate(s); err != nil || got != want {
		t.Fatalf("moved: %q, %v; want %q", got, err, want)
	}
	secret := filepath.Join(outside, "secret.jsonl")
	os.WriteFile(secret, []byte("{}\n"), 0o600)
	os.Remove(moved)
	if err := os.Symlink(secret, moved); err != nil {
		t.Fatal(err)
	}
	if _, err := (claudeJournal{}).Locate(s); err != errNoTranscript {
		t.Errorf("kept path now a link outside: err = %v, want errNoTranscript", err)
	}
}

func TestFoundPathsBounded(t *testing.T) {
	f := &foundPaths{m: map[string]string{}}
	for i := range claudeFoundMax + 1 {
		f.put(strconv.Itoa(i), "p")
	}
	if len(f.m) != 1 {
		t.Errorf("after %d puts: %d kept", claudeFoundMax+1, len(f.m))
	}
	if p, ok := f.get(strconv.Itoa(claudeFoundMax)); !ok || p != "p" {
		t.Errorf("the newest is gone")
	}
}
