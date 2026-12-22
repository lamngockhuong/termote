package main

import (
	"bytes"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

var (
	errNotHTML      = &codedError{"not_html", "not an .html or .htm file", http.StatusUnsupportedMediaType}
	errHTMLTooLarge = &codedError{"too_large", "file is larger than 4 MiB", http.StatusRequestEntityTooLarge}
	errHTMLBusy     = &codedError{"busy", "too many files at once; try again", http.StatusTooManyRequests}
	errHTMLSide     = inputError("side is not supported")
)

// htmlPreviewPathRe is the path of the HTML preview route, on this server or
// a machine's through the proxy: written exactly so, nothing else gets its
// policy (a trailing slash or a doubled one keeps the app's).
var htmlPreviewPathRe = regexp.MustCompile(`^/api/(?:mux|machines/[0-9a-f]{16}/mux)/panes/[^/]+/files/html$`)

// isHTMLPreviewPath reports whether p is the HTML preview route.
func isHTMLPreviewPath(p string) bool {
	return htmlPreviewPathRe.MatchString(p)
}

// htmlPreviewScripts reports whether a preview request asks for scripts:
// only scripts=1, exactly.
func htmlPreviewScripts(q url.Values) bool {
	return q.Get("scripts") == "1"
}

// htmlPreviewPolicy is the whole policy of the HTML preview route, set in
// place of the app's: the page runs sandboxed (an opaque origin, so it reads
// no cookie or storage of Termote's and its requests carry none), loads and
// sends nothing (default-src 'none': no fetch, no image or style from a
// network), and is framed by a page of this origin only. Without scripts no
// script runs at all; with them, only the page's own inline ones. svgPolicy's
// sources, plus the bases, forms and ancestors.
func htmlPreviewPolicy(scripts bool) string {
	parts := []string{"sandbox", "default-src 'none'"}
	if scripts {
		parts = []string{"sandbox allow-scripts", "default-src 'none'", "script-src 'unsafe-inline'"}
	}
	return strings.Join(append(parts,
		"style-src 'unsafe-inline'",
		"img-src data:",
		"base-uri 'none'",
		"form-action 'none'",
		"frame-ancestors 'self'",
	), "; ")
}

// htmlStorageShim runs before a previewed page's own scripts: in the
// sandbox's opaque origin, reading localStorage or sessionStorage throws a
// SecurityError, which stops a page that keeps its theme there before it
// draws anything. Where reading one throws, the window gets a Storage kept
// in the frame's memory only: empty at each load, never Termote's storage
// nor the browser's, gone with the frame. Plain ASCII, so it never changes
// how the page's own bytes are decoded.
const htmlStorageShim = `<script>(()=>{const m=()=>{const d=new Map,s={getItem:k=>d.has(k=String(k))?d.get(k):null,setItem:(k,v)=>{d.set(String(k),String(v))},removeItem:k=>{d.delete(String(k))},clear:()=>{d.clear()},key:i=>[...d.keys()][i]??null,get length(){return d.size}};return new Proxy(s,{get:(t,k)=>k in t?t[k]:typeof k=="string"&&d.has(k)?d.get(k):undefined,set:(t,k,v)=>(s.setItem(k,v),!0),deleteProperty:(t,k)=>(d.delete(String(k)),!0),has:(t,k)=>k in t||d.has(k),ownKeys:()=>[...d.keys()],getOwnPropertyDescriptor:(t,k)=>d.has(k)?{value:d.get(k),writable:!0,enumerable:!0,configurable:!0}:undefined})};for(const n of["localStorage","sessionStorage"])try{window[n]}catch{Object.defineProperty(window,n,{value:m(),configurable:!0})}})()</script>`

// withStorageShim puts htmlStorageShim into page, valid UTF-8: after a
// leading BOM, whitespace, comments and the doctype, so that a page with a
// doctype keeps its standards mode, or else at its start.
func withStorageShim(page []byte) []byte {
	i := 0
	if bytes.HasPrefix(page, []byte("\xef\xbb\xbf")) {
		i = 3
	}
	at := i
	for {
		for i < len(page) && strings.IndexByte(" \t\n\f\r", page[i]) >= 0 {
			i++
		}
		rest := page[i:]
		var end int
		switch {
		case bytes.HasPrefix(rest, []byte("<!--")):
			end = bytes.Index(rest[4:], []byte("-->"))
			if end >= 0 {
				end += 4 + 3
			}
		case len(rest) >= 9 && strings.EqualFold(string(rest[:9]), "<!doctype"):
			end = bytes.IndexByte(rest, '>')
			if end >= 0 {
				end++
			}
		default:
			end = -1
		}
		if end < 0 {
			break
		}
		i += end
		at = i
	}
	out := make([]byte, 0, len(page)+len(htmlStorageShim))
	out = append(out, page[:at]...)
	out = append(out, htmlStorageShim...)
	return append(out, page[at:]...)
}

// htmlKind reports whether path names an HTML file: .html or .htm, in any
// case.
func htmlKind(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".html", ".htm":
		return true
	}
	return false
}

