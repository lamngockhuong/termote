package main

import (
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// A listener of another user on the port (::1 beside the server on
// 127.0.0.1) would receive the token the browser posts: no file is written,
// and the plain link opens with the reason.
func TestURLOpenRefusesForeignListener(t *testing.T) {
	tc := newTestCLI(t, "linux")
	tc.env["XDG_STATE_HOME"] = t.TempDir()
	tc.saveConfig(savedConfig{Port: 7680, PasswordHash: testHash("secret")})
	tc.runner.paths["xdg-open"] = true
	old := listenerOwnerOf
	listenerOwnerOf = func(int) listenerOwner { return listenerOtherOwner }
	t.Cleanup(func() { listenerOwnerOf = old })
	called := false
	oldDial := dialLocalServer
	dialLocalServer = func(string, int) (net.Conn, error) { called = true; return nil, os.ErrNotExist }
	t.Cleanup(func() { dialLocalServer = oldDial })

	info := linkInfo{report: statusReport{Port: 7680, Auth: true}, url: "http://localhost:7680/"}
	unsigned, err := tc.openApp(info)
	if err != nil || unsigned != untrustedListenerMsg || !tc.runner.called("xdg-open http://localhost:7680/") {
		t.Fatalf("foreign listener: %q %v %v", unsigned, err, tc.runner.calls)
	}
	if called {
		t.Error("a token was asked for")
	}
	if entries, _ := os.ReadDir(tc.localSocketDir()); len(entries) != 0 {
		t.Errorf("files written: %v", entries)
	}
}

// A signed-in browser coming back to /login/link (Back from the app) goes to
// the app, not to an "expired" sign-in form.
func TestLoginLinkGetWithSession(t *testing.T) {
	h, _ := newSigninServer(t, false)
	c := signIn(t, h, "Browser")
	req := httptest.NewRequest("GET", loginLinkPath, nil)
	req.Host = "localhost:7680"
	req.AddCookie(c)
	if rec := serve(h, req); rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/" {
		t.Errorf("GET with a session: %d %q", rec.Code, rec.Header().Get("Location"))
	}
}

// Both pages a sign-in link goes through go on by themselves, in the sign-in
// page's look, with a way out that is there from the start, hidden until late.
func TestLoginLinkPagesGoOn(t *testing.T) {
	h, _ := newSigninServer(t, false)
	rec := postLink(h, url.Values{"t": {newLink(t, h)}, "hash": {"#/s/a/b"}}, nil)
	done := rec.Body.String()
	for k, want := range map[string]string{
		"Content-Type": "text/html; charset=utf-8", "Cache-Control": "no-store", "Location": "",
		"Referrer-Policy": "no-referrer", "X-Frame-Options": "DENY", "X-Content-Type-Options": "nosniff",
	} {
		if got := rec.Header().Get(k); got != want {
			t.Errorf("%s is %q", k, got)
		}
	}
	if csp := rec.Header().Get("Content-Security-Policy"); !strings.Contains(csp, "script-src 'self'") || strings.Contains(csp, "script-src 'self' 'unsafe-inline'") {
		t.Errorf("policy %q", csp)
	}
	var b strings.Builder
	if err := loginFilePage.Execute(&b, struct{ Action, Token, Hash string }{"http://127.0.0.1:1/login/link", `ab"><b>`, "#/s/a/b"}); err != nil {
		t.Fatal(err)
	}
	file := b.String()
	for name, c := range map[string]struct {
		page string
		want []string
	}{
		"done": {done, []string{
			`<meta http-equiv="refresh" content="0;url=/#/s/a/b">`, "<p>Signed in. Opening Termote...</p>",
			`<a class="late" href="/#/s/a/b">Continue</a>`,
		}},
		"file": {file, []string{
			`<meta name="referrer" content="no-referrer">`, "<p>Signing in to Termote...</p>",
			`<form method="post" action="http://127.0.0.1:1/login/link">`,
			`<input type="hidden" name="t" value="ab&#34;&gt;&lt;b&gt;">`,
			`<input type="hidden" name="hash" value="#/s/a/b">`,
			`<button class="late" type="submit">Continue</button>`,
			"<script>document.forms[0].submit()</script>",
		}},
	} {
		for _, want := range append(c.want, goingOnStyle) {
			if !strings.Contains(c.page, want) {
				t.Errorf("%s: no %s in %s", name, want, c.page)
			}
		}
	}
	// The file holds a token: every address in it is inline or its own form's.
	for _, m := range regexp.MustCompile(`(?:src|href|action|url)\s*[=(]\s*["']?([^"'\s)>]+)`).FindAllStringSubmatch(file, -1) {
		if !strings.HasPrefix(m[1], "data:") && !strings.HasPrefix(m[1], "#") && m[1] != "http://127.0.0.1:1/login/link" {
			t.Errorf("the file names %s", m[1])
		}
	}
	if strings.Contains(file, "@import") || strings.Count(file, "<script") != 1 {
		t.Error("the file loads something, or has another script")
	}
	// Hidden by visibility, which keeps the space and takes the way out from
	// the keyboard and screen readers, and shown by an animation that the
	// reduced-motion rule, the blink's alone, does not stop.
	if !strings.Contains(goingOnStyle, "visibility: hidden; animation: late 0s 5s forwards;") ||
		!strings.Contains(goingOnStyle, "@keyframes late { to { visibility: visible; } }") ||
		strings.Count(goingOnStyle, "prefers-reduced-motion") != 1 {
		t.Error("the way out is not hidden first, or not shown later")
	}
}

// The E2E spec writes the CLI's file by hand: it must post the same fields
// as the file the CLI writes, or it would pass while the CLI fails.
func TestLoginFileFieldsMatchE2E(t *testing.T) {
	var b strings.Builder
	loginFilePage.Execute(&b, struct{ Action, Token, Hash string }{"http://localhost:1/login/link", "ab", "#/s/a/b"})
	spec, err := os.ReadFile("../pwa/e2e/login-link.spec.ts")
	if err != nil {
		t.Skipf("no E2E spec here: %v", err)
	}
	re := regexp.MustCompile(`<(form|input)[^>]*>`)
	tags := func(s string) []string {
		var out []string
		for _, m := range re.FindAllString(s, -1) {
			m = regexp.MustCompile(`(value|action)="[^"]*"`).ReplaceAllString(m, `$1=""`)
			out = append(out, m)
		}
		slices.Sort(out)
		return out
	}
	if got, want := tags(string(spec)), tags(b.String()); !slices.Equal(got, want) {
		t.Errorf("E2E form %v, CLI file %v", got, want)
	}
}
