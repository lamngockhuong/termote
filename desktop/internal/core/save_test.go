package core

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestSaveName(t *testing.T) {
	for in, want := range map[string]string{
		"report.pdf":                         "report.pdf",
		"../../etc/passwd":                   "passwd",
		`C:\Users\x\a.txt`:                   "a.txt",
		"a\x00b\nc.txt":                      "abc.txt",
		`we<ird>:"|?*.txt`:                   "weird.txt",
		"  ..  ":                             "download",
		"":                                   "download",
		"dir/":                               "download",
		".hidden":                            "hidden",
		"report\u202efdp.exe":                "reportfdp.exe",
		"a\u200bb\u2066.txt":                 "ab.txt",
		strings.Repeat("x", 300) + ".tar.gz": strings.Repeat("x", 197) + ".gz",
		strings.Repeat("y", 300) + "." + strings.Repeat("z", 20): strings.Repeat("y", 200),
	} {
		if got := saveName(in); got != want {
			t.Errorf("saveName(%q) = %q, want %q", in, got, want)
		}
	}
}

// The cap is the server's: maxUploadFileSize is maxDownloadSize.
func TestMaxSaveBodyIsServers(t *testing.T) {
	src, err := os.ReadFile(filepath.Join("..", "..", "..", "server", "files_download.go"))
	if err != nil {
		t.Skip("no server source:", err)
	}
	if !strings.Contains(string(src), "maxDownloadSize = 100 << 20") || maxSaveBody != 100<<20 {
		t.Fatal("maxSaveBody differs from the server's upload cap")
	}
	up, _ := os.ReadFile(filepath.Join("..", "..", "..", "server", "files_upload.go"))
	if !strings.Contains(string(up), "maxUploadFileSize int64 = maxDownloadSize") {
		t.Fatal("the server's upload cap is no longer maxDownloadSize")
	}
}

func TestSavePath(t *testing.T) {
	ok := map[string]string{
		"/api/mux/files/raw?p=a%20b":                       "/api/mux/files/raw?p=a%20b",
		"/api/machines/0123456789abcdef/mux/files/raw?p=x": "/api/machines/0123456789abcdef/mux/files/raw?p=x",
	}
	for in, want := range ok {
		if got, good := savePath(in); !good || got != want {
			t.Errorf("savePath(%q) = %q %v", in, got, good)
		}
	}
	for _, bad := range []string{
		"http://evil/api/x", "//evil/api/x", "/login", "/api/mux/desktop/events", "/api/../x", "/api/x/..",
		`/api/a\b`, "/api/x#frag", "%zz", "https://u@h/api/x",
	} {
		if _, good := savePath(bad); good {
			t.Errorf("savePath(%q) accepted", bad)
		}
	}
}

