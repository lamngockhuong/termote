package main

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

// The pure checks shared by files/open-windows and files/open-local, run on
// every OS: Windows reads the same names whether the server runs under WSL
// or on Windows itself.

func TestWindowsReadsAsIs(t *testing.T) {
	for p, want := range map[string]bool{
		"/":                           true,
		"/home/u/.bashrc":             true,
		"/home/u/a b/x.tar.gz":        true,
		"/mnt/c/Users/LAMNGO~1.KHU/x": true,
		"/home/u/ünï/文件.txt":          true,
		"/home/u/a\x7fb":              true,
		"/home/u/a,b/x.txt":           false,
		"/home/u/proj./x.txt":         false,
		"/home/u/proj /x.txt":         false,
		`/home/u/x\y`:                 false,
		"/home/u/d\uf03a/x.txt":       false,
		"/home/u/x.txt\uf02e":         false,
		"/home/u/\uefff\uf100":        true,
	} {
		if got := windowsReadsAsIs(p); got != want {
			t.Errorf("windowsReadsAsIs(%q) = %v, want %v", p, got, want)
		}
	}
}

// The root and the folders above it count on the way too: a pane root or a
// Place named like a shell object, or one inside such a folder (an unpacked
// archive), asks for what is below it, not only for itself.
func TestShellFoldersOnWay(t *testing.T) {
	const shell = "x.{20D04FE0-3AEA-1069-A2D8-08002B30309D}"
	for _, tc := range []struct {
		root, rel string
		want      []string
	}{
		{"/home/u/repo", "a/b.txt", nil},
		{"/home/u/" + shell, "a/b.txt", []string{"/home/u/" + shell}},
		{"/home/u/" + shell, ".", []string{"/home/u/" + shell}},
		{"/home/u/" + shell + "/repo", "a", []string{"/home/u/" + shell}},
		{"/home/u/repo", "a/" + shell + "/c/d", []string{"/home/u/repo/a/" + shell}},
		{"/home/u/repo", shell, nil}, // the item itself is asked about on its own
	} {
		// Windows separates the folders it lists with a backslash
		for i, w := range tc.want {
			tc.want[i] = filepath.FromSlash(w)
		}
		if got := shellFoldersOnWay(filepath.FromSlash(tc.root), filepath.FromSlash(tc.rel)); fmt.Sprint(got) != fmt.Sprint(tc.want) {
			t.Errorf("shellFoldersOnWay(%q, %q) = %q, want %q", tc.root, tc.rel, got, tc.want)
		}
	}
}

func TestWindowsMayRun(t *testing.T) {
	for name, want := range map[string]bool{
		"a.txt": false, "a.TXT": false, "dir/a.md": false, "Makefile": false, "a.pdf": false,
		"a.cmd": true, "a.sh": true, "a.py": true, "a.vb\u017f": true, "a.t\u00e9xt": true,
		".bashrc": true, "a.": true,
		"a.docx": true, "a.rtf": true, "a.xml": true, "a.html": true, "a.svg": true, "a.lua": true,
		"a.jl": true, "a.csv": true, "a.epub": true, "a.zip": true,
		"a.jsx": true, "a.hs": true, "a.mp4": true, "a.mp3": true, "a.mkv": true, "a.png": false, "a.ts": true, "a.mts": true, "a.tsx": false, "a.cts": false,
	} {
		if got := windowsMayRun(name); got != want {
			t.Errorf("windowsMayRun(%q) = %v", name, got)
		}
	}
}

// A shell object above the pane root that holds a shortcut refuses what is
// below it, read as a root of its own; one holding nothing it follows does
// not.
func TestShellsOnWayReachAboveRoot(t *testing.T) {
	shell := filepath.Join(t.TempDir(), "x.{0AFACED1-E828-11D1-9187-B532F1E9575D}")
	repo := filepath.Join(shell, "repo")
	if err := os.MkdirAll(filepath.Join(repo, "a"), 0o755); err != nil {
		t.Fatal(err)
	}
	rt, err := os.OpenRoot(repo)
	if err != nil {
		t.Fatal(err)
	}
	defer rt.Close()
	if reaches, err := shellsOnWayReach(rt, repo, "a"); reaches || err != nil {
		t.Errorf("empty shell object above = %v, %v", reaches, err)
	}
	if err := os.WriteFile(filepath.Join(shell, "target.lnk"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if reaches, err := shellsOnWayReach(rt, repo, "a"); !reaches || err != nil {
		t.Errorf("shell object above holding a shortcut = %v, %v", reaches, err)
	}
}
