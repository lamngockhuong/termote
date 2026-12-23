package main

import (
	"bufio"
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"sync"
	"unicode/utf8"
)

// Claude Code writes every turn of a session to
// <claudeDir>/projects/<mangled cwd>/<sessionId>.jsonl (format checked against
// Claude Code 2.1.28x). The rows the transcript shows:
//
//	{"type":"user","message":{"content":"text" | [text|image|tool_result...]}}
//	{"type":"assistant","message":{"content":[text|thinking|tool_use...]}}
//
// plus bookkeeping rows (mode, permission-mode, ai-title, attachment,
// file-history-*, ...) that are skipped, except the attachment a message the
// user sent mid-turn is written as (claudeQueuedPrompt). Rows marked isSidechain are a
// subagent's own conversation and isMeta rows are injected for the model, so
// neither is shown. The filtering follows collie (MIT), which reads the same
// files: github.com/AltanS/collie bridge/journal/claude.ts.

// Caps per part; the phone needs the gist of a tool result, not a whole file.
const (
	claudeMaxText    = 32 * 1024
	claudeMaxResult  = 8 * 1024
	claudeMaxSummary = 200
	// A tool card's command, and all the old and new text of one edit call
	claudeMaxCommand = 8 * 1024
	claudeMaxEdits   = 16 * 1024
	// An AskUserQuestion card: each question, option and answer text, and
	// all of a call's questions with their options
	claudeMaxAskText = 1024
	claudeMaxAsk     = 16 * 1024
	claudeMaxAskList = 8 // questions of a call, options of a question, answers
)

var claudeSessionIDRe = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

// isSessionID accepts a canonical lowercase UUID, the only form Claude Code
// writes; the id becomes part of a file name, so nothing else is accepted.
func isSessionID(s string) bool { return claudeSessionIDRe.MatchString(s) }

// defaultClaudeDir is the config dir of a Claude Code started by the user
// running the server: CLAUDE_CONFIG_DIR when the server has it, else
// ~/.claude. Used where the agent's own process cannot be read (herdr).
func defaultClaudeDir() string {
	if d := os.Getenv("CLAUDE_CONFIG_DIR"); d != "" {
		return d
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, ".claude")
}

type claudeJournal struct{}

// lineReaders reuses the agentMaxLine buffers Parse reads with.
var lineReaders = sync.Pool{New: func() any { return bufio.NewReaderSize(nil, agentMaxLine) }}

func (claudeJournal) Agent() string { return "claude" }

// Locate finds <claudeDir>/projects/*/<id>.jsonl. The result must resolve to
// a file inside claudeDir, so a symlink cannot point the read elsewhere. A
// session forked from another (ForkOf) has no file of its own until its first
// message, and until then is the conversation it was forked from.
func (claudeJournal) Locate(s AgentSession) (string, error) {
	if !isSessionID(s.ID) || s.ClaudeDir == "" || !filepath.IsAbs(s.ClaudeDir) {
		return "", errNoTranscript
	}
	root, err := filepath.EvalSymlinks(s.ClaudeDir)
	if err != nil {
		return "", errNoTranscript
	}
	if s.Transcript != "" {
		return claudeTranscriptAt(root, s.ID, s.Transcript)
	}
	path, err := locateClaudeTranscript(root, s.ID)
	if errors.Is(err, errTranscriptNotWritten) && isSessionID(s.ForkOf) && s.ForkOf != s.ID {
		if parent, perr := locateClaudeTranscript(root, s.ForkOf); perr == nil {
			return parent, nil
		}
	}
	return path, err
}

// claudeTranscriptAt is path when it resolves to <root>/projects/<dir>/<id>.jsonl,
// a regular file: the transcript the history scan matched to a root, never
// another project's file of the same id.
func claudeTranscriptAt(root, id, path string) (string, error) {
	real, err := filepath.EvalSymlinks(path)
	if err != nil || filepath.Base(real) != id+".jsonl" ||
		filepath.Dir(filepath.Dir(real)) != filepath.Join(root, "projects") {
		return "", errNoTranscript
	}
	if fi, err := os.Stat(real); err != nil || !fi.Mode().IsRegular() {
		return "", errNoTranscript
	}
	return real, nil
}

// locateClaudeTranscript finds <root>/projects/*/<id>.jsonl, root resolved.
// Searching lists every project dir, which costs a directory read per project
// (hundreds on a long-used machine) and runs for every pane each time the
// agents are summarized, so a path once found is kept (claudeFound) and only
// checked again the next time, as the search checks it: it must still resolve
// to a regular file inside root. A session that has no file yet is searched
// again each time, so its first message is seen at once.
func locateClaudeTranscript(root, id string) (string, error) {
	key := root + "\x00" + id
	if m, ok := claudeFound.get(key); ok {
		if real, ok := claudeTranscriptIn(root, m); ok {
			return real, nil
		}
		claudeFound.drop(key)
	}
	matches, err := filepath.Glob(filepath.Join(root, "projects", "*", id+".jsonl"))
	if err != nil {
		return "", err
	}
	if len(matches) == 0 {
		// Claude Code creates the file with the session's first message.
		return "", errTranscriptNotWritten
	}
	for _, m := range matches {
		if real, ok := claudeTranscriptIn(root, m); ok {
			claudeFound.put(key, m)
			return real, nil
		}
	}
	return "", errNoTranscript
}

