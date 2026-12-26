package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func lanTestFile(t *testing.T) string {
	t.Helper()
	return filepath.Join(t.TempDir(), "conf", "lan-networks.json")
}

func corruptCopies(t *testing.T, path string) []string {
	t.Helper()
	m, err := filepath.Glob(path + ".corrupt-*")
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func TestLANNetworkStoreTrust(t *testing.T) {
	path := lanTestFile(t)
	if s, err := readLANFile(path); err != nil || s.Block || s.Corrupt || len(s.Networks) != 0 {
		t.Fatalf("no file: %+v %v", s, err)
	}
	other := testNet("192.0.2.1", testMACOther, "192.0.2.0/24")
	ids, err := trustLANNetworks(path, []lanNetwork{testHome, testHome, other})
	if err != nil || len(ids) != 2 {
		t.Fatalf("trust: %v %v", ids, err)
	}
	if again, err := trustLANNetworks(path, []lanNetwork{testHome}); err != nil || len(again) != 0 {
		t.Errorf("trusted again: %v %v", again, err)
	}
	s, err := readLANFile(path)
	if err != nil || len(s.Networks) != 2 || !s.trusts(testHome) || !s.trusts(other) || s.trusts(testNet("192.0.2.1", testMACHome, "192.0.2.0/25")) {
		t.Errorf("read back: %+v %v", s, err)
	}
	if runtime.GOOS != "windows" {
		if fi, _ := os.Stat(path); fi.Mode().Perm() != 0o600 {
			t.Errorf("mode %v", fi.Mode())
		}
	}
}

func TestLANNetworkStoreFull(t *testing.T) {
	path := lanTestFile(t)
	var nets []lanNetwork
	for i := range maxLANNetworks {
		nets = append(nets, testNet("192.0.2.1", fmt.Sprintf("02:00:5e:00:00:%02x", i), "192.0.2.0/24"))
	}
	if ids, err := trustLANNetworks(path, nets); err != nil || len(ids) != maxLANNetworks {
		t.Fatal(err)
	}
	if ids, err := trustLANNetworks(path, []lanNetwork{testHome}); !errors.Is(err, errLANNetworksFull) || ids != nil {
		t.Errorf("one more: %v %v", ids, err)
	}
}

// A file that cannot be used trusts nothing, counts as block on, and is kept
// beside the new one once the user changes something.
func TestLANNetworkStoreCorrupt(t *testing.T) {
	good := `{"id":"0123456789abcdef","gateway":"192.0.2.1","mac":"` + testMACHome + `","subnet":"192.0.2.0/24"}`
	many := strings.TrimSuffix(strings.Repeat(good+",", maxLANNetworks+1), ",")
	for name, content := range map[string]string{
		"not JSON":       `{"block": false, "networks": [` + testMACHome,
		"empty":          ``,
		"bad id":         `{"networks":[` + strings.Replace(good, "0123456789abcdef", "home", 1) + `]}`,
		"same id twice":  `{"networks":[` + good + `,` + good + `]}`,
		"bad MAC":        `{"networks":[` + strings.Replace(good, testMACHome, "home", 1) + `]}`,
		"upper case MAC": `{"networks":[` + strings.Replace(good, testMACHome, strings.ToUpper(testMACHome), 1) + `]}`,
		"subnet not one": `{"networks":[` + strings.Replace(good, "192.0.2.0/24", "192.0.2.9/24", 1) + `]}`,
		"IPv6 gateway":   `{"networks":[` + strings.Replace(good, `"192.0.2.1"`, `"2001:db8::1"`, 1) + `]}`,
		"no gateway":     `{"networks":[` + strings.Replace(good, `"192.0.2.1"`, `""`, 1) + `]}`,
		"too many":       `{"networks":[` + many + `]}`,
	} {
		path := lanTestFile(t)
		writeFile(t, path, content)
		s, err := readLANFile(path)
		if err == nil || !s.Corrupt || !s.Block || len(s.Networks) != 0 {
			t.Errorf("%s: %+v %v", name, s, err)
			continue
		}
		if strings.Contains(err.Error(), testMACHome) {
			t.Errorf("%s: the error holds a MAC: %v", name, err)
		}
		if ids, err := trustLANNetworks(path, []lanNetwork{testHome}); err != nil || len(ids) != 1 {
			t.Errorf("%s: trust: %v", name, err)
			continue
		}
		if s, err := readLANFile(path); err != nil || !s.trusts(testHome) || !s.Block {
			t.Errorf("%s: repaired: %+v %v", name, s, err)
		}
		if c := corruptCopies(t, path); len(c) != 1 || string(mustRead(t, c[0])) != content {
			t.Errorf("%s: copies %v", name, c)
		}
	}
}

// A change that is refused leaves an unusable file where it is.
func TestLANNetworkStoreCorruptKept(t *testing.T) {
	path := lanTestFile(t)
	writeFile(t, path, "broken")
	if err := changeLANFile(path, func(*lanFile) error { return errUnknownLANNetwork }); !errors.Is(err, errUnknownLANNetwork) {
		t.Fatal(err)
	}
	if string(mustRead(t, path)) != "broken" || len(corruptCopies(t, path)) != 0 {
		t.Error("the file was moved")
	}
}

func TestLANNetworkStoreUnwritable(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "conf"), "a file")
	if _, err := trustLANNetworks(filepath.Join(dir, "conf", "lan-networks.json"), []lanNetwork{testHome}); err == nil {
		t.Error("saved under a file")
	}
}

