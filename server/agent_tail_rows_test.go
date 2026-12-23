package main

import (
	"fmt"
	"io"
	"math/rand/v2"
	"reflect"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
)

// journalLines writes n random lines of one agent's transcript: messages,
// calls with their results some rows later, rows that change an entry before
// them, rows that show nothing, and texts of up to maxText bytes.
type journalLines func(r *rand.Rand, n, maxText int) string

func claudeLines(sidechain bool) journalLines {
	return func(r *rand.Rand, n, maxText int) string {
		var b strings.Builder
		var open []string // calls without a result yet
		row := func(i int, typ, extra, content string) {
			fmt.Fprintf(&b, `{"type":"%s","uuid":"u%d","parentUuid":"u%d","isSidechain":%t%s,"timestamp":"2026-01-01T00:00:00Z","cwd":"/w","message":{"role":"%s","model":"m%d","usage":{"input_tokens":%d},"content":%s}}`+"\n",
				typ, i, i-1, sidechain, extra, typ, i%3, i, content)
		}
		image := `{"type":"image","source":{"type":"base64","media_type":"image/png","data":"AAAA"}}`
		for i := range n {
			text := strings.Repeat("x", r.IntN(maxText)+1)
			switch k := r.IntN(12); {
			case k < 3:
				id := fmt.Sprintf("call%d", i)
				open = append(open, id)
				row(i, "assistant", "", `[{"type":"text","text":"`+text+`"},{"type":"tool_use","id":"`+id+`","name":"Bash","input":{"command":"ls `+text+`"}}]`)
			case k < 6 && len(open) > 0:
				j := r.IntN(len(open))
				row(i, "user", "", `[{"type":"tool_result","tool_use_id":"`+open[j]+`","content":"`+text+`"}]`)
				open = append(open[:j], open[j+1:]...)
			case k == 6:
				row(i, "user", "", `"<command-name>/go</command-name><command-args>now</command-args>"`)
			case k == 7: // images of the command when it is the row before
				row(i, "user", `,"isMeta":true`, `[`+image+`,`+image+`]`)
			case k == 8:
				row(i, "user", "", `[{"type":"text","text":"see"},`+image+`]`)
			case k == 9:
				b.WriteString(`{"type":"mode","mode":"` + text + `"}` + "\n")
			case k == 10:
				b.WriteString("not json, \"user\"\n\n")
			default:
				row(i, "assistant", "", `[{"type":"text","text":"é`+text+`"}]`)
			}
		}
		return b.String()
	}
}

func codexLines(r *rand.Rand, n, maxText int) string {
	var b strings.Builder
	event := func(payload string) {
		b.WriteString(`{"timestamp":"2026-01-01T00:00:00Z","type":"event_msg","payload":` + payload + "}\n")
	}
	for i := range n {
		text := strings.Repeat("x", r.IntN(maxText)+1)
		switch r.IntN(9) {
		case 0:
			event(`{"type":"task_started"}`)
		case 1:
			event(`{"type":"task_complete"}`)
		case 2, 3:
			event(fmt.Sprintf(`{"type":"token_count","info":{"last_token_usage":{"total_tokens":%d},"model_context_window":1000}}`, i))
		case 4:
			event(`{"type":"user_message","message":"` + text + `"}`)
		case 5:
			event(`{"type":"agent_message","message":"` + text + `"}`)
		case 6:
			event(fmt.Sprintf(`{"type":"item_completed","item":{"type":"CommandExecution","id":"c%d","command":"ls","aggregated_output":"%s","exit_code":0}}`, i, text))
		case 7:
			event(`{"type":"agent_message","message":""}`) // known, shows nothing
		default:
			b.WriteString(`{"type":"response_item","payload":"` + text + `"}` + "\n")
		}
	}
	return b.String()
}

var tailJournals = []struct {
	name    string
	adapter journalAdapter
	lines   journalLines
}{
	{"claude", claudeJournal{}, claudeLines(false)},
	{"claude subagent", claudeSubagentJournal{}, claudeLines(true)},
	{"codex", codexJournal{}, codexLines},
}