// claudeTranscriptIn resolves m, a path the search matched, when it is a
// regular file inside root.
func claudeTranscriptIn(root, m string) (string, bool) {
	real, err := filepath.EvalSymlinks(m)
	if err != nil || !pathWithin(root, real) {
		return "", false
	}
	if fi, err := os.Stat(real); err != nil || !fi.Mode().IsRegular() {
		return "", false
	}
	return real, true
}

// claudeFoundMax bounds claudeFound: past it the map starts over, which costs
// one search per session still in use.
const claudeFoundMax = 4096

// claudeFound keeps the path the search matched per root and session id.
var claudeFound = &foundPaths{m: map[string]string{}}

type foundPaths struct {
	mu sync.Mutex
	m  map[string]string
}

func (f *foundPaths) get(key string) (string, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	p, ok := f.m[key]
	return p, ok
}

func (f *foundPaths) put(key, path string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.m) >= claudeFoundMax {
		clear(f.m)
	}
	f.m[key] = path
}

func (f *foundPaths) drop(key string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.m, key)
}

// pathWithin reports whether p is inside dir (both already resolved).
func pathWithin(dir, p string) bool {
	rel, err := filepath.Rel(dir, p)
	return err == nil && rel != "." && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) && !filepath.IsAbs(rel)
}

// claudeRow is the part of a transcript row the parser reads. encoding/json
// spends nearly all of its time scanning, so each line is decoded exactly
// once: fields not listed here are skipped (toolUseResult among them, which
// repeats every tool output), and content is decoded generically since it is
// a string or a list of blocks.
type claudeRow struct {
	Type             string `json:"type"`
	UUID             string `json:"uuid"`
	ParentUUID       string `json:"parentUuid"`
	Timestamp        string `json:"timestamp"`
	IsSidechain      bool   `json:"isSidechain"`
	IsMeta           bool   `json:"isMeta"`
	IsCompactSummary bool   `json:"isCompactSummary"`
	// ThinkingDisplay: what a thinking block's text on this row is.
	// "updates": the progress update Claude Code draws between tool calls as
	// a reply (labelled "· summary"), thinking itself being withheld (empty)
	ThinkingDisplay string `json:"thinkingDisplay"`
	// ToolUseResult: Claude Code's structured record of the row's tool
	// result; read for an Artifact publish (claudeArtifactRef), the
	// answers to AskUserQuestion (claudeAskAnswers) and a call the user
	// declined (claudeDeclined)
	ToolUseResult json.RawMessage `json:"toolUseResult"`
	// ToolDenialKind: why the row's tool call did not run (user-rejected,
	// permission-rule, automode-blocked, ...), written since 2.1.3xx
	ToolDenialKind string            `json:"toolDenialKind"`
	Cwd            string            `json:"cwd"`
	Message        *claudeMessage    `json:"message"`
	Attachment     *claudeAttachment `json:"attachment"`
}

type claudeMessage struct {
	Content any `json:"content"`
	// Model and Usage are on assistant rows; every row of one
	// message repeats the same usage.
	Model string       `json:"model"`
	Usage *claudeUsage `json:"usage"`
}

// claudeAttachment is the part of an attachment row read: a message the
// user sent while Claude Code worked, absorbed into the running turn, is
// written only as one of these (type queued_command), never as a user row.
type claudeAttachment struct {
	Type        string `json:"type"`
	Prompt      any    `json:"prompt"`
	CommandMode string `json:"commandMode"`
	Origin      *struct {
		Kind string `json:"kind"`
	} `json:"origin"`
}

// claudeQueuedPrompt reports an attachment that is a prompt the user typed
// into the queue (origin human, mode prompt), and its content. A queued
// task notification or a subagent's hand-back (origin peer) is plumbing,
// left out as every other attachment is.
func claudeQueuedPrompt(rowType string, a *claudeAttachment) (any, bool) {
	if rowType != "attachment" || a == nil || a.Type != "queued_command" ||
		a.CommandMode != "prompt" || a.Origin == nil || a.Origin.Kind != "human" || a.Prompt == nil {
		return nil, false
	}
	return a.Prompt, true
}

// claudeUsage is the token counts of an assistant row's request.
type claudeUsage struct {
	InputTokens              int64 `json:"input_tokens"`
	CacheReadInputTokens     int64 `json:"cache_read_input_tokens"`
	CacheCreationInputTokens int64 `json:"cache_creation_input_tokens"`
}

// claudeInputSensitive reports whether a tool call's input names a sensitive
// file, so an edit card leaves the file's text out.
func claudeInputSensitive(in map[string]any) bool {
	for _, k := range []string{"file_path", "notebook_path", "path"} {
		if p := jsonStr(in[k]); p != "" && isSensitive(p) {
			return true
		}
	}
	return false
}

// Parse reads rows until the last complete line. A line longer than
// agentMaxLine is read through a longLineClipper, which cuts every long
// string in it (the base64 of an image sent with a message), and parsed
// from what is left; when even that does not fit, it leaves a clipped note in
// its place. A tool result is returned as its own orphan part;
// foldToolResults attaches it to its call.
func (j claudeJournal) Parse(r io.Reader, start int64) ([]TranscriptEntry, int64) {
	rows, next := j.Rows(r, start)
	return j.Entries(rows), next
}

