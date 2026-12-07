package main

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// hcSimDoc is herdr-app's document on the sim's core: doc.get reads it,
// doc.set writes it over the version read, as herdr-core does.
type hcSimDoc struct {
	mu      sync.Mutex
	value   json.RawMessage
	version uint64
	// conflicts: how many writes still lose to another writer (the version
	// moves on under them).
	conflicts int
	// getErr, setErr: doc.get, doc.set fail with this kind.
	getErr, setErr string
	// mutate, when set, is what the other writer does at each conflict.
	mutate func(map[string]any)
	sets   int
	// own is termote-layout (hcSimAppSource unless changed).
	own json.RawMessage
}

// The fields herdr-app writes that Termote does not know must survive a write.
const hcSimDocValue = `{"spaces":[
 {"id":"sp1","name":"","folder":"/w","look":{"theme":"dusk","font_size":13.5},"tabs":[
  {"id":"tb1","name":"","root":{"id":"r1","type":"row","children":[
   {"id":"b1","type":"block","content":{"terminal":"t1"},"size":{"weight":1.5}},
   {"id":"b2","type":"block","content":{"terminal":"t2"},"size":{"px":320}}]}},
  {"id":"tbx","name":"empty","root":{"id":"rx","type":"row","children":[]}},
  {"id":"tb2","name":"","root":{"id":"b4","type":"block","content":{"terminal":"t4"}}}]},
 {"id":"sp2","name":"two","folder":"/v","tabs":[
  {"id":"tb3","name":"","root":{"id":"b6","type":"block","content":{"terminal":"t6"}}}]}]}`

// hcSimAppSource is a termote-layout whose layout source is herdr-app.
const hcSimAppSource = `{"schema":1,"source":"herdr-app","seeded":true,"groups":[]}`

// withDoc gives the sim's core a document holding sp1 (tb1, an empty tab
// tbx, tb2) and sp2 (tb3: t6) and a termote-layout whose source is
// herdr-app, and waits until the mux has read them.
func (s *hcSim) withDoc(t *testing.T) *hcSimDoc {
	t.Helper()
	d := &hcSimDoc{value: json.RawMessage(hcSimDocValue), version: 5, own: json.RawMessage(hcSimAppSource)}
	s.mu.Lock()
	core := s.core
	s.terms["t6"] = map[string]any{"address": "t6", "labels": map[string]string{hcLabelSpace: "sp2", hcLabelTab: "tb3"},
		"state": "live", "cols": 80, "rows": 24, "cwd": "/v", "created_ms": 50}
	rec := s.recLocked("t6")
	s.mu.Unlock()
	core.handle("doc.get", func(f *fakeHcCore, id uint64, params json.RawMessage) {
		var p struct{ Name hcDocName }
		json.Unmarshal(params, &p)
		d.mu.Lock()
		defer d.mu.Unlock()
		if d.getErr != "" {
			f.replyError(id, d.getErr, "doc.get failed")
			return
		}
		if p.Name == hcOwnDoc {
			f.reply(id, map[string]any{"value": d.own, "version": 2})
			return
		}
		f.reply(id, map[string]any{"value": d.value, "version": d.version})
	})
	core.handle("doc.set", func(f *fakeHcCore, id uint64, params json.RawMessage) {
		var p struct {
			Name    string          `json:"name"`
			Version uint64          `json:"version"`
			Value   json.RawMessage `json:"value"`
		}
		json.Unmarshal(params, &p)
		d.mu.Lock()
		defer d.mu.Unlock()
		d.sets++
		if d.setErr != "" {
			f.replyError(id, d.setErr, "doc.set failed")
			return
		}
		if d.conflicts > 0 {
			d.conflicts--
			d.version++
			if d.mutate != nil {
				var v map[string]any
				json.Unmarshal(d.value, &v)
				d.mutate(v)
				d.value = mustJSON(v)
			}
		}
		if hcDocName(p.Name) != hcAppDoc || p.Version != d.version {
			f.replyError(id, "conflict", "stale")
			return
		}
		d.value, d.version = p.Value, d.version+1
		f.reply(id, map[string]any{"version": d.version})
	})
	s.emit("t6", "created", rec)
	s.emit("", "doc", map[string]any{"name": hcOwnDoc, "version": 2})
	s.emit("", "doc", map[string]any{"name": hcAppDoc, "version": d.version})
	waitFor(t, func() bool {
		snap, err := s.m.Snapshot(ctx5s(t))
		return err == nil && s.m.state.hasDoc() && s.m.state.mode() == hcModeApp && len(hcHerdrOnly(snap).Groups) == 2
	})
	return d
}

// doc is the document as the core holds it now.
func (d *hcSimDoc) doc(t *testing.T) map[string]any {
	t.Helper()
	d.mu.Lock()
	defer d.mu.Unlock()
	var v map[string]any
	if err := json.Unmarshal(d.value, &v); err != nil {
		t.Fatal(err)
	}
	return v
}

func (d *hcSimDoc) setCount() int {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.sets
}

// ids lists the ids of a document array.
func hcSimIDs(list []any) string {
	var ids []string
	for _, v := range list {
		ids = append(ids, hcDocID(v))
	}
	return strings.Join(ids, ",")
}

