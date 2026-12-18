package core

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"io"
	"log"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

// The HTML preview's frame (pwa/src/utils/html-preview.ts). The webview's
// frame cannot send the launch's token, which /api/* needs, and must never
// hold it: the page asks POST /desktop/html-frame (with the token) for a
// one-time key to the files/html URL it would frame, and the frame loads
// GET /desktop/html-frame?key=<key>. Go reads that URL over the link with
// the app's cookies and answers the bytes with headers it sets itself: the
// server's preview policy for the stored URL's scripts=1, framed by the
// app only. The app policy's frame-src names this route alone of them.

const (
	// HTMLFramePath is the frame's route, which frame-src names.
	HTMLFramePath = "/desktop/html-frame"
	// htmlFrameKeyLife is how long a key waits for its frame.
	htmlFrameKeyLife = 60 * time.Second
	// htmlFrameMaxKeys keys wait at most; a new one drops the oldest.
	htmlFrameMaxKeys = 16
	// htmlFrameMaxBody caps the key request's body.
	htmlFrameMaxBody = 4 << 10
	// htmlFrameMaxSize caps the page sent: the server's maxViewSize, and
	// room for the storage script it puts into a page whose scripts run
	// (htmlStorageShim in server/files_html.go).
	htmlFrameMaxSize = 4<<20 + 4<<10
	// htmlFrameTail is the end of both preview policies (htmlPreviewPolicy
	// in server/files_html.go; a test checks).
	htmlFrameTail = "; style-src 'unsafe-inline'; img-src data:; base-uri 'none'; form-action 'none'; frame-ancestors 'self'"
)

// htmlFrameURLRe is a files/html URL of the app's /api, of this server or a
// machine, with its query.
var htmlFrameURLRe = regexp.MustCompile(`^/api/(?:mux|machines/[0-9a-f]{16}/mux)/panes/[^/?#]+/files/html\?`)

// htmlFramePolicy is the server's HTML preview policy.
func htmlFramePolicy(scripts bool) string {
	if scripts {
		return "sandbox allow-scripts; default-src 'none'; script-src 'unsafe-inline'" + htmlFrameTail
	}
	return "sandbox; default-src 'none'" + htmlFrameTail
}

