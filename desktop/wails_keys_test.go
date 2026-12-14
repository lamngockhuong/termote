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

// linkedWails reads file (under pkg/application) of the Wails the build
// links: go.mod's replace when there is one. It skips without a go command
// or a module cache.
func linkedWails(t *testing.T, file string) string {
	t.Helper()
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
	src, err := os.ReadFile(filepath.Join(dir, "pkg", "application", file))
	if err != nil {
		t.Fatal(err)
	}
	return string(src)
}

// requireStillV310 fails when go.mod's require left v3.1.0 while its replace
// still names the fork, which is v3.1.0 plus its fixes: moving the require
// alone would keep linking that copy.
func requireStillV310(t *testing.T, fix string) {
	t.Helper()
	mod, err := os.ReadFile("go.mod")
	if err != nil {
		t.Fatal(err)
	}
	if regexp.MustCompile(`(?m)^replace github\.com/wailsapp/wails/v3 =>`).Match(mod) &&
		!regexp.MustCompile(`(?m)^\s*github\.com/wailsapp/wails/v3 v3\.1\.0\r?$`).Match(mod) {
		t.Error("Wails is no longer v3.1.0 but go.mod still replaces it with v3.1.0 plus " + fix +
			": remove the replace once the new version has the fixes, else rebase them onto it")
	}
}

// The interface size keys (CmdOrCtrl+=, CmdOrCtrl+-, CmdOrCtrl+0) and F11
// need two fixes Wails v3.1.0 lacks, on the fork go.mod replaces it with:
// on Windows a punctuation key matches the accelerator written with its
// character (wailsapp/wails#6547; v3.1.0 names it OEM_PLUS), and on Linux a
// digit or punctuation key matches at all and a matched key is consumed
// instead of reaching the page too. This reads the Wails source the build
// links, so it fails if the replace goes away before a release has both.
func TestWailsMatchesAppKeys(t *testing.T) {
	requireStillV310(t, "the key fixes")
	win := linkedWails(t, "webview_window_windows.go")
	if !strings.Contains(win, "punctuationAcceleratorCandidates(") {
		t.Error("the linked Wails matches a Windows punctuation key by its OEM name only, so CmdOrCtrl+= and CmdOrCtrl+- " +
			"never fire: keep the replace in go.mod (wailsapp/wails#6547) or check how this version matches them")
	}
	linux := linkedWails(t, "linux_cgo.go")
	if !strings.Contains(linux, "printableKeyName(") || !strings.Contains(linux, "claimsKeyBinding(") ||
		!strings.Contains(linux, "return C.gboolean(1)") {
		t.Error("the linked Wails drops digits and punctuation on Linux, or lets a matched key reach the page: " +
			"keep the replace in go.mod or check how this version handles a key binding")
	}
	if c := linkedWails(t, "linux_cgo.c"); !strings.Contains(c, "gtk_event_controller_set_propagation_phase(key_controller, GTK_PHASE_CAPTURE)") {
		t.Error("the linked Wails' key controller is not in the capture phase on Linux: WebKit may see the key first")
	}
}