// checkTail compares readTailMemo with readTail at end and returns how many
// bytes readTailMemo read.
func checkTail(t *testing.T, a journalAdapter, journal string, end int, file string) int64 {
	t.Helper()
	c := &countingReader{r: strings.NewReader(journal[:end])}
	got, err := readTailMemo(a, c, int64(end), "s1", file)
	if err != nil {
		t.Fatal(err)
	}
	want, err := readTail(a, strings.NewReader(journal[:end]), int64(end))
	if err != nil {
		t.Fatal(err)
	}
	if got.start != want.start || got.end != want.end || len(got.entries) != len(want.entries) {
		t.Fatalf("end %d: page [%d, %d) of %d entries, readTail has [%d, %d) of %d",
			end, got.start, got.end, len(got.entries), want.start, want.end, len(want.entries))
	}
	for i := range want.entries {
		if !reflect.DeepEqual(got.entries[i], want.entries[i]) {
			t.Fatalf("end %d, entry %d:\n got %+v\nwant %+v", end, i, got.entries[i], want.entries[i])
		}
	}
	return c.n.Load()
}

func TestReadTailMemoOfAGrowingTranscriptIsReadTail(t *testing.T) {
	for _, j := range tailJournals {
		for _, size := range []struct {
			name             string
			lines, text      int
			steps, maxGrowth int
		}{
			{"every byte", 12, 20, 0, 1},
			{"one window", 900, 200, 120, 2000},
			{"several windows", 700, 6000, 60, 40_000},
			{"past the cap", 500, 60_000, 12, 200_000},
		} {
			t.Run(j.name+"/"+size.name, func(t *testing.T) {
				t.Parallel()
				for seed := range uint64(3) {
					r := rand.New(rand.NewPCG(seed, 7))
					journal := j.lines(r, size.lines, size.text)
					file := fmt.Sprint(t.Name(), seed)
					end := 0
					if size.steps > 0 {
						end = max(0, len(journal)-size.steps*size.maxGrowth/2)
					}
					for ; end < len(journal); end += 1 + r.IntN(size.maxGrowth) {
						checkTail(t, j.adapter, journal, end, file)
						if r.IntN(4) == 0 { // up to a line end exactly
							if n := strings.IndexByte(journal[end:], '\n'); n >= 0 {
								end += n + 1
								checkTail(t, j.adapter, journal, end, file)
							}
						}
					}
					checkTail(t, j.adapter, journal, len(journal), file)
				}
			})
		}
	}
}

// countingJournal counts the bytes it is given to decode.
type countingJournal struct {
	journalAdapter
	n *atomic.Int64
}

func (c countingJournal) Rows(r io.Reader, start int64) ([]journalRow, int64) {
	c.n.Add(r.(*io.SectionReader).Size())
	return c.journalAdapter.Rows(r, start)
}

func TestReadTailMemoDecodesOnlyWhatWasAdded(t *testing.T) {
	for _, j := range tailJournals {
		t.Run(j.name, func(t *testing.T) {
			r := rand.New(rand.NewPCG(1, 1))
			journal := j.lines(r, 2000, 300)
			a := countingJournal{j.adapter, new(atomic.Int64)}
			checkTail(t, a, journal, len(journal), t.Name())
			if n := a.n.Load(); n < agentTailChunk/2 {
				t.Fatalf("the first read decoded %d bytes", n)
			}
			for range 5 {
				added := j.lines(r, 3, 300)
				cut := len(journal) + len(added)/2
				journal += added
				for _, end := range []int{cut, len(journal)} {
					a.n.Store(0)
					read := checkTail(t, a, journal, end, t.Name())
					if n := a.n.Load(); n > int64(len(added)) {
						t.Fatalf("%d bytes were added, %d decoded", len(added), n)
					}
					// What the rows kept were decoded from is read once more
					// to be compared: a window and what is left of one block,
					// besides the look for a line start
					if limit := int64(agentTailChunk + tailBlockLen + 3*len(added) + 8*1024); read > limit {
						t.Fatalf("%d bytes were read, at most %d expected", read, limit)
					}
				}
			}
		})
	}
}

