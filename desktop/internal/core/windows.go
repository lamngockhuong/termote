package core

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"log"
	"mime"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"unicode"
)

// The app's windows: the page asks Go to open one, never the webview itself
// (window.open stays null, see pwa/src/utils/desktop-net.ts).
//
//   - POST /desktop/window {"link", "popup"}: a new window on link, a page of
//     the app (ValidWindowLink), which Go joins to the app's origin.
//   - POST /desktop/window/main {"link"}: a window Go opened hands link to the
//     main window and closes.
//   - POST /desktop/title {"title"}: the page's document.title, for the title
//     of the window that sent it.
//
// The window that sent a request is the ID in WindowIDHeader, which Wails
// sets on every request of a webview from the native window it came from,
// replacing whatever the page put there.

// WindowIDHeader names the webview that sent a request (Wails'
// webViewRequestHeaderWindowId).
const WindowIDHeader = "x-wails-window-id"

const (
	// maxWindowBody bounds the body of the two window routes.
	maxWindowBody = 4 << 10
	// maxWindowLink bounds a link: a renamed file's diff under a deep path,
	// every "/" and non-ASCII byte percent-encoded, still fits.
	maxWindowLink = 3584
	// maxTitleBody bounds the body of /desktop/title: maxTitle characters
	// written as \uXXXX escapes, and the rest of the JSON.
	maxTitleBody = 2 << 10
	// maxTitle bounds a page's title, in characters.
	maxTitle = 128
)

// The errors WindowOpener, MainOpener and TitleSetter return.
var (
	ErrTooManyWindows = errors.New("too many windows")
	ErrTooFast        = errors.New("a window was opened just now")
	ErrNotReady       = errors.New("no window can open now")
	ErrNotAWindow     = errors.New("not a window the app opened")
)

// WindowOpener opens a new window on link, a ValidWindowLink; popup asks for
// the smaller size of a popup.
type WindowOpener func(link string, popup bool) error

// MainOpener sends the main window to link and closes sender, a window the
// app opened.
type MainOpener func(sender uint, link string) error

// TitleSetter takes title, cleaned, as the page title of window sender.
type TitleSetter func(sender uint, title string) error

// UnsavedSetter takes whether the page of window sender holds changes of
// files that closing it would lose.
type UnsavedSetter func(sender uint, unsaved bool) error

// windowLinkRe is a link of the app's page: the root, this server or one
// machine (MACHINE_ID of the PWA), and an empty fragment, a pane's or the
// overview's (formatDeepLink and formatOverviewLink in
// pwa/src/utils/deep-link.ts), of the characters encodeURIComponent leaves
// and the separators of the fragment's path and query.
var windowLinkRe = regexp.MustCompile(`^/(\?machine=[0-9a-f]{16})?(#/(s/|overview)[A-Za-z0-9%\-_.!~*'()/?=&]*)?$`)

// ValidWindowLink reports a link a window may open: a page of the app, never
// another path or host.
func ValidWindowLink(link string) bool {
	return len(link) <= maxWindowLink && windowLinkRe.MatchString(link)
}

// cleanTitle is title as a window may show it: without control, format,
// private-use, unassigned, invisible or direction characters, variation
// selectors and blank fillers, every space one plain space, trimmed, at most
// maxTitle characters. It is stricter than cleanName: a title must not push
// the app's name out of sight with blanks.
func cleanTitle(title string) string {
	var b strings.Builder
	space := false
	for _, r := range title {
		switch {
		case dropTitleRune(r):
			continue
		case unicode.In(r, unicode.Zs, unicode.Zl, unicode.Zp):
			space = true
			continue
		}
		if space && b.Len() > 0 {
			b.WriteByte(' ')
		}
		space = false
		b.WriteRune(r)
	}
	runes := []rune(b.String())
	if len(runes) > maxTitle {
		runes = runes[:maxTitle]
	}
	return strings.TrimSpace(string(runes))
}

// dropTitleRune reports a character a title loses.
func dropTitleRune(r rune) bool {
	switch {
	case unsafeRune(r):
		return true
	case unicode.In(r, unicode.Cc, unicode.Cf, unicode.Co, unicode.Cs):
		return true
	case !unicode.In(r, unicode.L, unicode.M, unicode.N, unicode.P, unicode.S, unicode.Z):
		// Unassigned (Cn).
		return true
	case r >= 0xfe00 && r <= 0xfe0f, r >= 0xe0100 && r <= 0xe01ef, r >= 0x180b && r <= 0x180d:
		return true
	}
	switch r {
	case 0x34f, 0x115f, 0x1160, 0x3164, 0xffa0, 0x2800:
		return true
	}
	return false
}

// readJSONBody decodes r's JSON body, at most limit bytes and no unknown
// field, into v; false when it answered the error.
func readJSONBody(w http.ResponseWriter, r *http.Request, limit int64, v any) bool {
	return readJSONBodyCode(w, r, limit, v, "bad_request")
}

