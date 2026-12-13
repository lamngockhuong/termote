package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// On Windows, Wails' request cancellation enables the CDP Network domain on
// the page and on every worker it attaches to. With the default buffers the
// WebView2 renderer keeps a copy of every response body, up to about 200 MB
// per page, that garbage collection never releases (wailsapp/wails#6688).
// go.mod replaces Wails v3.1.0 with a copy that sends both limits at 0 until a
// release has the fix; this reads the Wails source the build links, so it
// fails if the replace goes away before that, or a new version enables the
// domain with the defaults again.
func TestWailsKeepsNoResponseBodies(t *testing.T) {
	// The replace names Wails v3.1.0 plus one commit, and applies to any
	// version go.mod requires: moving the require alone would keep linking
	// that copy.
	mod, err := os.ReadFile("go.mod")
	if err != nil {
		t.Fatal(err)
	}
	if regexp.MustCompile(`(?m)^replace github\.com/wailsapp/wails/v3 =>`).Match(mod) &&
		!regexp.MustCompile(`(?m)^\s*github\.com/wailsapp/wails/v3 v3\.1\.0\r?$`).Match(mod) {
		t.Error("Wails is no longer v3.1.0 but go.mod still replaces it with v3.1.0 plus the Network.enable fix: " +
			"remove the replace once the new version has the fix (wailsapp/wails#6688), else rebase the fix onto it")
	}
	out, err := exec.Command("go", "list", "-m", "-json", "github.com/wailsapp/wails/v3").Output()
	if err != nil {
		t.Skip("no go command to locate Wails:", err)
	}
	var linked struct {
		Dir     string
		Replace *struct{ Dir string }
	}
	if err := json.Unmarshal(out, &linked); err != nil {
		t.Fatal(err)
	}
	dir := linked.Dir
	if linked.Replace != nil && linked.Replace.Dir != "" {
		dir = linked.Replace.Dir
	}
	if dir == "" {
		t.Skip("Wails is not in the module cache")
	}
	src, err := os.ReadFile(filepath.Join(dir, "pkg", "application", "request_cancellation_windows.go"))
	if err != nil {
		t.Fatal(err)
	}
	text := string(src)
	if strings.Contains(text, `"Network.enable", params: struct{}{}`) ||
		!strings.Contains(text, `"maxTotalBufferSize": 0`) || !strings.Contains(text, `"maxResourceBufferSize": 0`) {
		t.Error("the linked Wails enables the Network domain with its default buffers: keep the replace in go.mod " +
			"(wailsapp/wails#6688) or check how this version calls Network.enable, then update this test")
	}
}
