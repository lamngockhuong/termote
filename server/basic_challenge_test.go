package main

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// Only a client that is no browser is asked for Basic credentials, on any
// path and method: a browser signs in with the form.
func TestBasicChallengeOnlyForNonBrowsers(t *testing.T) {
	for _, tc := range []struct {
		name string
		hdr  map[string]string
		want bool
	}{
		{"curl, wget", map[string]string{"User-Agent": "curl/8.23.0", "Accept": "*/*"}, true},
		{"no headers", nil, true},
		// Names a browser in its User-Agent, as PowerShell's -Credential
		// does, and waits for the challenge
		{"script with a browser's name", map[string]string{"User-Agent": "Mozilla/5.0 (Windows NT 10.0) PowerShell/7.5.0"}, true},
		{"browser over plain HTTP", map[string]string{"Accept-Language": "en-US,en;q=0.9", "Accept": "*/*"}, false},
		{"browser with an empty language", map[string]string{"Accept-Language": ""}, false},
		{"browser naming only its page", map[string]string{"Origin": "http://localhost:7680"}, false},
		{"browser over HTTPS", map[string]string{"Sec-Fetch-Mode": "no-cors"}, false},
	} {
		for _, target := range []string{"GET /api/mux/snapshot", "GET /api/none", "GET /assets/x.js", "GET /api/mux/stream", "HEAD /", "POST /x"} {
			for _, pass := range []string{"", "wrong"} {
				method, path, _ := strings.Cut(target, " ")
				req := httptest.NewRequest(method, path, nil)
				req.Host = "localhost:7680"
				for k, v := range tc.hdr {
					req.Header.Set(k, v)
				}
				if pass != "" {
					req.SetBasicAuth("admin", pass)
				}
				rec := serve(newTestHandler(t, &fakeMux{}), req)
				if rec.Code != http.StatusUnauthorized {
					t.Fatalf("%s: %s = %d, want 401", tc.name, target, rec.Code)
				}
				if got := rec.Header().Get("WWW-Authenticate") != ""; got != tc.want {
					t.Errorf("%s: %s with password %q: challenged %v, want %v", tc.name, target, pass, got, tc.want)
				}
			}
		}
	}
}

// What a client says it is changes only the challenge: credentials it sends
// are checked and counted the same, so no header buys a guess.
func TestBasicAuthCountsWhateverTheClientSays(t *testing.T) {
	for name, hdr := range map[string]map[string]string{
		"none":            nil,
		"Accept-Language": {"Accept-Language": "en"},
		"Origin":          {"Origin": "http://localhost:7680"},
		"foreign Origin":  {"Origin": "http://other.example"},
		"null Origin":     {"Origin": "null"},
		"Sec-Fetch":       {"Sec-Fetch-Mode": "no-cors", "Sec-Fetch-Site": "cross-site"},
	} {
		h := newTestHandler(t, &fakeMux{})
		try := func(pass string) int {
			req := httptest.NewRequest("GET", "/assets/none.js", nil)
			req.Host = "localhost:7680"
			for k, v := range hdr {
				req.Header.Set(k, v)
			}
			req.SetBasicAuth("admin", pass)
			return serve(h, req).Code
		}
		if got := try("secret"); got != http.StatusNotFound {
			t.Errorf("%s: right password = %d, want the 404 of a signed-in read", name, got)
		}
		for i := range authMaxFailures {
			if got := try("wrong"); got != http.StatusUnauthorized {
				t.Errorf("%s: wrong password %d = %d, want 401", name, i, got)
			}
		}
		if got := try("secret"); got != http.StatusTooManyRequests {
			t.Errorf("%s: after %d wrong passwords = %d, want 429", name, authMaxFailures, got)
		}
	}
}
