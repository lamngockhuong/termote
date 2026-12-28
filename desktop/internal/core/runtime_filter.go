package core

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

// POST /wails/runtime is how @wailsio/runtime calls Go: a JSON body
// {object, method, args}, numbers Wails maps to its own objects (the
// clipboard, the browser, but also a window's title, closing or hiding it).
// It takes no token, so the proxy lets through only the calls the PWA makes
// (runtimeAllowed) and refuses everything else, reading a call the way Wails
// does (pkg/application/transport_http.go in Wails 3.2.0):
//
//   - a body: json.Unmarshal of all of it, where a key given twice keeps its
//     last value; a query naming another object or method is refused too;
//   - no body: object and method from the query (WebKitGTK's fallback);
//   - a body the runtime split (x-wails-chunk-* headers, above 512 KiB): the
//     proxy keeps the parts itself, checks the call on the whole body once
//     every part came, and hands Wails one request with that body. Wails
//     never sees a part, so no part it would join can name another call.
//
// Browser OpenURL is let through only for an http, https or mailto link, as
// the page's own openExternal sends (Wails refuses only a few schemes), and
// for storePageURL.
//
// The object and method numbers are Wails' own constants: a test fails when
// Wails or @wailsio/runtime is not 3.2.0, to check them again.

// runtimeAllowed is object -> method of the calls the page may make:
// Clipboard SetText and Text (pwa/src/utils/copy-text.ts), Browser OpenURL
// (openExternal in pwa/src/utils/desktop.ts), and Window FilesDropped, which
// the runtime sends itself when the OS hands it a file dropped on the
// window (handlePlatformFileDrop, on every OS in Wails 3.2.0). Its paths
// come back only to the page that sent it (desktop/windows.go,
// filesDropped): Wails names the sending window in x-wails-window-name
// itself, over any value the page set (every window has a name, window-<id>
// when none is given; webViewAssetRequest.Header).
var runtimeAllowed = map[int]map[int]bool{
	1: {0: true, 1: true}, // Clipboard: SetText, Text
	6: {50: true},         // Window: FilesDropped
	9: {0: true},          // Browser: OpenURL
}

const (
	// maxRuntimeBody bounds a body sent whole: the runtime splits above
	// 512 Ki UTF-16 units, which UTF-8 makes up to 1.5 MiB.
	maxRuntimeBody = 2 << 20
	// maxRuntimeChunk, maxRuntimeChunkTotal and maxRuntimeAssembled are
	// Wails' own limits on a part, the number of parts and the whole body;
	// maxRuntimeAssembled bounds as well what every kept part holds at once.
	maxRuntimeChunk      = 1 << 20
	maxRuntimeChunkTotal = 1024
	maxRuntimeAssembled  = 64 << 20
	// maxRuntimePending bounds the split bodies kept at once, each for at
	// most runtimeChunkTTL.
	maxRuntimePending = 16
	runtimeChunkTTL   = 60 * time.Second
	// maxRuntimeInFlight bounds the runtime requests served at once, each
	// reading up to maxRuntimeBody (a part, maxRuntimeChunk): the runtime
	// sends a split body's parts one after another.
	maxRuntimeInFlight = 4
)

// The runtime's split-body headers.
const (
	chunkIDHeader    = "x-wails-chunk-id"
	chunkIndexHeader = "x-wails-chunk-index"
	chunkTotalHeader = "x-wails-chunk-total"
)

// runtimeFilter keeps the parts of split bodies until every part came.
type runtimeFilter struct {
	mu      sync.Mutex
	pending map[string]*runtimeParts
	size    int
	// inFlight counts the runtime requests being served.
	inFlight int
	now      func() time.Time
}

type runtimeParts struct {
	parts   map[int][]byte
	total   int
	size    int
	created time.Time
}

// runtimeCall is a call as Wails reads it.
type runtimeCall struct {
	Object *int            `json:"object"`
	Method *int            `json:"method"`
	Args   json.RawMessage `json:"args"`
}

// readRuntimeCall is the object, method and arguments Wails will call for
// body and query; false when Wails would not call one, or the query names
// another than the body.
func readRuntimeCall(body []byte, query url.Values) (obj, method int, args json.RawMessage, ok bool) {
	var c runtimeCall
	if len(body) > 0 {
		if json.Unmarshal(body, &c) != nil || c.Object == nil || c.Method == nil {
			return 0, 0, nil, false
		}
		for k, v := range map[string]int{"object": *c.Object, "method": *c.Method} {
			if s := query.Get(k); s != "" && s != strconv.Itoa(v) {
				return 0, 0, nil, false
			}
		}
		return *c.Object, *c.Method, c.Args, true
	}
	o, err1 := strconv.Atoi(query.Get("object"))
	m, err2 := strconv.Atoi(query.Get("method"))
	if err1 != nil || err2 != nil {
		return 0, 0, nil, false
	}
	if a := query.Get("args"); a != "" && json.Valid([]byte(a)) {
		args = json.RawMessage(a)
	}
	return o, m, args, true
}

// storePageURL is Termote's page in the Microsoft Store app, which Settings
// links to in a copy the Store updates (STORE_PAGE_URL in
// pwa/src/utils/desktop.ts).
const storePageURL = "ms-windows-store://pdp/?productid=9PC93GBDGRX7"

