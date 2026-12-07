package main

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

func mustHcDoc(t *testing.T, raw string) *hcDoc {
	t.Helper()
	d, err := parseHcDoc(json.RawMessage(raw))
	if err != nil || d == nil {
		t.Fatalf("parse %s: %v", raw, err)
	}
	return d
}

// sized is a live terminal of space/tab, cols x rows.
func sized(addr, space, tab string, cols, rows int, created int64) *hcTerminal {
	return hcTerm(addr, space, tab, cols, rows, created)
}

// seedNames is the names as "space/tab=name", sorted.
func seedNames(ns []hcSeedName) string {
	var out []string
	for _, n := range ns {
		out = append(out, n.space+"/"+n.tab+"="+n.name)
	}
	slices.Sort(out)
	return strings.Join(out, ",")
}

// seedShape is each space's tabs and trees: "sp1[tb1:(t1|t2) tb2:t3] sp2[...]".
func seedShape(l *hcLayout) string {
	var gs []string
	for _, g := range l.Groups {
		var ts []string
		for _, t := range g.Tabs {
			ts = append(ts, t.ID+":"+layoutShape(t.Root))
		}
		gs = append(gs, g.ID+"["+strings.Join(ts, " ")+"]")
	}
	return strings.Join(gs, " ")
}

func block(id, term string) string {
	return fmt.Sprintf(`{"id":%q,"type":"block","content":{"terminal":%q}}`, id, term)
}

