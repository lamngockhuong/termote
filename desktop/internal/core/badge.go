package core

import (
	"encoding/json"
	"log"
	"net/http"
	"strconv"
	"sync"
)

// The number on the app's icon: how many agents wait on the user, blocked or
// with a finished turn no one has seen. The webview has no Badging API, so in
// the desktop build the page posts its count to /desktop/badge when it
// changes (applyBadge in pwa/src/utils/app-badge.ts), and the app shows it:
// the dock's badge on macOS, an overlay on the taskbar button on Windows, the
// launcher's count on Linux (LauncherEntry).

// maxBadgeBody bounds the count the page posts.
const maxBadgeBody = 1 << 10

// maxBadge is the largest count taken (DESKTOP_BADGE_MAX in
// pwa/src/utils/app-badge.ts).
const maxBadge = 9999

// Badge shows the page's count on the app's icon through apply; 0 clears it.
type Badge struct {
	apply func(n int) error

	mu    sync.Mutex
	count int
	// shown is the count apply last showed; -1 when unknown (never applied,
	// or the last apply failed), so the next count is applied whatever it is.
	shown int
}

// NewBadge returns a badge shown through apply.
func NewBadge(apply func(n int) error) *Badge {
	return &Badge{apply: apply, shown: -1}
}

// badgeUpdate is a POST body.
type badgeUpdate struct {
	Count json.RawMessage `json:"count"`
}

func (b *Badge) serveHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	var in badgeUpdate
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBadgeBody)).Decode(&in); err != nil {
		writeJSONError(w, http.StatusBadRequest, "bad request")
		return
	}
	n, ok := badgeCount(in.Count)
	if !ok {
		writeJSONError(w, http.StatusBadRequest, "bad request")
		return
	}
	if err := b.Set(n); err != nil {
		log.Printf("badge: %v", ErrKind(err))
	}
	w.WriteHeader(http.StatusNoContent)
}

// badgeCount is the count the page sent when it is a JSON number written as
// a whole number from 0 to maxBadge: no string, fraction or exponent.
func badgeCount(raw json.RawMessage) (int, bool) {
	n, err := strconv.Atoi(string(raw))
	if err != nil || n < 0 || n > maxBadge {
		return 0, false
	}
	return n, true
}

// Set shows n, unless it is shown already.
func (b *Badge) Set(n int) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.count = n
	if n == b.shown {
		return nil
	}
	return b.show()
}

// Reapply shows the last count again, shown or not: on Windows the overlay
// needs the window the system last focused, which a count sent before that
// could not reach.
func (b *Badge) Reapply() error {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.show()
}

func (b *Badge) show() error {
	if b.apply == nil {
		return nil
	}
	if err := b.apply(b.count); err != nil {
		b.shown = -1
		return err
	}
	b.shown = b.count
	return nil
}

// BadgeLabel is the text for n on the icon: none at 0, "99+" past 99 (the
// overlay of a taskbar button holds two digits).
func BadgeLabel(n int) string {
	switch {
	case n <= 0:
		return ""
	case n > 99:
		return "99+"
	}
	return strconv.Itoa(n)
}
