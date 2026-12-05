//go:build windows

package core

import (
	"bytes"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

// runInstallPs1 runs the app's install.ps1 as the app does (PowerShell's
// -File on a temporary copy, the app's environment cleaned), its GitHub
// addresses pointed at a local server whose archive does not match its
// sha256. It returns the exit code, the output, and whether the releases
// were listed.
func runInstallPs1(t *testing.T) (int, string, bool) {
	t.Helper()
	if _, err := exec.LookPath("powershell.exe"); err != nil {
		t.Skip("no powershell.exe")
	}
	var listed atomic.Bool
	mux := http.NewServeMux()
	mux.HandleFunc("/releases", func(w http.ResponseWriter, _ *http.Request) {
		listed.Store(true)
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`[{"tag_name":"v2.40.0","draft":false,"prerelease":false}]`))
	})
	mux.HandleFunc("/download/v2.40.0/termote-2.40.0-windows-amd64.zip", func(w http.ResponseWriter, _ *http.Request) {
		w.Write([]byte("not the release"))
	})
	mux.HandleFunc("/download/v2.40.0/termote-2.40.0-windows-amd64.zip.sha256", func(w http.ResponseWriter, _ *http.Request) {
		w.Write([]byte(strings.Repeat("ab", 32) + "  termote-2.40.0-windows-amd64.zip\n"))
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	argv, file, stdin, err := NativeTarget("").installer("windows", t.TempDir())
	if err != nil || stdin || argv[len(argv)-1] != file {
		t.Fatalf("%q %v %v", argv, stdin, err)
	}
	script, _ := os.ReadFile(file)
	for _, r := range [][2]string{
		{"https://api.github.com/repos/$Repo/releases?per_page=30", srv.URL + "/releases"},
		{"https://github.com/$Repo/releases/download/v$Version", srv.URL + "/download/v$Version"},
	} {
		if !bytes.Contains(script, []byte(r[0])) {
			t.Fatalf("install.ps1 no longer fetches %s: change this test", r[0])
		}
		script = bytes.ReplaceAll(script, []byte(r[0]), []byte(r[1]))
	}
	if err := os.WriteFile(file, script, 0o600); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	wait, err := SpawnInstaller(argv, InstallerEnv(os.Environ()), nil, &out)
	if err != nil {
		t.Fatal(err)
	}
	code := 0
	var ee *exec.ExitError
	if err := wait(); errors.As(err, &ee) {
		code = ee.ExitCode()
	} else if err != nil {
		t.Fatal(err)
	}
	return code, out.String(), listed.Load()
}

// A download whose sha256 does not match stops install.ps1 run by -File for
// good: it exits 1, writes no current.txt and no version, and runs no
// `termote link`. TERMOTE_VERSION in the app's environment never reaches
// it: it lists the releases itself.
func TestInstallPs1StopsOnChecksumMismatch(t *testing.T) {
	local := t.TempDir()
	t.Setenv("LOCALAPPDATA", local)
	t.Setenv("TERMOTE_VERSION", "1.0.0")
	t.Setenv("TERMOTE_SKIP_SIGNATURE_CHECK", "1")
	code, out, listed := runInstallPs1(t)
	if code != 1 || !strings.Contains(out, "CHECKSUM MISMATCH") || strings.Contains(out, "is installed at") || !listed {
		t.Fatalf("exit %d, listed %v:\n%s", code, listed, out)
	}
	dir := filepath.Join(local, "termote")
	if _, err := os.Stat(filepath.Join(dir, "current.txt")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("current.txt: %v", err)
	}
	if entries, _ := os.ReadDir(filepath.Join(dir, "versions")); len(entries) != 0 {
		t.Fatalf("versions: %v", entries)
	}
}

// An install already there is left alone, current.txt unchanged: with no
// version pinned (the app pins none) the script says so and ends well.
func TestInstallPs1LeavesAnInstallAlone(t *testing.T) {
	local := t.TempDir()
	t.Setenv("LOCALAPPDATA", local)
	t.Setenv("TERMOTE_VERSION", "2.40.0")
	cur := filepath.Join(local, "termote", "current.txt")
	_ = os.MkdirAll(filepath.Dir(cur), 0o700)
	_ = os.WriteFile(cur, []byte("2.39.0"), 0o600)
	code, out, listed := runInstallPs1(t)
	if code != 0 || !strings.Contains(out, "already installed") || listed {
		t.Fatalf("exit %d, listed %v:\n%s", code, listed, out)
	}
	if b, _ := os.ReadFile(cur); string(b) != "2.39.0" {
		t.Fatalf("current.txt: %q", b)
	}
}
