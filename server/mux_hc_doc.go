package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"slices"
	"strconv"
	"strings"
)

// Writing herdr-app's layout document (hc), while the layout source setting
// says herdr-app (termote-layout's source; otherwise Termote keeps its own
// layout and never writes this one). herdr-app keeps a machine's spaces and
// tabs in the core's "herdr-app" document, and its window follows every
// write. Termote changes only what the PWA can: a space's or a tab's name,
// and the order of the spaces and of a space's tabs. The document is
// edited as generic JSON, so every field Termote does not know (looks,
// sizes, floating blocks) is written back as it was read, and each write
// goes over the version it was read at: a write herdr-app beat is read and
// made again.

var (
	// errHcNoLayout: herdr-app has not written this machine's layout (it
	// never ran here), or wrote one Termote does not understand.
	errHcNoLayout = &codedError{"no_layout", "herdr-app has no layout for this machine; open herdr-app", http.StatusConflict}
	// errHcSourceChanged: the layout source setting changed since the
	// snapshot was built, so the layout asked for is not written.
	errHcSourceChanged = &codedError{"layout_source_changed", "the layout source changed meanwhile; reload", http.StatusConflict}
	// errHcOwnUnknown: termote-layout is of another schema, or not shaped as
	// Termote writes it: neither followed nor written over.
	errHcOwnUnknown = &codedError{"own_layout_unknown", "Termote's saved layout is not one it can change", http.StatusConflict}
	// errHcDocBusy: another client kept changing the layout while Termote
	// wrote.
	errHcDocBusy = &codedError{"layout_busy", "the layout changed meanwhile; try again", http.StatusServiceUnavailable}
	// errHcDocSame: the edit changes nothing, so nothing is written.
	errHcDocSame = errors.New("hc document unchanged")
)

// hcDocWriteTries bounds the read-change-write rounds a conflict repeats.
const hcDocWriteTries = 3

