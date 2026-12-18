package core

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"net/url"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync/atomic"
	"time"
	"unicode/utf8"
)

// Opening a file of Files with the system's app, or showing it in the file
// manager: the page posts POST /desktop/open-file {pane, place, root, path,
// reveal, run, select} with the launch's token (serveOwn checked it and the
// origin). Only for the target on this computer: the server checks the path
// on files/open-local (desktop socket only) and answers where the item is
// and which item it is; the app reads that path again right before it hands
// it to the system's opener, and refuses it unless it is still that item,
// not a link (openChecked). The path comes from the server's answer only,
// never from the page. On macOS the app also reads the item's metadata, and
// on Linux a file's content, for what makes the system run a file that
// looks like a document (open_file_darwin.go, open_file_linux.go): the page
// asks the user first, as for a name the server says runs.

const (
	// OpenFilePath is the page's route.
	OpenFilePath = "/desktop/open-file"
	// openFileBodyMax bounds the page's request: a root and a path of
	// openPathMax each, JSON-escaped.
	openFileBodyMax = 16 << 10
	// openPathMax bounds the root and the path the page sends, and the
	// absolute path the server answers, in bytes.
	openPathMax = 4096
	// openAnswerMax bounds the server's answer read.
	openAnswerMax = 64 << 10
	// openTimeout bounds the server's check and the opener together.
	openTimeout = 20 * time.Second
)

// openerTimeout bounds the wait for one opener process; tests shorten it.
var openerTimeout = 10 * time.Second