// openURLAllowed reports whether Browser OpenURL's args name an http, https
// or mailto link, or exactly storePageURL, read as Wails reads them (a map,
// its "url" key).
func openURLAllowed(args json.RawMessage) bool {
	var m map[string]any
	if json.Unmarshal(args, &m) != nil {
		return false
	}
	link, ok := m["url"].(string)
	if !ok {
		return false
	}
	if link == storePageURL {
		return true
	}
	u, err := url.Parse(link)
	if err != nil {
		return false
	}
	switch strings.ToLower(u.Scheme) {
	case "http", "https", "mailto":
		return true
	}
	return false
}

// serveRuntime lets an allowed runtime call through to next, Wails' handler.
func (p *Proxy) serveRuntime(next http.Handler, w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		refuse(w)
		return
	}
	if !p.runtime.enter() {
		log.Printf("runtime: refused a call, %d served already", maxRuntimeInFlight)
		writeJSONCode(w, http.StatusTooManyRequests, "too_busy", "too many runtime calls at once")
		return
	}
	defer p.runtime.leave()
	if r.Header.Get(chunkIDHeader) != "" {
		p.runtime.serveChunk(next, w, r)
		return
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxRuntimeBody))
	if err != nil {
		if mbe := (*http.MaxBytesError)(nil); errors.As(err, &mbe) {
			writeJSONCode(w, http.StatusRequestEntityTooLarge, "too_large", "runtime call too large")
			return
		}
		refuse(w)
		return
	}
	forwardRuntime(next, w, r, body)
}

// forwardRuntime hands r with body to next when its call is allowed.
func forwardRuntime(next http.Handler, w http.ResponseWriter, r *http.Request, body []byte) {
	obj, method, args, ok := readRuntimeCall(body, r.URL.Query())
	if !ok {
		log.Printf("runtime: refused a call it cannot read")
		refuse(w)
		return
	}
	if !runtimeAllowed[obj][method] || (obj == 9 && method == 0 && !openURLAllowed(args)) {
		log.Printf("runtime: refused object %d method %d", obj, method)
		refuse(w)
		return
	}
	r2 := r.Clone(r.Context())
	for _, h := range []string{chunkIDHeader, chunkIndexHeader, chunkTotalHeader} {
		r2.Header.Del(h)
	}
	r2.Body = io.NopCloser(bytes.NewReader(body))
	r2.ContentLength = int64(len(body))
	next.ServeHTTP(w, r2)
}

// serveChunk keeps one part of a split body, and checks and forwards the
// whole body with its last part. A part that does not fit (a bad index, a
// total that changed, a part given twice, too many bodies, too large) drops
// the body's parts.
func (f *runtimeFilter) serveChunk(next http.Handler, w http.ResponseWriter, r *http.Request) {
	id := r.Header.Get(chunkIDHeader)
	total, err1 := strconv.Atoi(r.Header.Get(chunkTotalHeader))
	index, err2 := strconv.Atoi(r.Header.Get(chunkIndexHeader))
	if err1 != nil || err2 != nil || total <= 0 || total > maxRuntimeChunkTotal || index < 0 || index >= total {
		f.drop(id)
		refuse(w)
		return
	}
	part, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxRuntimeChunk))
	if err != nil {
		f.drop(id)
		writeJSONCode(w, http.StatusRequestEntityTooLarge, "too_large", "runtime call too large")
		return
	}
	body, status := f.keep(id, index, total, part)
	switch status {
	case http.StatusOK:
		if body == nil {
			// Not the last part: what Wails answers.
			w.WriteHeader(http.StatusOK)
			return
		}
		forwardRuntime(next, w, r, body)
	case http.StatusRequestEntityTooLarge:
		writeJSONCode(w, status, "too_large", "runtime call too large")
	default:
		refuse(w)
	}
}

// enter holds a place for a request: false when maxRuntimeInFlight are
// served already.
func (f *runtimeFilter) enter() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.inFlight >= maxRuntimeInFlight {
		return false
	}
	f.inFlight++
	return true
}

func (f *runtimeFilter) leave() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.inFlight--
}

// keep adds part to the body id: the whole body once every part came (nil
// before), or the status that refused it.
func (f *runtimeFilter) keep(id string, index, total int, part []byte) ([]byte, int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	now := f.clock()
	for k, e := range f.pending {
		if now.Sub(e.created) > runtimeChunkTTL {
			f.dropLocked(k)
		}
	}
	if f.pending == nil {
		f.pending = map[string]*runtimeParts{}
	}
	e := f.pending[id]
	if e == nil {
		if len(f.pending) >= maxRuntimePending {
			return nil, http.StatusForbidden
		}
		e = &runtimeParts{parts: map[int][]byte{}, total: total, created: now}
		f.pending[id] = e
	}
	if e.total != total {
		f.dropLocked(id)
		return nil, http.StatusForbidden
	}
	if _, twice := e.parts[index]; twice {
		f.dropLocked(id)
		return nil, http.StatusForbidden
	}
	if e.size+len(part) > maxRuntimeAssembled || f.size+len(part) > maxRuntimeAssembled {
		f.dropLocked(id)
		return nil, http.StatusRequestEntityTooLarge
	}
	e.parts[index] = part
	e.size += len(part)
	f.size += len(part)
	if len(e.parts) < e.total {
		return nil, http.StatusOK
	}
	body := make([]byte, 0, e.size)
	for i := range e.total {
		body = append(body, e.parts[i]...)
	}
	f.dropLocked(id)
	return body, http.StatusOK
}

func (f *runtimeFilter) drop(id string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.dropLocked(id)
}

func (f *runtimeFilter) dropLocked(id string) {
	if e := f.pending[id]; e != nil {
		f.size -= e.size
		delete(f.pending, id)
	}
}

func (f *runtimeFilter) clock() time.Time {
	if f.now != nil {
		return f.now()
	}
	return time.Now()
}
