package main

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// setupDirs makes a main checkout and a worktree, both real paths.
func setupDirs(t *testing.T) (main, wt string) {
	t.Helper()
	main, _ = filepath.EvalSymlinks(t.TempDir())
	wt, _ = filepath.EvalSymlinks(t.TempDir())
	return main, wt
}

func writeSetupFile(t *testing.T, path, data string, mode os.FileMode) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(data), mode); err != nil {
		t.Fatal(err)
	}
	os.Chmod(path, mode)
}

func resultOf(rs []setupItemResult, item string) setupItemResult {
	for _, r := range rs {
		if r.Item == item {
			return r
		}
	}
	return setupItemResult{}
}

func TestCopySetupFiles(t *testing.T) {
	main, wt := setupDirs(t)
	writeSetupFile(t, filepath.Join(main, ".env.local"), "SECRET=1\n", 0o640)
	writeSetupFile(t, filepath.Join(main, "config", "dev.json"), "{}", 0o600)
	writeSetupFile(t, filepath.Join(main, "big.bin"), "", 0o600)
	if err := os.Truncate(filepath.Join(main, "big.bin"), maxEnvCompare+1); err != nil {
		t.Fatal(err)
	}
	writeSetupFile(t, filepath.Join(main, "kept"), "main", 0o600)
	writeSetupFile(t, filepath.Join(wt, "kept"), "worktree", 0o600)
	os.MkdirAll(filepath.Join(main, "adir"), 0o755)
	outside := filepath.Join(t.TempDir(), "outside")
	writeSetupFile(t, outside, "outside", 0o600)

	var log bytes.Buffer
	items := []string{".env.local", "config/dev.json", "big.bin", "kept", "adir", "missing", "../x", "/etc/passwd", "a/.git/x"}
	symlinks := runtime.GOOS != "windows"
	if symlinks {
		os.Symlink(outside, filepath.Join(main, "link"))
		os.MkdirAll(filepath.Join(main, "real"), 0o755)
		writeSetupFile(t, filepath.Join(main, "real", "f"), "x", 0o600)
		os.Symlink(filepath.Join(main, "real"), filepath.Join(main, "via"))
		items = append(items, "link", "via/f")
	}
	rs := copySetupFiles(main, wt, items, &log)
	want := map[string]string{".env.local": "copied", "config/dev.json": "copied", "big.bin": "refused", "kept": "exists",
		"adir": "refused", "missing": "refused", "../x": "refused", "/etc/passwd": "refused", "a/.git/x": "refused",
		"link": "refused", "via/f": "refused"}
	for _, it := range items {
		if got := resultOf(rs, it); got.State != want[it] {
			t.Errorf("%s: %+v, want %s", it, got, want[it])
		}
		if !strings.Contains(log.String(), "copy "+it+": ") {
			t.Errorf("log has no line for %s: %s", it, log.String())
		}
	}
	if strings.Contains(log.String(), "SECRET") || strings.Contains(log.String(), "outside\n") {
		t.Errorf("log holds a file's content: %s", log.String())
	}
	if b, _ := os.ReadFile(filepath.Join(wt, "kept")); string(b) != "worktree" {
		t.Errorf("an existing file was overwritten: %q", b)
	}
	for _, gone := range []string{"big.bin", "adir", "link", "via", "x"} {
		if _, err := os.Lstat(filepath.Join(wt, gone)); err == nil {
			t.Errorf("%s was written to the worktree", gone)
		}
	}
	if runtime.GOOS != "windows" {
		fi, _ := os.Stat(filepath.Join(wt, ".env.local"))
		if fi.Mode().Perm() != 0o640 {
			t.Errorf("mode %v, want 0640", fi.Mode().Perm())
		}
	}
	// Job finish knows the copy for the main checkout's own.
	mr, _ := os.OpenRoot(main)
	wr, _ := os.OpenRoot(wt)
	defer mr.Close()
	defer wr.Close()
	if !envSameAsMain(wr, mr, ".env.local") {
		t.Error("finish does not see the copied file as the main checkout's")
	}
	// Run again: everything there is kept.
	log.Reset()
	rs = copySetupFiles(main, wt, []string{".env.local"}, &log)
	if rs[0].State != "exists" {
		t.Errorf("second copy = %+v", rs[0])
	}
	// A target folder in the worktree that is a file refuses the copy.
	writeSetupFile(t, filepath.Join(wt, "config2"), "file", 0o600)
	writeSetupFile(t, filepath.Join(main, "config2", "a"), "a", 0o600)
	if r := copySetupFiles(main, wt, []string{"config2/a"}, &log); r[0].State != "refused" {
		t.Errorf("copy under a file = %+v", r[0])
	}
	if r := copySetupFiles(filepath.Join(main, "nope"), wt, []string{".env.local"}, &log); r[0].State != "refused" {
		t.Errorf("copy from a missing checkout = %+v", r[0])
	}
	if r := copySetupFiles(main, filepath.Join(wt, "nope"), []string{".env.local"}, &log); r[0].State != "refused" {
		t.Errorf("copy into a missing worktree = %+v", r[0])
	}
	if copySetupFiles(main, wt, nil, &log) != nil {
		t.Error("no items gave results")
	}
}

func TestLinkSetupItems(t *testing.T) {
	main, wt := setupDirs(t)
	os.MkdirAll(filepath.Join(main, "data", "sub"), 0o755)
	writeSetupFile(t, filepath.Join(main, "shared.txt"), "x", 0o600)
	writeSetupFile(t, filepath.Join(wt, "taken"), "x", 0o600)
	writeSetupFile(t, filepath.Join(main, "taken"), "x", 0o600)
	var log bytes.Buffer
	rs := linkSetupItems(main, wt, []string{"data", "missing", "taken", "../x"}, &log)
	want := map[string]string{"data": "linked", "missing": "refused", "taken": "exists", "../x": "refused"}
	for it, st := range want {
		if got := resultOf(rs, it); got.State != st {
			t.Errorf("%s: %+v, want %s", it, got, st)
		}
	}
	if fi, err := os.Stat(filepath.Join(wt, "data", "sub")); err != nil || !fi.IsDir() {
		t.Errorf("the link does not lead to the main checkout's folder: %v", err)
	}
	if runtime.GOOS != "windows" {
		if r := linkSetupItems(main, wt, []string{"shared.txt"}, &log); r[0].State != "linked" {
			t.Errorf("file link = %+v", r[0])
		}
		// A link in the main checkout leading outside it is refused.
		os.Symlink(t.TempDir(), filepath.Join(main, "escape"))
		if r := linkSetupItems(main, wt, []string{"escape"}, &log); r[0].State != "refused" || !strings.Contains(r[0].Reason, "outside") {
			t.Errorf("escaping link = %+v", r[0])
		}
	}
	if r := linkSetupItems(filepath.Join(main, "nope"), wt, []string{"data"}, &log); r[0].State != "refused" {
		t.Errorf("link from a missing checkout = %+v", r[0])
	}
	if linkSetupItems(main, wt, nil, &log) != nil {
		t.Error("no items gave results")
	}
}
