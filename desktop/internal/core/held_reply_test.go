package core

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
)

func TestHeldRepliesStore(t *testing.T) {
	h := NewHeldReplies()
	now := time.Now()
	h.now = func() time.Time { return now }
	h.Hold("t1", "", "%1", "first")
	_, first, _ := h.get("t1", "", "%1")
	h.Hold("t1", "", "%1", "second")
	text, id, ok := h.get("t1", "", "%1")
	if !ok || text != "second" || id == first || len(id) != 16 {
		t.Fatalf("newest in place of the older: %q %q %v", text, id, ok)
	}
	// Each pane of each target and machine has its own.
	for _, k := range [][3]string{{"t2", "", "%1"}, {"t1", "0123456789abcdef", "%1"}, {"t1", "", "%2"}} {
		if _, _, ok := h.get(k[0], k[1], k[2]); ok {
			t.Fatalf("%v holds one", k)
		}
	}
	// An old id, or one of another target, leaves it.
	h.taken("t1", first)
	h.taken("t2", id)
	if _, _, ok := h.get("t1", "", "%1"); !ok {
		t.Fatal("an old id dropped the newer one")
	}
	h.taken("t1", id)
	if _, _, ok := h.get("t1", "", "%1"); ok {
		t.Fatal("not dropped")
	}
	// Expired after heldTTL.
	h.Hold("t1", "", "%1", "x")
	now = now.Add(heldTTL)
	if _, _, ok := h.get("t1", "", "%1"); ok {
		t.Fatal("expired kept")
	}
	// At most heldMax, the oldest going first.
	for i := range heldMax + 1 {
		h.Hold("t1", "", "%"+strings.Repeat("9", i+1), "x")
	}
	if len(h.items) != heldMax {
		t.Fatalf("%d kept", len(h.items))
	}
	if _, _, ok := h.get("t1", "", "%9"); ok {
		t.Fatal("the oldest kept")
	}
	// A reply past heldTextMax is cut, on a character.
	h.Hold("t1", "", "%big", strings.Repeat("é", heldTextMax))
	if text, _, _ := h.get("t1", "", "%big"); len(text) != heldTextMax || !utf8.ValidString(text) {
		t.Fatalf("%d bytes", len(text))
	}
	var none *HeldReplies
	none.Hold("t1", "", "%1", "x")
}

func TestHeldReplyRoute(t *testing.T) {
	b := newFakeBackend(t, "serve")
	p, h := newTestProxy(t, b)
	path := HeldReplyPath + "?pane=%251"
	// No store: 404.
	if w := do(h, http.MethodGet, path, nil, withToken()); w.Code != http.StatusNotFound {
		t.Fatalf("no store: %d", w.Code)
	}
	p.Held = NewHeldReplies()
	p.Held.Hold(b.Target.ID, "", "%1", "hello\nthere")
	p.Held.Hold(b.Target.ID, "0123456789abcdef", "%1", "machine")
	// Without the token or from another origin: refused.
	if w := do(h, http.MethodGet, path, nil, nil); w.Code != http.StatusForbidden {
		t.Fatalf("no token: %d", w.Code)
	}
	if w := do(h, http.MethodGet, path, nil, withToken("Origin", "https://evil.example")); w.Code != http.StatusForbidden {
		t.Fatalf("other origin: %d", w.Code)
	}
	w := do(h, http.MethodGet, path, nil, withToken())
	var got struct{ Text, ID string }
	if w.Code != http.StatusOK || json.Unmarshal(w.Body.Bytes(), &got) != nil || got.Text != "hello\nthere" || len(got.ID) != 16 ||
		w.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("get: %d %s", w.Code, w.Body)
	}
	if w := do(h, http.MethodGet, HeldReplyPath+"?machine=0123456789abcdef&pane=%251", nil, withToken()); !strings.Contains(w.Body.String(), "machine") {
		t.Fatalf("machine: %s", w.Body)
	}
	if w := do(h, http.MethodGet, HeldReplyPath+"?pane=%252", nil, withToken()); w.Code != http.StatusNoContent {
		t.Fatalf("other pane: %d", w.Code)
	}
	for _, bad := range []string{"", "?pane=", "?machine=x&pane=%251", "?pane=" + strings.Repeat("a", paneIDMax+1), "?pane=%FF"} {
		if w := do(h, http.MethodGet, HeldReplyPath+bad, nil, withToken()); w.Code != http.StatusBadRequest {
			t.Errorf("%q: %d", bad, w.Code)
		}
	}
	// A newer reply came: the old id leaves it.
	p.Held.Hold(b.Target.ID, "", "%1", "newer")
	if w := do(h, http.MethodPost, HeldReplyPath, strings.NewReader(`{"id":"`+got.ID+`"}`), withToken()); w.Code != http.StatusNoContent {
		t.Fatalf("post: %d", w.Code)
	}
	text, id, ok := p.Held.get(b.Target.ID, "", "%1")
	if !ok || text != "newer" {
		t.Fatal("an old id dropped a newer reply")
	}
	if w := do(h, http.MethodPost, HeldReplyPath, strings.NewReader(`{"id":"`+id+`"}`), withToken()); w.Code != http.StatusNoContent {
		t.Fatalf("post: %d", w.Code)
	}
	if _, _, ok := p.Held.get(b.Target.ID, "", "%1"); ok {
		t.Fatal("not dropped")
	}
	for _, bad := range []string{`{"id":"x"}`, `nope`, `{"id":"` + strings.Repeat("a", heldBodyMax) + `"}`} {
		if w := do(h, http.MethodPost, HeldReplyPath, strings.NewReader(bad), withToken()); w.Code != http.StatusBadRequest {
			t.Errorf("%q: %d", bad, w.Code)
		}
	}
	if w := do(h, http.MethodDelete, HeldReplyPath, nil, withToken()); w.Code != http.StatusMethodNotAllowed {
		t.Fatalf("delete: %d", w.Code)
	}
	// No target: nothing is given, nothing dropped.
	p.Held.Hold(b.Target.ID, "", "%1", "kept")
	_, id, _ = p.Held.get(b.Target.ID, "", "%1")
	p.SetBackend(nil)
	if w := do(h, http.MethodGet, path, nil, withToken()); w.Code != http.StatusNoContent {
		t.Fatalf("no target: %d", w.Code)
	}
	if w := do(h, http.MethodPost, HeldReplyPath, strings.NewReader(`{"id":"`+id+`"}`), withToken()); w.Code != http.StatusNoContent {
		t.Fatalf("no target post: %d", w.Code)
	}
	if _, _, ok := p.Held.get(b.Target.ID, "", "%1"); !ok {
		t.Fatal("dropped without a target")
	}
}
