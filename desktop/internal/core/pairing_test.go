package core

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestCookieStoreKeepsAndExpires(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sub", "cookies.json")
	s := OpenCookieStore(path)
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	s.now = func() time.Time { return now }
	if err := s.Update(nil); err != nil || s.Header() != "" {
		t.Fatal("empty update")
	}
	err := s.Update([]*http.Cookie{
		{Name: "b", Value: "2", MaxAge: 60},
		{Name: "a", Value: "1"},
		{Name: "c", Value: "3", Expires: now.Add(time.Hour)},
		{Name: "old", Value: "x", Expires: now.Add(-time.Hour)},
		{Name: "bad name", Value: "x"},
	})
	if err != nil {
		t.Fatal(err)
	}
	if got := s.Header(); got != "a=1; b=2; c=3" {
		t.Fatalf("header %q", got)
	}
	if runtime.GOOS != "windows" {
		st, _ := os.Stat(path)
		dir, _ := os.Stat(filepath.Dir(path))
		if st.Mode().Perm() != 0o600 || dir.Mode().Perm() != 0o700 {
			t.Fatalf("modes %v %v", st.Mode(), dir.Mode())
		}
	}
	// b expires after its Max-Age.
	now = now.Add(2 * time.Minute)
	if got := s.Header(); got != "a=1; c=3" {
		t.Fatalf("after b expired %q", got)
	}
	// A past expiry or a negative Max-Age deletes.
	_ = s.Update([]*http.Cookie{{Name: "a", MaxAge: -1}, {Name: "c", Expires: now.Add(-time.Second)}})
	if got := s.Header(); got != "" {
		t.Fatalf("after deletes %q", got)
	}
	_ = s.Update([]*http.Cookie{{Name: "termote_dev", Value: "d"}})
	// It reads back what it wrote.
	r := OpenCookieStore(path)
	if got := r.Header(); got != "termote_dev=d" {
		t.Fatalf("read back %q", got)
	}
}

func TestCookieStoreBounds(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cookies.json")
	s := OpenCookieStore(path)
	var cs []*http.Cookie
	for i := range maxCookies + 4 {
		cs = append(cs, &http.Cookie{Name: "c" + string(rune('a'+i)), Value: "v"})
	}
	_ = s.Update(cs)
	if n := strings.Count(s.Header(), "="); n != maxCookies {
		t.Fatalf("kept %d", n)
	}
	// A kept one is still replaced when full.
	_ = s.Update([]*http.Cookie{{Name: "ca", Value: "new"}})
	if !strings.Contains(s.Header(), "ca=new") {
		t.Fatal("not replaced")
	}
	// A file with bad names and too many is read within bounds.
	var list []storedCookie
	for i := range maxCookies + 4 {
		list = append(list, storedCookie{Name: "n" + string(rune('a'+i)), Value: "v"})
	}
	list = append(list, storedCookie{Name: "bad;name", Value: "v"})
	b, _ := json.Marshal(list)
	_ = os.WriteFile(path, b, 0o600)
	if n := strings.Count(OpenCookieStore(path).Header(), "="); n != maxCookies {
		t.Fatalf("read %d", n)
	}
	_ = os.WriteFile(path, []byte("not json"), 0o600)
	if OpenCookieStore(path).Header() != "" {
		t.Fatal("bad file")
	}
}

func TestWritePrivateErrors(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "file")
	_ = os.WriteFile(file, nil, 0o600)
	if err := writePrivate(filepath.Join(file, "x", "y"), nil); err == nil {
		t.Fatal("dir under a file")
	}
	// A dir where the file goes cannot be replaced.
	target := filepath.Join(dir, "target")
	_ = os.Mkdir(target, 0o700)
	_ = os.WriteFile(filepath.Join(target, "keep"), nil, 0o600)
	if err := writePrivate(target, []byte("x")); err == nil {
		t.Fatal("rename over a dir")
	}
	if runtime.GOOS != "windows" && os.Getuid() != 0 {
		ro := filepath.Join(dir, "ro")
		_ = os.Mkdir(ro, 0o500)
		if err := writePrivate(filepath.Join(ro, "f"), nil); err == nil {
			t.Fatal("read-only dir")
		}
	}
}