// htmlFrameURL checks raw as a URL the frame may load: a files/html path of
// the app's /api with its query, never another host, a check=1 or a path
// that climbs. It returns the URL as it is sent, and whether it runs scripts
// (scripts=1, exactly).
func htmlFrameURL(raw string) (string, bool, bool) {
	if !htmlFrameURLRe.MatchString(raw) || strings.ContainsAny(raw, "\\#") {
		return "", false, false
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "" || u.Host != "" || u.User != nil || u.Fragment != "" {
		return "", false, false
	}
	esc := strings.ToLower(u.EscapedPath())
	if strings.Contains(esc, "%2f") || strings.Contains(esc, "%5c") {
		return "", false, false
	}
	for _, seg := range strings.Split(u.Path, "/") {
		if seg == "." || seg == ".." {
			return "", false, false
		}
	}
	q := u.Query()
	if q.Has("check") {
		return "", false, false
	}
	return u.RequestURI(), q.Get("scripts") == "1", true
}

// htmlFrameKeys are the keys waiting for their frame.
type htmlFrameKeys struct {
	mu   sync.Mutex
	keys []htmlFrameKey
	now  func() time.Time
}

type htmlFrameKey struct {
	key     string
	url     string
	scripts bool
	expires time.Time
}

// add stores a new key for url and returns it.
func (k *htmlFrameKeys) add(url string, scripts bool) string {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	key := base64.RawURLEncoding.EncodeToString(b)
	k.mu.Lock()
	defer k.mu.Unlock()
	k.dropExpired()
	if len(k.keys) >= htmlFrameMaxKeys {
		k.keys = k.keys[len(k.keys)-htmlFrameMaxKeys+1:]
	}
	k.keys = append(k.keys, htmlFrameKey{key: key, url: url, scripts: scripts, expires: k.time().Add(htmlFrameKeyLife)})
	return key
}

// take uses key up: the URL it was made for, and whether it runs scripts.
// Every key is compared, in constant time.
func (k *htmlFrameKeys) take(key string) (string, bool, bool) {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.dropExpired()
	found := -1
	for i, e := range k.keys {
		if len(key) == len(e.key) && subtle.ConstantTimeCompare([]byte(key), []byte(e.key)) == 1 {
			found = i
		}
	}
	if found < 0 {
		return "", false, false
	}
	e := k.keys[found]
	k.keys = append(k.keys[:found:found], k.keys[found+1:]...)
	return e.url, e.scripts, true
}

func (k *htmlFrameKeys) dropExpired() {
	now := k.time()
	kept := k.keys[:0]
	for _, e := range k.keys {
		if now.Before(e.expires) {
			kept = append(kept, e)
		}
	}
	k.keys = kept
}

func (k *htmlFrameKeys) time() time.Time {
	if k.now != nil {
		return k.now()
	}
	return time.Now()
}

// serveHTMLFrameKey answers POST /desktop/html-frame {url}: a key for the
// frame (serveOwn checked the token and the origin).
func (p *Proxy) serveHTMLFrameKey(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	var body struct {
		URL string `json:"url"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, htmlFrameMaxBody)).Decode(&body); err != nil {
		writeJSONError(w, http.StatusBadRequest, "bad body")
		return
	}
	u, scripts, ok := htmlFrameURL(body.URL)
	if !ok {
		writeJSONError(w, http.StatusBadRequest, "bad url")
		return
	}
	writeJSON(w, map[string]string{"key": p.htmlFrames.add(u, scripts)})
}

// serveHTMLFrame answers GET /desktop/html-frame?key=: the page the key was
// made for, once, with the headers Go sets. A key unknown, used or expired,
// or a refusal of the server, is a short page of the app's: never the
// server's words.
func (p *Proxy) serveHTMLFrame(w http.ResponseWriter, r *http.Request) {
	u, scripts, ok := p.htmlFrames.take(r.URL.Query().Get("key"))
	if !ok {
		writePageStatus(w, http.StatusNotFound, htmlFramePage(p.lang(), "htmlFrame.gone"))
		return
	}
	b := p.backend()
	if b == nil {
		writePageStatus(w, http.StatusBadGateway, htmlFramePage(p.lang(), "htmlFrame.failed"))
		return
	}
	req, err := b.request(r.Context(), http.MethodGet, u, nil)
	if err != nil {
		writePageStatus(w, http.StatusBadGateway, htmlFramePage(p.lang(), "htmlFrame.failed"))
		return
	}
	res, err := b.do(req)
	if err != nil {
		writePageStatus(w, http.StatusBadGateway, htmlFramePage(p.lang(), "htmlFrame.failed"))
		return
	}
	defer res.Body.Close()
	if res.StatusCode/100 != 2 {
		writePageStatus(w, http.StatusBadGateway, htmlFramePage(p.lang(), "htmlFrame.failed"))
		return
	}
	page, err := io.ReadAll(io.LimitReader(res.Body, htmlFrameMaxSize+1))
	if err != nil || len(page) > htmlFrameMaxSize {
		if err != nil {
			log.Printf("html frame: reading the page: %v", ErrKind(err))
		}
		writePageStatus(w, http.StatusBadGateway, htmlFramePage(p.lang(), "htmlFrame.failed"))
		return
	}
	h := w.Header()
	h.Set("Content-Security-Policy", htmlFramePolicy(scripts))
	h.Set("X-Frame-Options", "SAMEORIGIN")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("Cross-Origin-Opener-Policy", "same-origin")
	h.Set("Cross-Origin-Resource-Policy", "same-origin")
	h.Set("Permissions-Policy", permissionsPolicy)
	h.Set("Cache-Control", "no-store")
	ct := "text/html"
	if res.Header.Get("Content-Type") == "text/html; charset=utf-8" {
		ct = "text/html; charset=utf-8"
	}
	h.Set("Content-Type", ct)
	h.Set("Content-Length", strconv.Itoa(len(page)))
	if r.Method == http.MethodHead {
		return
	}
	_, _ = w.Write(page)
}

// htmlFramePage is the frame's short page saying key's text, in lang.
func htmlFramePage(lang, key string) string {
	return pageHead(lang, "") + `<p>` + NativeText(lang, key) + `</p></main></body></html>`
}
