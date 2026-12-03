package main

// The server's policies (server/security_headers.go), copied for the spike:
// the desktop app serves the PWA itself, so it sets them on static files.

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"io/fs"
	"regexp"
	"strings"
)

var inlineScriptRe = regexp.MustCompile(`(?s)<script>(.*?)</script>`)

func inlineScriptHashes(files fs.FS, name string) []string {
	b, err := fs.ReadFile(files, name)
	if err != nil {
		return nil
	}
	return hashScripts(b)
}

func hashScripts(b []byte) []string {
	var out []string
	for _, m := range inlineScriptRe.FindAllSubmatch(b, -1) {
		script := bytes.ReplaceAll(bytes.ReplaceAll(m[1], []byte("\r\n"), []byte("\n")), []byte("\r"), []byte("\n"))
		sum := sha256.Sum256(script)
		out = append(out, "'sha256-"+base64.StdEncoding.EncodeToString(sum[:])+"'")
	}
	return out
}

// appPolicy is the server's app policy with no ws:/wss: host: the terminal
// goes over Wails Streams, which are fetches to 'self'.
func appPolicy(scripts []string) string {
	return strings.Join([]string{
		"default-src 'self'",
		"script-src " + strings.Join(append([]string{"'self'"}, scripts...), " "),
		"style-src 'self' 'unsafe-inline'",
		"img-src 'self' data: blob:",
		"connect-src 'self' https://api.github.com",
		"worker-src 'self'",
		"manifest-src 'self'",
		"object-src 'none'",
		"base-uri 'self'",
		"form-action 'self'",
		"frame-ancestors 'none'",
	}, "; ")
}

func mermaidSandboxScripts(files fs.FS) map[string][]string {
	names, _ := fs.Glob(files, "assets/mermaid-sandbox-*.html")
	out := map[string][]string{}
	for _, name := range names {
		out["/"+name] = inlineScriptHashes(files, name)
	}
	return out
}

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

// probePolicies: probe-real.html gets the Mermaid sandbox's own policy (its
// inline script by hash), so CSP alone should stop its fetches;
// probe-open.html the same sandbox with connect-src and script-src opened,
// so its requests reach the proxy and Wails, whose answers are measured.
func probePolicies() map[string]string {
	out := map[string]string{}
	for _, name := range []string{"probe-real.html", "probe-open.html"} {
		b, err := selftestFS.ReadFile("selftest/" + name)
		if err != nil {
			continue
		}
		h := hashScripts(b)
		if name == "probe-real.html" {
			out["/spike/"+name] = sandboxPolicy(h)
			continue
		}
		out["/spike/"+name] = strings.Join([]string{
			"default-src 'none'",
			"script-src " + strings.Join(append(h, "'self'"), " "),
			"connect-src *",
			"frame-ancestors 'self'",
			"sandbox allow-scripts",
		}, "; ")
	}
	return out
}