func TestReadTailMemoOfAFileWrittenOver(t *testing.T) {
	for _, j := range tailJournals {
		t.Run(j.name, func(t *testing.T) {
			r := rand.New(rand.NewPCG(2, 2))
			journal := j.lines(r, 600, 300)
			checkTail(t, j.adapter, journal, len(journal), t.Name())
			// Cut short, at a line end and inside a line
			cut := strings.LastIndexByte(journal[:len(journal)-2000], '\n') + 1
			checkTail(t, j.adapter, journal, cut, t.Name())
			checkTail(t, j.adapter, journal, cut-5, t.Name())
			checkTail(t, j.adapter, journal, len(journal), t.Name())
			// Cut and written on past where it ended, under one identity
			journal = journal[:cut] + j.lines(r, 100, 300)
			checkTail(t, j.adapter, journal, len(journal), t.Name())
			// Another transcript, longer
			journal = j.lines(r, 900, 300)
			checkTail(t, j.adapter, journal, len(journal), t.Name())
		})
	}
}

// maskText hides the text of the first line at or after entry i of the tail
// page whose text the page shows, in place: as many bytes as before.
func maskText(t *testing.T, a journalAdapter, journal string, page transcriptPage, i int) string {
	t.Helper()
	for ; i < len(page.entries); i++ {
		off := int(page.entries[i].off)
		line := journal[off : off+strings.IndexByte(journal[off:], '\n')]
		masked := journal[:off] + strings.ReplaceAll(line, "x", "#") + journal[off+len(line):]
		got, err := readTail(a, strings.NewReader(masked), int64(len(masked)))
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(got, page) {
			return masked
		}
	}
	t.Fatal("no text to hide")
	return ""
}

// A line changed in place, as a tool that hides a secret does, is not shown
// as it was once the file has grown.
func TestReadTailMemoOfALineChangedInPlace(t *testing.T) {
	for _, j := range tailJournals {
		for _, size := range []struct {
			name        string
			lines, text int
		}{{"one window", 2000, 300}, {"several windows", 700, 6000}} {
			for _, at := range []string{"start", "middle", "end"} {
				t.Run(j.name+"/"+size.name+"/"+at, func(t *testing.T) {
					r := rand.New(rand.NewPCG(6, 6))
					journal := j.lines(r, size.lines, size.text)
					// Changed after a first read, then after one that went on
					// from it
					for range 2 {
						checkTail(t, j.adapter, journal, len(journal), t.Name())
						page, err := readTail(j.adapter, strings.NewReader(journal), int64(len(journal)))
						if err != nil {
							t.Fatal(err)
						}
						i := map[string]int{"start": 0, "middle": len(page.entries) / 2, "end": len(page.entries) - 8}[at]
						// Grown by a line that shows nothing: the page still
						// starts where it did
						journal = maskText(t, j.adapter, journal, page, i) + `{"type":"mode","mode":"x"}` + "\n"
						checkTail(t, j.adapter, journal, len(journal), t.Name())
						journal += j.lines(r, 3, 300)
					}
				})
			}
		}
	}
}

// Any byte changed, a line end too, while the file grows to any byte.
func TestReadTailMemoOfBytesChangedInPlace(t *testing.T) {
	for _, j := range tailJournals {
		t.Run(j.name, func(t *testing.T) {
			t.Parallel()
			r := rand.New(rand.NewPCG(8, 8))
			journal := []byte(j.lines(r, 1500, 600))
			end := len(journal) / 2
			for end < len(journal) {
				checkTail(t, j.adapter, string(journal), end, t.Name())
				if r.IntN(3) > 0 {
					back := 1 + r.IntN([]int{10, 5000, 300_000}[r.IntN(3)])
					journal[max(0, end-back)] = "\n#\"x"[r.IntN(4)]
				}
				end += 1 + r.IntN(6000)
			}
		})
	}
}

