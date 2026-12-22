package main

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

var clientDebugNow = time.Date(2026, 12, 21, 15, 47, 14, 123e6, time.UTC)

const clientDebugGood = `{"page":"0123abcd","entries":[{"t":12.345,"ev":"vv-resize","m":{"vvH":380.5,"innerH":664},"s":{"ua":"Mozilla/5.0","mode":"standalone"}}]}`

func TestFormatClientDebugLine(t *testing.T) {
	var req clientDebugRequest
	if err := json.Unmarshal([]byte(clientDebugGood), &req); err != nil {
		t.Fatal(err)
	}
	got, err := formatClientDebug(req, clientDebugNow, "1.2.3", 42)
	if err != nil {
		t.Fatal(err)
	}
	// Numbers then strings, each in the fixed order.
	want := `2026-12-21T15:47:14.123Z v=1.2.3 pid=42 page=0123abcd t=12.35 ev=vv-resize innerH=664 vvH=380.5 mode="standalone" ua="Mozilla/5.0"` + "\n"
	if string(got) != want {
		t.Fatalf("got  %q\nwant %q", got, want)
	}
}

// No value can end its line or start another: control characters, line and
// paragraph separators and bidi controls are dropped, and the quote escapes
// what is left.
func TestFormatClientDebugCannotForgeALine(t *testing.T) {
	req := clientDebugRequest{Page: "0123abcd", Entries: []clientDebugEntry{{
		Ev: "error",
		S: map[string]string{
			"msg": "a\nb\r\x1b[31mc\u2028d\u2029e\u202ef\" g=1",
			"src": "x\x00y\u0085z",
		},
	}}}
	got, err := formatClientDebug(req, clientDebugNow, "1", 1)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(string(got), "\n") != 1 || strings.ContainsAny(string(got), "\r\x1b\x00\u2028\u2029\u202e\u0085") {
		t.Fatalf("%q", got)
	}
	if !strings.Contains(string(got), `msg="ab[31mcdef\" g=1" src="xyz"`) {
		t.Fatalf("%q", got)
	}
}

func TestFormatClientDebugRefuses(t *testing.T) {
	long := strings.Repeat("é", 301)
	ok := clientDebugEntry{Ev: "on"}
	many := make([]clientDebugEntry, clientDebugEntries+1)
	for i := range many {
		many[i] = ok
	}
	cases := map[string]clientDebugRequest{
		"short page":      {Page: "0123abc", Entries: []clientDebugEntry{ok}},
		"long page":       {Page: strings.Repeat("a", 33), Entries: []clientDebugEntry{ok}},
		"page not hex":    {Page: "0123abcG", Entries: []clientDebugEntry{ok}},
		"page uppercase":  {Page: "0123ABCD", Entries: []clientDebugEntry{ok}},
		"no entries":      {Page: "0123abcd"},
		"too many":        {Page: "0123abcd", Entries: many},
		"unknown event":   {Page: "0123abcd", Entries: []clientDebugEntry{{Ev: "text"}}},
		"negative time":   {Page: "0123abcd", Entries: []clientDebugEntry{{Ev: "on", T: -1}}},
		"huge time":       {Page: "0123abcd", Entries: []clientDebugEntry{{Ev: "on", T: 2e10}}},
		"unknown number":  {Page: "0123abcd", Entries: []clientDebugEntry{{Ev: "on", M: map[string]float64{"text": 1}}}},
		"huge number":     {Page: "0123abcd", Entries: []clientDebugEntry{{Ev: "on", M: map[string]float64{"vvH": -2e10}}}},
		"unknown string":  {Page: "0123abcd", Entries: []clientDebugEntry{{Ev: "on", S: map[string]string{"text": "x"}}}},
		"too long string": {Page: "0123abcd", Entries: []clientDebugEntry{{Ev: "error", S: map[string]string{"msg": long}}}},
		// The second entry is wrong: the first is not written either.
		"second wrong": {Page: "0123abcd", Entries: []clientDebugEntry{ok, {Ev: "nope"}}},
	}
	for name, req := range cases {
		if got, err := formatClientDebug(req, clientDebugNow, "1", 1); !errors.Is(err, errClientDebugEntry) || got != nil {
			t.Errorf("%s: %q %v", name, got, err)
		}
	}
	// 300 characters, not bytes
	req := clientDebugRequest{Page: "0123abcd", Entries: []clientDebugEntry{{Ev: "error", S: map[string]string{"msg": long[2:]}}}}
	if _, err := formatClientDebug(req, clientDebugNow, "1", 1); err != nil {
		t.Fatal(err)
	}
}

