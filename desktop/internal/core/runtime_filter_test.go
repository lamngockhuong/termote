package core

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"
)

// runtimeProxy is a test proxy whose Wails handler records the runtime
// bodies it gets.
func runtimeProxy(t *testing.T) (*Proxy, http.Handler, *[]string) {
	t.Helper()
	p := NewProxy(testToken, "wails://localhost", NewPolicies(testFiles, "wails://localhost"))
	var got []string
	wails := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		if r.Header.Get(chunkIDHeader) != "" || r.ContentLength != int64(len(b)) {
			t.Errorf("Wails got a part, or a wrong length: %v %d/%d", r.Header, r.ContentLength, len(b))
		}
		got = append(got, r.URL.RawQuery+"|"+string(b))
		_, _ = io.WriteString(w, "wails")
	})
	return p, p.Middleware(wails), &got
}

func callBody(obj, method int, args any) string {
	m := map[string]any{"object": obj, "method": method}
	if args != nil {
		m["args"] = args
	}
	b, _ := json.Marshal(m)
	return string(b)
}

func TestRuntimeFilterAllows(t *testing.T) {
	_, h, got := runtimeProxy(t)
	for _, body := range []string{
		callBody(1, 0, map[string]string{"text": "hi"}),
		callBody(1, 1, nil),
		callBody(9, 0, map[string]string{"url": "https://example.com"}),
		callBody(9, 0, map[string]string{"url": "mailto:someone@example.com"}),
		callBody(9, 0, map[string]string{"url": storePageURL}),
	} {
		w := do(h, "POST", "/wails/runtime", strings.NewReader(body), map[string]string{"Content-Type": "application/json"})
		if w.Code != 200 || w.Body.String() != "wails" {
			t.Fatalf("%s: %d %s", body, w.Code, w.Body)
		}
	}
	if len(*got) != 5 || (*got)[0] != "|"+callBody(1, 0, map[string]string{"text": "hi"}) {
		t.Fatalf("Wails got %q", *got)
	}
	// WebKitGTK's fallback: no body, the call in the query.
	w := do(h, "POST", "/wails/runtime?object=1&method=0&args=%7B%7D", nil, nil)
	if w.Code != 200 || len(*got) != 6 {
		t.Fatalf("query: %d", w.Code)
	}
	// Other /wails paths (Streams, files) are not filtered.
	w = do(h, "GET", "/wails/custom.js", nil, nil)
	if w.Code != 200 || len(*got) != 7 {
		t.Fatalf("other path: %d", w.Code)
	}
}