func TestHcLayoutSeed(t *testing.T) {
	// The machine of the report: a space "termote", a tab "toi", one pane
	// herdr-app adopted (adopt:p:t1r).
	t.Run("leftover", func(t *testing.T) {
		doc := mustHcDoc(t, `{"spaces":[{"id":"sp1","name":"termote","folder":"/w","tabs":[
			{"id":"tb1","name":"toi","root":{"id":"tb1","type":"row","children":[`+block("adopt:p:t1r", "t1r")+`]}}]}]}`)
		l, names := seedHcLayout(doc, layoutTerms(sized("t1r", "sp1", "tb1", 80, 24, 1)))
		if seedShape(l) != "sp1[tb1:t1r]" || seedNames(names) != "sp1/=termote,sp1/tb1=toi" {
			t.Errorf("%s %s", seedShape(l), seedNames(names))
		}
	})
	// Rows and columns: the shares of the cells the terminals have now, a
	// row of three cut in halves.
	t.Run("tree", func(t *testing.T) {
		doc := mustHcDoc(t, `{"spaces":[{"id":"sp1","name":"","tabs":[
			{"id":"tb1","name":"","root":{"id":"tb1","type":"row","children":[`+block("a", "t1")+`,`+block("b", "t2")+`,`+block("c", "t3")+`]}},
			{"id":"tb2","name":"","root":{"id":"tb2","type":"column","children":[
				{"id":"r","type":"row","children":[`+block("d", "t4")+`,{"id":"m","type":"block","content":{"mod":"clock"},"size":{"px":120}}, `+block("e", "t5")+`]},
				`+block("f", "t6")+`]}}]}]}`)
		terms := layoutTerms(
			sized("t1", "sp1", "tb1", 100, 40, 1), sized("t2", "sp1", "tb1", 50, 40, 2), sized("t3", "sp1", "tb1", 50, 40, 3),
			sized("t4", "sp1", "tb2", 30, 30, 4), sized("t5", "sp1", "tb2", 90, 30, 5), sized("t6", "sp1", "tb2", 120, 10, 6))
		l, names := seedHcLayout(doc, terms)
		if seedShape(l) != "sp1[tb1:(t1|(t2|t3)) tb2:((t4|t5)/t6)]" || len(names) != 0 {
			t.Fatalf("%s %s", seedShape(l), seedNames(names))
		}
		r1, r2 := l.Groups[0].Tabs[0].Root, l.Groups[0].Tabs[1].Root
		if r1.Ratio != 0.5 || r1.B.Ratio != 0.5 || r2.Ratio != 0.75 || r2.A.Ratio != 0.25 {
			t.Errorf("ratios %v %v %v %v", r1.Ratio, r1.B.Ratio, r2.Ratio, r2.A.Ratio)
		}
	})
	// A row of 40 panes stays shallow enough to read back.
	t.Run("wide", func(t *testing.T) {
		var kids []string
		var ts []*hcTerminal
		for i := range 40 {
			a := fmt.Sprintf("t%d", i+1)
			kids = append(kids, block("b"+a, a))
			ts = append(ts, sized(a, "sp1", "tb1", 10, 10, int64(i)))
		}
		doc := mustHcDoc(t, `{"spaces":[{"id":"sp1","tabs":[{"id":"tb1","root":{"id":"tb1","type":"row","children":[`+strings.Join(kids, ",")+`]}}]}]}`)
		l, _ := seedHcLayout(doc, layoutTerms(ts...))
		raw, _ := json.Marshal(l)
		back := mustLayout(t, string(raw))
		if n := len(hcLayoutLeaves(back.Groups[0].Tabs[0].Root)); n != 40 {
			t.Errorf("%d panes", n)
		}
	})
	// A stack shows its active child; hidden, floating and gone terminals
	// are left out.
	t.Run("stack", func(t *testing.T) {
		doc := mustHcDoc(t, `{"spaces":[{"id":"sp1","tabs":[{"id":"tb1","root":{"id":"tb1","type":"row","children":[
			{"id":"s","type":"stack","active":"y","children":[`+block("x", "t1")+`,`+block("y", "t2")+`]},
			{"id":"h","type":"block","hidden":true,"content":{"terminal":"t3"}},`+block("g", "t9")+`],
			"floating":[{"id":"fl","content":{"terminal":"t4"}}]}}]}]}`)
		terms := layoutTerms(sized("t1", "sp1", "tb1", 80, 24, 1), sized("t2", "sp1", "tb1", 80, 24, 2),
			sized("t3", "sp1", "tb1", 80, 24, 3), sized("t4", "sp1", "tb1", 80, 24, 4))
		l, _ := seedHcLayout(doc, terms)
		if seedShape(l) != "sp1[tb1:t2]" {
			t.Errorf("%s", seedShape(l))
		}
		// Brought in line, the others join on the right.
		if got := seedShape(reconcileHcLayout(l, terms, hcKeepListed)); got != "sp1[tb1:(((t2|t1)|t3)|t4)]" {
			t.Errorf("reconciled %s", got)
		}
	})
	// A tab whose terminals carry two tabs' labels becomes the tab most of
	// them carry; a lone tab split in herdr-app becomes two (the first in
	// the tree wins a tie), each named only when it holds most of its own.
	t.Run("keys", func(t *testing.T) {
		doc := mustHcDoc(t, `{"spaces":[{"id":"sp1","name":"web","tabs":[
			{"id":"tb1","name":"api","root":{"id":"tb1","type":"row","children":[`+block("a", "t1")+`,`+block("b", "t2")+`,`+block("c", "t3")+`]}},
			{"id":"adopt:tb:t4","name":"lone","root":{"id":"adopt:tb:t4","type":"row","children":[`+block("adopt:p:t4", "t4")+`,`+block("adopt:p:t5", "t5")+`]}}]}]}`)
		terms := layoutTerms(sized("t1", "sp1", "tb1", 80, 24, 1), sized("t2", "sp1", "tb1", 80, 24, 2),
			sized("t3", "sp1", "tbX", 80, 24, 3), sized("t4", "sp1", "", 80, 24, 4), sized("t5", "sp1", "tbY", 80, 24, 5))
		l, names := seedHcLayout(doc, terms)
		if seedShape(l) != "sp1[tb1:(t1|t2) tb-t4:t4]" {
			t.Errorf("%s", seedShape(l))
		}
		if seedNames(names) != "sp1/=web,sp1/tb-t4=lone,sp1/tb1=api" {
			t.Errorf("names %s", seedNames(names))
		}
		if got := seedShape(reconcileHcLayout(l, terms, hcKeepListed)); got != "sp1[tb1:(t1|t2) tb-t4:t4 tbX:t3 tbY:t5]" {
			t.Errorf("reconciled %s", got)
		}
	})
	// Names Termote would not accept are left out; a space or tab one of
	// whose terminals has a Termote name keeps it; a tab most of whose
	// terminals sit elsewhere is not named after this one.
	t.Run("names", func(t *testing.T) {
		doc := mustHcDoc(t, `{"spaces":[
			{"id":"sp1","name":"bad\u001bname","tabs":[{"id":"tb1","name":"","root":`+block("a", "t1")+`}]},
			{"id":"sp2","name":"two","tabs":[{"id":"tb2","name":"named","root":`+block("b", "t2")+`},
				{"id":"tb3","name":"three","root":`+block("c", "t3")+`}]},
			{"id":"sp3","name":"three","tabs":[{"id":"tb4","name":"x","root":`+block("d", "t5")+`}]}]}`)
		terms := layoutTerms(sized("t1", "sp1", "tb1", 80, 24, 1),
			layoutTerm("t2", "sp2", "tb2", 2, map[string]string{hcLabelGroupName: "mine"}),
			layoutTerm("t3", "sp2", "tb3", 3, map[string]string{hcLabelTabName: "kept"}),
			sized("t5", "sp3", "tb4", 80, 24, 5), sized("t6", "sp3", "tb4", 80, 24, 6), sized("t7", "sp3", "tb4", 80, 24, 7))
		_, names := seedHcLayout(doc, terms)
		if seedNames(names) != "sp2/tb2=named" {
			t.Errorf("names %s", seedNames(names))
		}
	})
}