func TestServeSave(t *testing.T) {
	dir := t.TempDir()
	b := newFakeBackend(t, "serve")
	_ = b.Cookies.Update([]*http.Cookie{{Name: "termote_dev", Value: "d"}})
	p, h := newTestProxy(t, nil)
	var asked string
	dest := filepath.Join(dir, "out.txt")
	p.Save = func(_ uint, name string) (string, error) { asked = name; return dest, nil }
	post := func(target, body string) (int, map[string]any) {
		w := do(h, http.MethodPost, target, strings.NewReader(body), withToken())
		var out map[string]any
		_ = json.Unmarshal(w.Body.Bytes(), &out)
		return w.Code, out
	}
	if w := do(h, http.MethodGet, "/desktop/save", nil, withToken()); w.Code != 405 {
		t.Fatalf("GET %d", w.Code)
	}
	if st, _ := post("/desktop/save?url=http://evil/api/x", ""); st != 400 {
		t.Fatalf("bad url %d", st)
	}
	// From the body, with no backend needed.
	if st, out := post("/desktop/save?name=../notes.md", "hello"); st != 200 || out["saved"] != true || asked != "notes.md" {
		t.Fatalf("body save: %d %v %q", st, out, asked)
	}
	if got, _ := os.ReadFile(dest); string(got) != "hello" {
		t.Fatalf("file %q", got)
	}
	// From a url, without a backend.
	if st, out := post("/desktop/save?name=x&url=/api/file%3Fp%3D1", ""); st != 503 || out["code"] != "unavailable" {
		t.Fatalf("no backend %d %v", st, out)
	}
	p.SetBackend(b)
	if st, out := post("/desktop/save?name=x&url=/api/file%3Fp%3D1", ""); st != 200 || out["saved"] != true {
		t.Fatalf("url save %d %v", st, out)
	}
	if got, _ := os.ReadFile(dest); string(got) != "file-content:1:termote_dev=d" {
		t.Fatalf("file %q", got)
	}
	if st, out := post("/desktop/save?name=x&url=/api/nope", ""); st != 502 || out["code"] != "save_failed" {
		t.Fatalf("404 %d %v", st, out)
	}
	// Cancelled, failed dialog, no dialog.
	p.Save = func(uint, string) (string, error) { return "", nil }
	if st, out := post("/desktop/save?name=x", "y"); st != 200 || out["saved"] != false {
		t.Fatalf("cancel %d %v", st, out)
	}
	p.Save = func(uint, string) (string, error) { return "", errors.New("no dialog") }
	if st, out := post("/desktop/save?name=x", "y"); st != 500 || out["code"] != "save_failed" {
		t.Fatalf("dialog error %d %v", st, out)
	}
	p.Save = func(uint, string) (string, error) { return filepath.Join(dir, "missing", "f"), nil }
	if st, out := post("/desktop/save?name=x", "y"); st != 500 || out["code"] != "save_failed" {
		t.Fatalf("write error %d %v", st, out)
	}
	p.Save = nil
	if st, _ := post("/desktop/save?name=x", "y"); st != 503 {
		t.Fatalf("no Save %d", st)
	}
	// Larger than the server's upload cap: refused before the dialog when the
	// length is known, and the half file removed when it is not.
	old := maxSaveBody
	maxSaveBody = 4
	t.Cleanup(func() { maxSaveBody = old })
	p.Save = func(uint, string) (string, error) { t.Fatal("asked where"); return "", nil }
	if st, out := post("/desktop/save?name=x", "12345"); st != 413 || out["code"] != "too_large" {
		t.Fatalf("too large %d %v", st, out)
	}
	big := filepath.Join(dir, "big")
	p.Save = func(uint, string) (string, error) { return big, nil }
	w := do(h, http.MethodPost, "/desktop/save?name=x", io.MultiReader(strings.NewReader("12"), strings.NewReader("345")), withToken())
	if _, err := os.Stat(big); w.Code != 413 || err == nil {
		t.Fatalf("streamed too large %d %v", w.Code, err)
	}
	maxSaveBody = old
	// An unreachable server.
	p.Save = func(uint, string) (string, error) { return dest, nil }
	dead := NewBackend(NativeTarget(""), NewLink([]string{"/nonexistent/termote"}, nil), OpenCookieStore(filepath.Join(dir, "c")))
	defer dead.Close()
	p.SetBackend(dead)
	if st, out := post("/desktop/save?name=x&url=/api/file", ""); st != 502 || out["code"] != "desktop_unreachable" {
		t.Fatalf("dead %d %v", st, out)
	}
}

type failReader struct{}

func (failReader) Read([]byte) (int, error) { return 0, errors.New("cut short") }

func TestWriteFileAtomic(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "f")
	_ = os.WriteFile(path, []byte("old"), 0o600)
	if err := writeFileAtomic(path, io.MultiReader(strings.NewReader("par"), failReader{})); err == nil {
		t.Fatal("no error")
	}
	if got, _ := os.ReadFile(path); string(got) != "old" {
		t.Fatalf("file changed: %q", got)
	}
	entries, _ := os.ReadDir(dir)
	if len(entries) != 1 {
		t.Fatalf("left %v", entries)
	}
	if err := writeFileAtomic(path, strings.NewReader("new")); err != nil {
		t.Fatal(err)
	}
	// The file replaced keeps its own permissions; a new one is 0644.
	st, _ := os.Stat(path)
	if got, _ := os.ReadFile(path); string(got) != "new" || (runtime.GOOS != "windows" && st.Mode().Perm() != 0o600) {
		t.Fatalf("file %q %v", got, st.Mode())
	}
	fresh := filepath.Join(dir, "fresh")
	if err := writeFileAtomic(fresh, strings.NewReader("n")); err != nil {
		t.Fatal(err)
	}
	if st, _ := os.Stat(fresh); runtime.GOOS != "windows" && st.Mode().Perm() != 0o644 {
		t.Fatalf("fresh %v", st.Mode())
	}
	// A link the user picked is written through, and stays a link.
	if runtime.GOOS != "windows" {
		link := filepath.Join(dir, "link")
		if err := os.Symlink(path, link); err != nil {
			t.Fatal(err)
		}
		if err := writeFileAtomic(link, strings.NewReader("via")); err != nil {
			t.Fatal(err)
		}
		fi, _ := os.Lstat(link)
		if got, _ := os.ReadFile(path); string(got) != "via" || fi.Mode()&os.ModeSymlink == 0 {
			t.Fatalf("link: %q %v", got, fi.Mode())
		}
	}
	// A dir in the way.
	sub := filepath.Join(dir, "sub")
	_ = os.Mkdir(sub, 0o700)
	_ = os.WriteFile(filepath.Join(sub, "x"), nil, 0o600)
	if err := writeFileAtomic(sub, strings.NewReader("x")); err == nil {
		t.Fatal("rename over a dir")
	}
}