// rootIDs names a root to a page that must not learn its path: a keyed hash,
// the key drawn when the server starts and never sent, so an id tells
// nothing of the path, not even whether a guess is right.
type rootIDs struct{ key []byte }

func newRootIDs() rootIDs {
	key := make([]byte, 32)
	rand.Read(key)
	return rootIDs{key}
}

func (r rootIDs) of(root string) string {
	m := hmac.New(sha256.New, r.key)
	m.Write([]byte(root))
	return base64.RawURLEncoding.EncodeToString(m.Sum(nil)[:16])
}

// htmlCheck is the answer of files/html's check=1. RootID stands for Root in
// the frame's URL, which the page shown can read.
type htmlCheck struct {
	downloadCheck
	RootID string `json:"rootId"`
}

// handleHTML serves GET files/html?root=&path=&reveal=[&scripts=1][&check=1]:
// the bytes of an .html or .htm file under the root, for the PWA to show in
// a sandboxed frame. securityHeaders gave the response its policy, by
// scripts=1 (htmlPreviewPolicy). check=1 runs the same checks and answers
// {root, path, size, rootId} instead, so the PWA can tell why a preview would
// fail (a frame never tells the page). The frame's own URL names the root by
// rootId, never root: a page whose scripts run reads its address. Either one
// is 409 once the root is another. A view-only client reads it too, as it
// reads files/raw; each send is audited.
func (f *filesAPI) handleHTML(w http.ResponseWriter, r *http.Request) {
	// The router matches the escaped path and securityHeaders the decoded
	// one: a pane segment holding an escaped slash (unresolved with a Place)
	// would get the app's policy instead of the sandbox. The bytes go out
	// only under the preview's.
	if !isHTMLPreviewPath(r.URL.Path) {
		jsonErrorCode(w, "not_found", "not found", http.StatusNotFound)
		return
	}
	req, cancel, ok := f.begin(w, r)
	if !ok {
		return
	}
	defer cancel()
	q := r.URL.Query()
	if id := q.Get("rootId"); id != "" && !hmac.Equal([]byte(id), []byte(f.rootIDs.of(req.root.Root))) {
		f.error(w, "files root", &rootChangedError{req.root.Root})
		return
	}
	check := q.Get("check") == "1"
	if check {
		// What the read would find: no slot free for it.
		free := cap(f.rawSlots) - len(f.rawSlots)
		if free == 0 || (isViewOnly(r) && free == 1) {
			f.error(w, "files html", errHTMLBusy)
			return
		}
	} else {
		if !f.takeRawSlot(r) {
			f.error(w, "files html", errHTMLBusy)
			return
		}
		defer func() { <-f.rawSlots }()
	}
	b, size, rel, err := f.readHTML(req, q, check)
	if err != nil {
		f.error(w, "files html", err)
		return
	}
	if check {
		w.Header().Set("Cache-Control", "no-store")
		jsonOK(w, htmlCheck{downloadCheck{Root: req.root.Root, Path: filepath.ToSlash(rel), Size: size}, f.rootIDs.of(req.root.Root)})
		return
	}
	by, via := auditWho(r)
	auditf("html", "path", filepath.ToSlash(rel), "size", size, "scripts", htmlPreviewScripts(q), "by", by, "via", via)
	h := w.Header()
	// Without a charset the page's BOM or <meta charset> picks one.
	if utf8.Valid(b) {
		h.Set("Content-Type", "text/html; charset=utf-8")
	} else {
		h.Set("Content-Type", "text/html")
	}
	// A page whose scripts run gets a Storage of its own where the sandbox
	// refuses one; a page in another encoding is sent as it is.
	if htmlPreviewScripts(q) && utf8.Valid(b) {
		b = withStorageShim(b)
	}
	n := int64(len(b))
	h.Set("Content-Length", strconv.FormatInt(n, 10))
	h.Set("Cache-Control", "no-store")
	h.Set("Cross-Origin-Resource-Policy", "same-origin")
	h.Set("Referrer-Policy", "no-referrer")
	sendChunks(w, n, bytes.NewReader(b))
}

