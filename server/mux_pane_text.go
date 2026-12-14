package main

import (
	"bytes"
	"context"
	"log"
	"net/http"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	// defaultPaneTextLines is how many history lines a text read asks for
	// when the client names none.
	defaultPaneTextLines = 1000
	// maxPaneTextLines caps the history lines of one text read.
	maxPaneTextLines = 5000
	// maxPaneText caps the text one read returns, in bytes; past it the
	// oldest lines go.
	maxPaneText = 2 << 20
)

// tailBuffer keeps the last max bytes written to it (plus at most max more
// until the next compaction), so a long capture never sits whole in memory.
type tailBuffer struct {
	buf     []byte
	max     int
	dropped bool
}

func (t *tailBuffer) Write(p []byte) (int, error) {
	t.buf = append(t.buf, p...)
	if len(t.buf) > 2*t.max {
		t.compact()
	}
	return len(p), nil
}

// compact drops all but the last max bytes.
func (t *tailBuffer) compact() {
	if len(t.buf) <= t.max {
		return
	}
	t.buf = append(t.buf[:0], t.buf[len(t.buf)-t.max:]...)
	t.dropped = true
}

// text returns what was kept and whether older bytes were dropped. A cut
// starts after the first line break kept, so no line is returned in part.
func (t *tailBuffer) text() (string, bool) {
	t.compact()
	b := t.buf
	if t.dropped {
		if i := bytes.IndexByte(b, '\n'); i >= 0 {
			b = b[i+1:]
		} else {
			b = nil
		}
	}
	return string(b), t.dropped
}

// maxCursorScreen caps the screen a cursor read returns, in bytes: past it
// the cursor is not reported.
const maxCursorScreen = 1 << 20

// paneCursorReader is a backend that can tell where a pane's cursor is
// (tmux, never psmux). Herdr and herdr-core give no terminal cursor in
// what they read, Zellij none at all: their text comes without one.
type paneCursorReader interface {
	// ReadCursor reads, at once, the cursor's cell on the visible screen
	// and that screen's rows (unjoined, no escapes).
	ReadCursor(ctx context.Context, paneID string) (paneCursor, error)
}

// paneCursor is the cursor's column and row (from 0, in cells, on the
// visible screen) and the screen's rows as read with it.
type paneCursor struct {
	Col, Row int
	rows     []string
}

// cellsAtMost is how many cells s takes at most: one per ASCII character,
// two for any other (a wide letter takes two, most others one), so a row
// is never taken for shorter than it is.
func cellsAtMost(s string) int {
	n := 0
	for _, r := range s {
		if r < utf8.RuneSelf {
			n++
		} else {
			n += 2
		}
	}
	return n
}

// atEnd reports whether the cursor sits past the last character of text's
// last line, with nothing after it: the cursor's row holds something, every
// row below is blank, the row ends at or before the cursor's column, and
// the row is how text's last line ends (a line wrapped over several rows
// ends with its last one). The row is cleaned as text was, so text typed
// between the two reads makes them differ and the answer false.
func (c paneCursor) atEnd(text string) bool {
	if c.Row < 0 || c.Row >= len(c.rows) || c.Col < 0 {
		return false
	}
	for _, below := range c.rows[c.Row+1:] {
		if cleanPaneText(below) != "" {
			return false
		}
	}
	row := cleanPaneText(c.rows[c.Row])
	if row == "" || strings.Contains(row, "\n") || cellsAtMost(row) > c.Col {
		return false
	}
	last := text[strings.LastIndexByte(text, '\n')+1:]
	return strings.HasSuffix(last, row)
}

// cleanPaneText removes control characters other than tab and line break
// (ESC among them, so what is left of an escape sequence is plain text that
// drives nothing), carriage returns and invalid UTF-8 (a U+FFFD the program
// printed stays), and the blank lines at the bottom of the screen. Format
// characters (bidi, zero-width) stay: joined emoji and some scripts need
// them; the PWA shows them.
func cleanPaneText(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for len(s) > 0 {
		r, size := utf8.DecodeRuneInString(s)
		keep := r == '\n' || r == '\t' || !(r == utf8.RuneError && size == 1) && !unicode.IsControl(r)
		if keep {
			b.WriteString(s[:size])
		}
		s = s[size:]
	}
	lines := strings.Split(b.String(), "\n")
	for i, l := range lines {
		lines[i] = strings.TrimRight(l, " \t")
	}
	for len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	return strings.Join(lines, "\n")
}

// parsePaneTextLines reads the lines query: empty → the default, else an
// integer in 1..maxPaneTextLines.
func parsePaneTextLines(q string) (int, bool) {
	if q == "" {
		return defaultPaneTextLines, true
	}
	n, err := strconv.Atoi(q)
	if err != nil || n < 1 || n > maxPaneTextLines {
		return 0, false
	}
	return n, true
}

// handlePaneText answers GET /api/mux/panes/{id}/text?lines=N: the pane's
// plain text, its history and screen with wrapped lines joined. A same-site
// read like the snapshot, and refused to a view-only client: its role shows
// the screen only, never the history.
func handlePaneText(m Mux, agent *agentAPI) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !requireMethod(w, r, http.MethodGet) {
			return
		}
		if msg := crossSiteRejection(agent.allowed, r); msg != "" {
			jsonError(w, msg, http.StatusForbidden)
			return
		}
		if !requireWriteRole(w, r) {
			return
		}
		lines, ok := parsePaneTextLines(r.URL.Query().Get("lines"))
		if !ok {
			jsonErrorCode(w, "invalid_lines", "lines must be an integer from 1 to "+strconv.Itoa(maxPaneTextLines), http.StatusBadRequest)
			return
		}
		if !m.Caps().PaneText {
			jsonErrorCode(w, "unsupported", errUnsupported.Error(), http.StatusNotImplemented)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), muxTimeout)
		defer cancel()
		buf := &tailBuffer{max: maxPaneText}
		more, err := m.ReadText(ctx, r.PathValue("id"), lines, buf)
		if err != nil {
			muxError(w, m, "read text", err)
			return
		}
		text, truncated := buf.text()
		text = cleanPaneText(text)
		count := 0
		if text != "" {
			count = strings.Count(text, "\n") + 1
		}
		reply := map[string]any{"text": text, "lines": count, "truncated": truncated, "more": more && !truncated}
		// The cursor, read after the text: a failed read only leaves it out
		if cr, ok := m.(paneCursorReader); ok {
			if c, err := cr.ReadCursor(ctx, r.PathValue("id")); err != nil {
				log.Printf("pane text cursor: %v", err)
			} else {
				reply["cursor"] = map[string]any{"col": c.Col, "row": c.Row, "atEnd": c.atEnd(text)}
			}
		}
		w.Header().Set("Cache-Control", "no-store")
		jsonOK(w, reply)
	}
}
