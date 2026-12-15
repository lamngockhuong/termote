package main

import (
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"golang.org/x/sys/windows"
)

// newWindowsOpenLocalFixture: a pane root whose path holds a space, as
// C:\Users\<name>\My Projects\repo does.
func newWindowsOpenLocalFixture(t *testing.T) *downloadFixture {
	t.Helper()
	root := filepath.Join(plainDir(t), "a b", "root")
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	f := registerFilesRoutes(mux, &filesFakeMux{dir: root, files: true}, hostAllowlist{}, nil)
	f.desktopOpen = true
	return &downloadFixture{root: root, f: f, mux: mux}
}

// A drive path with a space opens; Windows' rules for a program, a shell
// object and the folders Explorer shows apply as for files/open-windows.
func TestFilesOpenLocalWindows(t *testing.T) {
	fx := newWindowsOpenLocalFixture(t)
	const shell = "s.{20D04FE0-3AEA-1069-A2D8-08002B30309D}"
	fx.write(t, "a b.txt", "x")
	fx.write(t, "tool.cmd", "x")
	fx.write(t, "Makefile", "x")
	fx.write(t, "ini/desktop.ini", "x")
	fx.write(t, "ini/x.txt", "x")
	fx.write(t, shell+"/a.txt", "x")
	fx.write(t, "lnk/a.txt", "x")
	fx.write(t, "lnk/b.lnk", "x")
	fx.write(t, "sub/deep/a.txt", "x")
	fx.write(t, "sub/side/desktop.ini", "x")

	res := fx.openLocal(openLocalRequest{Path: "a b.txt"}, fullSession)
	if res.StatusCode != 200 {
		t.Fatalf("a b.txt = %d %s", res.StatusCode, errorCode(t, res))
	}
	if got := decodeOpenLocal(t, res); got.Abs != filepath.Join(fx.root, "a b.txt") || got.Kind != "file" {
		t.Errorf("a b.txt = %+v", got)
	}
	for _, c := range []struct {
		in     openLocalRequest
		status int
		code   string
	}{
		{openLocalRequest{Path: "tool.cmd"}, 403, "runs_program"},
		{openLocalRequest{Path: "tool.cmd", Run: true}, 200, ""},
		// Selected in the root, which Explorer lists: it holds a shell object
		{openLocalRequest{Path: "tool.cmd", Select: true}, 403, "folder_reaches"},
		// Windows asks which program opens a name with no extension
		{openLocalRequest{Path: "Makefile"}, 200, ""},
		// The root holds a shell object and a folder with a desktop.ini;
		// the folder holding the root, listed to select it, holds neither
		{openLocalRequest{Path: "."}, 403, "folder_reaches"},
		{openLocalRequest{Path: ".", Select: true}, 200, ""},
		// A folder holding a desktop.ini, opened or listed to select in it
		{openLocalRequest{Path: "ini"}, 403, "folder_reaches"},
		{openLocalRequest{Path: "ini/x.txt", Select: true}, 403, "folder_reaches"},
		{openLocalRequest{Path: "ini/x.txt"}, 200, ""},
		// A shell object on the way runs its handler, select or not
		{openLocalRequest{Path: shell + "/a.txt"}, 403, "runs_program"},
		{openLocalRequest{Path: shell + "/a.txt", Select: true}, 403, "runs_program"},
		{openLocalRequest{Path: shell}, 403, "runs_program"},
		{openLocalRequest{Path: shell, Select: true}, 403, "runs_program"},
		{openLocalRequest{Path: shell + "/a.txt", Run: true}, 200, ""},
		// A shortcut beside the item Explorer selects
		{openLocalRequest{Path: "lnk/a.txt", Select: true}, 403, "folder_reaches"},
		{openLocalRequest{Path: "lnk"}, 403, "folder_reaches"},
		// A folder the navigation pane shows on the way
		{openLocalRequest{Path: "sub/deep"}, 403, "folder_reaches"},
		{openLocalRequest{Path: "sub/deep/a.txt", Select: true}, 403, "folder_reaches"},
	} {
		res := fx.openLocal(c.in, fullSession)
		if res.StatusCode != c.status || c.code != "" && errorCode(t, res) != c.code {
			t.Errorf("%+v = %d, want %d %s", c.in, res.StatusCode, c.status, c.code)
		}
	}
}