// flakyReader fails the reads from the from-th to the one before the to-th.
type flakyReader struct {
	r           io.ReaderAt
	n, from, to int
}

func (f *flakyReader) ReadAt(p []byte, off int64) (int, error) {
	f.n++
	if f.n > f.from && f.n <= f.to {
		return 0, io.ErrUnexpectedEOF
	}
	return f.r.ReadAt(p, off)
}

// Reads that fail for a while leave nothing behind that a later page is made
// from. Here the first window holds enough entries, results among them whose
// calls are before it; the last page reads further back and needs the calls.
func TestReadTailMemoAfterReadsFailedForAWhile(t *testing.T) {
	silent := `{"type":"mode","mode":"` + strings.Repeat("x", 1000) + `"}` + "\n"
	var b strings.Builder
	for b.Len() < agentTailMax {
		b.WriteString(silent)
	}
	row := func(typ, content string) {
		b.WriteString(`{"type":"` + typ + `","uuid":"u","timestamp":"2026-01-01T00:00:00Z","message":{"role":"` + typ + `","content":[` + content + "]}}\n")
	}
	for i := range 150 {
		row("assistant", fmt.Sprintf(`{"type":"tool_use","id":"c%d","name":"Bash","input":{"command":"ls"}}`, i))
	}
	for i := range 300 {
		if i%2 == 0 {
			row("user", fmt.Sprintf(`{"type":"tool_result","tool_use_id":"c%d","content":"%s"}`, i/2, strings.Repeat("y", 800)))
		} else {
			row("assistant", `{"type":"text","text":"`+strings.Repeat("y", 800)+`"}`)
		}
	}
	first := b.Len()
	b.WriteString(claudeTextRow("b", "assistant", "more"))
	second := b.Len()
	b.WriteString(strings.Repeat(silent, 150))
	journal := b.String()
	for from := range 12 {
		for to := from + 1; to <= from+16; to++ {
			file := fmt.Sprint(t.Name(), from, to)
			checkTail(t, claudeJournal{}, journal, first, file)
			f := &flakyReader{r: strings.NewReader(journal), from: from, to: to}
			if _, err := readTailMemo(claudeJournal{}, f, int64(second), "s1", file); err != nil {
				t.Fatal(err)
			}
			checkTail(t, claudeJournal{}, journal, len(journal), file)
		}
	}
}

func TestReadTailMemoOfAnUnfinishedLongLine(t *testing.T) {
	journal := claudeTextRow("u1", "user", "hello") + claudeTextRow("a1", "assistant", strings.Repeat("y", agentMaxLine+1000)) +
		claudeTextRow("u2", "user", "again")
	first := strings.IndexByte(journal, '\n') + 1
	for _, end := range []int{first, first + 100, first + agentTailChunk - 1, first + agentMaxLine, len(journal) - 200, len(journal) - 1, len(journal)} {
		checkTail(t, claudeJournal{}, journal, end, t.Name())
	}
}

// cutReader fails every read that touches the bytes from bad on.
type cutReader struct {
	r   *strings.Reader
	bad int64
}

func (f cutReader) ReadAt(p []byte, off int64) (int, error) {
	if off >= f.bad {
		return 0, io.ErrUnexpectedEOF
	}
	n, err := f.r.ReadAt(p[:min(int64(len(p)), f.bad-off)], off)
	if err == nil && n < len(p) {
		err = io.ErrUnexpectedEOF
	}
	return n, err
}

// A read that fails part way answers with what it got, as readTail does, and
// the next one goes on from there.
func TestReadTailMemoAfterAFailedRead(t *testing.T) {
	r := rand.New(rand.NewPCG(3, 3))
	journal := claudeLines(false)(r, 300, 100)
	half := len(journal) / 2
	checkTail(t, claudeJournal{}, journal, half, t.Name())
	f := cutReader{strings.NewReader(journal), int64(half + 5000)}
	end := int64(half + 9000)
	got, err := readTailMemo(claudeJournal{}, f, end, "s1", t.Name())
	want, _ := readTail(claudeJournal{}, f, end)
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("page [%d, %d), %v; readTail has [%d, %d)", got.start, got.end, err, want.start, want.end)
	}
	checkTail(t, claudeJournal{}, journal, half+9001, t.Name())
}

