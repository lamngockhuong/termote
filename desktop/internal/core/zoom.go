package core

import (
	"net/http"
	"slices"
)

// POST /desktop/zoom {"percent"}: the page's interface size (Settings →
// Appearance → Interface size), as the zoom of the window that sent it. The
// webview's own zoom keys stay off (Ctrl+- and Ctrl+= reach the terminal);
// the page sends its saved size each time it loads and when it changes, and
// nothing at the default 100 in a window it never zoomed (ui-scale.ts).

// ZoomPercents are the sizes a page may ask for (UI_SCALES in
// pwa/src/utils/ui-scale.ts).
var ZoomPercents = []int{75, 80, 90, 100, 110, 125}

// maxZoomBody bounds the body of /desktop/zoom.
const maxZoomBody = 256

// ZoomSetter sets the zoom of window sender to factor (1 is 100%).
type ZoomSetter func(sender uint, factor float64) error

func (p *Proxy) serveZoom(w http.ResponseWriter, r *http.Request) {
	if p.SetZoom == nil {
		writeJSONCode(w, http.StatusNotFound, "not_found", "not found")
		return
	}
	var body struct {
		Percent int `json:"percent"`
	}
	if !readJSONBody(w, r, maxZoomBody, &body) {
		return
	}
	if !slices.Contains(ZoomPercents, body.Percent) {
		writeJSONCode(w, http.StatusBadRequest, "invalid_zoom", "not a size the app offers")
		return
	}
	sender, ok := senderID(r)
	if !ok {
		writeWindowError(w, "zoom", ErrNotAWindow)
		return
	}
	if err := p.SetZoom(sender, float64(body.Percent)/100); err != nil {
		writeWindowError(w, "zoom", err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
