package main

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"slices"
	"sort"
	"sync"
)

// The agent overview polls every few seconds and reads the end of every
// agent pane's transcript; readTail decodes up to agentTailMax of it, JSON
// row by row, so with tens of panes each poll decoded tens of megabytes
// that it had decoded for the last one. A transcript only grows (a new file
// under the name has another identity), so tails keeps, for each transcript:
//
//   - the last tail page read: a read up to the same end takes it as it is;
//   - the decoded rows that page was made from (tailRows): when the file has
//     grown, only what was added is decoded, and the page is made again from
//     the rows by the same code and the same windows as readTail, so it is
//     the page readTail returns.
//
// Only tails go through it: an older page the Chat view pages back to would
// take the place of the tail the overview reads next. Where the system gives
// a file no identity (Windows), the key is the session and the file name; a
// transcript only grows, so another file of one session at one size is not
// expected.

const (
	// tailMemoMax bounds the transcripts remembered; past it the memo starts
	// over, as claudeModels does.
	tailMemoMax = 512
	// tailRowsMax bounds the rows kept of one transcript, and tailRowsTotal
	// those of all, by journalRow.size. A transcript past the first is read
	// whole each time it grows; past the second all rows are dropped and
	// each transcript is read whole once more.
	tailRowsMax   = 4 * 1024 * 1024
	tailRowsTotal = 16 * 1024 * 1024
	// tailCheckLen is how much of the file before the end of the kept rows
	// must still be what it was for the rows to be used.
	tailCheckLen = 4 * 1024
)

type tailMemoKey struct {
	adapter, session, file string
}

type tailMemoEntry struct {
	end  int64 // the end readTail was asked to read up to
	page transcriptPage
	rows *tailRows // nil when not kept; never changed once stored
}

type tailMemo struct {
	mu    sync.Mutex
	files map[tailMemoKey]tailMemoEntry
	size  int64 // of the rows of all files
}

var tails = &tailMemo{files: map[tailMemoKey]tailMemoEntry{}}

// readTailMemo is readTail of f, the transcript of session with identity
// file, up to end, decoding only what the memo does not hold.
func readTailMemo(a journalAdapter, f io.ReaderAt, end int64, session, file string) (transcriptPage, error) {
	key := tailMemoKey{fmt.Sprintf("%T", a), session, file}
	tails.mu.Lock()
	e, ok := tails.files[key]
	tails.mu.Unlock()
	if ok && e.end == end {
		return clonePage(e.page), nil
	}
	rows := e.rows.grown(a, f, end)
	page, err := tailPage(end, func(lo, hi int64) (transcriptPage, error) { return rows.parse(a, f, lo, hi) })
	if err == nil {
		rows = rows.trimmed(f)
	} else {
		rows = nil
		if page, err = readTail(a, f, end); err != nil {
			return page, err
		}
	}
	tails.put(key, tailMemoEntry{end: end, page: clonePage(page), rows: rows})
	return page, nil
}

func (m *tailMemo) put(key tailMemoKey, e tailMemoEntry) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(m.files) >= tailMemoMax {
		clear(m.files)
		m.size = 0
	}
	m.size += e.rows.bytes() - m.files[key].rows.bytes()
	m.files[key] = e
	if m.size > tailRowsTotal {
		for k, old := range m.files {
			if k != key {
				old.rows = nil
				m.files[k] = old
			}
		}
		m.size = e.rows.bytes()
	}
}

// tailRows is the decoded rows of the complete lines in [start, end) of a
// transcript, both line starts. Before anything is read, end is -1.
type tailRows struct {
	start, end int64
	rows       []journalRow
	used       int64 // where the last range parse was asked for starts
	size       int64
	check      [sha256.Size]byte // of the tailCheckLen bytes before end
}

var errTailRows = errors.New("transcript rows do not join")

// grown is a copy of t with the lines added up to end, or an empty one, which
// is read from the end again, when t cannot be continued: there is none, the
// file is shorter or was written over, or more was added than the first
// window reads anyway.
func (t *tailRows) grown(a journalAdapter, f io.ReaderAt, end int64) *tailRows {
	if t == nil || end < t.end || end-t.end > agentTailChunk {
		return &tailRows{end: -1}
	}
	if check, ok := tailCheck(f, t.end); !ok || check != t.check {
		return &tailRows{end: -1}
	}
	added, next := a.Rows(io.NewSectionReader(f, t.end, end-t.end), t.end)
	return &tailRows{start: t.start, end: next, rows: slices.Concat(t.rows, added)}
}

// parse is parseRange from the rows, reading those before them that are
// missing. tailPage asks for ranges from the end of the file back, so each
// ends at the end of the file or at a line start already in the rows.
func (t *tailRows) parse(a journalAdapter, f io.ReaderAt, lo, hi int64) (transcriptPage, error) {
	start, ok := lineStartIn(f, lo, hi)
	if !ok || start >= hi {
		return transcriptPage{start: hi, end: hi}, nil
	}
	switch {
	case t.end < 0:
		t.rows, t.end = a.Rows(io.NewSectionReader(f, start, hi-start), start)
		t.start = start
	case start < t.start:
		older, next := a.Rows(io.NewSectionReader(f, start, t.start-start), start)
		if next != t.start {
			return transcriptPage{}, errTailRows
		}
		t.rows, t.start = slices.Concat(older, t.rows), start
	case start > t.end:
		return transcriptPage{}, errTailRows // a read stopped short of start
	}
	t.used = start
	return transcriptPage{
		entries: a.Entries(t.rows[t.from(start):t.from(hi)]),
		start:   start, end: min(t.end, hi),
	}, nil
}

// from is the index of the first row at or after off.
func (t *tailRows) from(off int64) int {
	return sort.Search(len(t.rows), func(i int) bool { return t.rows[i].entry.off >= off })
}

// trimmed is t as the memo keeps it: only the rows the page just read was
// made from, since a later page starts no earlier but for a rare one that
// reads the missing rows again. nil when there is nothing to continue from,
// or too much.
func (t *tailRows) trimmed(f io.ReaderAt) *tailRows {
	if t.end <= 0 {
		return nil
	}
	check, ok := tailCheck(f, t.end)
	if !ok {
		return nil
	}
	// A copy, so the rows left out are freed
	kept := &tailRows{start: t.used, end: t.end, rows: slices.Clone(t.rows[t.from(t.used):]), check: check}
	for i := range kept.rows {
		kept.size += kept.rows[i].size
	}
	if kept.size > tailRowsMax {
		return nil
	}
	return kept
}

func (t *tailRows) bytes() int64 {
	if t == nil {
		return 0
	}
	return t.size
}

// tailCheck hashes the bytes of f right before end. Lines carry ids and
// times, so a file cut and written again past end does not have the same.
func tailCheck(f io.ReaderAt, end int64) (sum [sha256.Size]byte, ok bool) {
	b := make([]byte, min(end, tailCheckLen))
	if n, _ := f.ReadAt(b, end-int64(len(b))); n != len(b) {
		return sum, false
	}
	return sha256.Sum256(b), true
}

// clonePage copies the entries and their parts, which readJournal changes
// in place (addImageRefs), so no two reads share one.
func clonePage(p transcriptPage) transcriptPage {
	if p.entries == nil {
		return p
	}
	entries := slices.Clone(p.entries)
	for i := range entries {
		entries[i].Parts = slices.Clone(entries[i].Parts)
	}
	p.entries = entries
	return p
}
