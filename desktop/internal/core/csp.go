package core

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"io/fs"
	"net/http"
	"regexp"
	"sort"
	"strings"
)

// The app serves the PWA's files itself, so it sets the two policies the
// server sets on them (server/security_headers.go): the app page's, and the
// Mermaid sandbox page's with its framing headers. Two differences from the
// server's app policy: connect-src is 'self' only (the terminal goes over
// Wails Streams, which are requests to the app, and the update check is off
// in the desktop build), and frame-src names the sandbox pages and the HTML
// preview's frame (html_frame.go) only.

// inlineScriptRe matches an inline script without attributes: the theme
// script in index.html, and the Mermaid sandbox page's.
var inlineScriptRe = regexp.MustCompile(`(?s)<script>(.*?)</script>`)

// mermaidSandboxGlob names the page the PWA frames with
// sandbox="allow-scripts" to draw Mermaid diagrams (pwa/vite.config.ts).
const mermaidSandboxGlob = "assets/mermaid-sandbox-*.html"

// permissionsPolicy is the server's: no device feature the app never uses.
const permissionsPolicy = "camera=(), microphone=(), geolocation=(), payment=(), usb=(), serial=(), hid=(), bluetooth=(), midi=(), display-capture=()"

// Policies holds the headers of each file the app serves, worked out once
// from the files: a page built into the app never changes while it runs.
type Policies struct {
	app     string
	sandbox map[string]string // URL path → the sandbox page's policy
}

// NewPolicies reads the inline scripts of index.html and of every Mermaid
// sandbox page in files. origin is the page's origin (AppOrigin), which
// frame-src needs to name a page by its path.
func NewPolicies(files fs.FS, origin string) *Policies {
	p := &Policies{sandbox: map[string]string{}}
	names, _ := fs.Glob(files, mermaidSandboxGlob)
	sort.Strings(names)
	frames := make([]string, 0, len(names))
	for _, name := range names {
		p.sandbox["/"+name] = sandboxPolicy(inlineScriptHashes(files, name))
		frames = append(frames, origin+"/"+name)
	}
	frames = append(frames, origin+HTMLFramePath)
	p.app = appPolicy(inlineScriptHashes(files, "index.html"), frames)
	return p
}

// Apply sets the headers of the file at path on h.
func (p *Policies) Apply(h http.Header, path string) {
	if pol, ok := p.sandbox[path]; ok {
		h.Set("Content-Security-Policy", pol)
		h.Set("X-Frame-Options", "SAMEORIGIN")
	} else {
		h.Set("Content-Security-Policy", p.app)
		h.Set("X-Frame-Options", "DENY")
	}
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Referrer-Policy", "no-referrer")
	h.Set("Cross-Origin-Opener-Policy", "same-origin")
	h.Set("Cross-Origin-Resource-Policy", "same-origin")
	h.Set("Permissions-Policy", permissionsPolicy)
}

// inlineScriptHashes returns the CSP source of each inline script of the
// file name ('sha256-…'), hashed with its line ends turned to LF as the
// engine hashes it.
func inlineScriptHashes(files fs.FS, name string) []string {
	b, err := fs.ReadFile(files, name)
	if err != nil {
		return nil
	}
	var out []string
	for _, m := range inlineScriptRe.FindAllSubmatch(b, -1) {
		script := bytes.ReplaceAll(bytes.ReplaceAll(m[1], []byte("\r\n"), []byte("\n")), []byte("\r"), []byte("\n"))
		sum := sha256.Sum256(script)
		out = append(out, "'sha256-"+base64.StdEncoding.EncodeToString(sum[:])+"'")
	}
	return out
}

// appPolicy is the server's app policy (contentSecurityPolicy) for the
// desktop app: requests to 'self' only, and frames of the sandbox pages and
// the HTML preview's frame only (html_frame.go).
func appPolicy(scripts, frames []string) string {
	frame := "'none'"
	if len(frames) > 0 {
		frame = strings.Join(frames, " ")
	}
	return strings.Join([]string{
		"default-src 'self'",
		"script-src " + strings.Join(append([]string{"'self'"}, scripts...), " "),
		"style-src 'self' 'unsafe-inline'",
		"img-src 'self' data: blob:",
		"connect-src 'self'",
		"frame-src " + frame,
		"worker-src 'self'",
		"manifest-src 'none'",
		"object-src 'none'",
		"base-uri 'self'",
		"form-action 'self'",
		"frame-ancestors 'none'",
	}, "; ")
}

// sandboxPolicy is the server's sandbox page policy: its own inline script
// by hash and a blob: worker, nothing loaded or sent, framed only by the
// app, and sandboxed (an opaque origin) even when opened on its own.
func sandboxPolicy(scripts []string) string {
	script := "'none'"
	if len(scripts) > 0 {
		script = strings.Join(scripts, " ")
	}
	return strings.Join([]string{
		"default-src 'none'",
		"script-src " + script,
		"worker-src blob:",
		"base-uri 'none'",
		"form-action 'none'",
		"frame-ancestors 'self'",
		"sandbox allow-scripts",
	}, "; ")
}

// pagePolicy is the policy of the pages the app writes itself (the offline
// page): inline styles, nothing else.
const pagePolicy = "default-src 'none'; style-src 'unsafe-inline'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'"
