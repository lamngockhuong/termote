package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
)

// The UI debug mode (POST /api/mux/debug/ui): a device with write access
// sends its layout measurements and events, and they are written to
// client-debug.log in the log directory, never to the server's own log. The
// lines are measurements only: every key is from a fixed list, every number
// finite and bounded, every string short and without a control character,
// so no line can carry page text or forge another line.

const (
	clientDebugRoute    = "/api/mux/debug/ui"
	clientDebugLogName  = "client-debug.log"
	clientDebugBody     = 64 << 10
	clientDebugEntries  = 50
	clientDebugMaxSize  = 2 << 20
	clientDebugKeep     = 7 * 24 * time.Hour
	clientDebugPruneGap = time.Hour
	// How long a write, and termote logs, wait for the other to finish
	clientDebugLockWait    = 2 * time.Second
	clientDebugCLILockWait = 5 * time.Second
	// The rate limit: a burst of requests, then this many a second.
	clientDebugBurst = 20
	clientDebugRate  = 5
	// The largest number a measurement may be: a height in CSS pixels,
	// a timestamp in ms since the page loaded, a count.
	clientDebugMaxNumber = 1e10
)

var (
	errClientDebugUnavailable = &codedError{"client_debug_unavailable", "the UI debug log is not available on this server", http.StatusServiceUnavailable}
	errClientDebugRate        = &codedError{"rate_limited", "too many requests; try again shortly", http.StatusTooManyRequests}
	errClientDebugEntry       = &codedError{"bad_ui_debug", "a UI debug entry is not valid", http.StatusBadRequest}
	errClientDebugWrite       = &codedError{"ui_debug_write_failed", "cannot write the UI debug log", http.StatusInternalServerError}
)

// clientDebugEvents are the events a page reports.
var clientDebugEvents = map[string]bool{
	"on": true, "extend": true, "off": true, "snapshot": true,
	"vv-resize": true, "vv-scroll": true, "resize": true, "orientation": true,
	"kb-shown": true, "kb-hidden": true, "focus-in": true, "focus-out": true,
	"error": true, "rejection": true, "csp": true,
}

// clientDebugNumbers lists the numbers an entry may carry, in the order
// they are written.
var clientDebugNumbers = []string{
	"innerW", "innerH", "outerH", "clientH", "vvW", "vvH", "vvTop", "vvPageTop",
	"scrollY", "scrollH", "screenW", "screenH", "dpr",
	"dvh", "svh", "lvh", "vh", "pct",
	"bodyTop", "bodyH", "rootTop", "rootH", "frameTop", "frameH",
	"kbH", "line", "col", "dropped",
}

// clientDebugStrings lists the strings an entry may carry, with the most
// characters each may have, in the order they are written.
var clientDebugStrings = []struct {
	key string
	max int
}{
	{"mode", 30}, {"field", 40}, {"msg", 300}, {"src", 300},
	{"dir", 100}, {"blocked", 200}, {"ua", 300},
}

var (
	clientDebugNumberSet = func() map[string]bool {
		m := map[string]bool{}
		for _, k := range clientDebugNumbers {
			m[k] = true
		}
		return m
	}()
	clientDebugStringMax = func() map[string]int {
		m := map[string]int{}
		for _, s := range clientDebugStrings {
			m[s.key] = s.max
		}
		return m
	}()
)

type clientDebugEntry struct {
	T  float64            `json:"t"`
	Ev string             `json:"ev"`
	M  map[string]float64 `json:"m"`
	S  map[string]string  `json:"s"`
}

type clientDebugRequest struct {
	Page    string             `json:"page"`
	Entries []clientDebugEntry `json:"entries"`
}

// validClientDebugPage: a page load's id, 8 to 32 lowercase hex digits.
func validClientDebugPage(s string) bool {
	if len(s) < 8 || len(s) > 32 {
		return false
	}
	for _, c := range s {
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return false
		}
	}
	return true
}

func validClientDebugNumber(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0) && math.Abs(v) <= clientDebugMaxNumber
}

// cleanClientDebugText drops every control, line or paragraph separator and
// bidirectional formatting character, so a value stays on its line and
// reads as written.
func cleanClientDebugText(s string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.Is(unicode.Zl, r) || unicode.Is(unicode.Zp, r) || unicode.Is(unicode.Bidi_Control, r) {
			return -1
		}
		return r
	}, s)
}

func formatClientDebugNumber(v float64) string {
	return strconv.FormatFloat(math.Round(v*100)/100, 'f', -1, 64)
}

