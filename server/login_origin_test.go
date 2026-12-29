package main

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

// postFormFrom posts form to path with the Origin and Sec-Fetch-Site a
// browser sent ("" sends none).
func postFormFrom(h http.Handler, path string, form url.Values, origin, site string) *httptest.ResponseRecorder {
	req := httptest.NewRequest("POST", path, strings.NewReader(form.Encode()))
	req.Host = "localhost:7680"
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	if origin != "" {
		req.Header.Set("Origin", origin)
	}
	if site != "" {
		req.Header.Set("Sec-Fetch-Site", site)
	}
	return serve(h, req)
}

// checkFormHeaders fails unless rec is a page whose form a browser posts
// with its real Origin, and that no cache keeps.
func checkFormHeaders(t *testing.T, name string, rec *httptest.ResponseRecorder) {
	t.Helper()
	if got := rec.Header().Values("Referrer-Policy"); len(got) != 1 || got[0] != "same-origin" {
		t.Errorf("%s (%d): Referrer-Policy = %q, want same-origin", name, rec.Code, got)
	}
	if got := rec.Header().Get("Cache-Control"); got != "no-store" {
		t.Errorf("%s (%d): Cache-Control = %q, want no-store", name, rec.Code, got)
	}
}

// A form POST whose page is not known (Origin null, no Sec-Fetch-Site) is no
// sign-in attempt: the form comes back with why, the password unchecked and
// nothing counted.
func TestLoginPostUnknownPageIsNotCounted(t *testing.T) {
	h := newTestHandler(t, &fakeMux{})
	form := func(password string) url.Values {
		return url.Values{"username": {"admin"}, "password": {password}, "next": {"/?view=chat"}}
	}
	for i := range authMaxFailures + 1 {
		// The right password too: it is not checked
		rec := postFormFrom(h, loginPath, form([]string{"wrong", "secret"}[i%2]), "null", "")
		body := rec.Body.String()
		if rec.Code != http.StatusForbidden || sessionCookieOf(rec) != nil {
			t.Fatalf("POST %d = %d, want 403 and no cookie", i, rec.Code)
		}
		for _, want := range []string{unknownPageMsg, `name="next" value="/?view=chat"`, `name="username" value="admin"`} {
			if !strings.Contains(body, want) {
				t.Errorf("POST %d: no %q in the form", i, want)
			}
		}
		if strings.Contains(body, "secret") {
			t.Errorf("POST %d: the form holds the password", i)
		}
		checkFormHeaders(t, "unknown page", rec)
	}
	if rec := postFormFrom(h, loginPath, form("secret"), "http://localhost:7680", ""); rec.Code != http.StatusSeeOther {
		t.Errorf("the form's own POST = %d, want 303", rec.Code)
	}
	// Sec-Fetch-Site says which page it was, whatever the Origin
	if rec := postFormFrom(h, loginPath, form("secret"), "null", "same-origin"); rec.Code != http.StatusSeeOther {
		t.Errorf("Origin null from this site = %d, want 303", rec.Code)
	}
	if rec := postFormFrom(h, loginPath, form("secret"), "null", "cross-site"); rec.Code != http.StatusForbidden || strings.Contains(rec.Body.String(), "<form") {
		t.Errorf("Origin null from another site = %d, want 403 without a form", rec.Code)
	}
}

// The pairing form the same: no code is redeemed, nothing is counted.
func TestPairPostUnknownPageIsNotCounted(t *testing.T) {
	h, _, _, _ := newDeviceServer(t)
	code := makePairCode(t, h, `{"role":"view"}`)["code"].(string)
	for i := range authMaxFailures + 1 {
		rec := postFormFrom(h, pairPath, url.Values{"code": {[]string{"AAAAA-AAAAA", code}[i%2]}, "name": {"Phone"}}, "null", "")
		body := rec.Body.String()
		if rec.Code != http.StatusForbidden || len(rec.Result().Cookies()) != 0 {
			t.Fatalf("POST %d = %d, want 403 and no cookie", i, rec.Code)
		}
		if !strings.Contains(body, unknownPageMsg) || !strings.Contains(body, `name="name" value="Phone"`) {
			t.Errorf("POST %d: body = %q", i, body)
		}
		checkFormHeaders(t, "unknown page", rec)
	}
	if rec := postFormFrom(h, pairPath, url.Values{"code": {code}}, "http://localhost:7680", ""); rec.Code != http.StatusSeeOther || len(rec.Result().Cookies()) == 0 {
		t.Errorf("the form's own POST = %d, want 303 and a cookie", rec.Code)
	}
}

// Every page that draws one of the forms has its headers, whatever its
// address and status.
func TestSignInFormPagesHeaders(t *testing.T) {
	h, _, _, _ := newDeviceServer(t)
	for path, want := range map[string]int{
		"/":                       http.StatusUnauthorized,
		"/some/route":             http.StatusUnauthorized,
		"/assets/gone.js":         http.StatusUnauthorized,
		loginPath:                 http.StatusOK,
		loginPath + "?next=/pair": http.StatusOK,
		loginLinkPath:             http.StatusUnauthorized,
		pairPath:                  http.StatusOK,
	} {
		req := httptest.NewRequest("GET", path, nil)
		req.Host = "localhost:7680"
		req.Header.Set("Accept", "text/html")
		rec := serve(h, req)
		if rec.Code != want || !strings.Contains(rec.Body.String(), `<form method="post"`) {
			t.Errorf("GET %s = %d, want %d and a form", path, rec.Code, want)
		}
		checkFormHeaders(t, "GET "+path, rec)
	}
	wrong := url.Values{"username": {"admin"}, "password": {"wrong"}}
	for i := range authMaxFailures + 1 {
		rec := postFormFrom(h, loginPath, wrong, "http://localhost:7680", "")
		if want := []int{http.StatusUnauthorized, http.StatusTooManyRequests}[i/authMaxFailures]; rec.Code != want {
			t.Errorf("wrong password %d = %d, want %d", i, rec.Code, want)
		}
		checkFormHeaders(t, "wrong password", rec)
	}
}
