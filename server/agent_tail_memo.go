package main

import (
	"fmt"
	"io"
	"slices"
	"sync"
)

// The agent overview polls every few seconds and reads the end of every
// agent pane's transcript; readTail parses up to agentTailMax of it, JSON
// row by row, so with tens of panes each poll decoded tens of megabytes
// that had not changed since the last one. A transcript only grows (a new
// file under the name has another identity), so the tail page of one file
// identity up to one size stays what it was: tails keeps the last tail page
// read of each transcript, and a read up to the same end takes it instead of
// parsing again. A transcript that grew is read again from its end. Only
// tails go through it: an older page the Chat view pages back to would take
// the place of the tail the overview reads next. Where the system gives a
// file no identity (Windows), the key is the session and the end alone; a
// transcript only grows, so another file of one session at one size is not
// expected.

// tailMemoMax bounds the transcripts remembered; past it the memo starts
// over, as claudeModels does.
const tailMemoMax = 512

type tailMemoKey struct {
	adapter, session, file string
}

type tailMemoEntry struct {
	end  int64 // the end readTail was asked to read up to
	page transcriptPage
}

type tailMemo struct {
	mu    sync.Mutex
	files map[tailMemoKey]tailMemoEntry
}

var tails = &tailMemo{files: map[tailMemoKey]tailMemoEntry{}}

// readTailMemo is readTail of f, the transcript of session with identity
// file, up to end, from the memo when that file was last read up to end.
func readTailMemo(a journalAdapter, f io.ReaderAt, end int64, session, file string) (transcriptPage, error) {
	key := tailMemoKey{fmt.Sprintf("%T", a), session, file}
	tails.mu.Lock()
	e, ok := tails.files[key]
	tails.mu.Unlock()
	if ok && e.end == end {
		return clonePage(e.page), nil
	}
	page, err := readTail(a, f, end)
	if err != nil {
		return page, err
	}
	tails.mu.Lock()
	if len(tails.files) >= tailMemoMax {
		clear(tails.files)
	}
	tails.files[key] = tailMemoEntry{end: end, page: clonePage(page)}
	tails.mu.Unlock()
	return page, nil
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
