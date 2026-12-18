package core

import (
	"errors"
	"html"
	"log"
	"net/http"
	"strings"
	"sync"
	"time"
)

// The routes of the app's own log in Settings > Desktop app, answered with
// the token and the page's own Origin (serveOwn), no-store, whether or not
// the app reaches a Termote:
//
//   - GET /desktop/app-log: the end of desktop.log.1 then desktop.log
//     (appLogReadMax), whether crash.txt holds a trace, and the folder.
//   - POST /desktop/app-log/open {}: opens the logs folder, the app's own,
//     with the system's file manager; it takes no path, and opens at most
//     once per appLogOpenGap (429 too_fast).
//   - POST /desktop/app-log/dump {}: writes a goroutine dump into the logs
//     folder (dump.go) and answers its base name: 409 busy while one is
//     written, 429 too_fast right after one the user asked for.
//
// GET /desktop/app-log/view is the same read as a page Go writes, as the
// offline page (no script, no frame, no-store), which links to it: the log
// is read there when no Termote answers, so the PWA and its Settings are not
// loaded. It needs no token (a page without script has none), only a GET of
// the app's own origin; it takes nothing and changes nothing.
//
// Neither route logs a read, so following the log does not feed it.

const (
	AppLogPath     = "/desktop/app-log"
	AppLogOpenPath = "/desktop/app-log/open"
	AppLogViewPath = "/desktop/app-log/view"
	AppLogDumpPath = "/desktop/app-log/dump"
	// appLogReadMax bounds what the page reads of the log.
	appLogReadMax = 512 << 10
	appLogOpenGap = 2 * time.Second
)

// errLogsTooFast: the logs folder was opened just now.
var errLogsTooFast = errors.New("the logs folder was opened just now")

// AppLogAPI serves the app's log from its logs folder.
type AppLogAPI struct {
	// Dir is the logs folder (LogsDir).
	Dir string
	// Dump writes a goroutine dump for reason (Dumper.Write); nil answers
	// 404 on the dump route.
	Dump func(reason string) (string, error)
	// open opens a folder with the system's file manager (openFolder).
	open func(dir string) error
	now  func() time.Time

	mu       sync.Mutex
	lastOpen time.Time
}

// NewAppLogAPI serves the log of the logs folder dir, by the name the file
// system holds it under (realFolder: a Store copy's real folder), which the
// page shows and the file manager opens.
func NewAppLogAPI(dir string) *AppLogAPI {
	return &AppLogAPI{Dir: realFolder(dir), open: openFolder, now: time.Now}
}

// OpenFolder opens the logs folder (the page's button, the menu's item), at
// most once per appLogOpenGap.
func (a *AppLogAPI) OpenFolder() error {
	a.mu.Lock()
	now := a.now()
	if !a.lastOpen.IsZero() && now.Sub(a.lastOpen) < appLogOpenGap {
		a.mu.Unlock()
		return errLogsTooFast
	}
	a.lastOpen = now
	a.mu.Unlock()
	return a.open(a.Dir)
}

func (p *Proxy) serveAppLog(w http.ResponseWriter, r *http.Request) {
	a := p.AppLog
	if a == nil {
		writeJSONCode(w, http.StatusNotFound, "not_found", "not found")
		return
	}
	switch r.URL.Path {
	case AppLogPath:
		if r.Method != http.MethodGet {
			w.Header().Set("Allow", http.MethodGet)
			writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
			return
		}
		text, err := ReadAppLog(a.Dir, appLogReadMax)
		if err != nil {
			log.Printf("app log: reading: %s", ErrKind(err))
			writeJSONCode(w, http.StatusInternalServerError, "read_failed", "the log could not be read")
			return
		}
		writeJSON(w, text)
	case AppLogDumpPath:
		a.serveDump(w, r)
	default: // AppLogOpenPath
		if !postEmpty(w, r) {
			return
		}
		switch err := a.OpenFolder(); {
		case err == nil:
			writeJSON(w, map[string]bool{"opened": true})
		case errors.Is(err, errLogsTooFast):
			writeJSONCode(w, http.StatusTooManyRequests, "too_fast", "the folder was opened just now")
		case errors.Is(err, errOpenUnsupported):
			writeJSONCode(w, http.StatusNotImplemented, "unavailable", "no file manager on this system")
		default:
			log.Printf("app log: opening the folder: %s", ErrKind(err))
			writeJSONCode(w, http.StatusInternalServerError, "open_failed", "the system could not open the folder")
		}
	}
}