func TestHcDocCapsFollowTheDocument(t *testing.T) {
	s := newHcSim(t)
	// No document (herdr-app never ran here): Termote keeps the layout.
	if c := s.m.Caps(); !c.RenameTab || !c.RenameGroup || !c.ReorderTabs || !c.ReorderGroups || !c.RenamePane || !c.PaneArrange {
		t.Fatalf("caps without a document %+v", c)
	}
	// One Termote does not understand: nothing is offered or written.
	s.appForeign(t)
	if c := s.m.Caps(); c.RenameTab || c.RenameGroup || c.ReorderTabs || c.ReorderGroups || c.RenamePane || c.PaneArrange {
		t.Fatalf("caps with a foreign document %+v", c)
	}
	if err := s.m.RenameTab(ctx5s(t), "tb1", "x", "tb1"); err != errHcNoLayout {
		t.Errorf("rename with a foreign document: %v", err)
	}
	if len(s.core.callsOf("doc.set")) != 0 {
		t.Error("wrote a document")
	}
	s.withDoc(t)
	if c := s.m.Caps(); !c.RenameTab || !c.RenameGroup || !c.ReorderTabs || !c.ReorderGroups || c.RenamePane || c.PaneArrange {
		t.Fatalf("caps with a document %+v", c)
	}
}

func TestHcDocRename(t *testing.T) {
	s := newHcSim(t)
	d := s.withDoc(t)
	ctx := ctx5s(t)
	if err := s.m.RenameTab(ctx, "tb1", "Build", "tb1"); err != nil {
		t.Fatal(err)
	}
	if err := s.m.RenameGroup(ctx, "sp1", "Proj"); err != nil {
		t.Fatal(err)
	}
	doc := d.doc(t)
	sp1 := hcDocFind(hcDocList(doc, "spaces"), "sp1")
	tb1 := hcDocFind(hcDocList(sp1, "tabs"), "tb1")
	if sp1["name"] != "Proj" || tb1["name"] != "Build" {
		t.Fatalf("names %v %v", sp1["name"], tb1["name"])
	}
	// Everything else as herdr-app wrote it, numbers included.
	d.mu.Lock()
	raw := string(d.value)
	d.mu.Unlock()
	for _, want := range []string{`"look":{"font_size":13.5,"theme":"dusk"}`, `"size":{"weight":1.5}`, `"size":{"px":320}`, `"folder":"/w"`} {
		if !strings.Contains(raw, want) {
			t.Errorf("lost %s in %s", want, raw)
		}
	}
	// The snapshot shows the names at once, without waiting for an event.
	snap, err := s.m.Snapshot(ctx)
	if err != nil || snap.Groups[0].Name != "Proj" || snap.Groups[0].Tabs[0].Name != "Build" {
		t.Fatalf("snapshot %+v %v", snap.Groups, err)
	}
	// The same name writes nothing.
	n := d.setCount()
	if err := s.m.RenameTab(ctx, "tb1", "Build", ""); err != nil || d.setCount() != n {
		t.Errorf("same name: %v, %d writes", err, d.setCount()-n)
	}
	for _, c := range []struct {
		tab, name, key string
		want           error
	}{
		{"tb1", "x", "tb2", errTabChanged},
		{"nope", "x", "", errUnknownTab},
	} {
		if err := s.m.RenameTab(ctx, c.tab, c.name, c.key); err != c.want {
			t.Errorf("rename %s: %v, want %v", c.tab, err, c.want)
		}
	}
	for _, bad := range []string{"", "a‮b", "a\x01", strings.Repeat("x", 65)} {
		var ie inputError
		if err := s.m.RenameTab(ctx, "tb1", bad, ""); !errors.As(err, &ie) {
			t.Errorf("tab name %q: %v", bad, err)
		}
		if err := s.m.RenameGroup(ctx, "sp1", bad); err != errInvalidGroupName {
			t.Errorf("group name %q: %v", bad, err)
		}
	}
	if err := s.m.RenameGroup(ctx, "nope", "x"); err != errUnknownGroup {
		t.Errorf("unknown group: %v", err)
	}
	if d.setCount() != n {
		t.Errorf("a refused rename wrote %d times", d.setCount()-n)
	}
}

