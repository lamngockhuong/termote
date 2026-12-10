package main

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// fillSlotsButOne takes every slot of slots but one, and gives them back
// when the test ends.
func fillSlotsButOne(t *testing.T, slots chan struct{}) {
	t.Helper()
	for range cap(slots) - 1 {
		slots <- struct{}{}
	}
	t.Cleanup(func() {
		for len(slots) > 0 {
			<-slots
		}
	})
}

// viewReadable makes dir a repo tracking its files: a view-only client
// reads tracked files only.
func viewReadable(t *testing.T, dir string) {
	t.Helper()
	requireGit(t)
	gitInit(t, dir)
	gitAdd(t, dir)
}

// A view-only search never takes the last free slot; a full one does.
func TestFilesSearchViewLeavesLastSlot(t *testing.T) {
	root := plainDir(t)
	writeFile(t, filepath.Join(root, "a.txt"), "hit\n")
	viewReadable(t, root)
	mux := http.NewServeMux()
	f := registerFilesRoutes(mux, &filesFakeMux{dir: root, files: true}, hostAllowlist{}, nil)
	fillSlotsButOne(t, f.searchSlots)
	const path = "/api/mux/panes/0/files/search?q=hit"
	rec := serve(mux, asView(apiRequest("GET", path, "")))
	if rec.Code != http.StatusTooManyRequests || decodeBody(t, rec)["code"] != "busy" {
		t.Errorf("view-only = %d %s", rec.Code, rec.Body)
	}
	if rec := serve(mux, apiRequest("GET", path, "")); rec.Code != http.StatusOK {
		t.Errorf("full = %d %s", rec.Code, rec.Body)
	}
	if len(f.searchSlots) != cap(f.searchSlots)-1 {
		t.Errorf("slots held = %d", len(f.searchSlots))
	}
}

// contentAs is the content route's status for q, read by a view-only
// client when view is set.
func (fx *encFixture) contentAs(t *testing.T, view bool, q url.Values) (int, map[string]any) {
	t.Helper()
	req := apiRequest("GET", "/api/mux/panes/0/files/content?"+q.Encode(), "")
	if view {
		req = asView(req)
	}
	rec := serve(fx.mux, req)
	return rec.Code, decodeBody(t, rec)
}

func TestFilesContentLargeReadViewLeavesLastSlot(t *testing.T) {
	fx := newEncFixture(t)
	big := strings.Repeat("a\n", maxPreviewSize/2+1)
	if err := os.WriteFile(filepath.Join(fx.root, "big.txt"), []byte(big), 0o644); err != nil {
		t.Fatal(err)
	}
	viewReadable(t, fx.root)
	fillSlotsButOne(t, fx.f.largeReadSlots)
	q := url.Values{"path": {"big.txt"}}
	if code, body := fx.contentAs(t, true, q); code != http.StatusTooManyRequests || body["code"] != "busy" {
		t.Errorf("view-only = %d %v", code, body["code"])
	}
	if code, body := fx.contentAs(t, false, q); code != http.StatusOK || body["text"] != big {
		t.Errorf("full = %d %v", code, body["code"])
	}
	if len(fx.f.largeReadSlots) != cap(fx.f.largeReadSlots)-1 {
		t.Errorf("slots held = %d", len(fx.f.largeReadSlots))
	}
}

// Every content read takes a slot until its answer is written, small ones
// too: many clients that never read their answers cannot pile them up in
// memory. A view-only client never takes the last; each read gives its
// slot back.
func TestFilesContentReadViewLeavesLastSlot(t *testing.T) {
	fx := newEncFixture(t)
	small := strings.Repeat("\x01", 4096)
	if err := os.WriteFile(filepath.Join(fx.root, "small.txt"), []byte(small), 0o644); err != nil {
		t.Fatal(err)
	}
	viewReadable(t, fx.root)
	q := url.Values{"path": {"small.txt"}}
	if code, body := fx.contentAs(t, true, q); code != http.StatusOK || body["text"] != small {
		t.Fatalf("view-only with free slots = %d %v", code, body["code"])
	}
	if len(fx.f.readSlots) != 0 {
		t.Fatalf("slots held after the answer = %d", len(fx.f.readSlots))
	}
	fillSlotsButOne(t, fx.f.readSlots)
	if code, body := fx.contentAs(t, true, q); code != http.StatusTooManyRequests || body["code"] != "busy" {
		t.Errorf("view-only = %d %v", code, body["code"])
	}
	if code, body := fx.contentAs(t, false, q); code != http.StatusOK || body["text"] != small {
		t.Errorf("full = %d %v", code, body["code"])
	}
	if len(fx.f.readSlots) != cap(fx.f.readSlots)-1 {
		t.Errorf("slots held = %d", len(fx.f.readSlots))
	}
	// A large read takes both, and gives both back.
	big := strings.Repeat("a\n", maxPreviewSize/2+1)
	if err := os.WriteFile(filepath.Join(fx.root, "big.txt"), []byte(big), 0o644); err != nil {
		t.Fatal(err)
	}
	if code, body := fx.contentAs(t, false, url.Values{"path": {"big.txt"}}); code != http.StatusOK || body["text"] != big {
		t.Errorf("large = %d %v", code, body["code"])
	}
	if len(fx.f.readSlots) != cap(fx.f.readSlots)-1 || len(fx.f.largeReadSlots) != 0 {
		t.Errorf("after a large read: read slots %d, large %d", len(fx.f.readSlots), len(fx.f.largeReadSlots))
	}
}

