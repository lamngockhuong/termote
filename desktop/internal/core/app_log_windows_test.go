package core

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// realFolder names the folder itself, as a plain path Explorer takes.
func TestRealFolder(t *testing.T) {
	dir := t.TempDir()
	got := realFolder(dir)
	if strings.HasPrefix(got, `\\?\`) || !filepath.IsAbs(got) {
		t.Fatalf("%q", got)
	}
	a, err := os.Stat(dir)
	if err != nil {
		t.Fatal(err)
	}
	b, err := os.Stat(got)
	if err != nil || !os.SameFile(a, b) {
		t.Fatalf("%q is not %q: %v", got, dir, err)
	}
	if missing := filepath.Join(dir, "missing"); realFolder(missing) != missing {
		t.Fatal("a missing folder changed")
	}
}