func newTestClientDebugLog(t *testing.T) (*clientDebugLog, *time.Time) {
	t.Helper()
	l := newClientDebugLog(t.TempDir(), false)
	now := clientDebugNow
	l.now = func() time.Time { return now }
	return l, &now
}

func TestNewClientDebugLogOff(t *testing.T) {
	if newClientDebugLog("", false) != nil || newClientDebugLog(t.TempDir(), true) != nil {
		t.Fatal("on without a dir or in a container")
	}
}

func TestClientDebugLogRotates(t *testing.T) {
	l, _ := newTestClientDebugLog(t)
	line := []byte(clientDebugNow.Format(time.RFC3339) + " " + strings.Repeat("x", 700<<10) + "\n")
	for i := 0; i < 2; i++ {
		if err := l.write(line); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := os.Stat(l.path + ".1"); err == nil {
		t.Fatal("rotated under the cap")
	}
	if err := l.write(line); err != nil {
		t.Fatal(err)
	}
	old, _ := os.Stat(l.path + ".1")
	cur, _ := os.Stat(l.path)
	if old == nil || old.Size() != 2*int64(len(line)) || cur.Size() != int64(len(line)) {
		t.Fatalf("after rotation: %v %v", old, cur)
	}
	if runtime.GOOS != "windows" && cur.Mode().Perm() != 0o600 {
		t.Fatalf("mode %v", cur.Mode())
	}
	// The next rotation replaces the older file.
	l.write(line)
	l.write(line)
	if old, _ := os.Stat(l.path + ".1"); old.Size() != 2*int64(len(line)) {
		t.Fatalf("older file: %d", old.Size())
	}
}

func TestClientDebugLogDropsOldLines(t *testing.T) {
	l, now := newTestClientDebugLog(t)
	day := func(d int) string {
		return now.Add(time.Duration(-d)*24*time.Hour).UTC().Format("2006-01-02T15:04:05.000Z") + " day " + string(rune('0'+d)) + "\n"
	}
	writeFile(t, l.path+".1", day(9)+day(8))
	writeFile(t, l.path, day(8)+"no time\n"+day(6)+day(1))
	if err := l.write([]byte(day(0))); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(l.path + ".1"); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("older file left: %v", err)
	}
	b, _ := os.ReadFile(l.path)
	if string(b) != day(6)+day(1)+day(0) {
		t.Fatalf("%q", b)
	}
	// Not again within the hour.
	old := day(8)
	writeFile(t, l.path, old)
	*now = now.Add(59 * time.Minute)
	l.write([]byte("x\n"))
	if b, _ := os.ReadFile(l.path); string(b) != old+"x\n" {
		t.Fatalf("pruned within the hour: %q", b)
	}
	*now = now.Add(time.Minute)
	l.write([]byte(day(0)))
	if b, _ := os.ReadFile(l.path); string(b) != day(0) {
		t.Fatalf("after an hour: %q", b)
	}
	// A file with nothing old is left as it was.
	before, _ := os.ReadFile(l.path)
	if err := pruneClientDebugFile(l.path, now.Add(-time.Hour)); err != nil {
		t.Fatal(err)
	}
	if after, _ := os.ReadFile(l.path); string(after) != string(before) {
		t.Fatal("rewritten")
	}
}

// A rename that fails leaves no temp file behind.
func TestPruneClientDebugFileRenameFails(t *testing.T) {
	p := filepath.Join(t.TempDir(), "a.log")
	writeFile(t, p, "old\n"+clientDebugNow.Format(time.RFC3339)+" new\n")
	clientDebugRename = func(string, string) error { return errors.New("in use") }
	t.Cleanup(func() { clientDebugRename = os.Rename })
	if err := pruneClientDebugFile(p, clientDebugNow.Add(-time.Hour)); err == nil {
		t.Fatal("no error")
	}
	if _, err := os.Stat(p + ".tmp"); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("temp file left: %v", err)
	}
}

