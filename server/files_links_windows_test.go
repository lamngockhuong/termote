package main

import (
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A link to another computer's share, directly or through a link to a local
// folder holding one, is refused before anything opens its target; a link
// that stays on a drive letter resolves as filepath.EvalSymlinks does. A path
// named on a share (a Place the user chose) is not a link and is not refused.
func TestEvalSymlinksRefusesRemoteLinks(t *testing.T) {
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	remote := `\\termote-test.invalid\share\f`
	if err := os.Symlink(remote, filepath.Join(dir, "unc")); err != nil {
		t.Skipf("no symbolic links here (Developer Mode off): %v", err)
	}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(os.Mkdir(filepath.Join(dir, "sub"), 0o700))
	must(os.Symlink(remote, filepath.Join(dir, "sub", "unc")))
	must(os.Symlink(filepath.Join(dir, "sub"), filepath.Join(dir, "tosub")))
	must(os.Symlink(`\\?\UNC\termote-test.invalid\share`, filepath.Join(dir, "longunc")))
	must(os.WriteFile(filepath.Join(dir, "sub", "a.txt"), []byte("a"), 0o600))
	must(os.Symlink(`sub\a.txt`, filepath.Join(dir, "local")))
	// A relative target whose ".." comes after another link: that link is
	// followed first, as EvalSymlinks does, so its share is seen.
	must(os.Symlink(`unc\..\sub`, filepath.Join(dir, "through")))
	for _, p := range []string{
		filepath.Join(dir, "unc"),
		filepath.Join(dir, "unc", "deeper"),
		filepath.Join(dir, "tosub", "unc"),
		filepath.Join(dir, "longunc"),
		filepath.Join(dir, "through"),
		filepath.Join(dir, "through", "a.txt"),
		dir + `\unc\..\sub\a.txt`,
		dir + `\tosub\unc\..\a.txt`,
	} {
		if _, err := evalSymlinks(p); !errors.Is(err, errRemoteLink) {
			t.Errorf("evalSymlinks(%s) = %v, want errRemoteLink", p, err)
		}
	}
	if got, err := evalSymlinks(filepath.Join(dir, "local")); err != nil || got != filepath.Join(dir, "sub", "a.txt") {
		t.Errorf("local link = %q, %v", got, err)
	}
	if got, err := evalSymlinks(filepath.Join(dir, "tosub", "a.txt")); err != nil || got != filepath.Join(dir, "sub", "a.txt") {
		t.Errorf("link to a local folder = %q, %v", got, err)
	}
	if got, err := evalSymlinks(dir + `\tosub\..\sub\a.txt`); err != nil || got != filepath.Join(dir, "sub", "a.txt") {
		t.Errorf("a link then .. = %q, %v", got, err)
	}
	// resolvedPath, which the tree, search and the deny lists use, keeps the
	// link itself.
	if got := resolvedPath(filepath.Join(dir, "unc")); got != filepath.Join(dir, "unc") {
		t.Errorf("resolvedPath = %q", got)
	}
}

func TestDriveVolume(t *testing.T) {
	for v, want := range map[string]bool{
		"C:": true, "z:": true, `\\?\C:`: true,
		"": false, `\\host\share`: false, `\\?\UNC\host\share`: false, `\\.\pipe`: false, "1:": false,
	} {
		if got := driveVolume(v); got != want {
			t.Errorf("driveVolume(%q) = %v, want %v", v, got, want)
		}
	}
}

// The trash's sweep never stats a deleted file's old path through a folder
// that became a link to another computer's share.
func TestTrashSweepRefusesRemoteLinkOnPath(t *testing.T) {
	tt := newTestTrash(t)
	root := plainDir(t)
	if err := os.Symlink(`\\termote-test.invalid\share`, filepath.Join(root, "sub")); err != nil {
		t.Skipf("no symbolic links here (Developer Mode off): %v", err)
	}
	if err := trashPathCheck(filepath.Join(root, "sub", "back.txt")); !errors.Is(err, errRemoteLink) {
		t.Fatalf("check = %v, want errRemoteLink", err)
	}
	id := randomHex(16)
	writeFile(t, filepath.Join(tt.dir, id), "data")
	tt.mu.Lock()
	tt.writeRecordLocked(id, trashRecord{Root: root, Path: "sub/back.txt", Kind: "file", DeletedAt: tt.clock})
	tt.mu.Unlock()
	tt.sweep()
	if !tt.has(id) || !tt.has(id+".json") {
		t.Error("the entry left the trash")
	}
}

// The link check walks a path as filepath.EvalSymlinks does: "." and ".."
// parts, a link rooted on the drive without a volume, a file in the middle
// of the path and a loop of links, all on the drive here.
func TestCheckLocalLinksWalksAsEvalSymlinks(t *testing.T) {
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "sub"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "sub", "a.txt"), []byte("a"), 0o600); err != nil {
		t.Fatal(err)
	}
	rooted := dir[len(filepath.VolumeName(dir)):] + `\sub`
	if err := os.Symlink(rooted, filepath.Join(dir, "rooted")); err != nil {
		t.Skipf("no symbolic links here (Developer Mode off): %v", err)
	}
	if err := os.Symlink(filepath.Join(dir, "self"), filepath.Join(dir, "self")); err != nil {
		t.Fatal(err)
	}
	paths := []string{dir + `\.\sub\a.txt`, dir + `\sub\..\sub\a.txt`}
	// A target rooted without a volume is on the working directory's drive:
	// it leads to sub only when the temp dir is on that drive too.
	if wd, err := os.Getwd(); err == nil && strings.EqualFold(filepath.VolumeName(wd), filepath.VolumeName(dir)) {
		paths = append(paths, dir+`\rooted\a.txt`)
	} else if err := checkLocalLinks(dir + `\rooted\a.txt`); err != nil {
		t.Errorf("a link rooted on the working directory's drive = %v", err)
	}
	for _, p := range paths {
		want, err := filepath.EvalSymlinks(p)
		if err != nil {
			t.Fatal(err)
		}
		if got, err := evalSymlinks(p); err != nil || got != want {
			t.Errorf("evalSymlinks(%s) = %q, %v, want %q", p, got, err, want)
		}
	}
	vol := filepath.VolumeName(dir)
	for _, p := range []string{dir + `\sub\a.txt\x`, vol + `\..\..` + dir[len(vol):]} {
		if err := checkLocalLinks(p); err != nil {
			t.Errorf("checkLocalLinks(%s) = %v", p, err)
		}
	}
	if err := checkLocalLinks(filepath.Join(dir, "self", "x")); !errors.Is(err, errRemoteLink) {
		t.Errorf("a loop of links = %v, want errRemoteLink", err)
	}
}

// A file the agent named on a drive, through a folder that is a link to a
// share, is refused before anything follows the link.
func TestMentionedFileThroughRemoteLinkRefused(t *testing.T) {
	var p string
	fx := newMentionedFixture(t, func(fx *mentionedFixture) string {
		p = filepath.Join(fx.base, "pane", "lnk", "notes.md")
		return transcriptLine("see " + p)
	})
	if err := os.Symlink(`\\192.0.2.1\s`, filepath.Join(fx.base, "pane", "lnk")); err != nil {
		t.Skipf("no symbolic links here (Developer Mode off): %v", err)
	}
	if code, out := fx.open(t, p, false); code != http.StatusForbidden {
		t.Fatalf("open = %d %v", code, out)
	}
}
