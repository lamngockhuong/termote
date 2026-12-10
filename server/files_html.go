package main

import (
	"bytes"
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

// htmlKind reports whether path names an HTML file: .html or .htm, in any
// case.
func htmlKind(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".html", ".htm":
		return true
	}
	return false
}

// handleHTML serves GET files/html?root=&path=&reveal=[&scripts=1][&check=1]:
// the bytes of an .html or .htm file under the root, for the PWA to show in
// a sandboxed frame. securityHeaders gave the response its policy, by
// scripts=1 (htmlPreviewPolicy). check=1 runs the same checks and answers
// {root, path, size} instead, so the PWA can tell why a preview would fail
// (a frame never tells the page). A view-only client reads it too, as it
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
		jsonOK(w, downloadCheck{Root: req.root.Root, Path: filepath.ToSlash(rel), Size: size})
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
	h.Set("Content-Length", strconv.FormatInt(size, 10))
	h.Set("Cache-Control", "no-store")
	h.Set("Cross-Origin-Resource-Policy", "same-origin")
	h.Set("Referrer-Policy", "no-referrer")
	sendChunks(w, size, bytes.NewReader(b))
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
