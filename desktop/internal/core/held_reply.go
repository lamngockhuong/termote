package core

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

// A reply typed in a done notification that was not sent (a draft in the
// agent's box, another session, a "!", the screen locked...) is kept here,
// in memory only: one per pane of a target, the newest in place of an
// older one, for heldTTL; never on disk, never in a log. The page asks for
// it with the launch's token, GET /desktop/held-reply?machine=&pane=, when
// the Chat of a pane opens (pwa/src/hooks/use-desktop-held-reply.ts), puts
// it in the composer without sending it, then confirms with POST {id}: only
// then is it dropped, and only the one it was given (a newer reply of the
// pane stays).

const (
	// heldTTL is how long a reply is kept.
	heldTTL = 30 * time.Minute
	// heldMax bounds the replies kept; the oldest goes first.
	heldMax = 64
	// heldBodyMax bounds a confirmation's body.
	heldBodyMax = 1 << 10
	// heldTextMax bounds a reply kept, in bytes (four times what the server
	// takes): the OS hands over whatever was typed, or whatever a process
	// that called the toast activator put there.
	heldTextMax = 64 << 10
	// paneIDMax is the longest pane id the route takes.
	paneIDMax = 256
	// HeldReplyPath is the page's route.
	HeldReplyPath = "/desktop/held-reply"
)

var heldIDRe = regexp.MustCompile(`^[0-9a-f]{16}$`)

// heldReply is one reply kept.
type heldReply struct {
	target, key, text, id string
	expires               time.Time
}

// HeldReplies keeps the replies that were not sent.
type HeldReplies struct {
	mu    sync.Mutex
	items []*heldReply
	now   func() time.Time
}

// NewHeldReplies returns an empty store.
func NewHeldReplies() *HeldReplies { return &HeldReplies{now: time.Now} }

// heldKey names machine's pane of target.
func heldKey(target, machine, pane string) string { return target + "\x00" + machine + "\x00" + pane }

// prune drops the expired replies; h.mu is held.
func (h *HeldReplies) prune() {
	now := h.now()
	out := h.items[:0]
	for _, it := range h.items {
		if now.Before(it.expires) {
			out = append(out, it)
		}
	}
	clear(h.items[len(out):])
	h.items = out
}

// Hold keeps text for machine's pane of target, in place of the one kept.
func (h *HeldReplies) Hold(target, machine, pane, text string) {
	if h == nil {
		return
	}
	var raw [8]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return
	}
	if len(text) > heldTextMax {
		text = strings.ToValidUTF8(text[:heldTextMax], "")
	}
	key := heldKey(target, machine, pane)
	h.mu.Lock()
	defer h.mu.Unlock()
	h.prune()
	for i, it := range h.items {
		if it.key == key {
			h.items = append(h.items[:i], h.items[i+1:]...)
			break
		}
	}
	if len(h.items) >= heldMax {
		h.items = h.items[1:]
	}
	h.items = append(h.items, &heldReply{target: target, key: key, text: text, id: hex.EncodeToString(raw[:]), expires: h.now().Add(heldTTL)})
}

// get is the reply kept for machine's pane of target and its id.
func (h *HeldReplies) get(target, machine, pane string) (text, id string, ok bool) {
	key := heldKey(target, machine, pane)
	h.mu.Lock()
	defer h.mu.Unlock()
	h.prune()
	for _, it := range h.items {
		if it.key == key {
			return it.text, it.id, true
		}
	}
	return "", "", false
}

// taken drops the reply id of target: the page put it in a composer.
func (h *HeldReplies) taken(target, id string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for i, it := range h.items {
		if it.id == id && it.target == target {
			h.items = append(h.items[:i], h.items[i+1:]...)
			return
		}
	}
}

// validPaneID reports a pane id the route takes: one a notification's
// link may name (ValidLink's pattern, encoded), of a sane length.
func validPaneID(pane string) bool {
	return pane != "" && len(pane) <= paneIDMax && utf8.ValidString(pane) && linkSegRe.MatchString(encodeURIComponent(pane))
}

// serveHeldReply serves HeldReplyPath; the token and the origin were
// checked (serveOwn).
func (p *Proxy) serveHeldReply(w http.ResponseWriter, r *http.Request) {
	if p.Held == nil {
		writeJSONCode(w, http.StatusNotFound, "not_found", "not found")
		return
	}
	target := ""
	if b := p.backend(); b != nil {
		target = b.Target.ID
	}
	switch r.Method {
	case http.MethodGet:
		q := r.URL.Query()
		machine, pane := q.Get("machine"), q.Get("pane")
		if (machine != "" && !machineIDRe.MatchString(machine)) || !validPaneID(pane) {
			writeJSONError(w, http.StatusBadRequest, "bad request")
			return
		}
		text, id, ok := p.Held.get(target, machine, pane)
		if target == "" || !ok {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		writeJSON(w, map[string]string{"text": text, "id": id})
	case http.MethodPost:
		var in struct {
			ID string `json:"id"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, heldBodyMax)).Decode(&in); err != nil || !heldIDRe.MatchString(in.ID) {
			writeJSONError(w, http.StatusBadRequest, "bad request")
			return
		}
		if target != "" {
			p.Held.taken(target, in.ID)
		}
		w.WriteHeader(http.StatusNoContent)
	default:
		w.Header().Set("Allow", "GET, POST")
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
	}
}