// placeRe is a Place's or a mentioned file's id as the page sends it.
var placeRe = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}$`)

// openCodeRe is a server's error code passed on to the page.
var openCodeRe = regexp.MustCompile(`^[a-z_]{1,40}$`)

var (
	// errOpenChanged: the path is no longer the item the server checked
	// (a link, another item or kind swapped in since), or is gone.
	errOpenChanged = errors.New("the item changed since the server checked it")
	// errOpenUnsupported: no opener on this OS.
	errOpenUnsupported = errors.New("no opener on this system")
)

// openRuns is the opener's refusal of an item the system may run as a
// program, for metadata or content its name does not show: the page asks
// the user, then posts again with run.
type openRuns struct {
	// Why: "metadata" (macOS: a bundle bit, a file type or creator, a
	// resource fork, an "open with" of its own), "downloaded" (macOS: the
	// quarantine of a file from the internet), "content" (Linux: a program,
	// a script or a launcher by its content).
	Why string
}

func (e *openRuns) Error() string { return "the system may run it (" + e.Why + ")" }

// openFileRequest is the page's request.
type openFileRequest struct {
	Pane   string `json:"pane"`
	Place  string `json:"place"`
	Root   string `json:"root"`
	Path   string `json:"path"`
	Reveal bool   `json:"reveal"`
	Run    bool   `json:"run"`
	Select bool   `json:"select"`
}

// openItem is what the server answered: the item's absolute path on this
// computer, its kind ("file" or "dir") and its identity (decimal
// "<device>:<inode>" on Unix, "<volume serial>:<file index>" on Windows).
type openItem struct {
	Path string `json:"path"`
	Abs  string `json:"abs"`
	Kind string `json:"kind"`
	ID   string `json:"id"`
}

// valid reports an answer the opener takes: an absolute path without NUL
// or a line break (never read as a switch, nor as two lines), a known kind,
// an id of two decimal numbers.
func (it openItem) valid() bool {
	return it.Abs != "" && len(it.Abs) <= openPathMax && utf8.ValidString(it.Abs) &&
		filepath.IsAbs(it.Abs) && !strings.ContainsAny(it.Abs, "\x00\r\n") &&
		(it.Kind == "file" || it.Kind == "dir") && openIDRe.MatchString(it.ID)
}

var openIDRe = regexp.MustCompile(`^[0-9]{1,20}:[0-9]{1,20}$`)

// FileOpener serves OpenFilePath: one open at a time.
type FileOpener struct {
	busy atomic.Bool
	// open hands item to the system's opener (systemOpen); tests stub it.
	open func(ctx context.Context, item openItem, show, run bool) error
}

// NewFileOpener returns the route's opener, with the system's.
func NewFileOpener() *FileOpener { return &FileOpener{open: systemOpen} }

// validOpenText reports a root or path the route passes to the server.
func validOpenText(s string) bool {
	return len(s) <= openPathMax && utf8.ValidString(s) && !strings.ContainsAny(s, "\x00\r\n")
}

// serveOpenFile serves OpenFilePath; the token and the origin were checked
// (serveOwn).
func (p *Proxy) serveOpenFile(w http.ResponseWriter, r *http.Request) {
	o := p.OpenFile
	if o == nil {
		writeJSONCode(w, http.StatusNotFound, "not_found", "not found")
		return
	}
	var in openFileRequest
	if !readJSONBody(w, r, openFileBodyMax, &in) {
		return
	}
	if !validPaneID(in.Pane) || in.Place != "" && !placeRe.MatchString(in.Place) ||
		in.Root == "" || !validOpenText(in.Root) || in.Path == "" || !validOpenText(in.Path) {
		writeJSONCode(w, http.StatusBadRequest, "bad_request", "bad request")
		return
	}
	b := p.backend()
	if b == nil {
		writeJSONCode(w, http.StatusServiceUnavailable, "desktop_unreachable", "the Termote server cannot be reached")
		return
	}
	// A server under WSL names a Linux file: files/open-windows opens it.
	if b.Target.ID != LocalTarget {
		writeJSONCode(w, http.StatusConflict, "use_windows", "use Open in Windows")
		return
	}
	if !o.busy.CompareAndSwap(false, true) {
		writeJSONCode(w, http.StatusTooManyRequests, "busy", "an open is running")
		return
	}
	defer o.busy.Store(false)
	ctx, cancel := context.WithTimeout(r.Context(), openTimeout)
	defer cancel()
	item, ok := askOpenLocal(ctx, w, b, in)
	if !ok {
		return
	}
	err := o.open(ctx, item, in.Select, in.Run)
	var runs *openRuns
	switch {
	case err == nil:
		w.WriteHeader(http.StatusNoContent)
	case errors.As(err, &runs):
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusForbidden)
		_ = json.NewEncoder(w).Encode(map[string]string{"code": "runs_program", "error": "the system may run it as a program", "why": runs.Why})
	case errors.Is(err, errOpenChanged):
		writeJSONCode(w, http.StatusConflict, "changed", "the item changed since it was checked")
	case errors.Is(err, errOpenUnsupported):
		writeJSONCode(w, http.StatusNotImplemented, "unavailable", "no opener on this system")
	default:
		// The OS's words stay in the log, never reach the page
		log.Printf("open-file: %v", ErrKind(err))
		writeJSONCode(w, http.StatusInternalServerError, "open_failed", "the system could not open it")
	}
}

// askOpenLocal has the server check the page's request (files/open-local)
// and answers its item; false once it answered the page why not: the
// server's refusal as it gave it (its status, code and the root of a 409),
// a server that does not open on this machine (501, under WSL) as
// use_windows.
func askOpenLocal(ctx context.Context, w http.ResponseWriter, b *Backend, in openFileRequest) (openItem, bool) {
	var item openItem
	q := url.Values{"root": {in.Root}}
	if in.Place != "" {
		q.Set("place", in.Place)
	}
	path := "/api/mux/panes/" + url.PathEscape(in.Pane) + "/files/open-local?" + q.Encode()
	data, _ := json.Marshal(map[string]any{"path": in.Path, "reveal": in.Reveal, "run": in.Run, "select": in.Select})
	req, err := b.request(ctx, http.MethodPost, path, bytes.NewReader(data))
	if err != nil {
		writeJSONCode(w, http.StatusBadRequest, "bad_request", "bad request")
		return item, false
	}
	req.Header.Set("Content-Type", "application/json")
	res, err := b.do(req)
	if err != nil {
		log.Printf("open-file: %v", ErrKind(err))
		writeJSONCode(w, http.StatusBadGateway, "desktop_unreachable", "the Termote server cannot be reached")
		return item, false
	}
	defer res.Body.Close()
	body := io.LimitReader(res.Body, openAnswerMax)
	if res.StatusCode != http.StatusOK {
		passRefusal(w, res.StatusCode, body)
		return item, false
	}
	if err := json.NewDecoder(body).Decode(&item); err != nil || !item.valid() {
		log.Printf("open-file: the server's answer is not an item")
		writeJSONCode(w, http.StatusBadGateway, "open_failed", "the server's answer cannot be read")
		return item, false
	}
	return item, true
}

// passRefusal answers the page the server's refusal: its status and code
// (a word, else none), and the root a 409 names, nothing else of its body.
func passRefusal(w http.ResponseWriter, status int, body io.Reader) {
	var e struct {
		Code string `json:"code"`
		Root string `json:"root"`
	}
	_ = json.NewDecoder(body).Decode(&e)
	if status == http.StatusNotImplemented {
		writeJSONCode(w, http.StatusConflict, "use_windows", "use Open in Windows")
		return
	}
	if status < 400 || status > 599 {
		status = http.StatusBadGateway
	}
	out := map[string]string{"error": "refused by the server"}
	if openCodeRe.MatchString(e.Code) {
		out["code"] = e.Code
	}
	if status == http.StatusConflict && e.Root != "" && validOpenText(e.Root) {
		out["root"] = e.Root
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(out)
}

// startOpener runs cmd, an opener of the system (never a shell), and waits
// for it at most openerTimeout: an opener still running then (one that
// stays with the app it started) is left to end and reaped. checkExit:
// an exit status other than 0 is an error (Explorer answers 1 even when it
// opened the item, so Windows does not check it).
var startOpener = func(cmd *exec.Cmd, checkExit bool) error {
	if err := cmd.Start(); err != nil {
		return err
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	select {
	case err := <-done:
		if checkExit {
			return err
		}
		return nil
	case <-time.After(openerTimeout):
		return nil
	}
}