func TestHcDocMove(t *testing.T) {
	s := newHcSim(t)
	d := s.withDoc(t)
	ctx := ctx5s(t)
	// sp1 shows tb1, tb2 (tbx has no terminal): tb2 first, tbx stays put.
	if id, err := s.m.MoveTab(ctx, "tb2", 0); err != nil || id != "tb2" {
		t.Fatalf("move tab: %q %v", id, err)
	}
	sp1 := hcDocFind(hcDocList(d.doc(t), "spaces"), "sp1")
	if got := hcSimIDs(hcDocList(sp1, "tabs")); got != "tb2,tbx,tb1" {
		t.Errorf("tabs %s", got)
	}
	if err := s.m.MoveGroup(ctx, "sp2", 0); err != nil {
		t.Fatal(err)
	}
	if got := hcSimIDs(hcDocList(d.doc(t), "spaces")); got != "sp2,sp1" {
		t.Errorf("spaces %s", got)
	}
	snap, _ := s.m.Snapshot(ctx)
	if snap.Groups[0].ID != "sp2" || snap.Groups[1].Tabs[0].ID != "tb2" {
		t.Errorf("snapshot %+v", snap.Groups)
	}
	n := d.setCount()
	if id, err := s.m.MoveTab(ctx, "tb2", 0); err != nil || id != "tb2" || d.setCount() != n {
		t.Errorf("same place: %q %v", id, err)
	}
	for _, c := range []struct {
		tab   string
		index int
		want  error
	}{{"tb2", 3, errInvalidIndex}, {"nope", 0, errUnknownTab}, {"to-t3", 0, errUnsupported}} {
		if _, err := s.m.MoveTab(ctx, c.tab, c.index); err != c.want {
			t.Errorf("move %s to %d: %v", c.tab, c.index, err)
		}
	}
	if err := s.m.MoveGroup(ctx, "sp1", 2); err != errInvalidIndex {
		t.Errorf("group index: %v", err)
	}
	if err := s.m.MoveGroup(ctx, hcOtherGroup, 0); err != errUnsupported {
		t.Errorf("the group of other terminals moved: %v", err)
	}
	if err := s.m.MoveGroup(ctx, "nope", 0); err != errUnknownGroup {
		t.Errorf("unknown group: %v", err)
	}
	if d.setCount() != n {
		t.Error("a refused move wrote")
	}
}

func TestHcDocConflict(t *testing.T) {
	s := newHcSim(t)
	d := s.withDoc(t)
	ctx := ctx5s(t)
	// herdr-app wrote in between once: read again and write.
	d.mu.Lock()
	d.conflicts = 1
	d.mu.Unlock()
	if err := s.m.RenameTab(ctx, "tb1", "One", ""); err != nil {
		t.Fatal(err)
	}
	if d.setCount() != 2 {
		t.Errorf("%d writes", d.setCount())
	}
	// It keeps writing: give up, busy.
	d.mu.Lock()
	d.conflicts = hcDocWriteTries
	d.mu.Unlock()
	if err := s.m.RenameTab(ctx, "tb1", "Two", ""); err != errHcDocBusy {
		t.Errorf("busy: %v", err)
	}
	if name := hcDocFind(hcDocList(hcDocFind(hcDocList(d.doc(t), "spaces"), "sp1"), "tabs"), "tb1")["name"]; name != "One" {
		t.Errorf("name %v", name)
	}
}

// Another client sets the layout source to Termote: a write to herdr-app's
// document reads termote-layout again last and does not go through.
func TestHcDocSourceChecked(t *testing.T) {
	s := newHcSim(t)
	d := s.withDoc(t)
	d.mu.Lock()
	d.own = json.RawMessage(`{"schema":1,"seeded":true,"groups":[]}`)
	d.mu.Unlock()
	if err := s.m.RenameTab(ctx5s(t), "tb1", "Build", "tb1"); !errors.Is(err, errHcSourceChanged) {
		t.Errorf("rename after the source changed: %v", err)
	}
	if d.setCount() != 0 || s.m.state.mode() != hcModeTermote {
		t.Errorf("%d writes, mode %v", d.setCount(), s.m.state.mode())
	}
	// A source Termote does not know: nothing is written either.
	d.mu.Lock()
	d.own = json.RawMessage(`{"schema":1,"source":"elsewhere"}`)
	d.mu.Unlock()
	if err := s.m.editDoc(ctx5s(t), func(doc map[string]any) error { doc["x"] = 1; return nil }); !errors.Is(err, errHcOwnUnknown) || d.setCount() != 0 {
		t.Errorf("write with an unknown source: %v", err)
	}
	if err := s.m.RenameGroup(ctx5s(t), "sp1", "x"); !errors.Is(err, errHcOwnUnknown) {
		t.Errorf("rename with an unknown source: %v", err)
	}
}

// A core with herdr-app's document left over and termote-layout never
// written (no herdr-app running): Termote keeps the layout by default,
// names a new tab at once, moves and splits, and never writes herdr-app's
// document.
func TestHcLeftoverAppDocDefault(t *testing.T) {
	s := newHcSim(t)
	d := s.withDocs(t)
	v := d.put(string(hcAppDoc), `{"spaces":[{"id":"sp1","name":"termote","folder":"/w","tabs":[{"id":"tb1","name":"toi","root":{"id":"tb1","type":"row","children":[{"id":"adopt:p:t1","type":"block","content":{"terminal":"t1"}}]}}]}]}`)
	s.emit("", "doc", map[string]any{"name": hcAppDoc, "version": v})
	waitFor(t, func() bool { return s.m.state.hasDoc() })
	if c := s.m.Caps(); !c.PaneArrange || !c.RenamePane || !c.RenameTab || !c.ReorderTabs {
		t.Fatalf("caps %+v", c)
	}
	ctx := ctx5s(t)
	tab, err := s.m.NewTab(ctx, "sp1", "mine")
	if err != nil {
		t.Fatal(err)
	}
	if r := s.runCalls(); r[len(r)-1]["labels"].(map[string]any)[hcLabelTabName] != "mine" {
		t.Errorf("new tab not named at once: %v", r[len(r)-1])
	}
	if err := s.m.RenameTab(ctx, tab, "ours", ""); err != nil {
		t.Errorf("rename the new tab: %v", err)
	}
	if _, err := s.m.MoveTab(ctx, tab, 0); err != nil {
		t.Errorf("move the new tab: %v", err)
	}
	if _, err := s.m.SplitPane(ctx, "t1", SplitDown, ""); err != nil {
		t.Errorf("split down: %v", err)
	}
	if _, ver := d.get(string(hcAppDoc)); ver != v || d.setCount(string(hcAppDoc)) != 0 {
		t.Errorf("herdr-app's document written: version %d, %d writes", ver, d.setCount(string(hcAppDoc)))
	}
}