func (claudeJournal) Rows(r io.Reader, start int64) ([]journalRow, int64) {
	return parseClaudeRows(r, start, false)
}

// Entries leaves only a command's images to join (addClaudeEntry): every
// other row is an entry of its own.
func (claudeJournal) Entries(rows []journalRow) []TranscriptEntry {
	entries := slices.Grow([]TranscriptEntry(nil), len(rows))
	for i := range rows {
		entries = addClaudeEntry(entries, rows[i].entry)
	}
	return entries
}

// parseClaudeRows is claudeJournal.Rows; sidechain keeps the rows of a subagent's
// conversation, which the session's transcript leaves out.
func parseClaudeRows(r io.Reader, start int64, sidechain bool) ([]journalRow, int64) {
	br, done := lineReader(r)
	defer done()
	var rows []journalRow
	off := start
	for {
		line, err := br.ReadSlice('\n')
		if errors.Is(err, bufio.ErrBufferFull) {
			lineStart, n := off, int64(len(line))
			var clip longLineClipper
			clip.write(line)
			for errors.Is(err, bufio.ErrBufferFull) {
				line, err = br.ReadSlice('\n')
				n += int64(len(line))
				clip.write(line)
			}
			if err != nil {
				return rows, off // the long line is not complete yet
			}
			off = lineStart + n
			if !clip.overflow {
				if e, ok := parseClaudeRowAs(clip.out, lineStart, sidechain); ok {
					rows = append(rows, newJournalRow(rowEntry, e, n))
				}
				continue
			}
			rows = append(rows, newJournalRow(rowEntry, TranscriptEntry{
				ID: fmt.Sprintf("clipped-%d", lineStart), Role: "note", off: lineStart,
				Parts: []TranscriptPart{{Kind: "text", Clipped: true}},
			}, 0))
			continue
		}
		if err != nil {
			return rows, off // EOF: a partial last line is read next time
		}
		lineStart := off
		off += int64(len(line))
		// Most rows are bookkeeping; skip those without decoding them.
		if !bytes.Contains(line, []byte(`"user"`)) && !bytes.Contains(line, []byte(`"assistant"`)) &&
			!bytes.Contains(line, []byte(`"queued_command"`)) {
			continue
		}
		if e, ok := parseClaudeRowAs(line, lineStart, sidechain); ok {
			rows = append(rows, newJournalRow(rowEntry, e, int64(len(line))))
		}
	}
}

// longLineKeep is how many bytes of each JSON string a longLineClipper
// keeps. Even a string made only of \uXXXX escapes still decodes past
// claudeMaxText, so a text cut here is still reported clipped.
const longLineKeep = 6 * claudeMaxText

// longLineClipper copies a JSON line too long to hold, keeping at most
// longLineKeep bytes of each string. A string is cut only before a complete
// character or escape, so what is left still decodes. Past agentMaxLine of
// output (a line made of many short strings) it sets overflow and keeps
// nothing more.
type longLineClipper struct {
	out      []byte
	overflow bool
	inString bool
	escape   bool
	hexLeft  int // hex digits of a \uXXXX escape still to come
	strLen   int
	dropping bool
}

func (c *longLineClipper) write(p []byte) {
	for _, b := range p {
		keep := true
		switch {
		case !c.inString:
			if b == '"' {
				c.inString, c.strLen, c.dropping = true, 0, false
			}
		case c.escape:
			c.escape = false
			if b == 'u' {
				c.hexLeft = 4
			}
			keep = !c.dropping
		case c.hexLeft > 0:
			c.hexLeft--
			keep = !c.dropping
		case b == '"':
			c.inString = false
		default:
			if !c.dropping && c.strLen >= longLineKeep && utf8.RuneStart(b) {
				c.dropping = true
			}
			c.escape = b == '\\'
			keep = !c.dropping
			c.strLen++
		}
		if !keep || c.overflow {
			continue
		}
		if len(c.out) >= agentMaxLine {
			c.overflow, c.out = true, nil
			continue
		}
		c.out = append(c.out, b)
	}
}

func parseClaudeRow(line []byte, off int64) (TranscriptEntry, bool) {
	return parseClaudeRowAs(line, off, false)
}