// serveDump writes a goroutine dump the page asked for (AppLogDumpPath).
func (a *AppLogAPI) serveDump(w http.ResponseWriter, r *http.Request) {
	if a.Dump == nil {
		writeJSONCode(w, http.StatusNotFound, "not_found", "not found")
		return
	}
	if !postEmpty(w, r) {
		return
	}
	switch name, err := a.Dump(DumpSettings); {
	case err == nil:
		writeJSON(w, map[string]string{"file": name})
	case errors.Is(err, ErrDumpBusy):
		writeJSONCode(w, http.StatusConflict, "busy", "a dump is being written")
	case errors.Is(err, ErrDumpTooFast):
		writeJSONCode(w, http.StatusTooManyRequests, "too_fast", "a dump was written just now")
	default:
		// Dumper.Write logged why.
		writeJSONCode(w, http.StatusInternalServerError, "dump_failed", "the dump could not be written")
	}
}

// postEmpty takes a POST whose body is {}, else answers and returns false.
func postEmpty(w http.ResponseWriter, r *http.Request) bool {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return false
	}
	var body struct{}
	if !readToolBody(r, &body) {
		writeJSONError(w, http.StatusBadRequest, "bad request body")
		return false
	}
	return true
}

// serveAppLogView answers the log as a page (AppLogViewPath).
func (p *Proxy) serveAppLogView(w http.ResponseWriter, r *http.Request) {
	if !getOnly(w, r) {
		return
	}
	if !p.sameOrigin(r) {
		refuse(w)
		return
	}
	if p.AppLog == nil {
		http.NotFound(w, r)
		return
	}
	text, err := ReadAppLog(p.AppLog.Dir, appLogReadMax)
	if err != nil {
		log.Printf("app log: reading: %s", ErrKind(err))
	}
	writePage(w, appLogPage(p.lang(), text, err != nil))
}

// appLogPage shows, in lang, the log read (failed: it could not be), with
// links to read it again and back to the offline page. Everything put in it
// is escaped.
func appLogPage(lang string, text AppLogText, failed bool) string {
	tr := func(key string) string { return NativeText(lang, key) }
	var b strings.Builder
	b.WriteString(pageHead(lang, ""))
	b.WriteString(`<h1>` + tr("appLog.title") + `</h1><p>` + tr("appLog.intro") + `</p>`)
	if text.Dir != "" {
		b.WriteString(`<p>` + tr("appLog.folder") + ` <code>` + html.EscapeString(text.Dir) + `</code></p>`)
	}
	if text.Crash != "" {
		b.WriteString(`<p role="note">` + html.EscapeString(NativeText(lang, "appLog.crash", text.Crash)) + `</p>`)
	}
	switch {
	case failed:
		b.WriteString(`<p role="alert">` + tr("appLog.failed") + `</p>`)
	case text.Text == "" && text.Cut:
		// Its end is one line longer than what is read.
		b.WriteString(`<p>` + tr("appLog.cut") + `</p>`)
	case text.Text == "":
		b.WriteString(`<p>` + tr("appLog.empty") + `</p>`)
	default:
		if text.Cut {
			b.WriteString(`<p>` + tr("appLog.cut") + `</p>`)
		}
		b.WriteString(`<pre role="log">` + html.EscapeString(text.Text) + `</pre>`)
	}
	b.WriteString(`<p><a class="button" href="` + AppLogViewPath + `">` + tr("appLog.reload") + `</a> <a href="/desktop/offline">` +
		tr("page.back") + `</a></p></main></body></html>`)
	return b.String()
}