func TestHcDocUnderstoodOnly(t *testing.T) {
	s := newHcSim(t)
	d := s.withDoc(t)
	// A document herdr-app would not write (a space without id) is left alone.
	d.mu.Lock()
	d.value = json.RawMessage(`{"spaces":[{"name":"x","tabs":[]}]}`)
	d.mu.Unlock()
	if err := s.m.RenameGroup(ctx5s(t), "sp1", "x"); err != errHcNoLayout {
		t.Errorf("odd document: %v", err)
	}
	if d.setCount() != 0 {
		t.Error("wrote over a document it did not understand")
	}
}

func TestHcDocSetParams(t *testing.T) {
	ok := hcDocSetParams{Name: hcAppDoc, Version: 3, Value: json.RawMessage(`{"spaces":[]}`)}
	if err := ok.hcCheck(); err != nil {
		t.Fatal(err)
	}
	got := map[string]any{}
	json.Unmarshal(mustJSON(ok), &got)
	if got["name"] != string(hcAppDoc) || got["version"] != 3.0 || len(got) != 3 {
		t.Errorf("params %v", got)
	}
	for _, p := range []hcDocSetParams{
		{Name: hcAppDoc, Version: 0, Value: json.RawMessage(`{}`)},
		{Name: hcAppDoc, Version: 1, Value: json.RawMessage(`null`)},
		{Name: hcAppDoc, Version: 1, Value: json.RawMessage(`[]`)},
		{Name: hcAppDoc, Version: 1, Value: json.RawMessage(`{"a":`)},
		{Name: hcAppDoc, Version: 1, Value: json.RawMessage(`{"a":"` + strings.Repeat("x", hcDocMaxValue) + `"}`)},
		{Name: hcOwnDoc, Version: 0, Value: json.RawMessage(`null`)},
		{Version: 1, Value: json.RawMessage(`{}`)},
	} {
		if p.hcCheck() == nil {
			t.Errorf("accepted %.40s", p.Value)
		}
	}
}

// herdr-app moved tabs between Termote's read and its write: the move is
// made again on the order herdr-app left, not on the snapshot's.
func TestHcDocMoveKeepsAConcurrentMove(t *testing.T) {
	s := newHcSim(t)
	d := s.withDoc(t)
	// Another tab with a terminal, so three show: tb1, tb2, tb5.
	s.mu.Lock()
	s.terms["t7"] = map[string]any{"address": "t7", "labels": map[string]string{hcLabelSpace: "sp1", hcLabelTab: "tb5"},
		"state": "live", "cols": 80, "rows": 24, "cwd": "/w", "created_ms": 60}
	rec := s.recLocked("t7")
	s.mu.Unlock()
	s.emit("t7", "created", rec)
	d.mu.Lock()
	var v map[string]any
	json.Unmarshal(d.value, &v)
	sp1 := hcDocFind(hcDocList(v, "spaces"), "sp1")
	sp1["tabs"] = append(hcDocList(sp1, "tabs"), map[string]any{"id": "tb5", "name": "",
		"root": map[string]any{"id": "b7", "type": "block", "content": map[string]any{"terminal": "t7"}}})
	d.value, d.version = mustJSON(v), d.version+1
	version := d.version
	d.mu.Unlock()
	s.emit("", "doc", map[string]any{"name": hcAppDoc, "version": version})
	waitFor(t, func() bool {
		snap, _ := s.m.Snapshot(ctx5s(t))
		snap = hcHerdrOnly(snap)
		return len(snap.Groups) == 2 && len(snap.Groups[0].Tabs) == 3
	})
	// herdr-app puts tb5 first while Termote moves tb2 first.
	d.mu.Lock()
	d.conflicts = 1
	d.mutate = func(v map[string]any) {
		sp1 := hcDocFind(hcDocList(v, "spaces"), "sp1")
		tabs := hcDocList(sp1, "tabs")
		sp1["tabs"] = []any{tabs[3], tabs[0], tabs[1], tabs[2]} // tb5, tb1, tbx, tb2
	}
	d.mu.Unlock()
	if _, err := s.m.MoveTab(ctx5s(t), "tb2", 0); err != nil {
		t.Fatal(err)
	}
	sp1 = hcDocFind(hcDocList(d.doc(t), "spaces"), "sp1")
	if got := hcSimIDs(hcDocList(sp1, "tabs")); got != "tb2,tb5,tbx,tb1" {
		t.Errorf("tabs %s", got)
	}
}

