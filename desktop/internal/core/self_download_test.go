package core

import (
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
)

// fakeRelease serves a release's assets over TLS, as GitHub's download
// addresses do, signed with a test key.
type fakeRelease struct {
	srv   *httptest.Server
	priv  ed25519.PrivateKey
	mu    sync.Mutex
	files map[string][]byte // "v2.40.0/checksums.txt" -> body
	hits  map[string]int
}

func newFakeRelease(t *testing.T) *fakeRelease {
	t.Helper()
	r := &fakeRelease{priv: testReleaseKey(t), files: map[string][]byte{}, hits: map[string]int{}}
	r.srv = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		p := strings.TrimPrefix(req.URL.Path, "/dl/")
		r.mu.Lock()
		r.hits[p]++
		b, ok := r.files[p]
		r.mu.Unlock()
		if strings.HasPrefix(req.URL.Path, "/hop/") {
			// /hop/<n>/<path>: n redirects before the asset.
			var n int
			var rest string
			fmt.Sscanf(strings.TrimPrefix(req.URL.Path, "/hop/"), "%d", &n)
			_, rest, _ = strings.Cut(strings.TrimPrefix(req.URL.Path, "/hop/"), "/")
			if n > 0 {
				http.Redirect(w, req, fmt.Sprintf("/hop/%d/%s", n-1, rest), http.StatusFound)
				return
			}
			http.Redirect(w, req, "/dl/"+rest, http.StatusFound)
			return
		}
		if strings.HasPrefix(req.URL.Path, "/plain/") {
			http.Redirect(w, req, "http://"+req.Host+"/dl/"+strings.TrimPrefix(req.URL.Path, "/plain/"), http.StatusFound)
			return
		}
		if strings.HasPrefix(req.URL.Path, "/chunked/") {
			// No Content-Length: the answer is flushed before its body.
			r.mu.Lock()
			b, ok = r.files[strings.TrimPrefix(req.URL.Path, "/chunked/")]
			r.mu.Unlock()
			if ok {
				w.(http.Flusher).Flush()
			}
		}
		if !ok {
			http.NotFound(w, req)
			return
		}
		if !strings.HasPrefix(req.URL.Path, "/chunked/") {
			w.Header().Set("Content-Length", strconv.Itoa(len(b)))
		}
		_, _ = w.Write(b)
	}))
	t.Cleanup(r.srv.Close)
	return r
}

// fetcher reads this release from path ("/dl/" by default).
func (r *fakeRelease) fetcher(path string) *releaseFetcher {
	c := r.srv.Client()
	c.CheckRedirect = httpsRedirect
	return &releaseFetcher{client: c, base: r.srv.URL + path}
}

func (r *fakeRelease) put(name string, b []byte) {
	r.mu.Lock()
	r.files[name] = b
	r.mu.Unlock()
}

// publish puts release v with files (name -> body), its checksums listing
// them all and the signature.
func (r *fakeRelease) publish(v string, files map[string][]byte) {
	var listing strings.Builder
	for name, b := range files {
		sum := sha256.Sum256(b)
		fmt.Fprintf(&listing, "%s  %s\n", hex.EncodeToString(sum[:]), name)
		r.put("v"+v+"/"+name, b)
	}
	r.put("v"+v+"/"+checksumsName, []byte(listing.String()))
	r.put("v"+v+"/"+checksumsSigName, ed25519.Sign(r.priv, []byte(listing.String())))
}