// parseClaudeRowAs is parseClaudeRow; sidechain keeps a row of a subagent's
// conversation (isSidechain), which every row of a subagent's own file is.
func parseClaudeRowAs(line []byte, off int64, sidechain bool) (TranscriptEntry, bool) {
	var row claudeRow
	if json.Unmarshal(line, &row) != nil {
		return TranscriptEntry{}, false
	}
	if prompt, ok := claudeQueuedPrompt(row.Type, row.Attachment); ok {
		// What the terminal shows as the user's message mid-turn
		row.Type, row.Message = "user", &claudeMessage{Content: prompt}
	}
	if row.Message == nil {
		return TranscriptEntry{}, false
	}
	if (row.Type != "user" && row.Type != "assistant") || (row.IsSidechain && !sidechain) {
		return TranscriptEntry{}, false
	}
	if row.IsMeta {
		return claudeMetaImages(row.Type, row.ParentUUID, row.Message.Content, off)
	}
	e := TranscriptEntry{ID: row.UUID, TS: row.Timestamp, Role: row.Type, off: off, parent: row.ParentUUID}
	if e.ID == "" {
		e.ID = fmt.Sprintf("line-%d", off)
	}
	content := row.Message.Content
	if s, ok := content.(string); ok {
		// A string message reads as a single text block.
		content = []any{map[string]any{"type": "text", "text": s}}
	}
	if c, ok := content.([]any); ok {
		var blockRole string
		images, typed := 0, false
		toolResults := 0
		for _, item := range c {
			if b, _ := item.(map[string]any); jsonStr(b["type"]) == "tool_result" {
				toolResults++
			}
		}
		for _, item := range c {
			b, _ := item.(map[string]any)
			switch jsonStr(b["type"]) {
			case "image":
				e.Parts = append(e.Parts, TranscriptPart{Kind: "image", imageN: images})
				images++
			case "text":
				t, note := jsonStr(b["text"]), false
				if row.Type == "user" {
					// Only the user role carries Claude Code's envelopes;
					// the model's own words are shown as written.
					if tag := claudeEnvelope(strings.TrimLeft(t, " \t\r\n")); tag == "command-name" || tag == "command-message" {
						e.command = true
					}
					role, s, ok := classifyClaudeUserText(t)
					if !ok {
						continue
					}
					if role != "user" {
						blockRole = role
					}
					t, note = s, role == "note"
				}
				if strings.TrimSpace(t) != "" {
					p := textPart("text", t, claudeMaxText)
					p.note = note
					e.Parts = append(e.Parts, p)
					typed = typed || row.Type == "user" && !note
				}
			case "thinking":
				if t := jsonStr(b["thinking"]); strings.TrimSpace(t) != "" {
					kind := "thinking"
					if row.ThinkingDisplay == "updates" {
						kind, t = "text", strings.TrimSpace(t)
					}
					e.Parts = append(e.Parts, textPart(kind, t, claudeMaxText))
				}
			case "tool_use":
				name := jsonStr(b["name"])
				if name == "" {
					name = "tool"
				}
				in, _ := b["input"].(map[string]any)
				e.Parts = append(e.Parts, TranscriptPart{
					Kind: "tool", Tool: name, ToolID: jsonStr(b["id"]), Input: claudeToolInput(name, in),
					Detail: claudeToolDetail(name, in),
				})
			case "tool_result":
				result, clipped := clampText(stripANSI(toolResultText(b["content"])), claudeMaxResult)
				isErr, _ := b["is_error"].(bool)
				p := TranscriptPart{
					Kind: "tool", Tool: "result", ToolID: jsonStr(b["tool_use_id"]), Result: result,
					IsError: isErr, Orphan: true, Clipped: clipped,
				}
				// The record describes the row's result: only read when the
				// row holds one
				if isErr && claudeDeclined(result, row.ToolDenialKind, row.ToolUseResult, toolResults == 1) {
					p.IsError, p.Declined = false, true
				}
				if !isErr && toolResults == 1 {
					p.Artifact = claudeArtifactRef(row.ToolUseResult)
					p.Answers = claudeAskAnswers(row.ToolUseResult)
				}
				e.Parts = append(e.Parts, p)
			}
		}
		// An image is one the user pasted only beside words they typed: a
		// tool's image (a screenshot, an image file read) set at the top of a
		// row with none is never listed, so agent/image never gets a
		// reference to it.
		if !typed {
			e.Parts = slices.DeleteFunc(e.Parts, func(p TranscriptPart) bool { return p.Kind == "image" })
		}
		// A lone notice (a command's output, an interruption) is a note,
		// not the user's speech.
		if blockRole != "" && len(e.Parts) == 1 && e.Parts[0].Kind == "text" {
			e.Role = blockRole
		}
	}
	if len(e.Parts) == 0 {
		return TranscriptEntry{}, false
	}
	if row.IsCompactSummary {
		e.Role = "summary"
	}
	// Claude Code writes an error or an interruption as an assistant row of
	// model <synthetic> with zero usage: it filled no context.
	if u := row.Message.Usage; u != nil && row.Type == "assistant" && row.Message.Model != "<synthetic>" {
		// The whole prompt of the request: what fills the context.
		e.usage = &entryUsage{
			contextTokens: u.InputTokens + u.CacheReadInputTokens + u.CacheCreationInputTokens,
			model:         row.Message.Model,
			cwd:           row.Cwd,
		}
	}
	return e, true
}

// claudeMetaImages reads an isMeta row, injected for the model and never
// shown, for the images it carries: a slash command's row holds only the
// command as typed, and the row that expands it for the model, following
// it, holds the images pasted into its arguments. The images come back as a
// "meta" entry, which claudeJournal.Parse attaches to the command.
func claudeMetaImages(typ, parent string, content any, off int64) (TranscriptEntry, bool) {
	blocks, _ := content.([]any)
	if typ != "user" || parent == "" {
		return TranscriptEntry{}, false
	}
	e := TranscriptEntry{Role: "meta", off: off, parent: parent}
	for _, item := range blocks {
		if b, _ := item.(map[string]any); jsonStr(b["type"]) == "image" {
			e.Parts = append(e.Parts, TranscriptPart{Kind: "image", imageN: len(e.Parts), imageOff: off})
		}
	}
	return e, len(e.Parts) > 0
}