// A junction inside the root is refused as a link; one above it, where the
// server never resolved, is refused as a folder Explorer reaches out of. A
// root Windows reads as another path is refused before anything is read.
func TestFilesOpenLocalWindowsLinks(t *testing.T) {
	fx := newWindowsOpenLocalFixture(t)
	fx.write(t, "real/a.txt", "x")
	mklinkJ(t, filepath.Join(fx.root, "j"), filepath.Join(fx.root, "real"))
	for _, p := range []string{"j", "j/a.txt"} {
		if res := fx.openLocal(openLocalRequest{Path: p}, fullSession); res.StatusCode != 403 || errorCode(t, res) != "symlink" {
			t.Errorf("%s = %d", p, res.StatusCode)
		}
	}
	above := filepath.Join(plainDir(t), "above")
	mklinkJ(t, above, filepath.Join(fx.root, "real"))
	if _, err := fx.f.checkOpenLocal(filesRoot{Root: above}, openLocalRequest{Path: "a.txt"}); err != errWSLReaches {
		t.Errorf("a junction above the root: %v", err)
	}
	if link, err := windowsLinksOnWay(filepath.Join(above, "a.txt")); !link || err != nil {
		t.Errorf("windowsLinksOnWay through a junction = %v, %v", link, err)
	}
	if link, err := windowsLinksOnWay(filepath.Join(fx.root, "real", "a.txt")); link || err != nil {
		t.Errorf("windowsLinksOnWay = %v, %v", link, err)
	}
	if _, err := windowsLinksOnWay(filepath.Join(fx.root, "nope", "a.txt")); err == nil {
		t.Error("no error for a missing path")
	}
	// A symbolic link needs developer mode or an admin
	if err := os.Symlink(filepath.Join(fx.root, "real"), filepath.Join(fx.root, "s")); err == nil {
		if link, err := windowsLinksOnWay(filepath.Join(fx.root, "s", "a.txt")); !link || err != nil {
			t.Errorf("windowsLinksOnWay through a symlink = %v, %v", link, err)
		}
	}

	comma := filepath.Join(plainDir(t), "x,y")
	if err := os.MkdirAll(comma, 0o755); err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(comma, "a.txt"), "x")
	if _, err := fx.f.checkOpenLocal(filesRoot{Root: comma}, openLocalRequest{Path: "a.txt"}); err != errWSLName {
		t.Errorf("a root with a comma: %v", err)
	}
}

// The id is the volume's serial and the file's index: the same for two
// links to one file, another for another file.
func TestFileIDWindows(t *testing.T) {
	dir := plainDir(t)
	a, b, c := filepath.Join(dir, "a.txt"), filepath.Join(dir, "b.txt"), filepath.Join(dir, "c.txt")
	writeFile(t, a, "x")
	writeFile(t, c, "y")
	if err := os.Link(a, b); err != nil {
		t.Fatal(err)
	}
	ida, err := fileID(a, nil)
	if err != nil {
		t.Fatal(err)
	}
	if idb, _ := fileID(b, nil); idb != ida {
		t.Errorf("hard links: %q != %q", idb, ida)
	}
	if idc, _ := fileID(c, nil); idc == ida || idc == "" {
		t.Errorf("another file: %q, %q", idc, ida)
	}
	if _, err := fileID(filepath.Join(dir, "nope"), nil); err == nil {
		t.Error("no error for a missing file")
	}
	j := filepath.Join(dir, "j")
	mklinkJ(t, j, dir)
	if _, err := fileID(j, nil); err != errCreateSymlink {
		t.Errorf("a junction: %v", err)
	}
}

func TestIsLinkTag(t *testing.T) {
	const rp = windows.FILE_ATTRIBUTE_REPARSE_POINT
	for _, c := range []struct {
		attrs, tag uint32
		want       bool
	}{
		{rp, windows.IO_REPARSE_TAG_SYMLINK, true},
		{rp | windows.FILE_ATTRIBUTE_DIRECTORY, windows.IO_REPARSE_TAG_MOUNT_POINT, true},
		{rp, 0x9000701a, false}, // a OneDrive placeholder (IO_REPARSE_TAG_CLOUD_6)
		{rp, 0x8000001b, false}, // an app execution alias (IO_REPARSE_TAG_APPEXECLINK)
		{windows.FILE_ATTRIBUTE_DIRECTORY, windows.IO_REPARSE_TAG_MOUNT_POINT, false},
	} {
		if got := isLinkTag(c.attrs, c.tag); got != c.want {
			t.Errorf("isLinkTag(%#x, %#x) = %v", c.attrs, c.tag, got)
		}
	}
}