// seedSim is a sim whose core holds herdr-app's document app (none when
// "") and an unwritten termote-layout, read again as on a new connection.
func seedSim(t *testing.T, app string) (*hcSim, *fakeHcDocs) {
	t.Helper()
	s := newHcSim(t)
	s.m.docRetry = 20 * time.Millisecond
	d := s.withDocs(t)
	if app != "" {
		d.put(string(hcAppDoc), app)
	}
	return s, d
}

// labelCallsOf are the name labels written, as "terminal:key=name".
func seedLabels(s *hcSim) []string {
	var out []string
	for _, c := range s.core.callsOf("terminal.label") {
		var p struct {
			Terminal string            `json:"terminal"`
			Labels   map[string]string `json:"labels"`
		}
		json.Unmarshal(c.Params, &p)
		for k, v := range p.Labels {
			if k == hcLabelGroupName || k == hcLabelTabName {
				out = append(out, p.Terminal+":"+k+"="+v)
			}
		}
	}
	slices.Sort(out)
	return out
}

const seedSimApp = `{"spaces":[{"id":"sp1","name":"proj","folder":"/w","tabs":[
	{"id":"tb2","name":"second","root":{"id":"tb2","type":"row","children":[` + `{"id":"p4","type":"block","content":{"terminal":"t4"}}` + `]}},
	{"id":"tb1","name":"first","root":{"id":"tb1","type":"column","children":[` +
	`{"id":"p1","type":"block","content":{"terminal":"t1"}},{"id":"p2","type":"block","content":{"terminal":"t2"}}` + `]}}]}]}`

// The first read on a connection finds termote-layout never seeded: it is
// made from herdr-app's once, names follow, herdr-app's is never written,
// and neither a later read nor herdr-app's events make it again.
func TestHcSeedOnFirstRead(t *testing.T) {
	s, d := seedSim(t, seedSimApp)
	var order []string
	var mu sync.Mutex
	d.beforeSet = func(name string) {
		mu.Lock()
		order = append(order, "set:"+name)
		mu.Unlock()
	}
	s.missed()
	waitFor(t, func() bool { return len(seedLabels(s)) == 6 })
	raw, ver := d.get(string(hcOwnDoc))
	l := mustLayout(t, string(raw))
	if !l.Seeded || l.Source != "" || seedShape(l) != "sp1[tb2:t4 tb1:(t1/t2)]" || ver != 1 {
		t.Errorf("termote-layout %s at %d", raw, ver)
	}
	want := []string{"t1:termote.group=proj", "t1:termote.tab=first", "t2:termote.group=proj", "t2:termote.tab=first",
		"t4:termote.group=proj", "t4:termote.tab=second"}
	if got := seedLabels(s); !slices.Equal(got, want) {
		t.Errorf("labels %v", got)
	}
	if d.setCount(string(hcAppDoc)) != 0 {
		t.Error("herdr-app's document written")
	}
	// The labels were written after the document: the first label call
	// comes after the one doc.set.
	calls := s.core.allCalls()
	set := slices.IndexFunc(calls, func(c fakeHcCall) bool { return c.Method == "doc.set" })
	label := slices.IndexFunc(calls, func(c fakeHcCall) bool { return c.Method == "terminal.label" })
	if len(order) != 1 || set < 0 || label < set {
		t.Errorf("writes %v, doc.set at %d, first label at %d", order, set, label)
	}
	// Another read, herdr-app writing its document again: nothing is made.
	v := d.put(string(hcAppDoc), seedSimApp)
	s.emit("", "doc", map[string]any{"name": hcAppDoc, "version": v})
	s.missed()
	waitFor(t, func() bool { return s.m.state.docVersion(hcAppDoc) == v && s.m.state.ownLayout() })
	time.Sleep(100 * time.Millisecond)
	if d.setCount(string(hcOwnDoc)) != 1 {
		t.Errorf("made again: %d writes", d.setCount(string(hcOwnDoc)))
	}
	snap, _ := s.m.Snapshot(ctx5s(t))
	if g := hcHerdrOnly(snap).Groups[0]; g.Name != "proj" || g.Tabs[0].Name != "second" || g.Tabs[1].Name != "first" {
		t.Errorf("snapshot %+v", g)
	}
}