// addClaudeEntry adds a parsed row to entries. A meta entry's images go to
// the command it expands, the entry right before it, when that command has
// none yet; otherwise they are dropped, as every meta row is.
func addClaudeEntry(entries []TranscriptEntry, e TranscriptEntry) []TranscriptEntry {
	if e.Role != "meta" {
		return append(entries, e)
	}
	if n := len(entries); n > 0 {
		cmd := &entries[n-1]
		if cmd.command && cmd.ID == e.parent && !slices.ContainsFunc(cmd.Parts, func(p TranscriptPart) bool { return p.Kind == "image" }) {
			cmd.Parts = append(slices.Clip(cmd.Parts), e.Parts...) // never into the row's own parts
		}
	}
	return entries
}

func jsonStr(v any) string {
	s, _ := v.(string)
	return s
}

func textPart(kind, s string, limit int) TranscriptPart {
	text, clipped := clampText(stripANSI(s), limit)
	return TranscriptPart{Kind: kind, Text: text, Clipped: clipped}
}

// clampText cuts s to at most limit bytes without splitting a rune. What it
// cuts is a copy, so keeping it does not keep all of s in memory.
func clampText(s string, limit int) (string, bool) {
	if len(s) <= limit {
		return s, false
	}
	i := limit
	for i > 0 && !utf8.RuneStart(s[i]) {
		i--
	}
	return strings.Clone(s[:i]), true
}

// classifyClaudeUserText sorts a user text. Claude Code also uses the user
// role to carry plumbing: reminders addressed to the model are dropped, a
// slash command or a ! command shows as typed, their output, background task
// notices and injected prompts become notes. The envelopes are the ones the
// VS Code extension's chat recognises; scripts/claude-chat-tags.sh compares
// the two lists.
func classifyClaudeUserText(text string) (role, out string, ok bool) {
	t := strings.TrimLeft(text, " \t\r\n")
	if s, ok := claudeInterrupts[strings.TrimSpace(t)]; ok {
		return "note", s, true
	}
	tag := claudeEnvelope(t)
	switch tag {
	case "system-reminder", "local-command-caveat":
		return "", "", false
	case "command-name", "command-message":
		line := strings.TrimSpace(xmlInner(t, "command-name") + " " + xmlInner(t, "command-args"))
		return "user", line, line != ""
	case "local-command-stdout", "local-command-stderr":
		s := joinOutputs(t, "local-command-stdout", "local-command-stderr")
		return "note", s, s != ""
	case "bash-input":
		s := xmlInner(t, "bash-input")
		return "user", "! " + s, s != ""
	case "bash-stdout", "bash-stderr":
		s := joinOutputs(t, "bash-stdout", "bash-stderr")
		if code := xmlInner(t, "bash-exit-code"); code != "" && code != "0" {
			s = strings.TrimSpace(s + "\nExit code " + code)
		}
		return "note", s, s != ""
	case "task-notification":
		s := unescapeXML(xmlInner(t, "summary"))
		return "note", s, s != ""
	}
	if n, ok := claudeNotices[tag]; ok {
		s := n.label
		if body := unescapeXML(xmlInner(t, tag)); body != "" && !n.labelOnly {
			s += ": " + body
		}
		return "note", s, true
	}
	// An envelope this list does not know yet (a newer Claude Code's), whole
	// from its tag to its end tag, is plumbing too, not the user's words: a
	// note, kept as written, so a view-only client never reads what it holds.
	if wholeEnvelope(t) {
		return "note", strings.TrimSpace(t), true
	}
	text = stripPastedTags(text)
	return "user", text, strings.TrimSpace(text) != ""
}

// claudeInterrupts are the texts Claude Code writes as the user when the
// user stops a turn, and the note shown instead.
var claudeInterrupts = map[string]string{
	"[Request interrupted by user]":              "Interrupted",
	"[Request interrupted by user for tool use]": "Tool interrupted",
}

// claudeNotices are envelopes around a prompt Claude Code injects as the
// user (a teammate's or another session's message, an autonomous tick, an
// MCP update, a hook's output): a note with a label, the extension's own
// where it has one, then the body. An artifact envelope carries a file or
// instructions for the model, so its note is the label alone.
var claudeNotices = map[string]struct {
	label     string
	labelOnly bool
}{
	"teammate-message":            {label: "Teammate message"},
	"tick":                        {label: "Autonomous prompt"},
	"mcp-resource-update":         {label: "MCP resource update"},
	"mcp-polling-update":          {label: "MCP polling update"},
	"agent-message":               {label: "Agent message"},
	"cross-session-message":       {label: "Message from another session"},
	"coordinator-relay":           {label: "Coordinator message"},
	"channel":                     {label: "Channel message"},
	"remote-review":               {label: "Remote review"},
	"slack-ping":                  {label: "Slack message"},
	"slack-tag-message":           {label: "Slack message"},
	"fetched-web-content":         {label: "Fetched web content"},
	"user-prompt-submit-hook":     {label: "Hook output"},
	"post-tool-use-hook":          {label: "Hook output"},
	"artifact-type-instructions":  {label: "Artifact instructions", labelOnly: true},
	"artifact-file-content":       {label: "Artifact file", labelOnly: true},
	"artifact-origin-notes":       {label: "Artifact notes", labelOnly: true},
	"artifact-stored-declaration": {label: "Artifact saved", labelOnly: true},
	"cowritten-artifact-html":     {label: "Artifact page", labelOnly: true},
}

