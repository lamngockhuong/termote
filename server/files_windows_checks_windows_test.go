package main

import (
	"os"
	"path/filepath"
	"testing"
)

// On Windows itself the shared checks see a junction as it is (Go reads it
// as an irregular entry, not a folder): one in the folder Explorer lists
// reaches out, as does one in a subfolder when its thumbnail is drawn; a
// plain folder does not.
func TestFolderReachesWindowsJunctions(t *testing.T) {
	root := plainDir(t)
	writeFile(t, filepath.Join(root, "plain", "a.txt"), "x")
	writeFile(t, filepath.Join(root, "target", "a.txt"), "x")
	mklinkJ(t, filepath.Join(root, "direct", "j"), filepath.Join(root, "target"))
	mklinkJ(t, filepath.Join(root, "nested", "sub", "j"), filepath.Join(root, "target"))
	rt, err := os.OpenRoot(root)
	if err != nil {
		t.Fatal(err)
	}
	defer rt.Close()
	for _, c := range []struct {
		dir    string
		thumbs bool
		want   bool
	}{
		{"plain", true, false},
		{"direct", false, true},
		{"nested", false, false},
		{"nested", true, true},
	} {
		if got, err := folderReaches(rt, c.dir, c.thumbs); got != c.want || err != nil {
			t.Errorf("folderReaches(%s, %v) = %v, %v", c.dir, c.thumbs, got, err)
		}
	}
	// Selecting a file lists the folder holding it, junction included
	writeFile(t, filepath.Join(root, "direct", "a.txt"), "x")
	if got, err := windowsShowReaches(root, filepath.Join("direct", "a.txt"), false, true, true); !got || err != nil {
		t.Errorf("select beside a junction = %v, %v", got, err)
	}
	if got, err := windowsShowReaches(root, filepath.Join("plain", "a.txt"), false, true, true); got || err != nil {
		t.Errorf("select in a plain folder = %v, %v", got, err)
	}
}
