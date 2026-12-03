package core

import (
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"unicode"
)

// POST /desktop/save?name=<name>[&url=<the app's own /api path>]: the
// system's save dialog asks where, then Go writes the file there itself,
// from the server's answer at url, or from the request's body without one
// (pwa/src/utils/desktop-save.ts). A webview would otherwise hold a whole
// download in memory (WebView2), or save nothing for a link with download.
// The answer is {"saved": false} when the dialog was cancelled.

// saveName is name as a file name the dialog may offer: its last path
// element, without control characters, "download" when nothing is left.
func saveName(name string) string {
	name = strings.ReplaceAll(name, "\\", "/")
	name = name[strings.LastIndex(name, "/")+1:]
	name = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || strings.ContainsRune(`<>:"|?*`, r) {
			return -1
		}
		return r
	}, name)
	name = strings.Trim(strings.TrimSpace(name), ".")
	if name == "" {
		return "download"
	}
	return name
}

// savePath is the server path url names: a path of the app's /api, with its
// query, never another host, nor the app's own feed.
func savePath(raw string) (string, bool) {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "" || u.Host != "" || u.User != nil || u.Fragment != "" {
		return "", false
	}
	if !strings.HasPrefix(u.Path, "/api/") || strings.HasPrefix(u.Path, "/api/mux/desktop") ||
		strings.Contains(u.Path, "/../") || strings.HasSuffix(u.Path, "/..") || strings.Contains(u.Path, "\\") {
		return "", false
	}
	return u.RequestURI(), true
}

func (p *Proxy) serveSave(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	q := r.URL.Query()
	var from string
	if raw := q.Get("url"); raw != "" {
		var ok bool
		if from, ok = savePath(raw); !ok {
			writeJSONError(w, http.StatusBadRequest, "bad url")
			return
		}
	}
	b := p.backend()
	if p.Save == nil || (from != "" && b == nil) {
		writeJSONCode(w, http.StatusServiceUnavailable, "unavailable", "cannot save now")
		return
	}
	dest, err := p.Save(saveName(q.Get("name")))
	if err != nil {
		log.Printf("save: dialog: %v", err)
		writeJSONCode(w, http.StatusInternalServerError, "save_failed", "cannot ask where to save")
		return
	}
	if dest == "" {
		writeJSON(w, map[string]bool{"saved": false})
		return
	}
	body := io.Reader(r.Body)
	if from != "" {
		req, err := b.request(r.Context(), http.MethodGet, from, nil)
		if err != nil {
			writeJSONError(w, http.StatusBadRequest, "bad url")
			return
		}
		res, err := b.do(req)
		if err != nil {
			writeJSONCode(w, http.StatusBadGateway, "desktop_unreachable", "the termote server cannot be reached")
			return
		}
		defer res.Body.Close()
		if res.StatusCode != http.StatusOK {
			writeJSONCode(w, http.StatusBadGateway, "save_failed", fmt.Sprintf("the server answered %d", res.StatusCode))
			return
		}
		body = res.Body
	}
	if err := writeFileAtomic(dest, body); err != nil {
		log.Printf("save: %v", err)
		writeJSONCode(w, http.StatusInternalServerError, "save_failed", "cannot write the file")
		return
	}
	writeJSON(w, map[string]bool{"saved": true})
}

// writeFileAtomic writes what r gives to path through a file beside it and a
// rename, so a download cut short leaves no half file where the user asked.
func writeFileAtomic(path string, r io.Reader) error {
	f, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".part-*")
	if err != nil {
		return err
	}
	tmp := f.Name()
	ok := false
	defer func() {
		if !ok {
			os.Remove(tmp)
		}
	}()
	if _, err := io.Copy(f, r); err != nil {
		f.Close()
		return err
	}
	if err := f.Chmod(0o644); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		return err
	}
	ok = true
	return nil
}
