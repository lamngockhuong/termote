package core

import (
	"errors"
	"log"
	"net/http"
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
//
// Neither route logs a read, so following the log does not feed it.

const (
	AppLogPath     = "/desktop/app-log"
	AppLogOpenPath = "/desktop/app-log/open"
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
	default: // AppLogOpenPath
		if r.Method != http.MethodPost {
			w.Header().Set("Allow", http.MethodPost)
			writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
			return
		}
		var body struct{}
		if !readToolBody(r, &body) {
			writeJSONError(w, http.StatusBadRequest, "bad request body")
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