func TestLANNetworkStoreReload(t *testing.T) {
	buf := captureLockedLog(t)
	path := lanTestFile(t)
	s := &lanStore{path: path}
	if got := s.load(); got.Block || got.Corrupt {
		t.Fatalf("no file: %+v", got)
	}
	if _, err := trustLANNetworks(path, []lanNetwork{testHome}); err != nil {
		t.Fatal(err)
	}
	if got := s.load(); !got.trusts(testHome) {
		t.Error("a new file was not read")
	}
	writeFile(t, path, `{"networks":["`+testMACHome+`"]}`)
	for range 3 {
		if got := s.load(); !got.Corrupt || !got.Block {
			t.Errorf("broken: %+v", got)
		}
	}
	if logs := buf.String(); strings.Count(logs, "cannot be used") != 1 || !strings.Contains(logs, "termote network block off") || strings.Contains(logs, testMACHome) {
		t.Errorf("log:\n%s", logs)
	}
	os.Remove(path)
	if got := s.load(); got.Corrupt || got.Block {
		t.Errorf("removed: %+v", got)
	}
}

// While a file that cannot be used is replaced it stays where it is, so
// nobody reads the blocking as off in between, nor after a write that failed;
// also where the file system has no hard links.
func TestLANNetworkStoreCorruptReplaced(t *testing.T) {
	write, link := writeLANFile, linkLANFile
	defer func() { writeLANFile, linkLANFile = write, link }()
	noLink := func(string, string) error { return errors.New("no hard links") }
	for name, l := range map[string]func(string, string) error{"link": link, "copy": noLink} {
		linkLANFile = l
		path := lanTestFile(t)
		writeFile(t, path, "broken")
		meanwhile := func() {
			c := corruptCopies(t, path)
			if s, _ := readLANFile(path); !s.Corrupt || !s.Block || len(c) != 1 || string(mustRead(t, c[0])) != "broken" {
				t.Errorf("%s: meanwhile: %+v, copies %v", name, s, c)
			}
		}
		writeLANFile = func(string, string, string, string, []byte, bool) error {
			meanwhile()
			return errors.New("disk full")
		}
		if _, err := trustLANNetworks(path, []lanNetwork{testHome}); err == nil {
			t.Errorf("%s: no error", name)
		}
		if string(mustRead(t, path)) != "broken" || len(corruptCopies(t, path)) != 0 {
			t.Errorf("%s: the file did not stay as it was", name)
		}
		writeLANFile = func(store, dir, prefix, p string, data []byte, strict bool) error {
			meanwhile()
			return write(store, dir, prefix, p, data, strict)
		}
		if _, err := trustLANNetworks(path, []lanNetwork{testHome}); err != nil {
			t.Errorf("%s: %v", name, err)
		}
		if s, err := readLANFile(path); err != nil || !s.Block || !s.trusts(testHome) || len(corruptCopies(t, path)) != 1 {
			t.Errorf("%s: replaced: %+v %v", name, s, err)
		}
	}
}

// What can neither be linked nor copied (a directory here) stays: the change
// fails, and blocking goes on counting as on.
func TestLANNetworkStoreCannotKeep(t *testing.T) {
	path := lanTestFile(t)
	if err := os.MkdirAll(path, 0o700); err != nil {
		t.Fatal(err)
	}
	if _, err := trustLANNetworks(path, []lanNetwork{testHome}); err == nil || !strings.Contains(err.Error(), "move it away by hand") {
		t.Errorf("got %v", err)
	}
	if s, _ := readLANFile(path); !isDir(path) || !s.Block || !s.Corrupt || len(corruptCopies(t, path)) != 0 {
		t.Errorf("after: %+v", s)
	}
}