func TestPruneClientDebugFileTooLarge(t *testing.T) {
	p := filepath.Join(t.TempDir(), "big.log")
	f, _ := os.Create(p)
	f.Truncate(2*clientDebugMaxSize + 1)
	f.Close()
	if err := pruneClientDebugFile(p, clientDebugNow); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(p); !errors.Is(err, os.ErrNotExist) {
		t.Fatal("kept a file larger than the log ever writes")
	}
}

func TestClientDebugLogWriteErrors(t *testing.T) {
	l, _ := newTestClientDebugLog(t)
	// The log is a directory: cannot be opened, pruned or rotated.
	os.MkdirAll(filepath.Join(l.path, "x"), 0o700)
	if err := l.write([]byte("x\n")); err == nil {
		t.Fatal("wrote into a directory")
	}
	// The move fails, as while a reader holds the file on Windows: the log
	// is copied to the older file and emptied, so it stays under the cap.
	l2, _ := newTestClientDebugLog(t)
	writeFile(t, l2.path, strings.Repeat("x", clientDebugMaxSize))
	l2.lastPrune = clientDebugNow
	failRename(t)
	logs := captureLogs(t)
	if err := l2.write([]byte("y\n")); err != nil || !strings.Contains(logs.String(), "cannot move it") {
		t.Fatalf("rotation failed: %v %s", err, logs)
	}
	if b, _ := os.ReadFile(l2.path); string(b) != "y\n" {
		t.Fatalf("current %q", b)
	}
	if st, _ := os.Stat(l2.path + ".1"); st.Size() != clientDebugMaxSize {
		t.Fatalf("older file %d", st.Size())
	}
	// The copy fails too: nothing is written, the log keeps its size.
	writeFile(t, l2.path, strings.Repeat("x", clientDebugMaxSize))
	clientDebugWriteFile = func(string, []byte, os.FileMode) error { return errors.New("disk full") }
	t.Cleanup(func() { clientDebugWriteFile = os.WriteFile })
	if err := l2.write([]byte("z\n")); err == nil {
		t.Fatal("wrote past the cap")
	}
	if st, _ := os.Stat(l2.path); st.Size() != clientDebugMaxSize {
		t.Fatalf("size %d", st.Size())
	}
	// The lock cannot be taken (its name is a directory): nothing is written.
	l3, _ := newTestClientDebugLog(t)
	os.MkdirAll(filepath.Join(l3.path+".lock", "x"), 0o700)
	if err := l3.write([]byte("x\n")); err == nil {
		t.Fatal("wrote without the lock")
	}
	if err := withClientDebugLock(filepath.Dir(l3.path), func() error { return nil }); err == nil {
		t.Fatal("ran without the lock")
	}
	if err := withClientDebugLock(filepath.Join(t.TempDir(), "none"), func() error { return errors.New("ran") }); err == nil || err.Error() != "ran" {
		t.Fatalf("without a dir: %v", err)
	}
	os.Remove(l2.path + ".1")
	os.MkdirAll(filepath.Join(l2.path+".1", "y"), 0o700)
	if err := pruneClientDebugFile(filepath.Join(l2.path+".1"), clientDebugNow); err == nil {
		t.Fatal("read a directory")
	}
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		return
	}
	// The move fails and the log cannot be read: nothing is written.
	l4, _ := newTestClientDebugLog(t)
	writeFile(t, l4.path, strings.Repeat("x", clientDebugMaxSize))
	l4.lastPrune = clientDebugNow
	os.Chmod(l4.path, 0o200)
	if err := l4.write([]byte("x\n")); err == nil {
		t.Fatal("wrote an unreadable log past the cap")
	}
	// The dir cannot be written: the file is read, but cannot be replaced.
	dir := t.TempDir()
	p := filepath.Join(dir, "a.log")
	writeFile(t, p, "old\n"+clientDebugNow.Format(time.RFC3339)+" new\n")
	os.Chmod(dir, 0o500)
	defer os.Chmod(dir, 0o700)
	if err := pruneClientDebugFile(p, clientDebugNow.Add(-time.Hour)); err == nil {
		t.Fatal("pruned in a read-only dir")
	}
	os.Chmod(dir, 0o000)
	if err := pruneClientDebugFile(p, clientDebugNow); err == nil {
		t.Fatal("stat in an unreadable dir")
	}
}