func TestHcDocOddDocuments(t *testing.T) {
	s := newHcSim(t)
	d := s.withDoc(t)
	ctx := ctx5s(t)
	set := func(value string) {
		d.mu.Lock()
		d.value = json.RawMessage(value)
		d.mu.Unlock()
	}
	// Two spaces of one id: a move cannot tell them apart, nothing written.
	set(`{"spaces":[{"id":"sp1","tabs":[]},{"id":"sp2","tabs":[]},{"id":"sp1","name":"again","tabs":[]}]}`)
	if err := s.m.MoveGroup(ctx, "sp2", 0); err != errHcNoLayout {
		t.Errorf("duplicate ids: %v", err)
	}
	// Deleted (null over a version): no layout.
	set(`null`)
	if err := s.m.RenameGroup(ctx, "sp1", "x"); err != errHcNoLayout {
		t.Errorf("deleted document: %v", err)
	}
	if d.setCount() != 0 {
		t.Errorf("%d writes", d.setCount())
	}
	// Numbers past float64 and names with HTML and line separators survive.
	set(`{"spaces":[{"id":"sp1","name":"","n":12345678901234567890,"w":1.0,"tabs":[{"id":"tb1","name":"","root":{"id":"b1","type":"block","content":{"terminal":"t1"}}}]},
	 {"id":"sp2","name":"","tabs":[{"id":"tb3","name":"","root":{"id":"b6","type":"block","content":{"terminal":"t6"}}}]}]}`)
	if err := s.m.RenameTab(ctx, "tb1", "a<b>&c\u2028d", ""); err != nil {
		t.Fatal(err)
	}
	if err := s.m.RenameTab(ctx, "tb1", "a<b>&c\u2028d", ""); err != nil {
		t.Fatal(err)
	}
	d.mu.Lock()
	raw := string(d.value)
	d.mu.Unlock()
	if !strings.Contains(raw, "12345678901234567890") || !strings.Contains(raw, `"w":1.0`) {
		t.Errorf("numbers changed: %s", raw)
	}
	tb1 := hcDocFind(hcDocList(hcDocFind(hcDocList(d.doc(t), "spaces"), "sp1"), "tabs"), "tb1")
	if tb1["name"] != "a<b>&c\u2028d" || d.setCount() != 1 {
		t.Errorf("name %q, %d writes", tb1["name"], d.setCount())
	}
}

// A tab placed by its labels alone (herdr-app has not taken it in) shows
// after the document's tabs: it cannot be moved or renamed, and a move to its
// place lands last among the document's tabs.
func TestHcDocLabelOnlyTab(t *testing.T) {
	s := newHcSim(t)
	d := s.withDoc(t)
	ctx := ctx5s(t)
	s.mu.Lock()
	s.terms["t8"] = map[string]any{"address": "t8", "labels": map[string]string{hcLabelSpace: "sp1", hcLabelTab: "tbL"},
		"state": "live", "cols": 80, "rows": 24, "cwd": "/w", "created_ms": 70}
	rec := s.recLocked("t8")
	s.mu.Unlock()
	s.emit("t8", "created", rec)
	waitFor(t, func() bool {
		snap, _ := s.m.Snapshot(ctx)
		snap = hcHerdrOnly(snap)
		return len(snap.Groups) == 2 && len(snap.Groups[0].Tabs) == 3 && snap.Groups[0].Tabs[2].ID == "tbL"
	})
	if _, err := s.m.MoveTab(ctx, "tbL", 0); err != errUnknownTab {
		t.Errorf("move a label tab: %v", err)
	}
	if err := s.m.RenameTab(ctx, "tbL", "x", ""); err != errUnknownTab {
		t.Errorf("rename a label tab: %v", err)
	}
	if _, err := s.m.MoveTab(ctx, "tb1", 2); err != nil {
		t.Fatal(err)
	}
	sp1 := hcDocFind(hcDocList(d.doc(t), "spaces"), "sp1")
	if got := hcSimIDs(hcDocList(sp1, "tabs")); got != "tb2,tbx,tb1" {
		t.Errorf("tabs %s", got)
	}
	// Already last among the document's: nothing written.
	n := d.setCount()
	if _, err := s.m.MoveTab(ctx, "tb1", 2); err != nil || d.setCount() != n {
		t.Errorf("no-op move: %v, %d writes", err, d.setCount()-n)
	}
}

// hcSimAdopt does what herdr-app does with a tab Termote started by its
// labels: it takes the tab into its document, unnamed.
func (s *hcSim) hcSimAdopt(t *testing.T, d *hcSimDoc, space, tab string) {
	t.Helper()
	snap, _ := s.m.Snapshot(ctx5s(t))
	addr := ""
	for _, g := range snap.Groups {
		for _, tb := range g.Tabs {
			if tb.ID == tab && len(tb.Panes) > 0 {
				addr = tb.Panes[0].ID
			}
		}
	}
	if addr == "" {
		t.Fatalf("tab %s not shown", tab)
	}
	d.mu.Lock()
	var v map[string]any
	json.Unmarshal(d.value, &v)
	sp := hcDocFind(hcDocList(v, "spaces"), space)
	sp["tabs"] = append(hcDocList(sp, "tabs"), map[string]any{"id": tab, "name": "",
		"root": map[string]any{"id": "b" + addr, "type": "block", "content": map[string]any{"terminal": addr}}})
	d.value, d.version = mustJSON(v), d.version+1
	version := d.version
	d.mu.Unlock()
	s.emit("", "doc", map[string]any{"name": hcAppDoc, "version": version})
}