// readHTML checks and reads the HTML file q names, in openDocument's order:
// every check of the file on the open handle, so a missing file is 404 even
// when its name is sensitive. A check reads only what the checks need: it
// holds no slot.
func (f *filesAPI) readHTML(req *filesRequest, q url.Values, check bool) ([]byte, int64, string, error) {
	if q.Get("side") != "" {
		return nil, 0, "", errHTMLSide
	}
	p := q.Get("path")
	if f.viewHides(req, p, false, false) {
		return nil, 0, "", os.ErrNotExist
	}
	rel, err := cleanRelPath(p)
	if err != nil {
		return nil, 0, "", err
	}
	if !htmlKind(rel) {
		return nil, 0, "", errNotHTML
	}
	root := req.root
	if f.denied(root.Root, rel, root.GitDir) {
		return nil, 0, "", errPathNotAllowed
	}
	// A path into another work tree of the repository is read there (rootFor)
	fh, err := f.openRead(req.ctx, root, rel, req.view == nil)
	if err != nil {
		return nil, 0, "", err
	}
	defer fh.Close()
	b, size, err := readHTMLFile(root.Root, rel, q.Get("reveal") == "1", check, fh)
	if err != nil {
		return nil, 0, "", err
	}
	return b, size, rel, nil
}

// readHTMLFile reads the open fh: not sensitive unless revealed, a regular
// file within maxViewSize, not a Git LFS pointer. A file that grew since the
// check gives only the size checked. A check reads only the start the LFS
// pointer test needs, and returns no bytes.
func readHTMLFile(root, rel string, reveal, check bool, fh *os.File) ([]byte, int64, error) {
	if sensitivePath(root, rel) && !reveal {
		return nil, 0, errSensitiveImage
	}
	fi, err := fh.Stat()
	if err != nil || !fi.Mode().IsRegular() {
		return nil, 0, errNotHTML
	}
	if fi.Size() > maxViewSize {
		return nil, 0, &tooLargeError{errHTMLTooLarge, fi.Size()}
	}
	n := fi.Size()
	if check {
		n = min(n, int64(len(lfsPointerPrefix)))
	}
	b, err := io.ReadAll(io.LimitReader(fh, n))
	if err != nil {
		return nil, 0, err
	}
	if bytes.HasPrefix(b, []byte(lfsPointerPrefix)) {
		return nil, 0, errLFSPointer
	}
	if check {
		return nil, fi.Size(), nil
	}
	return b, int64(len(b)), nil
}