func TestClientDebugRateLimit(t *testing.T) {
	l, now := newTestClientDebugLog(t)
	for i := 0; i < clientDebugBurst; i++ {
		if !l.allow() {
			t.Fatalf("refused request %d of the burst", i)
		}
	}
	if l.allow() {
		t.Fatal("allowed past the burst")
	}
	*now = now.Add(time.Second)
	for i := 0; i < clientDebugRate; i++ {
		if !l.allow() {
			t.Fatalf("refused request %d of a second", i)
		}
	}
	if l.allow() {
		t.Fatal("allowed past the rate")
	}
	*now = now.Add(time.Hour)
	for i := 0; i < clientDebugBurst; i++ {
		l.allow()
	}
	if l.allow() {
		t.Fatal("the bucket grew past the burst")
	}
}

func clientDebugHandler(l *clientDebugLog) http.Handler {
	mux := http.NewServeMux()
	registerClientDebugRoute(mux, l)
	return mux
}

func TestClientDebugRoute(t *testing.T) {
	l, _ := newTestClientDebugLog(t)
	h := clientDebugHandler(l)
	post := func(body string) *httptest.ResponseRecorder {
		return serve(h, apiRequest("POST", clientDebugRoute, body))
	}
	if rec := post(clientDebugGood); rec.Code != 200 || !strings.Contains(rec.Body.String(), `"ok":true`) {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	b, _ := os.ReadFile(l.path)
	if !strings.Contains(string(b), "pid=") || !strings.Contains(string(b), " v="+cliVersion+" ") || !strings.Contains(string(b), "ev=vv-resize") {
		t.Fatalf("%q", b)
	}
	for name, body := range map[string]string{
		"not JSON":      "{",
		"unknown field": `{"page":"0123abcd","entries":[],"text":"x"}`,
		"entry field":   `{"page":"0123abcd","entries":[{"ev":"on","text":"x"}]}`,
		"string number": `{"page":"0123abcd","entries":[{"ev":"on","m":{"vvH":"1"}}]}`,
		"two values":    clientDebugGood + clientDebugGood,
		"too large":     `{"page":"` + strings.Repeat("a", clientDebugBody) + `"}`,
	} {
		if rec := post(body); rec.Code != 400 {
			t.Errorf("%s: %d %s", name, rec.Code, rec.Body)
		}
	}
	if rec := post(`{"page":"0123abcd","entries":[{"ev":"text"}]}`); rec.Code != 400 || !strings.Contains(rec.Body.String(), "bad_ui_debug") {
		t.Fatalf("bad entry: %d %s", rec.Code, rec.Body)
	}
	if rec := serve(h, apiRequest("GET", clientDebugRoute, "")); rec.Code != 405 {
		t.Fatalf("GET: %d", rec.Code)
	}
	view := apiRequest("POST", clientDebugRoute, clientDebugGood)
	view = view.WithContext(withAuth(view.Context(), authInfo{Kind: authDevice, Role: roleView, DeviceID: "d"}))
	if rec := serve(h, view); rec.Code != 403 || !strings.Contains(rec.Body.String(), "view_only") {
		t.Fatalf("view-only: %d %s", rec.Code, rec.Body)
	}
	// The burst is used up: 429, before the body is read.
	var last *httptest.ResponseRecorder
	for i := 0; i < clientDebugBurst; i++ {
		last = post("{")
	}
	if last.Code != 429 || !strings.Contains(last.Body.String(), "rate_limited") {
		t.Fatalf("rate: %d %s", last.Code, last.Body)
	}
}

func TestClientDebugRouteUnavailableAndWriteError(t *testing.T) {
	if rec := serve(clientDebugHandler(nil), apiRequest("POST", clientDebugRoute, clientDebugGood)); rec.Code != 503 ||
		!strings.Contains(rec.Body.String(), "client_debug_unavailable") {
		t.Fatalf("off: %d %s", rec.Code, rec.Body)
	}
	l, _ := newTestClientDebugLog(t)
	os.MkdirAll(filepath.Join(l.path, "x"), 0o700)
	logs := captureLogs(t)
	rec := serve(clientDebugHandler(l), apiRequest("POST", clientDebugRoute, clientDebugGood))
	if rec.Code != 500 || !strings.Contains(rec.Body.String(), "ui_debug_write_failed") || strings.Contains(rec.Body.String(), l.path) || !strings.Contains(logs.String(), "UI debug log") {
		t.Fatalf("write error: %d %s / %s", rec.Code, rec.Body, logs)
	}
}

// Through the whole server: the write guard refuses another site, and the
// snapshot offers the mode to a client that may write only.
func TestClientDebugThroughServer(t *testing.T) {
	if runningInContainer() {
		t.Skip("the mode is off in a container")
	}
	cfg := webhookConfigFor(t)
	cfg.InstanceDir = t.TempDir()
	h, _, _, err := buildServer(cfg, &fakeMux{})
	if err != nil {
		t.Fatal(err)
	}
	if rec := serve(h, apiRequest("POST", clientDebugRoute, clientDebugGood)); rec.Code != 200 {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	if _, err := os.Stat(filepath.Join(cfg.InstanceDir, clientDebugLogName)); err != nil {
		t.Fatal(err)
	}
	cross := apiRequest("POST", clientDebugRoute, clientDebugGood)
	cross.Header.Set("Origin", "https://evil.example")
	cross.Header.Set("Sec-Fetch-Site", "cross-site")
	if rec := serve(h, cross); rec.Code != 403 {
		t.Fatalf("cross-site: %d", rec.Code)
	}
	plain := apiRequest("POST", clientDebugRoute, clientDebugGood)
	plain.Header.Set("Content-Type", "text/plain")
	if rec := serve(h, plain); rec.Code == 200 {
		t.Fatal("took a text/plain body")
	}
	caps := func(r *http.Request) Caps {
		t.Helper()
		var s Snapshot
		json.Unmarshal(serve(h, r).Body.Bytes(), &s)
		return s.Caps
	}
	if !caps(apiRequest("GET", "/api/mux/snapshot", "")).ClientDebug {
		t.Fatal("not offered to a full client")
	}
	view := pairDevice(t, h, "view")
	if caps(asDevice("GET", "/api/mux/snapshot", "", view)).ClientDebug {
		t.Fatal("offered to a view-only device")
	}
	if rec := serve(h, asDevice("POST", clientDebugRoute, clientDebugGood, view)); rec.Code != 403 {
		t.Fatalf("view-only device: %d", rec.Code)
	}
	// Another Termote, even with the full role: the bridge refuses the route
	if caps(withBridgeRole(onBridge(apiRequest("GET", "/api/mux/snapshot", "")), "full")).ClientDebug {
		t.Fatal("offered over the bridge")
	}
	// Without an instance dir the mode is off.
	cfg.InstanceDir = ""
	h, _, _, _ = buildServer(cfg, &fakeMux{})
	if caps(apiRequest("GET", "/api/mux/snapshot", "")).ClientDebug {
		t.Fatal("offered without a log dir")
	}
}

// logs client prints the older file, then the current one; logs all shows
// the current one; logs clean empties both.
func TestLogsClient(t *testing.T) {
	tc := newTestCLI(t, "linux")
	if code := tc.main([]string{"logs", "client"}); code != 0 || !strings.Contains(tc.stderr.String()+tc.stdout.String(), "No UI debug log") {
		t.Fatalf("none: %d %s %s", code, tc.stdout, tc.stderr)
	}
	// No log at all: logs server warns, logs all says where it looked
	tc.main([]string{"logs", "server"})
	tc.main([]string{"logs", "all"})
	if out := tc.stderr.String() + tc.stdout.String(); !strings.Contains(out, "No server logs") || !strings.Contains(out, "(no logs in") {
		t.Fatalf("no logs:\n%s", out)
	}
	writeFile(t, filepath.Join(tc.logDir(), "termote.log"), "server line\n")
	stamp := func(ago time.Duration) string { return time.Now().Add(-ago).UTC().Format(time.RFC3339) }
	writeFile(t, filepath.Join(tc.logDir(), clientDebugLogName+".1"),
		stamp(8*24*time.Hour)+" stale line\n"+stamp(time.Hour)+" older line\n")
	writeFile(t, filepath.Join(tc.logDir(), clientDebugLogName), stamp(time.Minute)+" newer line\n")
	tc.stdout.Reset()
	if code := tc.main([]string{"logs", "client"}); code != 0 {
		t.Fatal(tc.stderr.String())
	}
	out := tc.stdout.String()
	if strings.Contains(out, "server line") || !strings.Contains(out, "older line") || strings.Index(out, "older line") > strings.Index(out, "newer line") {
		t.Fatalf("logs client:\n%s", out)
	}
	// A line older than 7 days is dropped on read too, from the file
	if b, _ := os.ReadFile(filepath.Join(tc.logDir(), clientDebugLogName+".1")); strings.Contains(out, "stale line") || strings.Contains(string(b), "stale line") {
		t.Fatalf("kept a line older than 7 days:\n%s", out)
	}
	tc.stdout.Reset()
	tc.main([]string{"logs", "all"})
	if out := tc.stdout.String(); !strings.Contains(out, "newer line") || !strings.Contains(out, "server line") {
		t.Fatalf("logs all:\n%s", out)
	}
	tc.main([]string{"logs", "clean"})
	assertLogsEmpty(t, tc)
	if st, err := os.Stat(filepath.Join(tc.logDir(), clientDebugLogName+".1")); err != nil || st.Size() != 0 {
		t.Fatalf("older file after clean: %v %v", st, err)
	}
	// Old lines cannot be dropped (the temporary file's name is a
	// directory): they are left out of what is printed, with a warning
	older := filepath.Join(tc.logDir(), clientDebugLogName+".1")
	writeFile(t, older, stamp(8*24*time.Hour)+" stale line\n"+stamp(time.Hour)+" older line\n")
	os.MkdirAll(filepath.Join(older+".tmp", "x"), 0o700)
	tc.stdout.Reset()
	tc.stderr.Reset()
	if code := tc.main([]string{"logs", "client"}); code != 0 {
		t.Fatal(tc.stderr.String())
	}
	if out := tc.stdout.String(); strings.Contains(out, "stale line") || !strings.Contains(out, "older line") ||
		!strings.Contains(tc.stderr.String()+out, "Could not drop") {
		t.Fatalf("prune failed:\n%s\n%s", out, tc.stderr)
	}
	os.RemoveAll(older + ".tmp")
	// The server holds the lock past the wait: neither command reads or
	// empties the log
	lock := filepath.Join(tc.logDir(), clientDebugLogName+".lock")
	os.Remove(lock)
	os.MkdirAll(filepath.Join(lock, "x"), 0o700)
	for _, cmd := range []string{"client", "clean"} {
		if code := tc.main([]string{"logs", cmd}); code == 0 {
			t.Fatalf("logs %s without the lock", cmd)
		}
	}
}

// A write that fails part way is taken out again: the device's retry
// neither repeats a line nor joins a cut one.
func TestClientDebugLogRollsBackAFailedWrite(t *testing.T) {
	l, _ := newTestClientDebugLog(t)
	l.lastPrune = clientDebugNow
	if err := l.write([]byte("a\n")); err != nil {
		t.Fatal(err)
	}
	clientDebugAppend = func(f *os.File, b []byte) (int, error) {
		n, _ := f.Write(b[:len(b)/2])
		return n, errors.New("disk full")
	}
	t.Cleanup(func() { clientDebugAppend = (*os.File).Write })
	if err := l.write([]byte("bbbb\n")); err == nil {
		t.Fatal("no error")
	}
	if b, _ := os.ReadFile(l.path); string(b) != "a\n" {
		t.Fatalf("log %q", b)
	}
	if runtime.GOOS == "windows" {
		return
	}
	// The log is gone by then: it cannot be cut back, and that is logged
	clientDebugAppend = func(f *os.File, b []byte) (int, error) {
		os.Remove(l.path)
		return 0, errors.New("disk full")
	}
	logs := captureLogs(t)
	if err := l.write([]byte("c\n")); err == nil || !strings.Contains(logs.String(), "cannot take back") {
		t.Fatalf("%v %s", err, logs)
	}
}

// failRename makes every move of the UI debug log fail until the test ends.
func failRename(t *testing.T) {
	t.Helper()
	clientDebugRename = func(string, string) error { return errors.New("in use") }
	t.Cleanup(func() { clientDebugRename = os.Rename })
}