// A tab made with a name takes it once herdr-app has taken the tab in.
func TestHcNewTabNamedOnceAdopted(t *testing.T) {
	s := newHcSim(t)
	d := s.withDoc(t)
	ctx := ctx5s(t)
	tab, err := s.m.NewTab(ctx, "sp1", "test")
	if err != nil {
		t.Fatal(err)
	}
	if d.setCount() != 0 {
		t.Fatalf("written before herdr-app took the tab in: %d", d.setCount())
	}
	s.hcSimAdopt(t, d, "sp1", tab)
	waitFor(t, func() bool {
		tb := hcDocFind(hcDocList(hcDocFind(hcDocList(d.doc(t), "spaces"), "sp1"), "tabs"), tab)
		return tb != nil && tb["name"] == "test"
	})
	waitFor(t, func() bool {
		snap, _ := s.m.Snapshot(ctx)
		for _, g := range snap.Groups {
			for _, tb := range g.Tabs {
				if tb.ID == tab {
					return tb.Name == "test"
				}
			}
		}
		return false
	})

	// Without a name nothing is written.
	n := d.setCount()
	tab2, err := s.m.NewTab(ctx, "sp1", "")
	if err != nil {
		t.Fatal(err)
	}
	s.hcSimAdopt(t, d, "sp1", tab2)
	waitFor(t, func() bool { return s.m.state.docVersion(hcAppDoc) == d.version })
	if d.setCount() != n {
		t.Errorf("unnamed tab written: %d", d.setCount()-n)
	}

	// A name the rename would refuse fails before any terminal starts.
	runs := len(s.runCalls())
	if _, err := s.m.NewTab(ctx, "sp1", "a\x1bb"); err == nil || len(s.runCalls()) != runs {
		t.Errorf("bad name: %v, %d runs", err, len(s.runCalls())-runs)
	}
}

// A task's tab takes the task's name once herdr-app has taken it in, as a
// tab made with a name does; a name the document refuses leaves it unnamed.
func TestHcNewTaskTabNamedOnceAdopted(t *testing.T) {
	s := newHcSim(t)
	d := s.withDoc(t)
	ctx := ctx5s(t)
	tt, err := s.m.NewTaskTab(ctx, "sp1", "task:termote:mux-update", "/w")
	if err != nil {
		t.Fatal(err)
	}
	s.hcSimAdopt(t, d, "sp1", tt.TabID)
	waitFor(t, func() bool {
		tb := hcDocFind(hcDocList(hcDocFind(hcDocList(d.doc(t), "spaces"), "sp1"), "tabs"), tt.TabID)
		return tb != nil && tb["name"] == "task:termote:mux-update"
	})
	n := d.setCount()
	bad, err := s.m.NewTaskTab(ctx, "sp1", "a\x1bb", "/w")
	if err != nil {
		t.Fatal(err)
	}
	s.hcSimAdopt(t, d, "sp1", bad.TabID)
	waitFor(t, func() bool { return s.m.state.docVersion(hcAppDoc) == d.version })
	if d.setCount() != n {
		t.Errorf("refused name written: %d", d.setCount()-n)
	}
}

// herdr-app never takes a task's tab in: the wait ends, nothing is written
// (only a tab from the PWA is placed).
func TestHcNewTaskTabNameGivesUp(t *testing.T) {
	s := newHcSim(t)
	d := s.withDoc(t)
	s.m.nameWait = 50 * time.Millisecond
	if _, err := s.m.NewTaskTab(ctx5s(t), "sp1", "test", "/w"); err != nil {
		t.Fatal(err)
	}
	time.Sleep(150 * time.Millisecond)
	if d.setCount() != 0 {
		t.Errorf("written: %d", d.setCount())
	}
}

// hcSimDocTab is tab id of space in the sim's document now, nil when none.
func hcSimDocTab(t *testing.T, d *hcSimDoc, space, id string) map[string]any {
	t.Helper()
	return hcDocFind(hcDocList(hcDocFind(hcDocList(d.doc(t), "spaces"), space), "tabs"), id)
}