func TestRuntimeFilterRefuses(t *testing.T) {
	_, h, got := runtimeProxy(t)
	for name, c := range map[string]struct{ method, target, body string }{
		"Window.SetTitle":       {"POST", "/wails/runtime", callBody(6, 0, map[string]string{"title": "x"})},
		"Window.Close":          {"POST", "/wails/runtime", callBody(6, 3, nil)},
		"Window.Hide":           {"POST", "/wails/runtime", callBody(6, 25, nil)},
		"Call":                  {"POST", "/wails/runtime", callBody(0, 0, nil)},
		"Application":           {"POST", "/wails/runtime", callBody(2, 0, nil)},
		"Events":                {"POST", "/wails/runtime", callBody(3, 0, nil)},
		"Dialog":                {"POST", "/wails/runtime", callBody(5, 0, nil)},
		"System":                {"POST", "/wails/runtime", callBody(8, 0, nil)},
		"CancelCall":            {"POST", "/wails/runtime", callBody(10, 0, nil)},
		"Clipboard, other":      {"POST", "/wails/runtime", callBody(1, 2, nil)},
		"Browser, other":        {"POST", "/wails/runtime", callBody(9, 1, nil)},
		"OpenURL, other scheme": {"POST", "/wails/runtime", callBody(9, 0, map[string]string{"url": "search-ms:query=x"})},
		"OpenURL, Store home":   {"POST", "/wails/runtime", callBody(9, 0, map[string]string{"url": "ms-windows-store://home"})},
		"OpenURL, Store, more":  {"POST", "/wails/runtime", callBody(9, 0, map[string]string{"url": storePageURL + "&mode=mini"})},
		"OpenURL, file":         {"POST", "/wails/runtime", callBody(9, 0, map[string]string{"url": "FILE:///etc/passwd"})},
		"OpenURL, no url":       {"POST", "/wails/runtime", callBody(9, 0, nil)},
		"OpenURL, url a number": {"POST", "/wails/runtime", callBody(9, 0, map[string]int{"url": 1})},
		"OpenURL, url twice":    {"POST", "/wails/runtime", `{"object":9,"method":0,"args":{"url":"https://a.example","url":"vscode://x"}}`},
		"OpenURL, query scheme": {"POST", "/wails/runtime?object=9&method=0&args=%7B%22url%22%3A%22vscode%3A%2F%2Fx%22%7D", ""},
		"key twice, last wins":  {"POST", "/wails/runtime", `{"object":1,"method":0,"args":{},"object":6}`},
		"key in other case":     {"POST", "/wails/runtime", `{"object":1,"method":0,"OBJECT":6}`},
		"query object":          {"POST", "/wails/runtime?object=6&method=0", ""},
		"body and query differ": {"POST", "/wails/runtime?object=6", callBody(1, 0, nil)},
		"bad JSON":              {"POST", "/wails/runtime", `{"object":1,`},
		"no method":             {"POST", "/wails/runtime", `{"object":1}`},
		"object a string":       {"POST", "/wails/runtime", `{"object":"1","method":0}`},
		"empty":                 {"POST", "/wails/runtime", ""},
		"GET with a query":      {"GET", "/wails/runtime?object=1&method=0", ""},
	} {
		w := do(h, c.method, c.target, strings.NewReader(c.body), map[string]string{"Content-Type": "application/json"})
		if w.Code != 403 || code(t, w) != "desktop_refused" {
			t.Errorf("%s: %d %s", name, w.Code, w.Body)
		}
	}
	// Another origin is refused before the call is read.
	w := do(h, "POST", "/wails/runtime", strings.NewReader(callBody(1, 0, nil)), map[string]string{"Origin": "null"})
	if w.Code != 403 {
		t.Errorf("other origin: %d", w.Code)
	}
	// A body sent whole past what the runtime sends whole.
	w = do(h, "POST", "/wails/runtime", bytes.NewReader(bytes.Repeat([]byte("a"), maxRuntimeBody+1)), nil)
	if w.Code != 413 {
		t.Errorf("too large: %d", w.Code)
	}
	if len(*got) != 0 {
		t.Fatalf("Wails got %q", *got)
	}
}

// A copy the runtime sends whole: 512 Ki characters of three UTF-8 bytes.
func TestRuntimeFilterLargeWholeBody(t *testing.T) {
	_, h, got := runtimeProxy(t)
	body := callBody(1, 0, map[string]string{"text": strings.Repeat("Ắ", 512*1024-1)})
	w := do(h, "POST", "/wails/runtime", strings.NewReader(body), nil)
	if w.Code != 200 || len(*got) != 1 || len((*got)[0]) != len(body)+1 {
		t.Fatalf("%d, %d bodies", w.Code, len(*got))
	}
}

// chunkHeaders are what sendChunked in @wailsio/runtime sends with a part.
func chunkHeaders(id string, index, total int) map[string]string {
	return map[string]string{chunkIDHeader: id, chunkIndexHeader: strconv.Itoa(index), chunkTotalHeader: strconv.Itoa(total)}
}

// sendSplit sends body as the runtime does above 512 KiB: parts of 512 KiB,
// in order; the last answer.
func sendSplit(h http.Handler, id, body string) (int, string) {
	const size = 512 * 1024
	total := (len(body) + size - 1) / size
	code, out := 0, ""
	for i := range total {
		end := min((i+1)*size, len(body))
		w := do(h, "POST", "/wails/runtime", strings.NewReader(body[i*size:end]), chunkHeaders(id, i, total))
		code, out = w.Code, w.Body.String()
		if code != 200 {
			break
		}
	}
	return code, out
}

