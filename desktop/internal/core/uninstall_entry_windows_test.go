//go:build windows

package core

import (
	"crypto/rand"
	"encoding/hex"
	"testing"

	"golang.org/x/sys/windows/registry"
)

// testUninstallKey makes a key under HKCU\Software\ that the test removes.
func testUninstallKey(t *testing.T, loc, version string) string {
	t.Helper()
	b := make([]byte, 6)
	rand.Read(b)
	path := `Software\TermoteDesktopTest-` + hex.EncodeToString(b)
	k, _, err := registry.CreateKey(registry.CURRENT_USER, path, registry.SET_VALUE)
	if err != nil {
		t.Fatal(err)
	}
	k.SetStringValue("InstallLocation", loc)
	k.SetStringValue("DisplayVersion", version)
	k.Close()
	t.Cleanup(func() { registry.DeleteKey(registry.CURRENT_USER, path) })
	return path
}

func displayVersion(t *testing.T, path string) string {
	t.Helper()
	k, err := registry.OpenKey(registry.CURRENT_USER, path, registry.QUERY_VALUE)
	if err != nil {
		t.Fatal(err)
	}
	defer k.Close()
	v, _, err := k.GetStringValue("DisplayVersion")
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func TestSyncUninstallEntry(t *testing.T) {
	const inst = `C:\Users\u\AppData\Local\Programs\Termote`
	for _, c := range []struct {
		name, loc, exe, want string
	}{
		{"installed copy", inst, inst + `\termote-desktop.exe`, "2.41.0"},
		{"other case, trailing slash", `c:\users\U\appdata\local\programs\termote\`, inst + `\termote-desktop.exe`, "2.41.0"},
		{"portable copy", inst, `C:\Users\u\Downloads\termote-desktop\termote-desktop.exe`, "2.40.0"},
		{"subfolder", inst, inst + `\x\termote-desktop.exe`, "2.40.0"},
		{"no location", "", inst + `\termote-desktop.exe`, "2.40.0"},
	} {
		path := testUninstallKey(t, c.loc, "2.40.0")
		if err := syncEntry(path, c.exe, "2.41.0"); err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if got := displayVersion(t, path); got != c.want {
			t.Errorf("%s: %s", c.name, got)
		}
	}
	if err := syncEntry(`Software\TermoteDesktopTest-none`, inst+`\termote-desktop.exe`, "2.41.0"); err != nil {
		t.Fatalf("no key: %v", err)
	}
}
