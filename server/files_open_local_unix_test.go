//go:build !windows

package main

import (
	"os"
	"path/filepath"
	"strconv"
	"syscall"
	"testing"
)

// setOpenLocalOS applies goos's rules to files/open-local for one test.
func setOpenLocalOS(t *testing.T, goos string) {
	t.Helper()
	old := openLocalOS
	openLocalOS = goos
	t.Cleanup(func() { openLocalOS = old })
}

// macOS and Linux run what Windows would only ask about: a file with no
// extension or an execute bit, one they do not open to show, and on macOS a
// folder with an extension (a bundle). Each opens once the user said run,
// and shows in its folder without being asked.
func TestFilesOpenLocalRunsProgramUnix(t *testing.T) {
	for _, goos := range []string{"darwin", "linux"} {
		t.Run(goos, func(t *testing.T) {
			setOpenLocalOS(t, goos)
			fx := newOpenLocalFixture(t)
			fx.write(t, "notes.md", "x")
			fx.write(t, "build", "x")
			fx.write(t, "run.md", "x")
			fx.write(t, "app.desktop", "x")
			fx.write(t, "link.webloc", "x")
			fx.write(t, "x.app/Contents/Info.plist", "x")
			fx.write(t, "src/a.go", "x")
			if err := os.Chmod(filepath.Join(fx.root, "run.md"), 0o744); err != nil {
				t.Fatal(err)
			}
			runs := map[string]bool{
				"notes.md": false, "src": false, ".": false,
				"build": true, "run.md": true, "app.desktop": true, "link.webloc": true,
				"x.app": goos == "darwin",
			}
			for p, want := range runs {
				res := fx.openLocal(openLocalRequest{Path: p}, fullSession)
				if want != (res.StatusCode == 403 && errorCode(t, res) == "runs_program") || !want && res.StatusCode != 200 {
					t.Errorf("%s = %d, want runs %v", p, res.StatusCode, want)
				}
				for _, in := range []openLocalRequest{{Path: p, Run: true}, {Path: p, Select: true}} {
					if res := fx.openLocal(in, fullSession); res.StatusCode != 200 {
						t.Errorf("%+v = %d %s", in, res.StatusCode, errorCode(t, res))
					}
				}
			}
		})
	}
}

// A FIFO is neither a file nor a folder; a link at the end or on the way is
// refused: the app opens no path the server did not check.
func TestFilesOpenLocalRefusesOddEntries(t *testing.T) {
	fx := newOpenLocalFixture(t)
	fx.write(t, "site/a.md", "x")
	if err := syscall.Mkfifo(filepath.Join(fx.root, "pipe"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("site", filepath.Join(fx.root, "in")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("site/a.md", filepath.Join(fx.root, "link.md")); err != nil {
		t.Fatal(err)
	}
	for p, code := range map[string]string{"pipe": "not_file", "in/a.md": "symlink", "link.md": "symlink", "in": "symlink"} {
		res := fx.openLocal(openLocalRequest{Path: p, Run: true}, fullSession)
		if errorCode(t, res) != code || res.StatusCode == 200 {
			t.Errorf("%s = %d, want %s", p, res.StatusCode, code)
		}
	}
	// Paths the opener could read as a switch or as two lines
	fx.write(t, "a\nb.md", "x")
	if res := fx.openLocal(openLocalRequest{Path: "a\nb.md"}, fullSession); res.StatusCode != 400 || errorCode(t, res) != "not_file" {
		t.Errorf("line break = %d", res.StatusCode)
	}
}

// The id is the item's device and inode, as the app reads them.
func TestFilesOpenLocalID(t *testing.T) {
	fx := newOpenLocalFixture(t)
	fx.write(t, "a.md", "x")
	res := fx.openLocal(openLocalRequest{Path: "a.md"}, fullSession)
	got := decodeOpenLocal(t, res)
	st := lstat(t, filepath.Join(fx.root, "a.md")).Sys().(*syscall.Stat_t)
	if want := strconv.FormatUint(uint64(st.Dev), 10) + ":" + strconv.FormatUint(st.Ino, 10); got.ID != want {
		t.Errorf("id = %q, want %q", got.ID, want)
	}
	if _, err := fileID("", fakeInfo{}); err == nil {
		t.Error("no error without a Stat_t")
	}
	if link, err := windowsLinksOnWay(fx.root); link || err != nil {
		t.Errorf("windowsLinksOnWay off Windows = %v, %v", link, err)
	}
}

// fakeInfo is a FileInfo with no Stat_t behind it.
type fakeInfo struct{ os.FileInfo }

func (fakeInfo) Sys() any { return nil }