// Reads of one transcript at once share the rows kept, never change them.
func TestReadTailMemoReadAtOnce(t *testing.T) {
	for _, j := range tailJournals {
		t.Run(j.name, func(t *testing.T) {
			r := rand.New(rand.NewPCG(5, 5))
			journal := j.lines(r, 400, 200)
			end := len(journal)
			for range 10 {
				checkTail(t, j.adapter, journal, end, t.Name())
				journal += j.lines(r, 5, 200)
				var wg sync.WaitGroup
				for i := range 4 {
					at := end + (len(journal)-end)*(i+1)/4
					wg.Go(func() {
						got, err := readTailMemo(j.adapter, strings.NewReader(journal), int64(at), "s1", t.Name())
						want, _ := readTail(j.adapter, strings.NewReader(journal), int64(at))
						if err != nil || !reflect.DeepEqual(got, want) {
							t.Errorf("end %d: another page than readTail's, %v", at, err)
						}
						for i := range got.entries { // as addImageRefs does
							for k := range got.entries[i].Parts {
								got.entries[i].Parts[k].Image = "ref"
							}
						}
					})
				}
				wg.Wait()
				end = len(journal)
			}
		})
	}
}

func TestTailMemoBoundsTheRowsKept(t *testing.T) {
	m := &tailMemo{files: map[tailMemoKey]tailMemoEntry{}}
	kept := func() (n int, size int64) {
		for _, e := range m.files {
			if e.rows != nil {
				n++
			}
			size += e.rows.bytes()
		}
		return n, size
	}
	put := func(i int, size int64) {
		m.put(tailMemoKey{file: fmt.Sprint(i)}, tailMemoEntry{end: 1, rows: &tailRows{size: size}})
	}
	for i := range 100 {
		put(i%30, tailRowsMax/3)
		if _, size := kept(); size != m.size || size > tailRowsTotal {
			t.Fatalf("%d bytes of rows kept, %d counted, at most %d", size, m.size, tailRowsTotal)
		}
	}
	if len(m.files) != 30 {
		t.Fatalf("dropping rows dropped pages: %d of 30 left", len(m.files))
	}
	for i := range tailMemoMax + 1 {
		put(1000+i, 1)
	}
	if n, size := kept(); size != m.size || n > tailMemoMax {
		t.Fatalf("%d transcripts, %d bytes kept, %d counted", n, size, m.size)
	}

	// Rows past the limit of one transcript are not kept.
	big := &tailRows{end: 1, rows: []journalRow{{size: tailRowsMax + 1}}}
	if big.trimmed() != nil {
		t.Fatal("rows past tailRowsMax were kept")
	}
}

// BenchmarkReadTailMemoGrown reads a transcript again after each line added.
func BenchmarkReadTailMemoGrown(b *testing.B) {
	for _, j := range tailJournals {
		for _, size := range []struct {
			name        string
			lines, text int
		}{{"small rows", 3000, 300}, {"large rows", 700, 20_000}} {
			b.Run(j.name+"/"+size.name, func(b *testing.B) {
				r := rand.New(rand.NewPCG(4, 4))
				journal := j.lines(r, size.lines, size.text)
				ends := []int64{int64(len(journal))}
				for range 64 {
					journal += j.lines(r, 1, 300)
					ends = append(ends, int64(len(journal)))
				}
				f := strings.NewReader(journal)
				b.ReportAllocs()
				for i := 0; b.Loop(); i++ {
					if i%len(ends) == 0 { // start over, untimed
						b.StopTimer()
						readTailMemo(j.adapter, f, ends[0], "bench", b.Name())
						i++
						b.StartTimer()
					}
					if _, err := readTailMemo(j.adapter, f, ends[i%len(ends)], "bench", b.Name()); err != nil {
						b.Fatal(err)
					}
				}
			})
		}
	}
}