// claudeEnvelopeRe matches the opening tag a plumbing text starts with; a
// tag may carry attributes (<teammate-message teammate_id="…">).
var claudeEnvelopeRe = regexp.MustCompile(`^<([a-z][a-z0-9_-]*)(?:[ \t][^>\r\n]*)?>`)

// wholeEnvelope reports whether t, past leading space, is one tag from its
// start to its own end tag: how an agent wraps what it puts in the user's
// role that the user did not type (a command's output, context).
func wholeEnvelope(t string) bool {
	t = strings.TrimSpace(t)
	tag := claudeEnvelope(t)
	return tag != "" && strings.HasSuffix(t, "</"+tag+">")
}

// claudeEnvelope returns the name of the tag t starts with, or "".
func claudeEnvelope(t string) string {
	if !strings.HasPrefix(t, "<") {
		return "" // speech, the common case: no regexp run
	}
	if m := claudeEnvelopeRe.FindStringSubmatch(t); m != nil {
		return m[1]
	}
	return ""
}

// joinOutputs joins the output and error output of a command, leaving out
// an empty one, with its XML escapes undone.
func joinOutputs(t, out, errOut string) string {
	s := unescapeXML(xmlInner(t, out))
	if e := unescapeXML(xmlInner(t, errOut)); e != "" {
		s = strings.TrimSpace(s + "\n" + e)
	}
	return s
}

// unescapeXML undoes the escapes Claude Code applies to text inside its
// envelopes (a command's output, a task summary).
var unescapeXML = strings.NewReplacer("&lt;", "<", "&gt;", ">", "&amp;", "&").Replace

// stripPastedTags removes the tags around an expanded paste, and the line
// breaks left at either end of the message.
func stripPastedTags(text string) string {
	if !strings.Contains(text, "<pasted_content id=") {
		return text
	}
	return strings.Trim(pastedTagRe.ReplaceAllString(text, ""), "\r\n")
}

// pastedTagRe matches the tags Claude Code wraps a long paste in when it
// expands its [Pasted text #N] token into the message (2.1.286):
// <pasted_content id="5edd"> … </pasted_content id="5edd">.
var pastedTagRe = regexp.MustCompile(`</?pasted_content id="[^"<>]*">\n?`)

// xmlInner returns the trimmed text of the first <tag>…</tag> in s; the
// opening tag may carry attributes.
func xmlInner(s, tag string) string {
	open := "<" + tag
	for {
		i := strings.Index(s, open)
		if i < 0 {
			return ""
		}
		s = s[i+len(open):]
		if s != "" && (s[0] == '>' || s[0] == ' ' || s[0] == '\t') {
			break
		}
	}
	_, rest, ok := strings.Cut(s, ">")
	if !ok {
		return ""
	}
	inner, _, _ := strings.Cut(rest, "</"+tag+">")
	return strings.TrimSpace(inner)
}

// claudeArtifactRe is a claude.ai Artifact's page, the only link a card
// takes from a tool result.
var claudeArtifactRe = regexp.MustCompile(`^https://claude\.ai/(?:code/)?artifact/[A-Za-z0-9_-]{1,64}$`)

// claudeArtifactRef reads the Artifact tool's record of a publish: its url,
// with `updated` (false the first time) or `created_from_type` (an Artifact
// made from a type). Any other record (another tool's, an Artifact read or
// listing) or another link gives nil. The card shows it only on an Artifact
// call.
func claudeArtifactRef(raw json.RawMessage) *ArtifactRef {
	if len(raw) == 0 || raw[0] != '{' {
		return nil
	}
	var r struct {
		URL             string `json:"url"`
		Updated         *bool  `json:"updated"`
		CreatedFromType bool   `json:"created_from_type"`
		Seq             int    `json:"seq"`
	}
	if json.Unmarshal(raw, &r) != nil || !claudeArtifactRe.MatchString(r.URL) {
		return nil
	}
	if r.Updated == nil && !r.CreatedFromType {
		return nil
	}
	ref := &ArtifactRef{URL: r.URL, Action: "created", Version: max(r.Seq, 0)}
	if r.Updated != nil && *r.Updated {
		ref.Action = "updated"
	}
	return ref
}

// claudeRejectedText begins the result Claude Code gives the model for a
// call the user declined in its dialog (Esc, or No), whatever the tool.
const claudeRejectedText = "The user doesn't want to proceed with this tool use."

// claudeDeclined tells a call the user declined from one that failed: the
// row's toolDenialKind (user-rejected) or toolUseResult ("User rejected tool
// use") when the row holds this one result, else the fixed start of the
// result, which rows written before those fields also carry. A call a
// permission rule, a hook or auto mode refused stays an error.
func claudeDeclined(result, kind string, record json.RawMessage, single bool) bool {
	if single {
		if kind != "" {
			return kind == "user-rejected"
		}
		var s string
		if json.Unmarshal(record, &s) == nil && s == "User rejected tool use" {
			return true
		}
	}
	return strings.HasPrefix(result, claudeRejectedText)
}