// formatClientDebug checks a request and turns it into the lines to write,
// each ending in a newline. Nothing is written when one entry is wrong.
func formatClientDebug(req clientDebugRequest, now time.Time, version string, pid int) ([]byte, error) {
	if !validClientDebugPage(req.Page) || len(req.Entries) == 0 || len(req.Entries) > clientDebugEntries {
		return nil, errClientDebugEntry
	}
	var b bytes.Buffer
	prefix := fmt.Sprintf("%s v=%s pid=%d page=%s", now.UTC().Format("2006-01-02T15:04:05.000Z"), version, pid, req.Page)
	for _, e := range req.Entries {
		if !clientDebugEvents[e.Ev] || !validClientDebugNumber(e.T) || e.T < 0 {
			return nil, errClientDebugEntry
		}
		for k, v := range e.M {
			if !clientDebugNumberSet[k] || !validClientDebugNumber(v) {
				return nil, errClientDebugEntry
			}
		}
		for k, v := range e.S {
			limit, ok := clientDebugStringMax[k]
			if !ok || len([]rune(v)) > limit {
				return nil, errClientDebugEntry
			}
		}
		b.WriteString(prefix)
		b.WriteString(" t=" + formatClientDebugNumber(e.T) + " ev=" + e.Ev)
		for _, k := range clientDebugNumbers {
			if v, ok := e.M[k]; ok {
				b.WriteString(" " + k + "=" + formatClientDebugNumber(v))
			}
		}
		for _, s := range clientDebugStrings {
			if v, ok := e.S[s.key]; ok {
				b.WriteString(" " + s.key + "=" + strconv.Quote(cleanClientDebugText(v)))
			}
		}
		b.WriteByte('\n')
	}
	return b.Bytes(), nil
}

// clientDebugLog appends to client-debug.log: at 2 MB it moves the file to
// client-debug.log.1 (replacing the older one) and starts a new one, and
// lines older than 7 days are dropped at the first write after a start and
// then at most once an hour. The file is opened for each write and closed
// again, so `termote logs clean` can empty it at any time.
type clientDebugLog struct {
	mu        sync.Mutex
	path      string
	now       func() time.Time
	lastPrune time.Time
	// The rate limit's bucket
	tokens float64
	filled time.Time
}

// newClientDebugLog returns nil, the mode off, without a log dir or in a
// container, whose log dir the host's `termote logs` does not read.
func newClientDebugLog(dir string, inContainer bool) *clientDebugLog {
	if dir == "" || inContainer {
		return nil
	}
	return &clientDebugLog{path: filepath.Join(dir, clientDebugLogName), now: time.Now, tokens: clientDebugBurst}
}

// allow takes one request from the bucket, refilled at clientDebugRate a
// second up to clientDebugBurst.
func (l *clientDebugLog) allow() bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	if !l.filled.IsZero() {
		l.tokens = math.Min(clientDebugBurst, l.tokens+now.Sub(l.filled).Seconds()*clientDebugRate)
	}
	l.filled = now
	if l.tokens < 1 {
		return false
	}
	l.tokens--
	return true
}

func (l *clientDebugLog) write(lines []byte) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	// The lock termote logs clean and termote logs client take too: neither
	// empties or prunes a file between this one's read and its write.
	unlock, err := lockStateFile(l.path+".lock", clientDebugLockWait)
	if err != nil {
		return err
	}
	defer unlock()
	now := l.now()
	if l.lastPrune.IsZero() || now.Sub(l.lastPrune) >= clientDebugPruneGap {
		l.lastPrune = now
		if err := pruneClientDebugLogs(l.path, now); err != nil {
			log.Printf("UI debug log: cannot drop old lines: %v", err)
		}
	}
	if st, err := os.Stat(l.path); err == nil && st.Size() > 0 && st.Size()+int64(len(lines)) > clientDebugMaxSize {
		if err := rotateClientDebugLog(l.path); err != nil {
			return err
		}
	}
	f, err := os.OpenFile(l.path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return err
	}
	var size int64
	if st, err := f.Stat(); err == nil {
		size = st.Size()
	}
	_, err = clientDebugAppend(f, lines)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		// A write can fail part way: what went in is taken out again, so
		// the device's retry neither repeats a line nor joins a cut one
		if terr := os.Truncate(l.path, size); terr != nil {
			log.Printf("UI debug log: cannot take back a failed write: %v", terr)
		}
	}
	return err
}