func TestSignin(t *testing.T) {
	// The fake server (another process) refuses a code without the app's
	// device name, named after the computer.
	stubHostname(t, "studio.local", nil)
	t.Setenv(fakePairNameEnv, "Desktop (studio)")
	b := newFakeBackend(t, "serve")
	ctx := context.Background()
	for _, tc := range []struct {
		in   signinRequest
		want signinAnswer
	}{
		{signinRequest{Code: "WRONG"}, signinAnswer{Error: "wrong"}},
		{signinRequest{Code: "BUSY"}, signinAnswer{Error: "busy"}},
		{signinRequest{Code: "CONFLICT"}, signinAnswer{Error: "conflict"}},
		{signinRequest{Code: "NA"}, signinAnswer{Error: "unavailable"}},
		{signinRequest{Code: "ERR"}, signinAnswer{Error: "failed"}},
		{signinRequest{Username: "admin", Password: "bad"}, signinAnswer{Error: "wrong"}},
		{signinRequest{Code: "GOOD"}, signinAnswer{OK: true}},
		{signinRequest{Username: "admin", Password: "pw"}, signinAnswer{OK: true}},
	} {
		if got := b.signin(ctx, tc.in); got != tc.want {
			t.Errorf("%+v: got %+v", tc.in, got)
		}
	}
	if got := b.Cookies.Header(); got != "termote_dev=dev1; termote_session=s1" {
		t.Fatalf("cookies %q", got)
	}
	// An unreachable server.
	dead := NewBackend(NativeTarget(""), NewLink([]string{"/nonexistent/termote"}, nil), OpenCookieStore(filepath.Join(t.TempDir(), "c")))
	defer dead.Close()
	if got := dead.signin(ctx, signinRequest{Code: "GOOD"}); got.Error != "unreachable" {
		t.Fatalf("dead: %+v", got)
	}
	// A request that cannot be built.
	var nilCtx context.Context
	if got := b.signin(nilCtx, signinRequest{Code: "GOOD"}); got.Error != "failed" {
		t.Fatalf("nil ctx: %+v", got)
	}
	if _, err := b.GetJSON(nilCtx, "/api/echo", nil); err == nil {
		t.Fatal("GetJSON nil ctx")
	}
	if _, err := dead.GetJSON(ctx, "/api/echo", nil); err == nil {
		t.Fatal("GetJSON dead")
	}
	if code, err := b.GetJSON(ctx, "/api/nope", nil); err != nil || code != 404 {
		t.Fatalf("GetJSON 404: %d %v", code, err)
	}
}

func TestServeSignin(t *testing.T) {
	signedIn := 0
	p, h := newTestProxy(t, nil)
	p.OnSignedIn = func() { signedIn++ }
	post := func(body string) (int, signinAnswer, string) {
		w := do(h, http.MethodPost, "/desktop/signin", strings.NewReader(body), withToken())
		var a signinAnswer
		_ = json.Unmarshal(w.Body.Bytes(), &a)
		return w.Code, a, code(t, w)
	}
	if w := do(h, http.MethodGet, "/desktop/signin", nil, withToken()); w.Code != 405 {
		t.Fatalf("GET: %d", w.Code)
	}
	if st, _, c := post("{"); st != 400 || c != "bad_request" {
		t.Fatalf("bad json: %d", st)
	}
	if st, _, _ := post(`{}`); st != 400 {
		t.Fatalf("empty: %d", st)
	}
	if st, _, _ := post(`{"code":"` + strings.Repeat("x", maxSigninBody) + `"}`); st != 400 {
		t.Fatalf("too big: %d", st)
	}
	if _, a, _ := post(`{"code":"GOOD"}`); a.Error != "unreachable" {
		t.Fatalf("no backend: %+v", a)
	}
	p.SetBackend(newFakeBackend(t, "serve"))
	if _, a, _ := post(`{"code":"WRONG"}`); a.Error != "wrong" || signedIn != 0 {
		t.Fatalf("wrong: %+v", a)
	}
	if _, a, _ := post(`{"code":"GOOD","name":"Laptop"}`); !a.OK || signedIn != 1 {
		t.Fatalf("good: %+v %d", a, signedIn)
	}
	p.OnSignedIn = nil
	if _, a, _ := post(`{"username":"admin","password":"pw"}`); !a.OK {
		t.Fatalf("password: %+v", a)
	}
}