// herdr-app (not running) never takes a tab from the PWA in: once the wait
// is over, Termote writes the tab herdr-app would write for its terminal,
// last in its space, named; a tab without a name too.
func TestHcPlaceNewTab(t *testing.T) {
	s := newHcSim(t)
	d := s.withDoc(t)
	s.m.nameWait = 50 * time.Millisecond
	ctx := ctx5s(t)
	tab, err := s.m.NewTab(ctx, "sp1", "test")
	if err != nil {
		t.Fatal(err)
	}
	waitFor(t, func() bool { return hcSimDocTab(t, d, "sp1", tab) != nil })
	sp1 := hcDocFind(hcDocList(d.doc(t), "spaces"), "sp1")
	tabs := hcDocList(sp1, "tabs")
	if hcDocID(tabs[len(tabs)-1]) != tab {
		t.Errorf("not last: %s", hcSimIDs(tabs))
	}
	var term string
	snap, _ := s.m.Snapshot(ctx)
	for _, g := range snap.Groups {
		for _, tb := range g.Tabs {
			if tb.ID == tab {
				term = tb.Panes[0].ID
			}
		}
	}
	// The same JSON as herdr-app's Tab::new for that terminal (adopt_layout,
	// a5b0c75): id, name, a row of one block whose id is adopt:p:<terminal>.
	want := `{"id":"` + tab + `","name":"test","root":{"children":[{"content":{"terminal":"` + term +
		`"},"id":"adopt:p:` + term + `","type":"block"}],"id":"` + tab + `","type":"row"}}`
	if got := string(mustJSON(hcSimDocTab(t, d, "sp1", tab))); got != want {
		t.Errorf("tab\n got %s\nwant %s", got, want)
	}
	// The snapshot follows it: named, in herdr-app's order, and it moves.
	waitFor(t, func() bool { return s.m.state.docHasTab(tab) })
	if _, err := s.m.MoveTab(ctx, tab, 0); err != nil {
		t.Errorf("move the placed tab: %v", err)
	}
	// No name: placed unnamed.
	tab2, err := s.m.NewTab(ctx, "sp2", "")
	if err != nil {
		t.Fatal(err)
	}
	waitFor(t, func() bool { return hcSimDocTab(t, d, "sp2", tab2) != nil })
	if n := hcSimDocTab(t, d, "sp2", tab2)["name"]; n != "" {
		t.Errorf("name %v", n)
	}
}

// Nothing is placed when herdr-app wrote its document during the wait, the
// space is not in it, its tabs are not shaped as herdr-app writes them, the
// layout source changed, or the terminal moved.
func TestHcPlaceNewTabRefused(t *testing.T) {
	for name, during := range map[string]func(s *hcSim, d *hcSimDoc){
		"herdr-app wrote": func(s *hcSim, d *hcSimDoc) {
			d.mu.Lock()
			d.version++
			v := d.version
			d.mu.Unlock()
			s.emit("", "doc", map[string]any{"name": hcAppDoc, "version": v})
			waitFor(s.t, func() bool { return s.m.state.docVersion(hcAppDoc) == v })
		},
		"written at the write": func(s *hcSim, d *hcSimDoc) {
			d.mu.Lock()
			d.conflicts = 1
			d.mu.Unlock()
		},
		"odd shape": func(s *hcSim, d *hcSimDoc) {
			d.mu.Lock()
			// A node type herdr-app does not write: the document still parses.
			d.value = json.RawMessage(strings.Replace(string(d.value), `"id":"rx","type":"row"`, `"id":"rx","type":"grid"`, 1))
			d.mu.Unlock()
		},
		"terminal moved": func(s *hcSim, d *hcSimDoc) {
			s.mu.Lock()
			s.terms["t"+strconv.Itoa(s.next)]["labels"] = map[string]string{hcLabelSpace: "sp2", hcLabelTab: "tb3"}
			s.mu.Unlock()
		},
		"source changed": func(s *hcSim, d *hcSimDoc) {
			d.mu.Lock()
			d.own = json.RawMessage(`{"schema":1,"seeded":true,"groups":[]}`)
			d.mu.Unlock()
		},
	} {
		t.Run(name, func(t *testing.T) {
			s := newHcSim(t)
			d := s.withDoc(t)
			s.m.nameWait = 100 * time.Millisecond
			if _, err := s.m.NewTab(ctx5s(t), "sp1", "test"); err != nil {
				t.Fatal(err)
			}
			during(s, d)
			time.Sleep(300 * time.Millisecond)
			if d.setCount() != 0 && name != "written at the write" {
				t.Errorf("written: %d", d.setCount())
			}
			if name == "written at the write" && d.setCount() != 1 {
				t.Errorf("%d writes", d.setCount())
			}
			for _, sp := range hcDocList(d.doc(t), "spaces") {
				so, _ := sp.(map[string]any)
				for _, tb := range hcDocList(so, "tabs") {
					if strings.Contains(string(mustJSON(tb)), "adopt:p:") {
						t.Errorf("placed: %v", tb)
					}
				}
			}
		})
	}
	// A space herdr-app's document does not hold.
	s := newHcSim(t)
	d := s.withDoc(t)
	s.m.nameWait = 50 * time.Millisecond
	s.mu.Lock()
	s.terms["t9"] = map[string]any{"address": "t9", "labels": map[string]string{hcLabelSpace: "spL", hcLabelTab: "tbM"},
		"state": "live", "cols": 80, "rows": 24, "cwd": "/w", "created_ms": 80}
	rec := s.recLocked("t9")
	s.mu.Unlock()
	s.emit("t9", "created", rec)
	waitFor(t, func() bool { _, ok := s.m.state.terminal("t9"); return ok })
	if _, err := s.m.NewTab(ctx5s(t), "spL", "x"); err != nil {
		t.Fatal(err)
	}
	time.Sleep(200 * time.Millisecond)
	if d.setCount() != 0 {
		t.Errorf("a space created: %d writes", d.setCount())
	}
}

