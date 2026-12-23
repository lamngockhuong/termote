package main

import (
	"bytes"
	"errors"
	"fmt"
	"hash/maphash"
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
//     the page readTail returns. The bytes the rows were decoded from are
//     read and hashed again first (tailSums): a line changed in place, to
//     hide a secret say, must not be shown as it was. That costs a small
//     part of decoding them.
//
// A file changed in place without growing is not noticed until it grows.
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
	// tailBlockLen is how much of a transcript one hash covers, at most.
	tailBlockLen = 64 * 1024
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
		rows = rows.trimmed()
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
	used       int64 // where the last range parse read starts, -1 when none
	size       int64
	// sums are of the bytes the rows were decoded from, up to where the file
	// was read: past end when a line was still being written.
	sums  tailSums
	short bool // a read stopped before the end it was asked for
}

var errTailRows = errors.New("transcript rows do not join")

// grown is a copy of t with the lines added up to end, or an empty one, which
// is read from the end again, when t cannot be continued: there is none, the
// file is shorter or not what it was, or more was added than the first window
// reads anyway.
func (t *tailRows) grown(a journalAdapter, f io.ReaderAt, end int64) *tailRows {
	empty := &tailRows{end: -1, used: -1}
	if t == nil || end < t.sums.end() || end-t.end > agentTailChunk {
		return empty
	}
	// Read once, so what is decoded is what is hashed
	added := make([]byte, end-t.end)
	if n, _ := f.ReadAt(added, t.end); n != len(added) {
		return empty
	}
	sums, ok := t.sums.grown(f, added, t.end)
	if !ok {
		return empty
	}
	rows, next := a.Rows(io.NewSectionReader(bytes.NewReader(added), 0, int64(len(added))), t.end)
	return &tailRows{start: t.start, end: next, rows: slices.Concat(t.rows, rows), used: -1, sums: sums}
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
		h := &hashedReader{f: f}
		t.rows, t.end = a.Rows(io.NewSectionReader(h, start, hi-start), start)
		t.start, t.sums, t.short = start, h.sums, h.sums.end() != hi
	case start < t.start:
		h := &hashedReader{f: f}
		older, next := a.Rows(io.NewSectionReader(h, start, t.start-start), start)
		if next != t.start {
			return transcriptPage{}, errTailRows
		}
		t.rows, t.start = slices.Concat(older, t.rows), start
		t.sums = slices.Concat(h.sums, t.sums)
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
// reads the missing rows again. nil when there is nothing to continue from
// (no range could be read, or one not to its end), or too much.
func (t *tailRows) trimmed() *tailRows {
	if t.end <= 0 || t.used < 0 || t.short {
		return nil
	}
	// Copies, so what is left out is freed
	kept := &tailRows{
		start: t.used, end: t.end,
		rows: slices.Clone(t.rows[t.from(t.used):]),
		sums: t.sums.from(t.used),
	}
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

// tailSums are the hashes of a range of a transcript, in blocks of at most
// tailBlockLen that follow each other, so the start of the range can move on
// without hashing the rest again.
type tailSums []tailBlock

type tailBlock struct {
	off, end int64
	sum      uint64
}

// tailSeed is random for each process, so no file can be written to have the
// hash of another.
var tailSeed = maphash.MakeSeed()

var tailBlocks = sync.Pool{New: func() any { return new([tailBlockLen]byte) }}

func (s tailSums) end() int64 {
	if len(s) == 0 {
		return -1
	}
	return s[len(s)-1].end
}

// from is a copy of s without the blocks that end at or before off.
func (s tailSums) from(off int64) tailSums {
	return slices.Clone(s[sort.Search(len(s), func(i int) bool { return s[i].end > off }):])
}

// add hashes p, the bytes that follow the last block; h holds the state of
// that block. The first bytes of all are at off.
func (s tailSums) add(h *maphash.Hash, p []byte, off int64) tailSums {
	for len(p) > 0 {
		if len(s) > 0 {
			off = s.end()
		}
		if len(s) == 0 || off-s[len(s)-1].off >= tailBlockLen {
			h.Reset()
			s = append(s, tailBlock{off: off, end: off})
		}
		b := &s[len(s)-1]
		n := min(int64(len(p)), tailBlockLen-(b.end-b.off))
		h.Write(p[:n])
		b.end += n
		b.sum = h.Sum64()
		p = p[n:]
	}
	return s
}

// grown is s with the hashes up to the end of added, the bytes of the file
// from off on, once every block is found to be what it was: before off in f,
// from there in added.
func (s tailSums) grown(f io.ReaderAt, added []byte, off int64) (tailSums, bool) {
	var h maphash.Hash
	h.SetSeed(tailSeed)
	buf := tailBlocks.Get().(*[tailBlockLen]byte)
	defer tailBlocks.Put(buf)
	for _, b := range s {
		h.Reset()
		if b.off < off {
			p := buf[:min(b.end, off)-b.off]
			if n, _ := f.ReadAt(p, b.off); n != len(p) {
				return nil, false
			}
			h.Write(p)
		}
		if b.end > off {
			h.Write(added[max(b.off, off)-off : b.end-off])
		}
		if h.Sum64() != b.sum {
			return nil, false
		}
	}
	return slices.Clone(s).add(&h, added[s.end()-off:], off), true
}

// hashedReader hashes what is read of f, one range from its start on.
type hashedReader struct {
	f    io.ReaderAt
	h    maphash.Hash
	sums tailSums
}

func (r *hashedReader) ReadAt(p []byte, off int64) (int, error) {
	if len(r.sums) == 0 {
		r.h.SetSeed(tailSeed)
	}
	n, err := r.f.ReadAt(p, off)
	r.sums = r.sums.add(&r.h, p[:n], off)
	return n, err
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