// hasDoc: herdr-app's document is read and understood, so names and order
// can be written.
func (s *hcState) hasDoc() bool {
	if s == nil {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.app == hcAppParsed && s.doc != nil
}

// docHasTab: the document kept holds tab id.
func (s *hcState) docHasTab(id string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.doc == nil {
		return false
	}
	for _, sp := range s.doc.Spaces {
		if slices.ContainsFunc(sp.Tabs, func(t hcDocTab) bool { return t.ID == id }) {
			return true
		}
	}
	return false
}

// hcDocValue is a document as doc.get reads it.
type hcDocValue struct {
	Value   json.RawMessage `json:"value"`
	Version uint64          `json:"version"`
}

// hcDocRound makes one write from the document as read: the value to write
// over its version, and what the state takes once it is written (at the
// version the write made). errHcDocSame: nothing to write.
type hcDocRound func(ctx context.Context, conn *hcConn, cur hcDocValue) (value json.RawMessage, written func(version uint64), err error)

// writeDoc reads document name, lets round make the new value, and writes
// it over the version read; a conflict (another writer between the two)
// reads and makes it again, at most hcDocWriteTries times. The state takes
// the written document at once, so the next snapshot shows the change.
func (m *hcMux) writeDoc(ctx context.Context, name hcDocName, round hcDocRound) error {
	conn, err := m.conn(ctx)
	if err != nil {
		return err
	}
	for range hcDocWriteTries {
		var cur hcDocValue
		if err := conn.call(ctx, hcDocGetParams{Name: name}, &cur); err != nil {
			return hcError(err)
		}
		value, written, err := round(ctx, conn, cur)
		if errors.Is(err, errHcDocSame) {
			return nil
		}
		if err != nil {
			return err
		}
		var set struct {
			Version uint64 `json:"version"`
		}
		err = conn.call(ctx, hcDocSetParams{Name: name, Version: cur.Version, Value: value}, &set)
		if hcErrorKind(err) == "conflict" {
			continue
		}
		if err != nil {
			return hcError(err)
		}
		if written != nil && set.Version > 0 {
			written(set.Version)
			m.bump()
		}
		return nil
	}
	return errHcDocBusy
}

// editDoc reads herdr-app's document, lets edit change it, and writes it
// over the version read (writeDoc). Each round reads termote-layout again
// last: the layout source must still be herdr-app (else errHcSourceChanged,
// nothing written).
func (m *hcMux) editDoc(ctx context.Context, edit func(doc map[string]any) error) error {
	return m.editDocAt(ctx, func(doc map[string]any, _ uint64) error { return edit(doc) })
}

// editDocAt is editDoc, edit told the version the document was read at.
func (m *hcMux) editDocAt(ctx context.Context, edit func(doc map[string]any, version uint64) error) error {
	return m.writeDoc(ctx, hcAppDoc, func(ctx context.Context, conn *hcConn, cur hcDocValue) (json.RawMessage, func(uint64), error) {
		// The same limits as a read: one past them is not herdr-app's.
		if d, err := parseHcDoc(cur.Value); err != nil || d == nil || cur.Version == 0 {
			if err != nil {
				log.Printf("hc: herdr-app document version %d not understood, not written: %v", cur.Version, err)
			}
			return nil, nil, errHcNoLayout
		}
		// It parsed as an object above, so it decodes. Numbers go back as
		// they were read.
		dec := json.NewDecoder(bytes.NewReader(cur.Value))
		dec.UseNumber()
		var doc map[string]any
		_ = dec.Decode(&doc)
		if err := edit(doc, cur.Version); err != nil {
			return nil, nil, err
		}
		// Keys come back sorted and <, >, & escaped: the same JSON value. It
		// holds only what the decoder made, so it encodes.
		value, _ := json.Marshal(doc)
		if err := m.checkSource(ctx, conn, hcModeApp); err != nil {
			return nil, nil, err
		}
		return value, func(version uint64) {
			if parsed, err := parseHcDoc(value); err == nil {
				m.state.setApp(version, hcAppParsed, parsed, false)
			}
		}, nil
	})
}

// editOwnDoc changes Termote's own layout: it reads termote-layout, whose
// source must still be Termote (else errHcSourceChanged, nothing written, and
// the snapshot follows the source read), then the terminals; edit gets the
// layout brought in line with those terminals (a pane is dropped only for a
// terminal the core no longer lists: the list, read after the document,
// holds every terminal its writer knew) and the terminals by address. A
// termote-layout of another schema, or of a source Termote does not know, is
// not written over (errHcOwnUnknown). herdr-app's document is not read. A
// write marks the layout seeded: it is never made from herdr-app's after
// that.
func (m *hcMux) editOwnDoc(ctx context.Context, edit func(l *hcLayout, terms map[string]*hcTerminal) error) error {
	return m.writeDoc(ctx, hcOwnDoc, func(ctx context.Context, conn *hcConn, cur hcDocValue) (json.RawMessage, func(uint64), error) {
		l, err := parseHcLayout(cur.Value)
		if err := m.sourceIs(cur.Version, l, err, hcModeTermote); err != nil {
			return nil, nil, err
		}
		var list struct {
			Terminals []hcTerminal `json:"terminals"`
		}
		if err := conn.call(ctx, hcListParams{}, &list); err != nil {
			return nil, nil, hcError(err)
		}
		terms := make(map[string]*hcTerminal, len(list.Terminals))
		for i := range list.Terminals {
			if t := &list.Terminals[i]; validHcAddress(t.Address) {
				terms[t.Address] = t
			}
		}
		next := reconcileHcLayout(l, terms, hcKeepListed)
		if err := edit(next, terms); err != nil {
			return nil, nil, err
		}
		next.Seeded = true
		value, err := json.Marshal(next)
		if err != nil {
			return nil, nil, err
		}
		return value, func(version uint64) { m.state.setOwn(version, next, false, false) }, nil
	})
}

// hcDocList is a JSON array of objects under key, the objects it holds only.
func hcDocList(obj map[string]any, key string) []any {
	list, _ := obj[key].([]any)
	return list
}

// hcDocID is an object's "id".
func hcDocID(v any) string {
	o, _ := v.(map[string]any)
	id, _ := o["id"].(string)
	return id
}

// hcDocFind is the object of list whose id is id.
func hcDocFind(list []any, id string) map[string]any {
	for _, v := range list {
		if hcDocID(v) == id {
			o, _ := v.(map[string]any)
			return o
		}
	}
	return nil
}

// hcDocTabSpace is the space holding tab id and that tab.
func hcDocTabSpace(doc map[string]any, id string) (space, tab map[string]any) {
	for _, s := range hcDocList(doc, "spaces") {
		so, _ := s.(map[string]any) // an object: the document parsed
		if t := hcDocFind(hcDocList(so, "tabs"), id); t != nil {
			return so, t
		}
	}
	return nil, nil
}

// validHcName accepts a space or tab name: what the group routes accept
// (validateTmuxTarget), without a control or format character.
func validHcName(name string) bool {
	return validateTmuxTarget(name) && !strings.ContainsFunc(name, hcUnsafeRune)
}

// setHcDocName sets o's name, errHcDocSame when it already is name.
func setHcDocName(o map[string]any, name string) error {
	if cur, _ := o["name"].(string); cur == name {
		return errHcDocSame
	}
	o["name"] = name
	return nil
}

// RenameTab names a tab of herdr-app's document, or of Termote's own layout
// (renameOwnTab). A tab Termote placed by its labels (herdr-app has not
// taken it in yet) is not in herdr-app's: unknown.
func (m *hcMux) RenameTab(ctx context.Context, tabID, name, key string) error {
	if key != "" && key != tabID {
		return errTabChanged
	}
	if !validHcName(name) {
		return inputError("invalid tab name")
	}
	if addr, ok := hcAloneTabPane(tabID); ok {
		return m.nameUnlabeled(ctx, addr, hcLabelTabName, name)
	}
	switch m.state.mode() {
	case hcModeTermote:
		return m.renameOwnTab(ctx, tabID, name)
	case hcModeUnknown:
		return m.modeError(ctx)
	}
	return m.editDoc(ctx, func(doc map[string]any) error {
		_, tab := hcDocTabSpace(doc, tabID)
		if tab == nil {
			return errUnknownTab
		}
		return setHcDocName(tab, name)
	})
}

// RenameGroup names a space of herdr-app's document, or of Termote's own
// layout (renameOwnGroup).
func (m *hcMux) RenameGroup(ctx context.Context, groupID, name string) error {
	if !validHcName(name) {
		return errInvalidGroupName
	}
	if groupID == hcOtherGroup {
		return errUnsupported
	}
	switch m.state.mode() {
	case hcModeTermote:
		return m.renameOwnGroup(ctx, groupID, name)
	case hcModeUnknown:
		return m.modeError(ctx)
	}
	return m.editDoc(ctx, func(doc map[string]any) error {
		space := hcDocFind(hcDocList(doc, "spaces"), groupID)
		if space == nil {
			return errUnknownGroup
		}
		return setHcDocName(space, name)
	})
}

// hcMovableTabs are the ids of the tabs of a group a move reorders, all but
// those of terminals without a space (shown after the tab of the terminal
// that started them), and index, a place among all of them once tabID is
// moved there, as a place among those.
func hcMovableTabs(all []Tab, tabID string, index int) ([]string, int) {
	var shown []string
	rank := 0
	at := 0 // place in all, tabID left out
	for _, t := range all {
		if t.ID == tabID {
			shown = append(shown, t.ID)
			continue
		}
		if !t.Unlabeled {
			shown = append(shown, t.ID)
			if at < index {
				rank++
			}
		}
		at++
	}
	return shown, rank
}

// hcMoved is ids with the one at from moved to index.
func hcMoved(ids []string, from, index int) []string {
	out := slices.Delete(slices.Clone(ids), from, from+1)
	return slices.Insert(out, index, ids[from])
}

// hcDocUnique reports whether every object of list has its own id: herdr-app
// writes no other, and a move could not tell two of one id apart.
func hcDocUnique(list []any) bool {
	seen := map[string]bool{}
	for _, v := range list {
		id := hcDocID(v)
		if id == "" || seen[id] {
			return false
		}
		seen[id] = true
	}
	return true
}

// moveInHcDoc moves id among the objects of list the snapshot shows (shown),
// as the document orders them now, to index; the others (a tab without a
// terminal) stay where they are. The snapshot lists what is placed by labels
// alone after the document's, so an index among those lands last among the
// document's. It is the reordered list, errHcDocSame when nothing moves.
func moveInHcDoc(list []any, shown []string, id string, index int, unknown error) ([]any, error) {
	if !hcDocUnique(list) {
		return nil, errHcNoLayout
	}
	ids := make([]string, len(list))
	for i, v := range list {
		ids[i] = hcDocID(v)
	}
	order, err := hcMoveAmong(ids, shown, id, index, unknown)
	if err != nil {
		return nil, err
	}
	out := make([]any, len(list))
	for i, v := range order {
		out[i] = hcDocFind(list, v)
	}
	return out, nil
}

// MoveTab moves a tab among its space's tabs. The snapshot gives which tabs
// show and checks the index; the order moved is the document's as read for
// the write, so a move herdr-app made meanwhile is kept. The id never changes.
func (m *hcMux) MoveTab(ctx context.Context, tabID string, index int) (string, error) {
	if _, ok := hcAloneTabPane(tabID); ok {
		return "", errUnsupported
	}
	snap, err := m.snapshot(ctx, false)
	if err != nil {
		return "", err
	}
	var all []Tab
	for _, g := range snap.Groups {
		if slices.ContainsFunc(g.Tabs, func(t Tab) bool { return t.ID == tabID }) {
			all = g.Tabs
		}
	}
	switch {
	case len(all) == 0:
		return "", errUnknownTab
	case index >= len(all):
		return "", errInvalidIndex
	}
	shown, index := hcMovableTabs(all, tabID, index)
	switch m.state.mode() {
	case hcModeTermote:
		if err := m.moveOwnTab(ctx, tabID, shown, index); err != nil {
			return "", err
		}
		return tabID, nil
	case hcModeUnknown:
		return "", m.modeError(ctx)
	}
	err = m.editDoc(ctx, func(doc map[string]any) error {
		space, _ := hcDocTabSpace(doc, tabID)
		if space == nil {
			return errUnknownTab
		}
		tabs, err := moveInHcDoc(hcDocList(space, "tabs"), shown, tabID, index, errUnknownTab)
		if err != nil {
			return err
		}
		space["tabs"] = tabs
		return nil
	})
	if err != nil {
		return "", err
	}
	return tabID, nil
}

// MoveGroup moves a space among the spaces, as MoveTab moves a tab. The
// index is among the spaces that can move in the nested view the snapshot
// route sends: a linked worktree cannot (errLinkedWorktree), it keeps its
// place in the document and the view lists it under its repository's space,
// so it moves with that one.
func (m *hcMux) MoveGroup(ctx context.Context, groupID string, index int) error {
	snap, err := m.snapshot(ctx, false)
	if err != nil {
		return err
	}
	snap = m.nester.nest(snap, false)
	if groupID == hcOtherGroup {
		return errUnsupported
	}
	shown := make([]string, 0, len(snap.Groups))
	found := false
	for _, g := range snap.Groups {
		if g.Other {
			continue // always last, and never moved
		}
		if g.ID == groupID {
			found = true
			if g.Worktree != nil && g.Worktree.Linked {
				return errLinkedWorktree
			}
		}
		if g.Worktree == nil || !g.Worktree.Linked {
			shown = append(shown, g.ID)
		}
	}
	switch {
	case !found:
		return errUnknownGroup
	case index >= len(shown):
		return errInvalidIndex
	}
	switch m.state.mode() {
	case hcModeTermote:
		return m.moveOwnGroup(ctx, groupID, shown, index)
	case hcModeUnknown:
		return m.modeError(ctx)
	}
	return m.editDoc(ctx, func(doc map[string]any) error {
		spaces, err := moveInHcDoc(hcDocList(doc, "spaces"), shown, groupID, index, errUnknownGroup)
		if err != nil {
			return err
		}
		doc["spaces"] = spaces
		return nil
	})
}

// Placing a new tab in herdr-app's document. While herdr-app is the layout
// source and a tab started from the PWA is not taken in by herdr-app within
// nameWait (herdr-app is not running), Termote writes the tab herdr-app would
// write once it takes the terminal in (herdr-app window.rs adopt_layout,
// a5b0c75): a tab of one pane, last in its space, the pane's id
// adopt:p:<terminal> (adoption_id). herdr-app then finds the terminal held
// and writes nothing, or, writing the same, the same document.

var (
	// errHcAppWrote: herdr-app's document changed while Termote waited, so
	// herdr-app may be running: nothing is placed.
	errHcAppWrote = errors.New("herdr-app's layout changed meanwhile; not placed")
	// errHcNoSpace: the space is not in herdr-app's document (Termote never
	// adds one).
	errHcNoSpace = errors.New("space not in herdr-app's layout; not placed")
	// errHcDocShape: the space's tabs are not shaped as herdr-app writes
	// them.
	errHcDocShape = errors.New("herdr-app's layout is not shaped as herdr-app writes it; not placed")
)

// hcDocNewTab is the tab herdr-app's Tab::new makes for one terminal: a row
// of one block. Every value is Termote's: a fresh tab id, a pane id
// (hcAdoptionID), a local address and a name validHcName accepts ("" for
// none).
func hcDocNewTab(tab, pane, addr, name string) map[string]any {
	return map[string]any{"id": tab, "name": name, "root": map[string]any{
		"id": tab, "type": "row", "children": []any{
			map[string]any{"id": pane, "type": "block", "content": map[string]any{"terminal": addr}},
		},
	}}
}

// hcDocIDs calls see with every id of doc: its spaces', tabs' and nodes'
// (floating blocks too).
func hcDocIDs(doc map[string]any, see func(id string)) {
	var walk func(v any, depth int)
	walk = func(v any, depth int) {
		o, ok := v.(map[string]any)
		if !ok || depth > hcDocMaxDepth {
			return
		}
		see(hcDocID(o))
		for _, c := range hcDocList(o, "children") {
			walk(c, depth+1)
		}
		for _, f := range hcDocList(o, "floating") {
			walk(f, depth+1)
		}
	}
	for _, s := range hcDocList(doc, "spaces") {
		see(hcDocID(s))
		so, _ := s.(map[string]any)
		for _, t := range hcDocList(so, "tabs") {
			see(hcDocID(t))
			to, _ := t.(map[string]any)
			walk(to["root"], 0)
		}
	}
}

// hcAdoptionID is the id herdr-app gives what it adopts for terminal addr
// (window.rs adoption_id): adopt:<prefix>:<addr>, then :1, :2, ... while a
// space, tab or node of doc has it.
func hcAdoptionID(doc map[string]any, prefix, addr string) string {
	used := map[string]bool{}
	hcDocIDs(doc, func(id string) { used[id] = true })
	base := "adopt:" + prefix + ":" + addr
	id := base
	for n := 1; used[id]; n++ {
		id = base + ":" + strconv.Itoa(n)
	}
	return id
}

// hcDocShapeOK reports whether every tab of space is shaped as herdr-app
// writes one: a root node of a known type, containers holding a list of
// nodes, a block's terminal a string.
func hcDocShapeOK(space map[string]any) bool {
	var node func(v any, depth int) bool
	node = func(v any, depth int) bool {
		o, ok := v.(map[string]any)
		if !ok || depth > hcDocMaxDepth {
			return false
		}
		switch o["type"] {
		case "block":
			c, ok := o["content"].(map[string]any)
			if !ok {
				return false
			}
			if t, has := c["terminal"]; has {
				if _, ok := t.(string); !ok {
					return false
				}
			}
			return true
		case "row", "column", "stack":
			kids, ok := o["children"].([]any)
			if !ok {
				return false
			}
			for _, k := range kids {
				if !node(k, depth+1) {
					return false
				}
			}
			return true
		}
		return false
	}
	tabs, ok := space["tabs"].([]any)
	if !ok {
		return false
	}
	for _, t := range tabs {
		to, ok := t.(map[string]any)
		if !ok || !node(to["root"], 0) {
			return false
		}
	}
	return true
}

// hcDocHoldsTerminal reports whether a block of doc shows terminal addr.
func hcDocHoldsTerminal(doc map[string]any, addr string) bool {
	found := false
	var walk func(v any, depth int)
	walk = func(v any, depth int) {
		o, ok := v.(map[string]any)
		if !ok || found || depth > hcDocMaxDepth {
			return
		}
		if c, ok := o["content"].(map[string]any); ok && c["terminal"] == addr {
			found = true
			return
		}
		for _, c := range hcDocList(o, "children") {
			walk(c, depth+1)
		}
		for _, f := range hcDocList(o, "floating") {
			walk(f, depth+1)
		}
	}
	for _, s := range hcDocList(doc, "spaces") {
		so, _ := s.(map[string]any)
		for _, t := range hcDocList(so, "tabs") {
			to, _ := t.(map[string]any)
			walk(to["root"], 0)
		}
	}
	return found
}

// placeTabInDoc adds tab, the terminal addr's, named name, last in space of
// herdr-app's document doc read at version, when it is still version from:
// errHcAppWrote otherwise, errHcNoSpace without that space, errHcDocShape for
// a space not shaped as herdr-app writes it. A tab already there is only
// named; a terminal already in a tab is not added again.
func placeTabInDoc(doc map[string]any, version, from uint64, space, tab, addr, name string) error {
	if version != from {
		return errHcAppWrote
	}
	if _, t := hcDocTabSpace(doc, tab); t != nil {
		if name == "" {
			return errHcDocSame
		}
		return setHcDocName(t, name)
	}
	sp := hcDocFind(hcDocList(doc, "spaces"), space)
	if sp == nil {
		return errHcNoSpace
	}
	if !hcDocShapeOK(sp) {
		return errHcDocShape
	}
	if hcDocHoldsTerminal(doc, addr) {
		return errHcDocSame
	}
	sp["tabs"] = append(hcDocList(sp, "tabs"), hcDocNewTab(tab, hcAdoptionID(doc, "p", addr), addr, name))
	return nil
}
