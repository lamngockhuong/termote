package core

import (
	"crypto/sha256"
	"encoding/base64"
	"net/http"
	"strings"
	"testing"
	"testing/fstest"
)

func hashOf(s string) string {
	sum := sha256.Sum256([]byte(s))
	return "'sha256-" + base64.StdEncoding.EncodeToString(sum[:]) + "'"
}

func TestPolicies(t *testing.T) {
	files := fstest.MapFS{
		"index.html":                    {Data: []byte("<script>a()\r\nb()</script><script src=x></script><script>c()</script>")},
		"assets/mermaid-sandbox-1.html": {Data: []byte("<script>draw()</script>")},
		"assets/mermaid-sandbox-2.html": {Data: []byte("<p>no script</p>")},
		"assets/other.html":             {Data: []byte("<script>x()</script>")},
	}
	p := NewPolicies(files, "wails://localhost")
	h := http.Header{}
	p.Apply(h, "/index.html")
	app := h.Get("Content-Security-Policy")
	for _, want := range []string{
		"script-src 'self' " + hashOf("a()\nb()") + " " + hashOf("c()"),
		"connect-src 'self'",
		"frame-src wails://localhost/assets/mermaid-sandbox-1.html wails://localhost/assets/mermaid-sandbox-2.html wails://localhost/desktop/html-frame;",
		"manifest-src 'none'",
		"frame-ancestors 'none'",
	} {
		if !strings.Contains(app, want) {
			t.Errorf("app policy lacks %q: %s", want, app)
		}
	}
	if h.Get("X-Frame-Options") != "DENY" || h.Get("Referrer-Policy") != "no-referrer" || h.Get("Cross-Origin-Opener-Policy") != "same-origin" ||
		h.Get("Cross-Origin-Resource-Policy") != "same-origin" || h.Get("X-Content-Type-Options") != "nosniff" || h.Get("Permissions-Policy") != permissionsPolicy {
		t.Fatalf("headers %v", h)
	}
	h = http.Header{}
	p.Apply(h, "/assets/mermaid-sandbox-1.html")
	if got := h.Get("Content-Security-Policy"); !strings.Contains(got, "script-src "+hashOf("draw()")+";") ||
		!strings.Contains(got, "sandbox allow-scripts") || h.Get("X-Frame-Options") != "SAMEORIGIN" {
		t.Fatalf("sandbox %v", h)
	}
	h = http.Header{}
	p.Apply(h, "/assets/mermaid-sandbox-2.html")
	if got := h.Get("Content-Security-Policy"); !strings.Contains(got, "script-src 'none'") {
		t.Fatal(got)
	}
	// Without files: no hash, and of the frames the HTML preview's only.
	empty := NewPolicies(fstest.MapFS{}, "wails://localhost")
	h = http.Header{}
	empty.Apply(h, "/")
	if got := h.Get("Content-Security-Policy"); !strings.Contains(got, "script-src 'self';") || !strings.Contains(got, "frame-src wails://localhost/desktop/html-frame;") {
		t.Fatal(got)
	}
}
