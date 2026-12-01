//go:build !windows

package main

import (
	"net"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

// zellijFakeSockets makes a socket dir and a session info dir: each socket
// in socks is a listening unix socket, each metadata entry a session's
// metadata file naming it.
func zellijFakeSockets(t *testing.T, socks []string, metadata map[string]string) (sockDir, infoDir string) {
	t.Helper()
	// Short: a unix socket path must fit in sun_path.
	base, err := os.MkdirTemp("", "zs")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(base) })
	sockDir, infoDir = filepath.Join(base, "s"), filepath.Join(base, "i")
	if err := os.Mkdir(sockDir, 0o700); err != nil {
		t.Fatal(err)
	}
	for _, s := range socks {
		l, err := net.Listen("unix", filepath.Join(sockDir, s))
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { l.Close() })
	}
	for id, name := range metadata {
		dir := filepath.Join(infoDir, id)
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		body := "name " + name + "\ntabs {\n    tab {\n        name \"Tab #1\"\n    }\n}\n"
		if err := os.WriteFile(filepath.Join(dir, zellijMetadataFile), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return sockDir, infoDir
}

// zellijFakeOwner maps a socket's base name to the pid of its server; a
// socket not in pids has no server.
func zellijFakeOwner(pids map[string]int) func(string) (int, error) {
	return func(path string) (int, error) {
		if fi, err := os.Lstat(path); err != nil || fi.Mode()&os.ModeSocket == 0 {
			return 0, errZellijServerNotFound
		}
		if pid, ok := pids[filepath.Base(path)]; ok {
			return pid, nil
		}
		return 0, errZellijServerNotFound
	}
}

// zellijFakeEnviron gives each pid a ZELLIJ_SESSION_NAME.
func zellijFakeEnviron(names map[int]string) func(int) ([]string, bool) {
	return func(pid int) ([]string, bool) {
		name, ok := names[pid]
		if !ok {
			return nil, false
		}
		return []string{"PATH=/bin", "ZELLIJ_SESSION_NAME=" + name}, true
	}
}

func TestZellijFindServerBySessionName(t *testing.T) {
	// Zellij 0.45 names the socket after the session; its server's
	// environment and metadata are never needed.
	sockDir, infoDir := zellijFakeSockets(t, []string{"dbgmain"}, nil)
	owner := zellijFakeOwner(map[string]int{"dbgmain": 41})
	pid, err := zellijFindServerIn(sockDir, infoDir, "dbgmain", owner, zellijFakeEnviron(nil))
	if err != nil || pid != 41 {
		t.Fatalf("got %d %v, want 41", pid, err)
	}
	if _, err := zellijFindServerIn(sockDir, infoDir, "other", owner, zellijFakeEnviron(nil)); err == nil {
		t.Fatal("a session with no socket was found")
	}
}

func TestZellijFindServerBySessionID(t *testing.T) {
	// Zellij 0.46 names the socket after a session id; the metadata the
	// server writes holds the name, also after a rename.
	sockDir, infoDir := zellijFakeSockets(t,
		[]string{"97a7cc0bfff1", "29f5e16b3dfd"},
		map[string]string{"97a7cc0bfff1": `"dbgmain"`, "29f5e16b3dfd": `"renamed"`, "0123456789ab": `"gone"`})
	// The lock file beside a socket is not a socket.
	os.WriteFile(filepath.Join(sockDir, ".29f5e16b3dfd.lock"), nil, 0o600)
	owner := zellijFakeOwner(map[string]int{"97a7cc0bfff1": 51, "29f5e16b3dfd": 52})
	// The environment keeps the name the server started with: never used
	// once the metadata names the session.
	environ := zellijFakeEnviron(map[int]string{51: "dbgmain", 52: "before"})
	for session, want := range map[string]int{"dbgmain": 51, "renamed": 52} {
		pid, err := zellijFindServerIn(sockDir, infoDir, session, owner, environ)
		if err != nil || pid != want {
			t.Fatalf("%s: got %d %v, want %d", session, pid, err, want)
		}
	}
	for _, session := range []string{"before", "gone", "97a7cc0bfff1"} {
		if pid, err := zellijFindServerIn(sockDir, infoDir, session, owner, environ); err == nil {
			t.Fatalf("%s found: %d", session, pid)
		}
	}
}

func TestZellijFindServerBeforeMetadata(t *testing.T) {
	// A server that has not written its metadata yet (its socket just made)
	// is named by the ZELLIJ_SESSION_NAME it started with.
	sockDir, infoDir := zellijFakeSockets(t, []string{"9f265d0d94e1", "29f5e16b3dfd"}, map[string]string{"29f5e16b3dfd": `"older"`})
	owner := zellijFakeOwner(map[string]int{"9f265d0d94e1": 61, "29f5e16b3dfd": 62})
	environ := zellijFakeEnviron(map[int]string{61: "fresh", 62: "fresh"})
	pid, err := zellijFindServerIn(sockDir, infoDir, "fresh", owner, environ)
	if err != nil || pid != 61 {
		t.Fatalf("got %d %v, want 61", pid, err)
	}
	// Past zellijMetadataYoung with still no metadata, the environment
	// names it no longer.
	zellijAgeSocket(t, sockDir, "9f265d0d94e1")
	if pid, err := zellijFindServerIn(sockDir, infoDir, "fresh", owner, environ); err == nil {
		t.Fatalf("an old socket without metadata was found: %d", pid)
	}
}

// zellijAgeSocket makes sock in sockDir older than zellijMetadataYoung.
func zellijAgeSocket(t *testing.T, sockDir, sock string) {
	t.Helper()
	old := time.Now().Add(-2 * zellijMetadataYoung)
	if err := os.Chtimes(filepath.Join(sockDir, sock), old, old); err != nil {
		t.Fatal(err)
	}
}

// Two renames, X "a" to "b" and Y "c" to "a", with metadata this server
// cannot read: X's environment still says "a", yet only the metadata may
// name a session, so "a" is not found rather than found as X; once the
// metadata reads, it is Y.
func TestZellijFindServerRenamedWithoutMetadata(t *testing.T) {
	sockDir, infoDir := zellijFakeSockets(t, []string{"aaaaaaaaaaa1", "aaaaaaaaaaa2"},
		map[string]string{"aaaaaaaaaaa1": `r"b"`, "aaaaaaaaaaa2": `r"a"`})
	owner := zellijFakeOwner(map[string]int{"aaaaaaaaaaa1": 91, "aaaaaaaaaaa2": 92})
	environ := zellijFakeEnviron(map[int]string{91: "a", 92: "c"})
	// Young sockets too: a metadata file there is never stood in for.
	if pid, err := zellijFindServerIn(sockDir, infoDir, "a", owner, environ); err == nil {
		t.Fatalf("a renamed session was found by its old name: %d", pid)
	}
	// Metadata in another cache dir (absent here), sockets past
	// zellijMetadataYoung: nothing found either.
	other := filepath.Join(filepath.Dir(infoDir), "elsewhere")
	zellijAgeSocket(t, sockDir, "aaaaaaaaaaa1")
	zellijAgeSocket(t, sockDir, "aaaaaaaaaaa2")
	if pid, err := zellijFindServerIn(sockDir, other, "a", owner, environ); err == nil {
		t.Fatalf("found through a starting environment: %d", pid)
	}
	for id, name := range map[string]string{"aaaaaaaaaaa1": `"b"`, "aaaaaaaaaaa2": `"a"`} {
		os.WriteFile(filepath.Join(infoDir, id, zellijMetadataFile), []byte("name "+name+"\n"), 0o600)
	}
	if pid, err := zellijFindServerIn(sockDir, infoDir, "a", owner, environ); err != nil || pid != 92 {
		t.Fatalf("got %d %v, want 92", pid, err)
	}
}

func TestZellijSocketYoung(t *testing.T) {
	now := time.Now()
	for d, want := range map[time.Duration]bool{
		0: true, zellijMetadataYoung: true, zellijMetadataYoung + time.Millisecond: false,
		-500 * time.Millisecond: true, -time.Second: false,
	} {
		if got := zellijSocketYoung(now.Add(-d), now); got != want {
			t.Errorf("age %v: %v", d, got)
		}
	}
}

func TestZellijFindServerFailsClosed(t *testing.T) {
	// Two sockets naming the session (a rename the metadata has not caught
	// up with): neither is taken.
	sockDir, infoDir := zellijFakeSockets(t, []string{"aaaaaaaaaaa1", "aaaaaaaaaaa2", "aaaaaaaaaaa3"},
		map[string]string{"aaaaaaaaaaa1": `"twice"`, "aaaaaaaaaaa2": `"twice"`, "aaaaaaaaaaa3": `"dead"`})
	owner := zellijFakeOwner(map[string]int{"aaaaaaaaaaa1": 71, "aaaaaaaaaaa2": 72})
	environ := zellijFakeEnviron(nil)
	if pid, err := zellijFindServerIn(sockDir, infoDir, "twice", owner, environ); err == nil {
		t.Fatalf("an ambiguous name was found: %d", pid)
	}
	// A socket nobody listens on (a server that crashed) is not a server.
	if pid, err := zellijFindServerIn(sockDir, infoDir, "dead", owner, environ); err == nil {
		t.Fatalf("a dead socket was found: %d", pid)
	}
	// A name with the shape of a session id is never taken from the socket
	// of that id, which is another session's.
	if pid, err := zellijFindServerIn(sockDir, infoDir, "aaaaaaaaaaa1", owner, environ); err == nil {
		t.Fatalf("another session's socket was taken: %d", pid)
	}
	// A missing socket dir finds nothing.
	if _, err := zellijFindServerIn(filepath.Join(sockDir, "none"), infoDir, "twice", owner, environ); err == nil {
		t.Fatal("found without a socket dir")
	}
}

func TestZellijFindServerSessionIDNamedSession(t *testing.T) {
	// A session whose name has the shape of an id, run without a session
	// index (its socket named after it), is found through its metadata.
	sockDir, infoDir := zellijFakeSockets(t, []string{"0123456789ab"}, map[string]string{"0123456789ab": `"0123456789ab"`})
	owner := zellijFakeOwner(map[string]int{"0123456789ab": 81})
	pid, err := zellijFindServerIn(sockDir, infoDir, "0123456789ab", owner, zellijFakeEnviron(nil))
	if err != nil || pid != 81 {
		t.Fatalf("got %d %v, want 81", pid, err)
	}
}

func TestZellijMetadataNameRefusals(t *testing.T) {
	dir := t.TempDir()
	good := filepath.Join(dir, "good.kdl")
	os.WriteFile(good, []byte("name \"main\"\n"), 0o600)
	if name, st := zellijMetadataName(good); st != zellijMetaKnown || name != "main" {
		t.Fatalf("got %q %v", name, st)
	}
	// No file: absent, the only state a starting environment may stand in
	// for.
	if _, st := zellijMetadataName(filepath.Join(dir, "none.kdl")); st != zellijMetaAbsent {
		t.Fatalf("missing file = %v", st)
	}
	unreadable := func(what, path string) {
		t.Helper()
		if _, st := zellijMetadataName(path); st != zellijMetaUnreadable {
			t.Errorf("%s = %v, want unreadable", what, st)
		}
	}
	link := filepath.Join(dir, "link.kdl")
	os.Symlink(good, link)
	unreadable("a symlink", link)
	fifo := filepath.Join(dir, "fifo.kdl")
	if err := unix.Mkfifo(fifo, 0o600); err == nil {
		unreadable("a fifo", fifo)
	}
	unreadable("a directory", dir)
	// A name in a form not parsed here (a raw string) names nothing.
	raw := filepath.Join(dir, "raw.kdl")
	os.WriteFile(raw, []byte("name r\"main\"\n"), 0o600)
	unreadable("a raw string", raw)
	// Only the head of the file is read: a name past it is not seen.
	far := filepath.Join(dir, "far.kdl")
	os.WriteFile(far, []byte(strings.Repeat("// pad\n", zellijMetadataMax/7+1)+"name \"main\"\n"), 0o600)
	unreadable("a name past the limit", far)
	old := fileOwner
	fileOwner = func(os.FileInfo) (int, bool) { return os.Getuid() + 1, true }
	t.Cleanup(func() { fileOwner = old })
	unreadable("another user's file", good)
}

func TestParseZellijMetadataName(t *testing.T) {
	for in, want := range map[string]string{
		"name \"main\"\ntabs {\n}\n":       "main",
		"name \"q\\\"b\\\\c dé\\tt\"\n":    "q\"b\\c dé\tt",
		"name \"a\\/b\\n\\r\\b\\f\"   \n":  "a/b\n\r\b\f",
		"name \"\\u{41}\\u{1F600}x\"\n":    "A\U0001F600x",
		"// comment\nname \"later\"\n":     "later",
		"name \"crlf\"\r\ntabs {\r\n}\r\n": "crlf",
	} {
		got, ok := parseZellijMetadataName([]byte(in))
		if !ok || got != want {
			t.Errorf("%q: got %q %v, want %q", in, got, ok, want)
		}
	}
	for _, in := range []string{
		"",
		"tabs {\n    name \"Tab #1\"\n}\n", // only a top-level name counts
		"name \"open\n",
		"name \"x\" extra\n",
		"name \"bad\\q\"\n",
		"name \"\\u{110000}\"\n",
		"name \"\\u{}\"\n",
		"name \"\\u41\"\n",
		"name \"trail\\",
		"name bare\n",
	} {
		if got, ok := parseZellijMetadataName([]byte(in)); ok {
			t.Errorf("%q: got %q", in, got)
		}
	}
}

func TestZellijIsSessionID(t *testing.T) {
	for name, want := range map[string]bool{
		"97a7cc0bfff1": true, "0123456789ab": true, "97A7CC0BFFF1": false,
		"97a7cc0bfff": false, "97a7cc0bfff12": false, "97a7cc0bfffg": false, "main": false,
	} {
		if got := zellijIsSessionID(name); got != want {
			t.Errorf("%q: %v", name, got)
		}
	}
}

func TestZellijSessionInfoDir(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	if runtime.GOOS == "darwin" {
		want := filepath.Join(home, "Library", "Caches", "org.Zellij-Contributors.Zellij", zellijContractDir, "session_info")
		if got := zellijSessionInfoDir(); got != want {
			t.Fatalf("got %s, want %s", got, want)
		}
		return
	}
	t.Setenv("XDG_CACHE_HOME", "/x/cache")
	if got, want := zellijSessionInfoDir(), filepath.Join("/x/cache", "zellij", zellijContractDir, "session_info"); got != want {
		t.Fatalf("got %s, want %s", got, want)
	}
	// A relative XDG_CACHE_HOME is ignored, as Zellij ignores it.
	t.Setenv("XDG_CACHE_HOME", "rel")
	if got, want := zellijSessionInfoDir(), filepath.Join(home, ".cache", "zellij", zellijContractDir, "session_info"); got != want {
		t.Fatalf("got %s, want %s", got, want)
	}
}
