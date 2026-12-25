package main

import (
	"context"
	"crypto/sha256"
	"io"
	"maps"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"
)

// The words of the history's sessions (what the user and the agent said),
// kept in memory for the history search: about a hundredth of what the
// transcripts hold, which is mostly tool results and pictures. Nothing is
// written to disk. A session is read once, chunk after chunk, and again only
// for what was appended since.

const (
	// historyTextIdle is how long the words stay after the last search.
	historyTextIdle = 10 * time.Minute
	// historyTextTail is how much of what was read is checked to be there
	// still, right before the place a grown file is read on from.
	historyTextTail = 4096
	// historyTextRow is about what one message costs beside its text.
	historyTextRow = 112
)

// Variables, so tests can lower them: how many bytes of words are kept, for
// every session, and how much of a transcript is read at a time.
var (
	historyTextMax   int64 = 64 << 20
	historyTextChunk int64 = 4 << 20
)

// historyMessage is one message of a transcript: off is its line's offset.
type historyMessage struct {
	off      int64
	id       string
	role, ts string
	text     string
}

// historyText is what was read of one session's transcript.
type historyText struct {
	messages []historyMessage
	// offs: the offset of every entry's line, shown words or not
	offs []int64
	// id, size and updated: the file as last read (openTranscript's identity
	// and size, the listing's time)
	id      string
	size    int64
	updated time.Time
	// next: where reading goes on, a line start; whole: all of size was read
	// (a last line still being written excepted)
	next  int64
	whole bool
	tail  [sha256.Size]byte
	cost  int64
	used  uint64
}

// historyTexts keeps the sessions' words, the least recently searched dropped
// past historyTextMax. One search at a time reads and changes the texts
// (historyAPI.searching); mu is for the timer that drops them all.
type historyTexts struct {
	mu    sync.Mutex
	texts map[string]*historyText
	clock uint64
	idle  *time.Timer
}

func newHistoryTexts() *historyTexts { return &historyTexts{texts: map[string]*historyText{}} }

// begin keeps the texts from being dropped during a search; end starts the
// wait after which they are.
func (x *historyTexts) begin() {
	x.mu.Lock()
	defer x.mu.Unlock()
	if x.idle != nil {
		x.idle.Stop()
	}
}

func (x *historyTexts) end(idle time.Duration) {
	x.mu.Lock()
	defer x.mu.Unlock()
	x.idle = time.AfterFunc(idle, x.drop)
}

func (x *historyTexts) drop() {
	x.mu.Lock()
	defer x.mu.Unlock()
	clear(x.texts)
}

// take returns the text kept under key, a new one when there is none, as the
// most recently used.
func (x *historyTexts) take(key string) *historyText {
	x.mu.Lock()
	defer x.mu.Unlock()
	t := x.texts[key]
	if t == nil {
		t = &historyText{}
		x.texts[key] = t
	}
	x.clock++
	t.used = x.clock
	return t
}

// trim drops the least recently used texts past historyTextMax, never the
// last one taken: a search that goes on inside a long session finds what it
// read of it.
func (x *historyTexts) trim() {
	x.mu.Lock()
	defer x.mu.Unlock()
	var total int64
	for _, t := range x.texts {
		total += t.cost
	}
	if total <= historyTextMax {
		return
	}
	keys := slices.SortedFunc(maps.Keys(x.texts), func(a, b string) int { return int(x.texts[a].used) - int(x.texts[b].used) })
	for _, k := range keys[:len(keys)-1] {
		if total <= historyTextMax {
			return
		}
		total -= x.texts[k].cost
		delete(x.texts, k)
	}
}

// read returns the words of s, whose file the listing saw change at updated.
// It stops after the chunk at which stop ends; whole is then false, and the
// next read goes on from there. A transcript that cannot be read has none.
func (x *historyTexts) read(ctx, stop context.Context, s AgentSession, updated time.Time) (t *historyText, whole bool) {
	adapter, ok := journalAdapters[s.Agent]
	if !ok {
		return &historyText{}, true
	}
	path, err := adapter.Locate(s)
	if err != nil {
		return &historyText{}, true
	}
	f, size, id, err := openTranscript(s, path)
	if err != nil {
		return &historyText{}, true
	}
	defer f.Close()
	t = x.take(path)
	defer x.trim()
	if !t.goesOn(f, id, size, updated) {
		*t = historyText{used: t.used}
	}
	if t.size != size {
		t.whole = false
	}
	t.id, t.size, t.updated = id, size, updated
	t.fill(ctx, stop, adapter, f)
	return t, t.whole
}

// goesOn reports whether the file open as f is the one t was read from, the
// same or longer: what was read of it holds.
func (t *historyText) goesOn(f io.ReaderAt, id string, size int64, updated time.Time) bool {
	if t.id != id || size < t.size {
		return false
	}
	if size == t.size {
		return updated.Equal(t.updated)
	}
	tail, ok := historyTailSum(f, t.next)
	return ok && tail == t.tail
}

// historyTailSum is the sum of the historyTextTail bytes before end.
func historyTailSum(f io.ReaderAt, end int64) (sum [sha256.Size]byte, ok bool) {
	b := make([]byte, min(historyTextTail, end))
	if n, _ := f.ReadAt(b, end-int64(len(b))); n < len(b) {
		return sum, false
	}
	return sha256.Sum256(b), true
}

// fill reads the rest of f into t, a chunk at least. A line longer than a
// chunk is read in one with what comes before it.
func (t *historyText) fill(ctx, stop context.Context, adapter journalAdapter, f io.ReaderAt) {
	if t.whole {
		return
	}
	for chunk := historyTextChunk; ctx.Err() == nil; {
		hi := min(t.next+chunk, t.size)
		rows, next := adapter.Rows(io.NewSectionReader(f, t.next, hi-t.next), t.next)
		if next == t.next && hi < t.size {
			chunk *= 2
			continue
		}
		t.add(adapter.Entries(rows))
		t.next, chunk = next, historyTextChunk
		t.tail, _ = historyTailSum(f, t.next)
		if hi == t.size {
			t.whole = true
			return
		}
		if stop.Err() != nil {
			return
		}
	}
}

// add keeps the words of entries: the text of the user's and the agent's
// messages, no tool part, no thinking, no note and no summary.
func (t *historyText) add(entries []TranscriptEntry) {
	for _, e := range entries {
		// In order, for openAt: a note Codex's parser adds late is left out
		if n := len(t.offs); n == 0 || t.offs[n-1] < e.off {
			t.offs = append(t.offs, e.off)
			t.cost += 8
		}
		if e.Role != "user" && e.Role != "assistant" {
			continue
		}
		var said []string
		for _, p := range e.Parts {
			if p.Kind == "text" && !p.note && p.Text != "" {
				said = append(said, p.Text)
			}
		}
		if len(said) == 0 {
			continue
		}
		// A copy: the parser's string may be a part of a longer one
		text := strings.Clone(historyWords(strings.Join(said, "\n")))
		t.messages = append(t.messages, historyMessage{off: e.off, id: strings.Clone(e.ID), role: e.Role, ts: strings.Clone(e.TS), text: text})
		t.cost += int64(len(text)+len(e.ID)) + historyTextRow
	}
}

// historyWords is s as searched and sent: a run of blanks as one space, no
// control or invisible character.
func historyWords(s string) string {
	blank := false
	return strings.Map(func(r rune) rune {
		switch {
		case unicode.IsSpace(r):
			if blank {
				return -1
			}
			blank = true
			return ' '
		case unicode.IsControl(r) || hiddenRune(r):
			return -1
		}
		blank = false
		return r
	}, s)
}