func TestFilesContentDecodeViewLeavesLastSlot(t *testing.T) {
	fx := newEncFixture(t)
	viewReadable(t, fx.root)
	fillSlotsButOne(t, fx.f.decodeSlots)
	q := url.Values{"path": {"sjis.txt"}}
	if code, body := fx.contentAs(t, true, q); code != http.StatusTooManyRequests || body["code"] != "busy" {
		t.Errorf("view-only = %d %v", code, body["code"])
	}
	if code, body := fx.contentAs(t, false, q); code != http.StatusOK || body["encoding"] != "shift_jis" {
		t.Errorf("full = %d %v", code, body["code"])
	}
	if len(fx.f.decodeSlots) != cap(fx.f.decodeSlots)-1 {
		t.Errorf("slots held = %d", len(fx.f.decodeSlots))
	}
}

// A heavy git command for a view-only client waits rather than take the
// last free slot, and times out while it stays the last; a full client's
// runs.
func TestGitViewLeavesLastSlot(t *testing.T) {
	requireGit(t)
	repo := newTestRepo(t)
	g := newGitRunner()
	g.timeout = 300 * time.Millisecond
	fillSlotsButOne(t, g.sem)
	call := gitCall{root: repo, heavy: true, noBackoff: true}
	view := withAuth(t.Context(), authInfo{Kind: authDevice, Role: roleView, DeviceID: "d1"})
	if _, _, err := g.output(view, call, "status", "--porcelain"); !errors.Is(err, errGitTimeout) {
		t.Errorf("view-only = %v", err)
	}
	if _, _, err := g.output(t.Context(), call, "status", "--porcelain"); err != nil {
		t.Errorf("full = %v", err)
	}
	if len(g.sem) != cap(g.sem)-1 {
		t.Errorf("slots held = %d", len(g.sem))
	}

	// Once another slot frees, the waiting view-only command runs.
	g.timeout = 5 * time.Second
	done := make(chan error, 1)
	go func() {
		_, _, err := g.output(view, call, "status", "--porcelain")
		done <- err
	}()
	time.Sleep(50 * time.Millisecond)
	<-g.sem
	select {
	case err := <-done:
		if err != nil {
			t.Errorf("view-only after a slot freed = %v", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("view-only never ran")
	}
}

// Every diff, blame, git status and commit or branch file list takes a read
// slot until its answer is written, as a content read does: many clients that
// never read their answers cannot pile them up in memory. A view-only client
// never takes the last; each read gives its slot back.
func TestFilesGitReadsViewLeaveLastReadSlot(t *testing.T) {
	requireGit(t)
	repo := newTestRepo(t)
	gitT(t, repo, "branch", "trunk")
	gitT(t, repo, "checkout", "-q", "-b", "feat")
	writeFile(t, filepath.Join(repo, "a.txt"), "one\ntwo\n")
	gitT(t, repo, "-c", "user.name=t", "-c", "user.email=t@t", "commit", "-q", "-am", "two")
	writeFile(t, filepath.Join(repo, "a.txt"), "one\ntwo\nthree\n")
	head := strings.TrimSpace(gitT(t, repo, "rev-parse", "HEAD"))
	mux := http.NewServeMux()
	f := registerFilesRoutes(mux, &filesFakeMux{dir: repo, files: true}, hostAllowlist{}, nil)
	paths := map[string]string{
		"diff":        "diff?path=a.txt",
		"branch diff": "branch/diff?base=trunk&path=a.txt",
		"commit diff": "commit/diff?path=a.txt&commit=" + head,
		"blame":       "blame?path=a.txt&hash=" + hashHex([]byte("one\ntwo\nthree\n")),
		"changes":     "changes",
		"branch":      "branch?base=trunk",
		"commit":      "commit",
	}
	get := func(view bool, p string) *httptest.ResponseRecorder {
		req := apiRequest("GET", "/api/mux/panes/0/files/"+p, "")
		if view {
			req = asView(req)
		}
		return serve(mux, req)
	}
	for name, p := range paths {
		if rec := get(true, p); rec.Code != http.StatusOK {
			t.Errorf("%s: view-only with free slots = %d %s", name, rec.Code, rec.Body)
		}
		if len(f.readSlots) != 0 {
			t.Errorf("%s: slots held after the answer = %d", name, len(f.readSlots))
		}
	}
	fillSlotsButOne(t, f.readSlots)
	for name, p := range paths {
		if rec := get(true, p); rec.Code != http.StatusTooManyRequests || decodeBody(t, rec)["code"] != "busy" {
			t.Errorf("%s: view-only = %d %s", name, rec.Code, rec.Body)
		}
		if rec := get(false, p); rec.Code != http.StatusOK {
			t.Errorf("%s: full = %d %s", name, rec.Code, rec.Body)
		}
		if len(f.readSlots) != cap(f.readSlots)-1 {
			t.Errorf("%s: slots held = %d", name, len(f.readSlots))
		}
	}
	f.readSlots <- struct{}{}
	for name, p := range paths {
		if rec := get(false, p); rec.Code != http.StatusTooManyRequests {
			t.Errorf("%s: full with no free slot = %d %s", name, rec.Code, rec.Body)
		}
	}
}
