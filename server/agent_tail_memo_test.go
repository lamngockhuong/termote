package main

import (
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
)

// countingReader counts the bytes read through it.
type countingReader struct {
	r *strings.Reader
	n atomic.Int64
}

func (c *countingReader) ReadAt(p []byte, off int64) (int, error) {
	n, err := c.r.ReadAt(p, off)
	c.n.Add(int64(n))
	return n, err
}

func claudeTextRow(uuid, role, text string) string {
	return `{"type":"` + role + `","uuid":"` + uuid + `","timestamp":"2026-01-01T00:00:00Z","message":{"role":"` + role +
		`","content":[{"type":"text","text":"` + text + `"}]}}` + "\n"
}

func TestReadTailMemoReusesAnUnchangedTail(t *testing.T) {
	journal := claudeTextRow("u1", "user", "hello") + claudeTextRow("a1", "assistant", "hi there")
	c := &countingReader{r: strings.NewReader(journal)}
	size := int64(len(journal))
	file := t.Name() // an identity no other test uses

	first, err := readTailMemo(claudeJournal{}, c, size, "s1", file)
	if err != nil || len(first.entries) != 2 {
		t.Fatalf("first read: %d entries, %v", len(first.entries), err)
	}
	read := c.n.Load()
	if read == 0 {
		t.Fatal("the first read read nothing")
	}

	// The same file up to the same end: nothing is read again.
	second, err := readTailMemo(claudeJournal{}, c, size, "s1", file)
	if err != nil || len(second.entries) != 2 || second.start != first.start || second.end != first.end {
		t.Fatalf("second read: %+v, %v", second, err)
	}
	if c.n.Load() != read {
		t.Fatalf("an unchanged transcript was read again: %d bytes, then %d", read, c.n.Load())
	}

	// A change to one read's entries is not seen by another.
	second.entries[0].Parts[0].Text = "changed"
	third, _ := readTailMemo(claudeJournal{}, c, size, "s1", file)
	if third.entries[0].Parts[0].Text == "changed" {
		t.Fatal("two reads share an entry")
	}

	// The transcript grew: it is read again, and the new row is in.
	grown := journal + claudeTextRow("u2", "user", "again")
	g := &countingReader{r: strings.NewReader(grown)}
	page, err := readTailMemo(claudeJournal{}, g, int64(len(grown)), "s1", file)
	if err != nil || len(page.entries) != 3 {
		t.Fatalf("grown read: %d entries, %v", len(page.entries), err)
	}
	if g.n.Load() == 0 {
		t.Fatal("a grown transcript was not read")
	}

	// Another file identity (a new file under the name) is read on its own.
	other := &countingReader{r: strings.NewReader(journal)}
	if _, err := readTailMemo(claudeJournal{}, other, size, "s1", file+"-new"); err != nil || other.n.Load() == 0 {
		t.Fatalf("another identity was not read: %d bytes, %v", other.n.Load(), err)
	}
}

type nopCloseReader struct{ *countingReader }

func (nopCloseReader) Close() error { return nil }

func TestReadJournalOlderPageKeepsTheRememberedTail(t *testing.T) {
	var b strings.Builder
	for i := range agentMaxEntries + 50 {
		b.WriteString(claudeTextRow("u"+strconv.Itoa(i), "user", "hello"))
	}
	journal := b.String()
	c := &countingReader{r: strings.NewReader(journal)}
	f, size, file := nopCloseReader{c}, int64(len(journal)), t.Name()

	tail, err := readJournal(claudeJournal{}, f, size, file, "s1", transcriptResponse{}, "", "")
	if err != nil || tail.Before == "" {
		t.Fatalf("tail: %v, before %q", err, tail.Before)
	}
	older, err := readJournal(claudeJournal{}, f, size, file, "s1", transcriptResponse{}, "", tail.Before)
	if err != nil || len(older.Entries) != 50 {
		t.Fatalf("older page: %d entries, %v", len(older.Entries), err)
	}
	read := c.n.Load()
	again, err := readJournal(claudeJournal{}, f, size, file, "s1", transcriptResponse{}, "", "")
	if err != nil || len(again.Entries) != agentMaxEntries {
		t.Fatalf("tail again: %d entries, %v", len(again.Entries), err)
	}
	if c.n.Load() != read {
		t.Fatalf("reading an older page made the tail be read again: %d bytes", c.n.Load()-read)
	}
}