// claudeAskAnswers reads the answers AskUserQuestion's record holds, a
// question's text to the answer the user picked or typed, sorted by
// question, each capped; nil for any other record.
func claudeAskAnswers(raw json.RawMessage) []ToolAnswer {
	if len(raw) == 0 || raw[0] != '{' {
		return nil
	}
	var r struct {
		Questions []any          `json:"questions"`
		Answers   map[string]any `json:"answers"`
	}
	if json.Unmarshal(raw, &r) != nil || r.Questions == nil || len(r.Answers) == 0 {
		return nil
	}
	keys := slices.Sorted(maps.Keys(r.Answers))
	var out []ToolAnswer
	for _, q := range keys {
		a, ok := r.Answers[q].(string)
		if !ok || strings.TrimSpace(q) == "" || strings.TrimSpace(a) == "" {
			continue
		}
		if len(out) == claudeMaxAskList {
			break
		}
		out = append(out, ToolAnswer{Question: askText(q), Answer: askText(a)})
	}
	return out
}

// askText is one text of an AskUserQuestion card: its question cut the same
// way in the call and in the answers, so the card can match them.
func askText(s string) string {
	s, _ = clampText(strings.TrimSpace(stripANSI(s)), claudeMaxAskText)
	return s
}

// claudeAskQuestions reads AskUserQuestion's questions for its card: each
// header, question and option, the list and every text capped; the second
// result says some were left out or cut.
func claudeAskQuestions(in map[string]any) ([]ToolQuestion, bool) {
	list, _ := in["questions"].([]any)
	budget, clipped := claudeMaxAsk, false
	var out []ToolQuestion
	take := func(s string) (string, bool) {
		t := askText(s)
		if len(t) > budget {
			return "", false
		}
		budget -= len(t)
		clipped = clipped || len(t) < len(strings.TrimSpace(stripANSI(s)))
		return t, true
	}
	for _, x := range list {
		m, _ := x.(map[string]any)
		text, ok := take(jsonStr(m["question"]))
		if !ok || len(out) == claudeMaxAskList {
			return out, true
		}
		if text == "" {
			continue
		}
		header, ok := take(oneLine(jsonStr(m["header"])))
		if !ok {
			return out, true
		}
		multi, _ := m["multiSelect"].(bool)
		q := ToolQuestion{Header: header, Question: text, MultiSelect: multi}
		opts, _ := m["options"].([]any)
		for _, o := range opts {
			om, _ := o.(map[string]any)
			label, ok1 := take(jsonStr(om["label"]))
			desc, ok2 := take(jsonStr(om["description"]))
			if !ok1 || !ok2 || len(q.Options) == claudeMaxAskList {
				clipped = true
				break
			}
			if label != "" {
				q.Options = append(q.Options, ToolOption{Label: label, Description: desc})
			}
		}
		out = append(out, q)
	}
	return out, clipped
}

// toolResultText flattens a tool output: a string, or a list of blocks of
// which those carrying text are kept (Claude Code's text blocks, Codex's
// input_text and inputText content items).
func toolResultText(content any) string {
	switch c := content.(type) {
	case string:
		return c
	case []any:
		var texts []string
		for _, item := range c {
			b, _ := item.(map[string]any)
			if t := jsonStr(b["text"]); t != "" {
				texts = append(texts, t)
			}
		}
		return strings.Join(texts, "\n")
	}
	return ""
}

// claudeToolInput is a Claude Code call's input in one line: for its Skill
// tool the skill that ran (its args, sorted first, say only what for).
func claudeToolInput(name string, in map[string]any) string {
	// AskUserQuestion: its first question (its header if it has none)
	if name == "AskUserQuestion" {
		list, _ := in["questions"].([]any)
		if len(list) > 0 {
			m, _ := list[0].(map[string]any)
			if s := cmp.Or(strings.TrimSpace(jsonStr(m["question"])), strings.TrimSpace(jsonStr(m["header"]))); s != "" {
				return oneLine(s)
			}
		}
		return ""
	}
	if name == "Skill" {
		if s := strings.TrimSpace(jsonStr(in["skill"])); s != "" {
			return oneLine(s)
		}
	}
	return summarizeToolInput(in)
}

// summarizeToolInput turns a tool call's input into one line: the argument
// that names what the call acts on, else its first string value.
func summarizeToolInput(in map[string]any) string {
	str := func(v any) string {
		switch v := v.(type) {
		case string:
			return strings.TrimSpace(v)
		case []any:
			var parts []string
			for _, x := range v {
				if s, ok := x.(string); ok {
					parts = append(parts, s)
				}
			}
			return strings.TrimSpace(strings.Join(parts, " "))
		}
		return ""
	}
	// Order matters: Grep has both pattern and path, and the pattern is what
	// was searched for.
	for _, k := range []string{"file_path", "command", "pattern", "query", "url", "path", "description", "prompt"} {
		if s := str(in[k]); s != "" {
			return oneLine(s)
		}
	}
	keys := make([]string, 0, len(in))
	for k := range in {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		if s, ok := in[k].(string); ok && strings.TrimSpace(s) != "" {
			return oneLine(s)
		}
	}
	return ""
}