func TestRuntimeFilterSplitBody(t *testing.T) {
	_, h, got := runtimeProxy(t)
	text := callBody(1, 0, map[string]string{"text": strings.Repeat("a", 600*1024)})
	if code, out := sendSplit(h, "c1", text); code != 200 || out != "wails" {
		t.Fatalf("copy of 600 KiB: %d %s", code, out)
	}
	if len(*got) != 1 || (*got)[0] != "|"+text {
		t.Fatalf("Wails got %d bodies", len(*got))
	}
	// The window's call, split.
	if code, _ := sendSplit(h, "c2", callBody(6, 0, map[string]string{"title": strings.Repeat("x", 600*1024)})); code != 403 {
		t.Fatalf("window call split: %d", code)
	}
	// Part 0 names the clipboard, a later part the window: the whole body is
	// what counts, and its last key wins.
	sneaky := callBody(1, 0, map[string]string{"text": strings.Repeat("a", 600*1024)})
	sneaky = sneaky[:len(sneaky)-1] + `,"object":6}`
	if code, _ := sendSplit(h, "c3", sneaky); code != 403 {
		t.Fatalf("key in a later part: %d", code)
	}
	// Parts out of order are joined by index, as Wails does.
	whole := callBody(1, 0, map[string]string{"text": "ok"})
	if w := do(h, "POST", "/wails/runtime", strings.NewReader(whole[10:]), chunkHeaders("c4", 1, 2)); w.Code != 200 {
		t.Fatalf("part 1 first: %d", w.Code)
	}
	if w := do(h, "POST", "/wails/runtime", strings.NewReader(whole[:10]), chunkHeaders("c4", 0, 2)); w.Code != 200 || (*got)[len(*got)-1] != "|"+whole {
		t.Fatalf("part 0 last: %d %q", w.Code, *got)
	}
	if len(*got) != 2 {
		t.Fatalf("Wails got %d bodies", len(*got))
	}
}

func TestRuntimeFilterSplitRefuses(t *testing.T) {
	p, h, got := runtimeProxy(t)
	for name, hdr := range map[string]map[string]string{
		"no total":       {chunkIDHeader: "a", chunkIndexHeader: "0"},
		"index too high": chunkHeaders("a", 2, 2),
		"total too high": chunkHeaders("a", 0, maxRuntimeChunkTotal+1),
		"negative":       chunkHeaders("a", -1, 2),
	} {
		if w := do(h, "POST", "/wails/runtime", strings.NewReader("x"), hdr); w.Code != 403 {
			t.Errorf("%s: %d", name, w.Code)
		}
	}
	// A part given twice, or a total that changes, drops the body.
	do(h, "POST", "/wails/runtime", strings.NewReader("x"), chunkHeaders("b", 0, 3))
	if w := do(h, "POST", "/wails/runtime", strings.NewReader("x"), chunkHeaders("b", 0, 3)); w.Code != 403 {
		t.Errorf("twice: %d", w.Code)
	}
	do(h, "POST", "/wails/runtime", strings.NewReader("x"), chunkHeaders("c", 0, 3))
	if w := do(h, "POST", "/wails/runtime", strings.NewReader("x"), chunkHeaders("c", 1, 4)); w.Code != 403 {
		t.Errorf("total changed: %d", w.Code)
	}
	if len(p.runtime.pending) != 0 {
		t.Errorf("kept %d bodies after refusals", len(p.runtime.pending))
	}
	// A part past Wails' own limit.
	if w := do(h, "POST", "/wails/runtime", bytes.NewReader(make([]byte, maxRuntimeChunk+1)), chunkHeaders("d", 0, 2)); w.Code != 413 {
		t.Errorf("part too large: %d", w.Code)
	}
	// At most maxRuntimePending bodies at once, each for runtimeChunkTTL.
	now := time.Now()
	p.runtime.now = func() time.Time { return now }
	for i := range maxRuntimePending {
		if w := do(h, "POST", "/wails/runtime", strings.NewReader("x"), chunkHeaders("p"+strconv.Itoa(i), 0, 2)); w.Code != 200 {
			t.Fatalf("body %d: %d", i, w.Code)
		}
	}
	if w := do(h, "POST", "/wails/runtime", strings.NewReader("x"), chunkHeaders("over", 0, 2)); w.Code != 403 {
		t.Errorf("one body too many: %d", w.Code)
	}
	now = now.Add(runtimeChunkTTL + time.Second)
	if w := do(h, "POST", "/wails/runtime", strings.NewReader("x"), chunkHeaders("p0", 1, 2)); w.Code != 200 || len(p.runtime.pending) != 1 {
		t.Errorf("after the TTL: %d, %d kept", w.Code, len(p.runtime.pending))
	}
	if p.runtime.size != 1 {
		t.Errorf("kept size %d", p.runtime.size)
	}
	if len(*got) != 0 {
		t.Fatalf("Wails got %q", *got)
	}
}

