package core

import (
	"encoding/json"
	"errors"
	"html"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// appLogProxy is a proxy without a backend serving the log of a temporary
// folder, whose folder opener is recorded.
func appLogProxy(t *testing.T) (http.Handler, *AppLogAPI, *[]string, *time.Time) {
	t.Helper()
	p, h := newTestProxy(t, nil)
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, AppLogName), []byte("2026/12/16 start\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	var opened []string
	now := time.Date(2026, 12, 16, 10, 0, 0, 0, time.UTC)
	a := NewAppLogAPI(dir)
	a.open = func(d string) error {
		opened = append(opened, d)
		return nil
	}
	a.now = func() time.Time { return now }
	p.AppLog = a
	return h, a, &opened, &now
}

// The log is read with no Termote reached, with the token only.
func TestAppLogPageReads(t *testing.T) {
	h, a, _, _ := appLogProxy(t)
	w := do(h, http.MethodGet, AppLogPath, nil, withToken())
	if w.Code != http.StatusOK || w.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	var got AppLogText
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil || got.Text != "2026/12/16 start\n" || got.Dir != a.Dir || got.Crash != "" {
		t.Fatalf("%+v %v", got, err)
	}
	for name, hdr := range map[string]map[string]string{
		"no token":     nil,
		"other origin": withToken("Origin", "https://evil.example"),
		"cross site":   withToken("Sec-Fetch-Site", "cross-site"),
	} {
		if w := do(h, http.MethodGet, AppLogPath, nil, hdr); w.Code != http.StatusForbidden {
			t.Errorf("%s: %d", name, w.Code)
		}
	}
	if w := do(h, http.MethodPost, AppLogPath, strings.NewReader("{}"), withToken()); w.Code != http.StatusMethodNotAllowed {
		t.Errorf("POST: %d", w.Code)
	}
}

// The open route opens the app's own folder and takes no path; at most one
// per appLogOpenGap.
func TestAppLogPageOpensFolder(t *testing.T) {
	h, a, opened, now := appLogProxy(t)
	if w := do(h, http.MethodPost, AppLogOpenPath, strings.NewReader(`{"path":"/etc"}`), withToken()); w.Code != http.StatusBadRequest {
		t.Fatalf("a path: %d", w.Code)
	}
	if w := do(h, http.MethodPost, AppLogOpenPath, strings.NewReader("{}"), withToken()); w.Code != http.StatusOK {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	if w := do(h, http.MethodPost, AppLogOpenPath, strings.NewReader("{}"), withToken()); w.Code != http.StatusTooManyRequests || code(t, w) != "too_fast" {
		t.Fatalf("again: %d %s", w.Code, w.Body)
	}
	*now = now.Add(appLogOpenGap)
	if w := do(h, http.MethodPost, AppLogOpenPath, strings.NewReader("{}"), withToken()); w.Code != http.StatusOK {
		t.Fatalf("later: %d", w.Code)
	}
	if len(*opened) != 2 || (*opened)[0] != a.Dir || (*opened)[1] != a.Dir {
		t.Fatalf("%q", *opened)
	}
	if w := do(h, http.MethodGet, AppLogOpenPath, nil, withToken()); w.Code != http.StatusMethodNotAllowed {
		t.Fatalf("GET: %d", w.Code)
	}
	if w := do(h, http.MethodPost, AppLogOpenPath, strings.NewReader("{}"), nil); w.Code != http.StatusForbidden {
		t.Fatalf("no token: %d", w.Code)
	}
	*now = now.Add(appLogOpenGap)
	a.open = func(string) error { return errOpenUnsupported }
	if w := do(h, http.MethodPost, AppLogOpenPath, strings.NewReader("{}"), withToken()); w.Code != http.StatusNotImplemented {
		t.Fatalf("unsupported: %d", w.Code)
	}
	*now = now.Add(appLogOpenGap)
	a.open = func(string) error { return errors.New("failed") }
	if w := do(h, http.MethodPost, AppLogOpenPath, strings.NewReader("{}"), withToken()); w.Code != http.StatusInternalServerError || code(t, w) != "open_failed" {
		t.Fatalf("failed: %d", w.Code)
	}
}

func TestAppLogPageWithoutAPI(t *testing.T) {
	_, h := newTestProxy(t, nil)
	if w := do(h, http.MethodGet, AppLogPath, nil, withToken()); w.Code != http.StatusNotFound {
		t.Fatalf("%d", w.Code)
	}
}

// The offline page links to the log as a page of its own: no script, no
// token, everything escaped, for a GET of the app's own origin only.
func TestAppLogViewPage(t *testing.T) {
	h, a, _, _ := appLogProxy(t)
	if err := os.WriteFile(filepath.Join(a.Dir, AppLogName), []byte("start <script>x</script> & go\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(a.Dir, CrashLogName), []byte("panic\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	w := do(h, http.MethodGet, AppLogViewPath, nil, nil)
	body := w.Body.String()
	if w.Code != http.StatusOK || w.Header().Get("Content-Security-Policy") != pagePolicy || w.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("%d %v", w.Code, w.Header())
	}
	if strings.Contains(body, "<script") || !strings.Contains(body, "start &lt;script&gt;x&lt;/script&gt; &amp; go") {
		t.Fatalf("not escaped: %s", body)
	}
	if strings.Contains(body, testToken) || !strings.Contains(body, `role="note">The app crashed before: its trace is in crash.txt in`) || !strings.Contains(body, html.EscapeString(a.Dir)) {
		t.Fatalf("token, crash note or folder: %s", body)
	}
	if !strings.Contains(body, `href="`+AppLogViewPath+`"`) || !strings.Contains(body, `href="/desktop/offline"`) {
		t.Fatalf("links: %s", body)
	}
	for name, hdr := range map[string]map[string]string{
		"other origin": {"Origin": "https://evil.example"},
		"cross site":   {"Sec-Fetch-Site": "cross-site"},
	} {
		if w := do(h, http.MethodGet, AppLogViewPath, nil, hdr); w.Code != http.StatusForbidden {
			t.Errorf("%s: %d", name, w.Code)
		}
	}
	if w := do(h, http.MethodPost, AppLogViewPath, strings.NewReader("{}"), withToken()); w.Code != http.StatusMethodNotAllowed {
		t.Errorf("POST: %d", w.Code)
	}
	// Empty, cut and failed reads say so.
	if err := os.WriteFile(filepath.Join(a.Dir, AppLogName), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if body := do(h, http.MethodGet, AppLogViewPath, nil, nil).Body.String(); !strings.Contains(body, NativeText("en", "appLog.empty")) {
		t.Errorf("empty: %s", body)
	}
	// A log whose end is one line longer than what is read is cut, not empty.
	if p := appLogPage("en", AppLogText{Cut: true}, false); !strings.Contains(p, NativeText("en", "appLog.cut")) || strings.Contains(p, NativeText("en", "appLog.empty")) {
		t.Errorf("cut, no line: %s", p)
	}
	if p := appLogPage("vi", AppLogText{Text: "x\n", Cut: true}, false); !strings.Contains(p, NativeText("vi", "appLog.cut")) || !strings.Contains(p, `lang="vi"`) {
		t.Errorf("cut: %s", p)
	}
	// A log that cannot be read: a folder where the file goes fails on
	// every OS (a folder named as the logs folder is not found on Windows).
	broken := t.TempDir()
	if err := os.Mkdir(filepath.Join(broken, AppLogName), 0o700); err != nil {
		t.Fatal(err)
	}
	a.Dir = broken
	if body := do(h, http.MethodGet, AppLogViewPath, nil, nil).Body.String(); !strings.Contains(body, `role="alert"`) {
		t.Errorf("failed: %s", body)
	}
	_, bare := newTestProxy(t, nil)
	if w := do(bare, http.MethodGet, AppLogViewPath, nil, nil); w.Code != http.StatusNotFound {
		t.Errorf("without the API: %d", w.Code)
	}
}

// The offline page links to the log's page.
func TestOfflinePageLinksTheLog(t *testing.T) {
	if p := offlinePage("en", OfflineInfo{Target: "local"}, false); !strings.Contains(p, `href="`+AppLogViewPath+`"`) {
		t.Fatalf("%s", p)
	}
}

// The dump route writes a dump for the page, with the token only, and says
// why there is none.
func TestAppLogPageDump(t *testing.T) {
	h, a, _, _ := appLogProxy(t)
	if w := do(h, http.MethodPost, AppLogDumpPath, strings.NewReader("{}"), withToken()); w.Code != http.StatusNotFound {
		t.Fatalf("no dumper: %d", w.Code)
	}
	var reasons []string
	var answer error
	a.Dump = func(reason string) (string, error) {
		reasons = append(reasons, reason)
		if answer != nil {
			return "", answer
		}
		return "goroutines-20261218-093000.123.txt", nil
	}
	w := do(h, http.MethodPost, AppLogDumpPath, strings.NewReader("{}"), withToken())
	var got struct {
		File string `json:"file"`
	}
	if w.Code != http.StatusOK || json.Unmarshal(w.Body.Bytes(), &got) != nil || got.File != "goroutines-20261218-093000.123.txt" {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	for _, c := range []struct {
		err    error
		status int
		code   string
	}{
		{ErrDumpBusy, http.StatusConflict, "busy"},
		{ErrDumpTooFast, http.StatusTooManyRequests, "too_fast"},
		{errors.New("disk full"), http.StatusInternalServerError, "dump_failed"},
	} {
		answer = c.err
		w := do(h, http.MethodPost, AppLogDumpPath, strings.NewReader("{}"), withToken())
		if w.Code != c.status || code(t, w) != c.code {
			t.Errorf("%v: %d %s", c.err, w.Code, w.Body)
		}
	}
	if len(reasons) != 4 || reasons[0] != DumpSettings {
		t.Fatalf("%q", reasons)
	}
	if w := do(h, http.MethodGet, AppLogDumpPath, nil, withToken()); w.Code != http.StatusMethodNotAllowed {
		t.Fatalf("GET: %d", w.Code)
	}
	if w := do(h, http.MethodPost, AppLogDumpPath, strings.NewReader(`{"reason":"x"}`), withToken()); w.Code != http.StatusBadRequest {
		t.Fatalf("a field: %d", w.Code)
	}
	if w := do(h, http.MethodPost, AppLogDumpPath, strings.NewReader("{}"), nil); w.Code != http.StatusForbidden {
		t.Fatalf("no token: %d", w.Code)
	}
	if len(reasons) != 4 {
		t.Fatalf("refused requests wrote a dump: %q", reasons)
	}
}