// claudeToolDetail reads what a tool call's card shows: the description the
// model gave it (a Skill's args), a Bash command whole, and the text of Edit,
// MultiEdit and Write. Edits of a file the Files view would not show without
// reveal are left out, as its diff is.
func claudeToolDetail(tool string, in map[string]any) *ToolDetail {
	d := &ToolDetail{}
	if s := jsonStr(in["description"]); strings.TrimSpace(s) != "" {
		d.Description = oneLine(s)
	}
	// A skill's args say what it was asked to do, as a description would
	if tool == "Skill" {
		if s := jsonStr(in["args"]); strings.TrimSpace(s) != "" {
			d.Description = oneLine(s)
		}
	}
	if tool == "Bash" {
		if s := strings.TrimSpace(jsonStr(in["command"])); s != "" {
			d.Command, d.Clipped = clampText(stripANSI(s), claudeMaxCommand)
		}
	}
	if tool == "AskUserQuestion" {
		var clipped bool
		d.Questions, clipped = claudeAskQuestions(in)
		d.Clipped = d.Clipped || clipped
	}
	var edits []ToolEdit
	switch tool {
	case "Edit":
		edits = []ToolEdit{{Old: jsonStr(in["old_string"]), New: jsonStr(in["new_string"])}}
	case "MultiEdit":
		list, _ := in["edits"].([]any)
		for _, x := range list {
			m, _ := x.(map[string]any)
			edits = append(edits, ToolEdit{Old: jsonStr(m["old_string"]), New: jsonStr(m["new_string"])})
		}
	case "Write":
		edits = []ToolEdit{{New: jsonStr(in["content"])}}
	}
	if len(edits) > 0 {
		if claudeInputSensitive(in) {
			d.Hidden = true
		} else {
			var clipped bool
			d.Edits, clipped = clampEdits(edits, claudeMaxEdits)
			d.Clipped = d.Clipped || clipped
		}
	}
	if d.Description == "" && d.Command == "" && len(d.Edits) == 0 && len(d.Questions) == 0 && !d.Hidden {
		return nil
	}
	return d
}

// clampEdits keeps edits while their text fits in limit bytes; the one that
// crosses it is cut, the rest are dropped.
func clampEdits(edits []ToolEdit, limit int) ([]ToolEdit, bool) {
	out := make([]ToolEdit, 0, len(edits))
	for _, e := range edits {
		e.Old, e.New = stripANSI(e.Old), stripANSI(e.New)
		if e.Old == "" && e.New == "" {
			continue
		}
		var c1, c2 bool
		e.Old, c1 = clampText(e.Old, limit)
		limit -= len(e.Old)
		e.New, c2 = clampText(e.New, limit)
		limit -= len(e.New)
		out = append(out, e)
		if c1 || c2 {
			return out, true
		}
	}
	return out, false
}

func oneLine(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	if len(s) > claudeMaxSummary {
		s, _ = clampText(s, claudeMaxSummary)
		s += "…"
	}
	return s
}

// ansiRe matches CSI sequences and two-character escapes; transcript text is
// rendered as text, so a colour code would show as garbage.
var ansiRe = regexp.MustCompile("\x1b\\[[0-9;?]*[ -/]*[@-~]|\x1b[@-Z\\\\-_]")

func stripANSI(s string) string {
	if !strings.Contains(s, "\x1b") {
		return s
	}
	return ansiRe.ReplaceAllString(s, "")
}

// claudeSessionFile is <claudeDir>/sessions/<pid>.json, which Claude Code
// writes for every interactive process and does not remove when it exits.
type claudeSessionFile struct {
	PID         int    `json:"pid"`
	SessionID   string `json:"sessionId"`
	Status      string `json:"status"`
	ProcStart   string `json:"procStart"`
	ProcStartFt string `json:"procStartFt"` // Windows: process creation FILETIME
	PIDDomain   string `json:"pidDomain"`
}

// readClaudeSessionFile reads the session file of pid, if Claude Code wrote one.
func readClaudeSessionFile(claudeDir string, pid int) (claudeSessionFile, bool) {
	var f claudeSessionFile
	fh, err := os.OpenFile(filepath.Join(claudeDir, "sessions", fmt.Sprintf("%d.json", pid)), os.O_RDONLY|openNonblock, 0)
	if err != nil {
		return f, false
	}
	defer fh.Close()
	// Only a regular file, read up to a limit: a FIFO or a link to a device
	// must not block or exhaust memory (openNonblock: opening a FIFO does
	// not wait for a writer).
	if fi, err := fh.Stat(); err != nil || !fi.Mode().IsRegular() {
		return f, false
	}
	const limit = 64 * 1024
	b, err := io.ReadAll(io.LimitReader(fh, limit+1))
	if err != nil || len(b) > limit || json.Unmarshal(b, &f) != nil || f.PID != pid {
		return f, false
	}
	return f, true
}

// procStart is the start-time token the file records for its process.
func (f claudeSessionFile) procStart() string {
	if f.ProcStartFt != "" {
		return f.ProcStartFt
	}
	return f.ProcStart
}

// claudeStatus maps a session file status to the badge statuses: busy while
// a turn runs, waiting while a dialog is open, idle otherwise. shell: the
// turn is done and background shells it started still run (Claude Code
// 2.1.330; before, the file said idle then): it takes a message as when
// idle, and its screen's line names what still runs.
func claudeStatus(s string) string {
	switch s {
	case "busy":
		return "working"
	case "idle", "shell":
		return "idle"
	case "waiting": // a dialog is open (measured on 2.1.286)
		return "blocked"
	}
	return "unknown"
}
