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
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/hashicorp/yamux"
)

// The app signs in to its target as a paired full device (termote pair
// --role full) or with the password, through the server's own /pair and
// /login: the PWA's sign-in screen (desktop mode) posts the code or the
// password to /desktop/signin, the app's Go side posts the form to the
// server and keeps the cookie the answer sets, in a 0600 file of its own.
// The webview never holds it: the proxy strips every cookie the page sends
// and every Set-Cookie the server answers, and attaches the kept ones.

// serverHost is the Host of every request to the server; the server takes it
// on the desktop socket only (desktopSocketHost in server/desktop_socket.go).
const serverHost = "termote.desktop"

// serverOrigin is what a page of the server's own sends as Origin, so the
// server's writeGuard and crossSiteRejection take the app's requests.
const serverOrigin = "http://" + serverHost

// cookieNameRe is a cookie name the store keeps; the server sets termote_*.
var cookieNameRe = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,64}$`)

// maxCookies bounds the cookies kept for one target.
const maxCookies = 16

type storedCookie struct {
	Name    string    `json:"name"`
	Value   string    `json:"value"`
	Expires time.Time `json:"expires,omitzero"`
}

// CookieStore keeps the cookies the server set for the app, in path (0600),
// written again on each change.
type CookieStore struct {
	mu      sync.Mutex
	path    string
	cookies map[string]storedCookie
	now     func() time.Time
}

// OpenCookieStore reads the cookies kept in path; a missing or unreadable
// file is an empty store (the app pairs again).
func OpenCookieStore(path string) *CookieStore {
	s := &CookieStore{path: path, cookies: map[string]storedCookie{}, now: time.Now}
	b, err := os.ReadFile(path)
	if err != nil {
		return s
	}
	var list []storedCookie
	if json.Unmarshal(b, &list) != nil {
		return s
	}
	for _, c := range list {
		if cookieNameRe.MatchString(c.Name) && len(s.cookies) < maxCookies {
			s.cookies[c.Name] = c
		}
	}
	return s
}

// Header is the Cookie header of the live cookies, "" without one.
func (s *CookieStore) Header() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()
	names := make([]string, 0, len(s.cookies))
	for name, c := range s.cookies {
		if c.Expires.IsZero() || c.Expires.After(now) {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	parts := make([]string, 0, len(names))
	for _, name := range names {
		parts = append(parts, name+"="+s.cookies[name].Value)
	}
	return strings.Join(parts, "; ")
}

// Update takes the cookies of a server answer: a cookie with a past expiry
// or a negative Max-Age is dropped, any other one kept or replaced.
func (s *CookieStore) Update(cs []*http.Cookie) error {
	if len(cs) == 0 {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()
	for _, c := range cs {
		if !cookieNameRe.MatchString(c.Name) {
			continue
		}
		var exp time.Time
		switch {
		case c.MaxAge < 0:
			delete(s.cookies, c.Name)
			continue
		case c.MaxAge > 0:
			exp = now.Add(time.Duration(c.MaxAge) * time.Second)
		case !c.Expires.IsZero():
			if !c.Expires.After(now) {
				delete(s.cookies, c.Name)
				continue
			}
			exp = c.Expires
		}
		if _, ok := s.cookies[c.Name]; !ok && len(s.cookies) >= maxCookies {
			continue
		}
		s.cookies[c.Name] = storedCookie{Name: c.Name, Value: c.Value, Expires: exp}
	}
	return s.save()
}

// save writes the store through a temp file and a rename, 0600 in a 0700
// dir. Called with s.mu held.
func (s *CookieStore) save() error {
	list := make([]storedCookie, 0, len(s.cookies))
	for _, c := range s.cookies {
		list = append(list, c)
	}
	sort.Slice(list, func(i, j int) bool { return list[i].Name < list[j].Name })
	b, _ := json.Marshal(list) // plain strings and times: it cannot fail
	return writePrivate(s.path, b)
}

// writePrivate writes b to path, readable by this user only, through a temp
// file and a rename, so a crash never leaves half a file.
func writePrivate(path string, b []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".tmp-*")
	if err != nil {
		return err
	}
	tmp := f.Name()
	defer os.Remove(tmp)
	if err := f.Chmod(0o600); err != nil {
		f.Close()
		return err
	}
	if _, err := f.Write(b); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// Backend is how the app reaches one target: its link, the cookies the
// server set for the app there, and HTTP over the link.
type Backend struct {
	Target    Target
	Link      *Link
	Cookies   *CookieStore
	transport *http.Transport
	client    *http.Client
	// snapMu guards snapCall, the read of the snapshot in flight
	// (readTargetSnapshot).
	snapMu   sync.Mutex
	snapCall *snapFlight
}

// NewBackend returns the backend of target, reached through link.
func NewBackend(target Target, link *Link, cookies *CookieStore) *Backend {
	tr := &http.Transport{
		DialContext:         link.DialContext,
		MaxIdleConnsPerHost: 16,
		IdleConnTimeout:     90 * time.Second,
		// The page's Accept-Encoding goes through, and so does the
		// server's encoding: the webview decodes it.
		DisableCompression: true,
	}
	return &Backend{
		Target:    target,
		Link:      link,
		Cookies:   cookies,
		transport: tr,
		client: &http.Client{
			Transport: tr,
			// A redirect is the answer: the pair and login forms redirect
			// once signed in.
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
	}
}

// Close ends the link; the backend is not used again.
func (b *Backend) Close() {
	b.Link.Close()
	b.transport.CloseIdleConnections()
}

// setServerHeaders makes h what a page of the server's own sends: the
// app's cookies and none of the page's, the same-origin values the
// server's guards take, no referrer.
func (b *Backend) setServerHeaders(h http.Header, write bool) {
	h.Del("Cookie")
	if c := b.Cookies.Header(); c != "" {
		h.Set("Cookie", c)
	}
	if write || h.Get("Origin") != "" {
		h.Set("Origin", serverOrigin)
	}
	h.Set("Sec-Fetch-Site", "same-origin")
	h.Del("Referer")
}

// request is a request to the server at path (with its query), with the
// app's cookies.
func (b *Backend) request(ctx context.Context, method, path string, body io.Reader) (*http.Request, error) {
	req, err := http.NewRequestWithContext(ctx, method, serverOrigin+path, body)
	if err != nil {
		return nil, err
	}
	b.setServerHeaders(req.Header, method != http.MethodGet && method != http.MethodHead)
	return req, nil
}

// do sends req and keeps the cookies its answer sets.
func (b *Backend) do(req *http.Request) (*http.Response, error) {
	res, err := b.client.Do(req)
	if err != nil {
		return nil, err
	}
	_ = b.Cookies.Update(res.Cookies())
	return res, nil
}

// Check starts the link when it is not running and reports why the server
// cannot be reached. A link that runs already says nothing about the server:
// desktop-link dials it for each stream and outlives it. So the server is
// asked, and when nothing answers the link starts again, which reports the
// server as any start does.
func (b *Backend) Check(ctx context.Context) error {
	used := b.Link.current()
	if err := b.Link.Check(ctx); err != nil || used == nil {
		return err
	}
	req, err := b.request(ctx, http.MethodGet, "/api/mux/health", nil)
	if err != nil {
		return err
	}
	res, err := b.do(req)
	if err == nil {
		// Any answer is the server's.
		res.Body.Close()
		return nil
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	// Not one another check, or an update, started meanwhile.
	b.Link.restartIf(func(s *yamux.Session) bool { return s == used })
	// It may have waited for another start.
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return b.Link.Check(ctx)
}

// GetJSON reads the server's JSON answer at path into v.
func (b *Backend) GetJSON(ctx context.Context, path string, v any) (int, error) {
	return b.GetJSONMax(ctx, path, v, 32<<20)
}

// GetJSONMax is GetJSON reading at most max bytes of the answer: a longer
// one fails to decode.
func (b *Backend) GetJSONMax(ctx context.Context, path string, v any, max int64) (int, error) {
	req, err := b.request(ctx, http.MethodGet, path, nil)
	if err != nil {
		return 0, err
	}
	res, err := b.do(req)
	if err != nil {
		return 0, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return res.StatusCode, nil
	}
	return res.StatusCode, json.NewDecoder(io.LimitReader(res.Body, max)).Decode(v)
}

// PostJSON posts body as JSON to path, as a page of the server's own does:
// the status, and the code of an error's JSON body ("" when it has none).
// GetJSON drops the body of an answer other than 200; a write's refusal
// says why in its code.
func (b *Backend) PostJSON(ctx context.Context, path string, body any) (status int, code string, err error) {
	data, err := json.Marshal(body)
	if err != nil {
		return 0, "", err
	}
	req, err := b.request(ctx, http.MethodPost, path, bytes.NewReader(data))
	if err != nil {
		return 0, "", err
	}
	req.Header.Set("Content-Type", "application/json")
	res, err := b.do(req)
	if err != nil {
		return 0, "", err
	}
	defer res.Body.Close()
	if res.StatusCode >= 300 {
		var e struct {
			Code string `json:"code"`
		}
		_ = json.NewDecoder(io.LimitReader(res.Body, 64<<10)).Decode(&e)
		code = e.Code
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(res.Body, 64<<10))
	return res.StatusCode, code, nil
}

// signinRequest is what the PWA's sign-in screen posts: a pairing code, a
// username and password, or auto (pair automatically; user marks a press
// of the user's).
type signinRequest struct {
	Code     string `json:"code"`
	Name     string `json:"name"`
	Username string `json:"username"`
	Password string `json:"password"`
	Auto     bool   `json:"auto"`
	User     bool   `json:"user"`
}

// signinAnswer: ok, or why not (wrong, busy, conflict, unavailable,
// unreachable, failed, and the auto_* reasons of automatic pairing), with
// the CLI's refusal for auto_refused, and the target's name for a failed
// automatic attempt.
type signinAnswer struct {
	OK      bool   `json:"ok"`
	Error   string `json:"error,omitempty"`
	Message string `json:"message,omitempty"`
	Target  string `json:"target,omitempty"`
}

// maxSigninBody bounds the sign-in request (the server's maxLoginBody).
const maxSigninBody = 4 << 10

// signin posts the pairing code or the password to the server's form and
// keeps the cookie it sets. The password never goes to a log.
func (b *Backend) signin(ctx context.Context, in signinRequest) signinAnswer {
	form := url.Values{}
	path := "/login"
	if in.Code != "" {
		path = "/pair"
		form.Set("code", in.Code)
		// The server keeps this name only when the code has none: the
		// manual hint's command names no device, so a typed code names it
		// as automatic pairing does.
		name := in.Name
		if name == "" {
			name = appDeviceName()
		}
		form.Set("name", name)
	} else {
		form.Set("username", in.Username)
		form.Set("password", in.Password)
		form.Set("next", "/")
	}
	req, err := b.request(ctx, http.MethodPost, path, strings.NewReader(form.Encode()))
	if err != nil {
		return signinAnswer{Error: "failed"}
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	res, err := b.do(req)
	if err != nil {
		return signinAnswer{Error: "unreachable"}
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(res.Body, 1<<20))
	res.Body.Close()
	switch res.StatusCode {
	case http.StatusSeeOther, http.StatusFound:
		return signinAnswer{OK: true}
	case http.StatusUnauthorized:
		return signinAnswer{Error: "wrong"}
	case http.StatusTooManyRequests:
		return signinAnswer{Error: "busy"}
	case http.StatusConflict:
		return signinAnswer{Error: "conflict"}
	case http.StatusNotImplemented:
		return signinAnswer{Error: "unavailable"}
	}
	return signinAnswer{Error: "failed"}
}

// serveSignin answers POST /desktop/signin.
func (p *Proxy) serveSignin(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	var in signinRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxSigninBody)).Decode(&in); err != nil {
		writeJSONError(w, http.StatusBadRequest, "bad request")
		return
	}
	manual := in.Code != "" || in.Username != ""
	if in.Auto == manual || in.User && !in.Auto {
		writeJSONError(w, http.StatusBadRequest, "bad request")
		return
	}
	b := p.backend()
	if b == nil {
		writeJSON(w, signinAnswer{Error: "unreachable"})
		return
	}
	var ans signinAnswer
	if in.Auto {
		ans = p.autoSignin(r, b, in.User)
		if !ans.OK {
			ans.Target = b.Target.Label
		}
	} else {
		ans = b.signin(r.Context(), in)
	}
	if ans.OK {
		if p.Settings != nil {
			if err := p.Settings.MarkSignedIn(b.Target); err != nil {
				log.Printf("cannot keep that the app signed in: %v", ErrKind(err))
			}
		}
		if p.OnSignedIn != nil {
			p.OnSignedIn()
		}
	}
	writeJSON(w, ans)
}

// autoSignin pairs the app automatically: on a target it never signed in
// to, or when the user asked (user). Once it signed in there, a page that
// shows the sign-in screen again gets auto_signed_out: a sign-out or a
// revoke keeps its effect until the user presses "Pair automatically".
//
// The app may be signed in already: the page came to the sign-in screen
// while the app was pairing itself again (a new password restarts Termote
// and signs every device out, then the app pairs again). It waits for an
// attempt in flight, and when the app's cookie is a full session it answers
// OK without minting a code: the server refuses to pair a browser that is
// signed in (409, as for a full device list).
func (p *Proxy) autoSignin(r *http.Request, b *Backend, user bool) signinAnswer {
	if p.AutoPair == nil {
		return signinAnswer{Error: "failed"}
	}
	p.AutoPair.waitCall(r.Context(), b)
	if SessionFull(r.Context(), b) == nil {
		return signinAnswer{OK: true}
	}
	if !user && p.Settings != nil && p.Settings.SignedIn(b.Target) {
		return signinAnswer{Error: "auto_signed_out"}
	}
	return p.AutoPair.Pair(r.Context(), b, user)
}

// errNoBackend: no target is chosen yet.
var errNoBackend = errors.New("no target")