// readJSONBodyCode is readJSONBody answering a body that does not decode
// with badCode.
func readJSONBodyCode(w http.ResponseWriter, r *http.Request, limit int64, v any, badCode string) bool {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return false
	}
	if mt, _, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err != nil || mt != "application/json" {
		writeJSONCode(w, http.StatusUnsupportedMediaType, "unsupported", "JSON only")
		return false
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, limit))
	if err != nil {
		if mbe := (*http.MaxBytesError)(nil); errors.As(err, &mbe) {
			writeJSONCode(w, http.StatusRequestEntityTooLarge, "too_large", "body too large")
			return false
		}
		writeJSONError(w, http.StatusBadRequest, "cannot read the body")
		return false
	}
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil || dec.More() {
		writeJSONCode(w, http.StatusBadRequest, badCode, "bad JSON")
		return false
	}
	return true
}

// SenderID is the window that sent r, from the header Wails sets; false when
// there is none.
func SenderID(r *http.Request) (uint, bool) {
	n, err := strconv.ParseUint(r.Header.Get(WindowIDHeader), 10, 32)
	return uint(n), err == nil && n != 0
}

// writeWindowError answers what an opener or setter returned; links and
// titles are never logged (a file's path, a tab's name).
func writeWindowError(w http.ResponseWriter, route string, err error) {
	switch {
	case errors.Is(err, ErrTooManyWindows):
		writeJSONCode(w, http.StatusTooManyRequests, "too_many_windows", "too many windows are open")
	case errors.Is(err, ErrTooFast):
		writeJSONCode(w, http.StatusTooManyRequests, "too_fast", "a window was opened just now")
	case errors.Is(err, ErrNotReady):
		writeJSONCode(w, http.StatusConflict, "not_ready", "no window can open now")
	case errors.Is(err, ErrNotAWindow):
		writeJSONCode(w, http.StatusForbidden, "not_a_window", "not a window of the app")
	default:
		log.Printf("%s: %v", route, ErrKind(err))
		writeJSONCode(w, http.StatusInternalServerError, "window_failed", "cannot open the window")
	}
}

func (p *Proxy) serveWindow(w http.ResponseWriter, r *http.Request) {
	if p.OpenWindow == nil {
		writeJSONCode(w, http.StatusNotFound, "not_found", "not found")
		return
	}
	var body struct {
		Link  string `json:"link"`
		Popup bool   `json:"popup"`
	}
	if !readJSONBody(w, r, maxWindowBody, &body) {
		return
	}
	if !ValidWindowLink(body.Link) {
		writeJSONCode(w, http.StatusBadRequest, "bad_link", "not a link of the app")
		return
	}
	if err := p.OpenWindow(body.Link, body.Popup); err != nil {
		writeWindowError(w, "window", err)
		return
	}
	writeJSON(w, map[string]bool{"ok": true})
}

func (p *Proxy) serveWindowMain(w http.ResponseWriter, r *http.Request) {
	if p.OpenInMain == nil {
		writeJSONCode(w, http.StatusNotFound, "not_found", "not found")
		return
	}
	var body struct {
		Link string `json:"link"`
	}
	if !readJSONBody(w, r, maxWindowBody, &body) {
		return
	}
	if !ValidWindowLink(body.Link) {
		writeJSONCode(w, http.StatusBadRequest, "bad_link", "not a link of the app")
		return
	}
	sender, ok := SenderID(r)
	if !ok {
		writeWindowError(w, "window/main", ErrNotAWindow)
		return
	}
	if err := p.OpenInMain(sender, body.Link); err != nil {
		writeWindowError(w, "window/main", err)
		return
	}
	writeJSON(w, map[string]bool{"ok": true})
}

func (p *Proxy) serveTitle(w http.ResponseWriter, r *http.Request) {
	if p.SetTitle == nil {
		writeJSONCode(w, http.StatusNotFound, "not_found", "not found")
		return
	}
	var body struct {
		Title string `json:"title"`
	}
	if !readJSONBody(w, r, maxTitleBody, &body) {
		return
	}
	sender, ok := SenderID(r)
	if !ok {
		writeWindowError(w, "title", ErrNotAWindow)
		return
	}
	if err := p.SetTitle(sender, cleanTitle(body.Title)); err != nil {
		writeWindowError(w, "title", err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// serveUnsaved takes one boolean, never a file's name or text.
func (p *Proxy) serveUnsaved(w http.ResponseWriter, r *http.Request) {
	if p.SetUnsaved == nil {
		writeJSONCode(w, http.StatusNotFound, "not_found", "not found")
		return
	}
	var body struct {
		Unsaved bool `json:"unsaved"`
	}
	if !readJSONBody(w, r, maxTitleBody, &body) {
		return
	}
	sender, ok := SenderID(r)
	if !ok {
		writeWindowError(w, "unsaved", ErrNotAWindow)
		return
	}
	if err := p.SetUnsaved(sender, body.Unsaved); err != nil {
		writeWindowError(w, "unsaved", err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