// The pane id herdr-app would give: adopt:p:<terminal>, numbered past any
// id the document already holds.
func TestHcAdoptionID(t *testing.T) {
	var doc map[string]any
	json.Unmarshal([]byte(`{"spaces":[{"id":"adopt:p:t9:2","tabs":[{"id":"x","root":{"id":"adopt:p:t9","type":"row",
		"children":[{"id":"adopt:p:t9:1","type":"block","content":{"terminal":"t1"}}],
		"floating":[{"id":"adopt:p:t9:3","content":{"terminal":"t2"}}]}}]}]}`), &doc)
	if got := hcAdoptionID(doc, "p", "t9"); got != "adopt:p:t9:4" {
		t.Errorf("id %s", got)
	}
	if got := hcAdoptionID(doc, "p", "t8"); got != "adopt:p:t8" {
		t.Errorf("id %s", got)
	}
	// A terminal already in a tab is not added again; a tab already there is
	// only named.
	if err := placeTabInDoc(doc, 1, 1, "adopt:p:t9:2", "y", "t2", "n"); err != errHcDocSame {
		t.Errorf("terminal held: %v", err)
	}
	if err := placeTabInDoc(doc, 1, 1, "adopt:p:t9:2", "x", "t5", "n"); err != nil || hcDocFind(hcDocList(hcDocFind(hcDocList(doc, "spaces"), "adopt:p:t9:2"), "tabs"), "x")["name"] != "n" {
		t.Errorf("tab there: %v", err)
	}
	if err := placeTabInDoc(doc, 2, 1, "adopt:p:t9:2", "z", "t5", ""); err != errHcAppWrote {
		t.Errorf("version moved: %v", err)
	}
}

// With Termote's own layout, a new tab is named at once and herdr-app's
// document is never written.
func TestHcPlaceNeverWithOwnLayout(t *testing.T) {
	s := newHcSim(t)
	d := s.withDocs(t)
	v := d.put(string(hcAppDoc), `{"spaces":[{"id":"sp1","name":"","folder":"/w","tabs":[]}]}`)
	s.emit("", "doc", map[string]any{"name": hcAppDoc, "version": v})
	waitFor(t, func() bool { return s.m.state.hasDoc() })
	s.m.nameWait = 50 * time.Millisecond
	if _, err := s.m.NewTab(ctx5s(t), "sp1", "x"); err != nil {
		t.Fatal(err)
	}
	time.Sleep(150 * time.Millisecond)
	if d.setCount(string(hcAppDoc)) != 0 {
		t.Error("herdr-app's document written")
	}
}

func TestHcDocCapsOnAnEmptyMux(t *testing.T) {
	if (&hcMux{}).Caps().RenameTab {
		t.Error("caps without state")
	}
}

func TestHcDocCoreErrors(t *testing.T) {
	s := newHcSim(t)
	d := s.withDoc(t)
	ctx := ctx5s(t)
	d.mu.Lock()
	d.getErr = "unavailable"
	d.mu.Unlock()
	if err := s.m.RenameTab(ctx, "tb1", "x", ""); err != errHcRestarting {
		t.Errorf("doc.get failing: %v", err)
	}
	d.mu.Lock()
	d.getErr, d.setErr = "", "invalid"
	d.mu.Unlock()
	if err := s.m.RenameGroup(ctx, "sp1", "x"); err == nil || hcErrorKind(err) != "invalid" {
		t.Errorf("doc.set failing: %v", err)
	}
	// A space placed by its labels alone is not in the document.
	s.mu.Lock()
	s.terms["t9"] = map[string]any{"address": "t9", "labels": map[string]string{hcLabelSpace: "spL", hcLabelTab: "tbM"},
		"state": "live", "cols": 80, "rows": 24, "cwd": "/w", "created_ms": 80}
	rec := s.recLocked("t9")
	s.mu.Unlock()
	s.emit("t9", "created", rec)
	waitFor(t, func() bool {
		snap, _ := s.m.Snapshot(ctx)
		return len(hcHerdrOnly(snap).Groups) == 3
	})
	d.mu.Lock()
	d.setErr = ""
	d.mu.Unlock()
	if err := s.m.MoveGroup(ctx, "spL", 0); err != errUnknownGroup {
		t.Errorf("move a label space: %v", err)
	}
}

// The core does not run: nothing is read or written.
func TestHcDocCoreDown(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	m := newHcMux(ctx, "/usr/bin/hc", nil)
	m.client.running = func(context.Context, []string) (bool, error) { return false, nil }
	if err := m.RenameTab(ctx5s(t), "tb1", "x", ""); err != errHcUnavailable {
		t.Errorf("rename: %v", err)
	}
	if _, err := m.MoveTab(ctx5s(t), "tb1", 0); err == nil {
		t.Error("move tab without a core")
	}
	if err := m.MoveGroup(ctx5s(t), "sp1", 0); err == nil {
		t.Error("move group without a core")
	}
}
