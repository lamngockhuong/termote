//go:build windows

package core

import (
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"golang.org/x/sys/windows/registry"
)

// windowsLinkHarness writes under a key of the test's own in
// HKEY_CURRENT_USER, never the user's Software\Classes\termote.
func windowsLinkHarness(t *testing.T) (*windowsLinkHandler, string, string) {
	t.Helper()
	base := `Software\TermoteTest-` + strconv.FormatInt(time.Now().UnixNano(), 36)
	t.Cleanup(func() {
		for _, sub := range []string{`\Classes\shell\open\command`, `\Classes\shell\open`, `\Classes\shell`, `\Classes\DefaultIcon`, `\Classes`, `\Setup`, ""} {
			registry.DeleteKey(registry.CURRENT_USER, base+sub)
		}
	})
	exe := filepath.Join(t.TempDir(), "Ter mote", "termote-desktop.exe")
	os.MkdirAll(filepath.Dir(exe), 0o755)
	os.WriteFile(exe, []byte("x"), 0o755)
	return &windowsLinkHandler{
		exe:      func() (string, error) { return exe, nil },
		tmp:      func() string { return `Z:\nonexistent-tmp` },
		packaged: func() bool { return false },
		classKey: base + `\Classes`,
		setupKey: base + `\Setup`,
	}, exe, base
}

func TestWindowsLinkHandler(t *testing.T) {
	w, exe, base := windowsLinkHarness(t)
	h := &LinkHandler{version: "1.2.3", plat: w}
	if s := h.State(); s.State != LinkHandlerNone {
		t.Fatalf("before: %+v", s)
	}
	if err := h.Set(true); err != nil {
		t.Fatal(err)
	}
	read := func(sub, name string) string {
		t.Helper()
		k, err := registry.OpenKey(registry.CURRENT_USER, base+`\Classes`+sub, registry.QUERY_VALUE)
		if err != nil {
			t.Fatal(err)
		}
		defer k.Close()
		v, _, err := k.GetStringValue(name)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	// The keys the setup install writes too (installer.nsi).
	if read(`\shell\open\command`, "") != `"`+exe+`" "%1"` || read("", "URL Protocol") != "" ||
		read("", "") != "URL:Termote link" || read(`\DefaultIcon`, "") != exe+",0" {
		t.Fatal("the keys differ")
	}
	if s := h.State(); s.State != LinkHandlerThis {
		t.Fatalf("after: %+v", s)
	}
	// Another copy (a different case is the same file).
	other := `C:\Other\termote-desktop.exe`
	k, _, _ := registry.CreateKey(registry.CURRENT_USER, base+`\Classes\shell\open\command`, registry.SET_VALUE)
	k.SetStringValue("", linkCommand(other))
	k.Close()
	if s := h.State(); s.State != LinkHandlerOther {
		t.Fatalf("another copy: %+v", s)
	}
	if err := h.Set(false); err != nil || read(`\shell\open\command`, "") != linkCommand(other) {
		t.Fatalf("another copy's key was removed: %v", err)
	}
	k, _, _ = registry.CreateKey(registry.CURRENT_USER, base+`\Classes\shell\open\command`, registry.SET_VALUE)
	k.SetStringValue("", linkCommand(filepath.Join(filepath.Dir(exe), "TERMOTE-DESKTOP.EXE")))
	k.Close()
	if err := h.Set(false); err != nil {
		t.Fatal(err)
	}
	if _, err := registry.OpenKey(registry.CURRENT_USER, base+`\Classes`, registry.QUERY_VALUE); err == nil {
		t.Fatal("the scheme's key stayed")
	}
	if s := h.State(); s.State != LinkHandlerNone {
		t.Fatalf("removed: %+v", s)
	}
}

// The setup install's copy and the Store's are the installer's: nothing to
// change; a copy in a temporary folder cannot be registered.
func TestWindowsLinkHandlerWhere(t *testing.T) {
	w, exe, base := windowsLinkHarness(t)
	if w.installed() {
		t.Fatal("a zip's copy counted as installed")
	}
	k, _, err := registry.CreateKey(registry.CURRENT_USER, base+`\Setup`, registry.SET_VALUE)
	if err != nil {
		t.Fatal(err)
	}
	k.SetStringValue("InstallLocation", `C:\Elsewhere`)
	if w.installed() {
		t.Fatal("another folder's setup counted")
	}
	k.SetStringValue("InstallLocation", filepath.Dir(exe)+`\`)
	k.Close()
	if !w.installed() {
		t.Fatal("the setup install not installed")
	}
	h := &LinkHandler{version: "1.2.3", plat: w}
	if s := h.State(); s.State != LinkHandlerInstalled {
		t.Fatalf("%+v", s)
	}
	w.setupKey = base + `\None`
	w.packaged = func() bool { return true }
	if !w.installed() {
		t.Fatal("the Store's copy not installed")
	}
	w.packaged = func() bool { return false }
	w.tmp = func() string { return filepath.Dir(filepath.Dir(exe)) }
	if _, why := w.location(); why != AutostartReasonTemp {
		t.Fatalf("temp: %q", why)
	}
	w.exe = func() (string, error) { return "relative.exe", nil }
	if _, why := w.location(); why != AutostartReasonExtracted {
		t.Fatalf("relative: %q", why)
	}
	if err := w.write(`C:\a"b.exe`); err == nil {
		t.Fatal("a quote written")
	}
}