func TestSelfDownloadChecksums(t *testing.T) {
	r := newFakeRelease(t)
	r.publish("2.40.0", map[string][]byte{"a": []byte("x")})
	f := r.fetcher("/dl/")
	ctx := context.Background()
	if l, err := f.Checksums(ctx, "2.40.0"); err != nil || checksumOf(l, "a") == "" {
		t.Fatalf("%s %v", l, err)
	}
	// Through redirects on HTTPS, five requests at most (the server's
	// rule): four redirects go, a fifth does not.
	if _, err := r.fetcher("/hop/3/").Checksums(ctx, "2.40.0"); err != nil {
		t.Fatalf("4 redirects: %v", err)
	}
	if _, err := r.fetcher("/hop/4/").Checksums(ctx, "2.40.0"); err == nil || !strings.Contains(err.Error(), "redirect refused") {
		t.Fatalf("5 redirects: %v", err)
	}
	if _, err := r.fetcher("/plain/").Checksums(ctx, "2.40.0"); err == nil || !strings.Contains(err.Error(), "redirect refused") {
		t.Fatalf("to HTTP: %v", err)
	}
	if _, err := (&releaseFetcher{client: http.DefaultClient, base: "http://127.0.0.1:1/"}).Checksums(ctx, "2.40.0"); err == nil || !strings.Contains(err.Error(), "not an HTTPS") {
		t.Fatalf("HTTP base: %v", err)
	}
	// A bad signature, a missing one, an old or odd version.
	r.put("v2.40.0/"+checksumsName, []byte("tampered"))
	if _, err := f.Checksums(ctx, "2.40.0"); !errors.Is(err, errBadSignature) {
		t.Fatalf("tampered: %v", err)
	}
	if _, err := f.Checksums(ctx, "2.41.0"); err == nil || !strings.Contains(err.Error(), "cannot download checksums.txt") {
		t.Fatalf("missing: %v", err)
	}
	r.put("v2.42.0/"+checksumsName, []byte("x"))
	if _, err := f.Checksums(ctx, "2.42.0"); err == nil || !strings.Contains(err.Error(), "checksums.txt.sig") {
		t.Fatalf("no signature: %v", err)
	}
	r.put("v2.43.0/"+checksumsName, make([]byte, maxChecksumsSize+1))
	if _, err := f.Checksums(ctx, "2.43.0"); err == nil || !strings.Contains(err.Error(), "larger than") {
		t.Fatalf("too large: %v", err)
	}
	for _, v := range []string{"1.9.0", "2.40", "../2.40.0"} {
		if _, err := f.Checksums(ctx, v); err == nil || !strings.Contains(err.Error(), "not a signed release") {
			t.Fatalf("%s: %v", v, err)
		}
	}
}

func TestSelfDownloadPackage(t *testing.T) {
	r := newFakeRelease(t)
	body := []byte("the new app")
	r.put("v2.40.0/pkg", body)
	f := r.fetcher("/dl/")
	sum := sha256.Sum256(body)
	want := hex.EncodeToString(sum[:])
	dir := t.TempDir()
	ctx := context.Background()
	dst := filepath.Join(dir, "pkg")
	if err := f.Download(ctx, f.assetURL("2.40.0", "pkg"), dst, strings.ToUpper(want), 100, nil); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(dst); string(b) != string(body) {
		t.Fatalf("%q", b)
	}
	// Never over an existing file.
	if err := f.Download(ctx, f.assetURL("2.40.0", "pkg"), dst, want, 100, nil); err == nil {
		t.Fatal("wrote over a file")
	}
	for _, c := range []struct {
		name, want string
		limit      int64
		err        string
	}{
		{"bad", strings.Repeat("0", 64), 100, "sha256"},
		{"big", want, 5, "larger than"},
	} {
		p := filepath.Join(dir, c.name)
		if err := f.Download(ctx, f.assetURL("2.40.0", "pkg"), p, c.want, c.limit, nil); err == nil || !strings.Contains(err.Error(), c.err) {
			t.Fatalf("%s: %v", c.name, err)
		}
		if _, err := os.Stat(p); !os.IsNotExist(err) {
			t.Fatalf("%s left behind", c.name)
		}
	}
	if err := f.Download(ctx, f.assetURL("2.40.0", "none"), filepath.Join(dir, "none"), want, 100, nil); !errors.Is(err, errNotFound) {
		t.Fatal(err)
	}
	if got, err := fileSHA256(dst); err != nil || got != want {
		t.Fatal(got, err)
	}
	if _, err := fileSHA256(filepath.Join(dir, "missing")); err == nil {
		t.Fatal("no error")
	}
}

func TestPackageName(t *testing.T) {
	for _, c := range [][4]string{
		{"linux", "amd64", "2.40.0", "termote-desktop-2.40.0-linux-amd64.AppImage"},
		{"windows", "arm64", "2.40.0-rc.1", "termote-desktop-2.40.0-rc.1-windows-arm64.zip"},
		{"darwin", "arm64", "2.40.0", "termote-desktop-2.40.0-darwin-arm64.zip"},
	} {
		if got := packageName(c[0], c[1], c[2]); got != c[3] {
			t.Errorf("%v: %s", c, got)
		}
	}
	// The names the packaging script gives.
	b, err := os.ReadFile(filepath.Join("..", "..", "..", "scripts", "package-desktop.sh"))
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{`name="termote-desktop-$VERSION-$GOOS_T-$GOARCH_T"`, `file="$name.AppImage"`, `file="$name.zip"`, `"$TMP/$name/termote-desktop.exe"`} {
		if !strings.Contains(string(b), s) {
			t.Errorf("package-desktop.sh has no %s", s)
		}
	}
}