// The object and method numbers are Wails 3.2.0's: check them again when
// either side moves.
func TestRuntimeFilterPinnedToWails(t *testing.T) {
	mod, err := os.ReadFile(filepath.Join("..", "..", "go.mod"))
	if err != nil {
		t.Fatal(err)
	}
	if !regexp.MustCompile(`(?m)^\s*github\.com/wailsapp/wails/v3 v3\.2\.0\r?$`).Match(mod) {
		t.Error("Wails is no longer v3.2.0: check runtimeAllowed against messageprocessor.go, messageprocessor_clipboard.go " +
			"and messageprocessor_browser.go, and the body reading of transport_http.go, then update this test")
	}
	pkg, err := os.ReadFile(filepath.Join("..", "..", "..", "pwa", "package.json"))
	if err != nil {
		t.Skip("no PWA source:", err)
	}
	if !strings.Contains(string(pkg), `"@wailsio/runtime": "3.2.0"`) {
		t.Error("@wailsio/runtime is no longer 3.2.0: check runtimeAllowed and how runtime.ts sends a call, then update this test")
	}
}

// The runtime requests served at once are bounded: a body is read only
// once a place is held.
func TestRuntimeFilterInFlight(t *testing.T) {
	p, h, got := runtimeProxy(t)
	for range maxRuntimeInFlight {
		if !p.runtime.enter() {
			t.Fatal("no place before the limit")
		}
	}
	body := callBody(1, 0, map[string]string{"text": "hi"})
	headers := map[string]string{"Content-Type": "application/json"}
	w := do(h, "POST", "/wails/runtime", strings.NewReader(body), headers)
	if w.Code != 429 || code(t, w) != "too_busy" || len(*got) != 0 {
		t.Fatalf("over the limit: %d %s %q", w.Code, w.Body, *got)
	}
	w = do(h, "POST", "/wails/runtime", strings.NewReader("x"), map[string]string{chunkIDHeader: "a", chunkIndexHeader: "0", chunkTotalHeader: "2"})
	if w.Code != 429 || len(p.runtime.pending) != 0 {
		t.Fatalf("a part over the limit: %d, %d kept", w.Code, len(p.runtime.pending))
	}
	p.runtime.leave()
	w = do(h, "POST", "/wails/runtime", strings.NewReader(body), headers)
	if w.Code != 200 || len(*got) != 1 {
		t.Fatalf("after a place came free: %d", w.Code)
	}
	if p.runtime.inFlight != maxRuntimeInFlight-1 {
		t.Fatalf("a served request kept its place: %d", p.runtime.inFlight)
	}
}

// A file dropped on a window reaches Go through the page (Window
// FilesDropped), with the window's own name, which Wails sets on every
// request of a window.
func TestRuntimeFilterFilesDropped(t *testing.T) {
	_, h, got := runtimeProxy(t)
	body := callBody(6, 50, map[string]any{
		"filenames":      []string{"/home/u/a.pdf"},
		"x":              1,
		"y":              2,
		"elementDetails": map[string]any{"attributes": map[string]string{"data-file-drop-target": "terminal"}},
	})
	for _, name := range []string{"", "window-1"} {
		w := do(h, "POST", "/wails/runtime", strings.NewReader(body), map[string]string{"Content-Type": "application/json", "x-wails-window-name": name})
		if w.Code != 200 {
			t.Fatalf("window name %q: %d %s", name, w.Code, w.Body)
		}
	}
	if len(*got) != 2 {
		t.Fatalf("Wails got %q", *got)
	}
}