// rotateClientDebugLog moves the log p to p.1. On Windows a reader holding
// p (termote logs follow) makes the move fail: p is then copied to p.1 and
// emptied, so the log never grows past the cap. An error leaves the lines
// out: the device sends them again.
func rotateClientDebugLog(p string) error {
	err := clientDebugRename(p, p+".1")
	if err == nil {
		return nil
	}
	log.Printf("UI debug log: cannot move it to %s (%v): copying it", filepath.Base(p)+".1", err)
	data, err := os.ReadFile(p)
	if err != nil {
		return err
	}
	if err := clientDebugWriteFile(p+".1", data, 0o600); err != nil {
		return err
	}
	return os.Truncate(p, 0)
}

// pruneClientDebugLogs drops the lines older than clientDebugKeep from the
// log p and its older file; the caller holds the lock.
func pruneClientDebugLogs(p string, now time.Time) error {
	cutoff := now.Add(-clientDebugKeep)
	var errs []error
	for _, f := range []string{p + ".1", p} {
		if err := pruneClientDebugFile(f, cutoff); err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", filepath.Base(f), err))
		}
	}
	return errors.Join(errs...)
}

// clientDebugLineKept reports whether a log line was written at cutoff or
// later; a line without a time is not kept.
func clientDebugLineKept(line []byte, cutoff time.Time) bool {
	stamp, _, _ := bytes.Cut(line, []byte(" "))
	t, err := time.Parse(time.RFC3339, string(stamp))
	return err == nil && !t.Before(cutoff)
}

// withClientDebugLock runs fn holding the UI debug log's lock in dir, the
// one the server takes for each write. Without dir there is no log: fn
// runs without it.
func withClientDebugLock(dir string, fn func() error) error {
	if _, err := os.Stat(dir); errors.Is(err, os.ErrNotExist) {
		return fn()
	}
	unlock, err := lockStateFile(filepath.Join(dir, clientDebugLogName+".lock"), clientDebugCLILockWait)
	if err != nil {
		return err
	}
	defer unlock()
	return fn()
}

// pruneClientDebugFile drops the lines of p written before cutoff (and any
// line without a time), removing p when none is left. A file larger than
// twice the cap was not written by this log and is removed.
func pruneClientDebugFile(p string, cutoff time.Time) error {
	st, err := os.Stat(p)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if st.Size() > 2*clientDebugMaxSize {
		return os.Remove(p)
	}
	data, err := os.ReadFile(p)
	if err != nil {
		return err
	}
	var kept bytes.Buffer
	for _, line := range bytes.SplitAfter(data, []byte("\n")) {
		if len(line) == 0 {
			continue
		}
		if clientDebugLineKept(line, cutoff) {
			kept.Write(line)
		}
	}
	switch {
	case kept.Len() == len(data):
		return nil
	case kept.Len() == 0:
		return os.Remove(p)
	}
	tmp := p + ".tmp"
	if err := os.WriteFile(tmp, kept.Bytes(), 0o600); err != nil {
		return err
	}
	if err := clientDebugRename(tmp, p); err != nil {
		os.Remove(tmp)
		return err
	}
	return nil
}

// clientDebugRename, clientDebugWriteFile and clientDebugAppend are
// os.Rename, os.WriteFile and (*os.File).Write; tests make them fail.
var (
	clientDebugRename    = os.Rename
	clientDebugWriteFile = os.WriteFile
	clientDebugAppend    = (*os.File).Write
)

// registerClientDebugRoute mounts POST /api/mux/debug/ui. l is nil when the
// mode is off on this server: the route then answers 503.
func registerClientDebugRoute(mux *http.ServeMux, l *clientDebugLog) {
	mux.HandleFunc(clientDebugRoute, func(w http.ResponseWriter, r *http.Request) {
		if !requireMethod(w, r, http.MethodPost) || !requireWriteRole(w, r) {
			return
		}
		if l == nil {
			pushError(w, errClientDebugUnavailable)
			return
		}
		if !l.allow() {
			pushError(w, errClientDebugRate)
			return
		}
		var req clientDebugRequest
		r.Body = http.MaxBytesReader(w, r.Body, clientDebugBody)
		dec := json.NewDecoder(r.Body)
		dec.DisallowUnknownFields()
		if err := dec.Decode(&req); err != nil || dec.Decode(&struct{}{}) != io.EOF {
			jsonErrorCode(w, "invalid_request", "invalid JSON body", http.StatusBadRequest)
			return
		}
		lines, err := formatClientDebug(req, l.now(), cliVersion, os.Getpid())
		if err != nil {
			pushError(w, err)
			return
		}
		if err := l.write(lines); err != nil {
			log.Printf("UI debug log: %v", err)
			pushError(w, errClientDebugWrite)
			return
		}
		jsonOK(w, map[string]bool{"ok": true})
	})
}