// The installers are built from the self-update packages and never taken
// for one: their names differ from every name self-update downloads.
func TestInstallerNames(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("..", "..", "..", "scripts", "package-desktop-installer.sh"))
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{`name="termote-desktop-$VERSION-$GOOS_T-$GOARCH_T"`, `dmg="$name.dmg"`,
		`setup="$name-setup.exe"`, `emit "$name.deb"`, `emit "$name.rpm"`} {
		if !strings.Contains(string(b), s) {
			t.Errorf("package-desktop-installer.sh has no %s", s)
		}
	}
	for _, goos := range []string{"linux", "darwin", "windows"} {
		for _, goarch := range []string{"amd64", "arm64"} {
			base := "termote-desktop-2.40.0-" + goos + "-" + goarch
			for _, inst := range []string{base + ".dmg", base + "-setup.exe", base + ".deb", base + ".rpm"} {
				if inst == packageName(goos, goarch, "2.40.0") {
					t.Errorf("%s is a self-update package's name", inst)
				}
			}
		}
	}
}

// Any answer but 200 is refused; 404 is told apart.
func TestSelfDownloadStatus(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "down", http.StatusBadGateway)
	}))
	defer srv.Close()
	f := &releaseFetcher{client: srv.Client(), base: srv.URL + "/"}
	if _, err := f.Checksums(context.Background(), "2.40.0"); err == nil || !strings.Contains(err.Error(), "answered 502") {
		t.Fatal(err)
	}
	if _, err := f.get(context.Background(), "https://bad host/"); err == nil {
		t.Fatal("bad URL")
	}
}

// The download tells the bytes written over the answer's length, or -1
// without one; a cancelled one leaves no file.
func TestSelfDownloadProgress(t *testing.T) {
	r := newFakeRelease(t)
	body := make([]byte, 300<<10)
	for i := range body {
		body[i] = byte(i)
	}
	r.put("v2.40.0/pkg", body)
	sum := sha256.Sum256(body)
	want := hex.EncodeToString(sum[:])
	dir := t.TempDir()
	ctx := context.Background()
	type report struct{ done, total int64 }
	var got []report
	record := func(done, total int64) { got = append(got, report{done, total}) }
	f := r.fetcher("/dl/")
	if err := f.Download(ctx, f.assetURL("2.40.0", "pkg"), filepath.Join(dir, "a"), want, packageMax, record); err != nil {
		t.Fatal(err)
	}
	n := int64(len(body))
	if len(got) < 2 || got[len(got)-1] != (report{n, n}) {
		t.Fatalf("%v", got)
	}
	for i := 1; i < len(got); i++ {
		if got[i].done < got[i-1].done || got[i].total != n {
			t.Fatalf("%v", got)
		}
	}
	// No length: indeterminate.
	got = nil
	c := r.fetcher("/chunked/")
	if err := c.Download(ctx, c.assetURL("2.40.0", "pkg"), filepath.Join(dir, "b"), want, packageMax, record); err != nil {
		t.Fatal(err)
	}
	if len(got) == 0 || got[len(got)-1] != (report{n, -1}) {
		t.Fatalf("%v", got)
	}
	// A length past the limit reads as none, then fails the limit.
	got = nil
	if err := f.Download(ctx, f.assetURL("2.40.0", "pkg"), filepath.Join(dir, "c"), want, 100, record); err == nil {
		t.Fatal("over the limit")
	}
	for _, g := range got {
		if g.total != -1 {
			t.Fatalf("%v", got)
		}
	}
	// Cancelled: no file left.
	cctx, cancel := context.WithCancel(ctx)
	cancel()
	dst := filepath.Join(dir, "d")
	if err := f.Download(cctx, f.assetURL("2.40.0", "pkg"), dst, want, packageMax, record); err == nil {
		t.Fatal("cancelled download went on")
	}
	if _, err := os.Stat(dst); !os.IsNotExist(err) {
		t.Fatal("cancelled download left its file")
	}
}