// Automatic pairing from the sign-in screen: on a target's first run when
// the page mounts, then only on the user's press; every success is kept.
func TestServeSigninAuto(t *testing.T) {
	p, h := newTestProxy(t, nil)
	signedIn := 0
	p.OnSignedIn = func() { signedIn++ }
	post := func(body string) (int, signinAnswer) {
		w := do(h, http.MethodPost, "/desktop/signin", strings.NewReader(body), withToken())
		var a signinAnswer
		_ = json.Unmarshal(w.Body.Bytes(), &a)
		return w.Code, a
	}
	for _, body := range []string{`{"auto":true,"code":"X"}`, `{"auto":true,"username":"admin"}`, `{"user":true,"code":"X"}`, `{"user":true}`} {
		if st, _ := post(body); st != 400 {
			t.Fatalf("%s: %d", body, st)
		}
	}
	if _, a := post(`{"auto":true}`); a.Error != "unreachable" {
		t.Fatalf("no backend: %+v", a)
	}
	b := newFakeBackend(t, "serve")
	p.SetBackend(b)
	if _, a := post(`{"auto":true}`); a.Error != "failed" {
		t.Fatalf("no pairer: %+v", a)
	}
	f := &fakeRunner{on: func([]string) ([]byte, error) { return pairAnswer(goodCode, "full", "native"), nil }}
	p.AutoPair = NewAutoPairer(f.run)
	p.AutoPair.gap, p.AutoPair.try = 0, 0
	dir := t.TempDir()
	p.Settings = NewSettingsStore(dir)
	if st, a := post(`{"auto":true}`); st != 200 || !a.OK || signedIn != 1 || !p.Settings.SignedIn(b.Target) {
		t.Fatalf("first run: %d %+v %d", st, a, signedIn)
	}
	// Still signed in (the screen opened while the app paired itself
	// again): OK at once, for a mount and a press, minting nothing.
	for _, body := range []string{`{"auto":true}`, `{"auto":true,"user":true}`} {
		if _, a := post(body); !a.OK || f.runs.Load() != 1 {
			t.Fatalf("still signed in, %s: %+v %d", body, a, f.runs.Load())
		}
	}
	signedIn = 1
	// Signed out: a mount no longer pairs, the user's press does.
	signOut := func() {
		t.Helper()
		if err := b.Cookies.Update([]*http.Cookie{{Name: "termote_dev", MaxAge: -1}}); err != nil || b.Cookies.Header() != "" {
			t.Fatalf("sign-out: %v %q", err, b.Cookies.Header())
		}
	}
	signOut()
	if _, a := post(`{"auto":true}`); a.Error != "auto_signed_out" || a.Target != "This computer" || f.runs.Load() != 1 {
		t.Fatalf("after a sign-out: %+v", a)
	}
	if _, a := post(`{"auto":true,"user":true}`); !a.OK || f.runs.Load() != 2 || signedIn != 2 {
		t.Fatalf("the user's press: %+v", a)
	}
	// A manual sign-in is kept too; a store that cannot write is logged.
	p2, h2 := newTestProxy(t, newFakeBackend(t, "serve"))
	p2.Settings = NewSettingsStore(filepath.Join(dir, "settings.json", "x"))
	w := do(h2, http.MethodPost, "/desktop/signin", strings.NewReader(`{"code":"GOOD"}`), withToken())
	if !strings.Contains(w.Body.String(), `"ok":true`) {
		t.Fatalf("manual: %s", w.Body)
	}
}

func TestSettingsStore(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "cfg")
	s := NewSettingsStore(dir)
	local, wsl := NativeTarget(""), WSLTarget("Ubuntu")
	if s.SignedIn(local) || s.Load().Target != "" {
		t.Fatal("fresh")
	}
	if err := s.SetTarget(wsl.ID); err != nil {
		t.Fatal(err)
	}
	if err := s.MarkSignedIn(wsl); err != nil || s.MarkSignedIn(wsl) != nil {
		t.Fatal(err)
	}
	if got := s.Load(); got.Target != wsl.ID || !slices.Equal(got.SignedIn, []string{wsl.ID}) {
		t.Fatalf("%+v", got)
	}
	// Choosing a target keeps what was signed in to.
	_ = s.SetTarget(local.ID)
	if !s.SignedIn(wsl) || s.SignedIn(local) {
		t.Fatal("kept")
	}
	// A cookie file of an earlier version counts as signed in; a sign-in
	// still keeps it in the settings (the cookie file may go).
	_ = os.WriteFile(CookiePath(dir, local), []byte("[]"), 0o600)
	if !s.SignedIn(local) {
		t.Fatal("cookie file")
	}
	if err := s.MarkSignedIn(local); err != nil || !slices.Equal(s.Load().SignedIn, []string{wsl.ID, local.ID}) {
		t.Fatalf("kept with a cookie file: %v %+v", err, s.Load())
	}
}

// The sign-in screen that opens while the app pairs itself again (after a
// new password) waits for that attempt, then goes on signed in, without a
// code of its own.
func TestServeSigninWaitsForPairAgain(t *testing.T) {
	b := newFakeBackend(t, "serve")
	p, h := newTestProxy(t, b)
	p.Settings = NewSettingsStore(t.TempDir())
	if err := p.Settings.MarkSignedIn(b.Target); err != nil {
		t.Fatal(err)
	}
	release := make(chan struct{})
	started := make(chan struct{}, 4)
	f := &fakeRunner{on: func([]string) ([]byte, error) {
		started <- struct{}{}
		<-release
		return pairAnswer(goodCode, "full", "native"), nil
	}}
	p.AutoPair = NewAutoPairer(f.run)
	again := make(chan bool, 1)
	go func() {
		ok, _ := PairAgain(context.Background(), p.AutoPair, b)
		again <- ok
	}()
	<-started
	answer := make(chan string, 1)
	go func() {
		w := do(h, http.MethodPost, "/desktop/signin", strings.NewReader(`{"auto":true}`), withToken())
		answer <- w.Body.String()
	}()
	select {
	case got := <-answer:
		t.Fatalf("answered before the attempt ended: %s", got)
	case <-time.After(50 * time.Millisecond):
	}
	close(release)
	if got := <-answer; !strings.Contains(got, `"ok":true`) {
		t.Fatalf("mount: %s", got)
	}
	if !<-again || f.runs.Load() != 1 {
		t.Fatalf("pair again: runs %d", f.runs.Load())
	}
}