// Without herdr-app's document, or with a layout of Termote's own already
// there: termote-layout is only marked seeded.
func TestHcSeedNothingToMake(t *testing.T) {
	for name, own := range map[string]string{"no herdr-app": "", "own layout": `{"schema":1,"groups":[{"id":"sp1","tabs":[{"id":"tb2","root":{"pane":"t4"}}]}]}`} {
		t.Run(name, func(t *testing.T) {
			app := ""
			if own != "" {
				app = seedSimApp
			}
			s, d := seedSim(t, app)
			if own != "" {
				d.put(string(hcOwnDoc), own)
			}
			s.missed()
			waitFor(t, func() bool { return d.setCount(string(hcOwnDoc)) == 1 })
			raw, _ := d.get(string(hcOwnDoc))
			l := mustLayout(t, string(raw))
			if !l.Seeded || (own != "" && seedShape(l) != "sp1[tb2:t4]") || len(seedLabels(s)) != 0 {
				t.Errorf("termote-layout %s, labels %v", raw, seedLabels(s))
			}
		})
	}
}

// Another source, or one of another schema: nothing is written.
func TestHcSeedOnlyForTermote(t *testing.T) {
	for _, own := range []string{hcSimAppSource, `{"schema":2}`, `{"schema":1,"source":"odd"}`} {
		s, d := seedSim(t, seedSimApp)
		d.put(string(hcOwnDoc), own)
		s.missed()
		waitFor(t, func() bool { return s.m.state.docVersion(hcOwnDoc) == 1 && s.m.state.mode() != hcModeTermote })
		time.Sleep(50 * time.Millisecond)
		if d.setCount(string(hcOwnDoc)) != 0 {
			t.Errorf("%s: written", own)
		}
	}
}

// A write that loses to another writer is made again; a failed read is
// tried again later, and the layout is still made from herdr-app's.
func TestHcSeedRetries(t *testing.T) {
	s, d := seedSim(t, seedSimApp)
	d.mu.Lock()
	d.conflicts[string(hcOwnDoc)] = 1
	d.mu.Unlock()
	fails := 2
	var mu sync.Mutex
	s.core.handle("terminal.list", func(f *fakeHcCore, id uint64, _ json.RawMessage) {
		mu.Lock()
		failing := fails > 0
		fails--
		mu.Unlock()
		if failing {
			f.replyError(id, "unavailable", "busy")
			return
		}
		s.mu.Lock()
		var list []any
		for a := range s.terms {
			list = append(list, s.recLocked(a))
		}
		s.mu.Unlock()
		f.reply(id, map[string]any{"terminals": list})
	})
	s.missed()
	waitFor(t, func() bool {
		raw, _ := d.get(string(hcOwnDoc))
		return raw != nil && mustLayout(t, string(raw)).Seeded
	})
	raw, _ := d.get(string(hcOwnDoc))
	if l := mustLayout(t, string(raw)); seedShape(l) != "sp1[tb2:t4 tb1:(t1/t2)]" {
		t.Errorf("layout %s", raw)
	}
	mu.Lock()
	defer mu.Unlock()
	if fails >= 0 {
		t.Errorf("terminal.list read %d times too few", fails+1)
	}
}
