//go:build !windows

package core

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A socket file an earlier primary left goes once the lock is held; the
// socket is this user's only, and goes with the listener.
func TestPrimarySocketFile(t *testing.T) {
	shortClaimWaits(t)
	dir := t.TempDir()
	p := filepath.Join(dir, instanceSockName)
	if err := os.WriteFile(p, []byte("left"), 0o644); err != nil {
		t.Fatal(err)
	}
	a := openLock(t, dir)
	shown := servePrimary(t, a)
	fi, err := os.Stat(p)
	if err != nil {
		t.Fatal(err)
	}
	if fi.Mode()&os.ModeSocket == 0 || fi.Mode().Perm() != 0o600 {
		t.Fatalf("socket %v", fi.Mode())
	}
	if err := sendShow(dir); err != nil {
		t.Fatal(err)
	}
	waitShown(t, shown, 1)
	a.ReleaseRunning()
	if _, err := os.Stat(p); !os.IsNotExist(err) {
		t.Fatalf("socket left after the listener closed: %v", err)
	}
}

// A copy that is not the primary never removes the socket.
func TestPrimarySecondKeepsSocket(t *testing.T) {
	shortClaimWaits(t)
	dir := t.TempDir()
	servePrimary(t, openLock(t, dir))
	b := openLock(t, dir)
	if got := b.Claim(""); got != ClaimShown {
		t.Fatal(got)
	}
	b.Close()
	if err := sendShow(dir); err != nil {
		t.Fatalf("the primary's socket went with the second copy: %v", err)
	}
}

// A config dir too long for sun_path: the socket goes to this user's own
// dir in the temp dir, under a name hashed from the config dir.
func TestPrimaryLongSocketPath(t *testing.T) {
	shortClaimWaits(t)
	orig := maxSocketPath
	t.Cleanup(func() { maxSocketPath = orig })
	maxSocketPath = 10
	// t.TempDir is too long for sun_path on macOS (/var/folders/...): the
	// stand-in temp dir has to be short, as the real one is.
	tmp, err := os.MkdirTemp("/tmp", "tm")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(tmp) })
	t.Setenv("XDG_RUNTIME_DIR", "")
	t.Setenv("TMPDIR", tmp)
	dir := t.TempDir()
	p, err := instanceSocketPath(dir)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(p, tmp) || !strings.HasSuffix(p, instanceHash(dir)+".sock") {
		t.Fatalf("socket at %s", p)
	}
	shown := servePrimary(t, openLock(t, dir))
	b := openLock(t, dir)
	if got := b.Claim(""); got != ClaimShown {
		t.Fatal(got)
	}
	waitShown(t, shown, 1)
	// Another user's dir (here: one others may open) is refused.
	if err := os.Chmod(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := instanceSocketPath(dir); err == nil {
		t.Fatal("a dir others may open was kept")
	}
	if err := os.Chmod(filepath.Dir(p), 0o700); err != nil {
		t.Fatal(err)
	}
	// A link in its place is refused too.
	link := filepath.Join(tmp, "link-target")
	if err := os.Mkdir(link, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := privateTempDir(link); err != nil {
		t.Fatal(err)
	}
	ln := filepath.Join(tmp, "a-link")
	if err := os.Symlink(link, ln); err != nil {
		t.Fatal(err)
	}
	if err := privateTempDir(ln); err == nil {
		t.Fatal("a link was kept")
	}
	if err := privateTempDir(filepath.Join(tmp, "missing", "x")); err == nil {
		t.Fatal("made a dir under a missing one")
	}
	// Still too long in the temp dir: no socket.
	t.Setenv("TMPDIR", filepath.Join(tmp, strings.Repeat("d", 120)))
	if err := os.MkdirAll(os.TempDir(), 0o700); err != nil {
		t.Fatal(err)
	}
	if _, err := instanceSocketPath(dir); err == nil {
		t.Fatal("a path longer than sun_path")
	}
	if _, err := dialInstance(dir); err == nil {
		t.Fatal("dialed with no path")
	}
	c := openLock(t, t.TempDir())
	if c.Claim("") != ClaimPrimary {
		t.Fatal("not primary")
	}
	c.dir = dir
	if err := c.ServeShow(func() bool { return true }); err == nil {
		t.Fatal("listened with no path")
	}
}

// The user's runtime dir comes before the temp dir; a relative one is not
// taken.
func TestSocketBase(t *testing.T) {
	run := t.TempDir()
	t.Setenv("XDG_RUNTIME_DIR", run)
	if socketBase() != run {
		t.Fatal(socketBase())
	}
	t.Setenv("XDG_RUNTIME_DIR", "relative")
	if socketBase() != os.TempDir() {
		t.Fatal(socketBase())
	}
}
