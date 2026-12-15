//go:build darwin

package core

import (
	"context"
	"errors"
	"path/filepath"
	"slices"
	"testing"

	"golang.org/x/sys/unix"
)

// macOS: the item's extended attributes, read on its descriptor, ask
// before /usr/bin/open runs; once the user confirmed (run), or to show it
// (open -R), open runs with the path checked.
func TestDarwinOpen(t *testing.T) {
	dir := t.TempDir()
	plain := filepath.Join(dir, "notes.txt")
	writeFile(t, plain, "text", 0o644)
	runs := recordOpeners(t, nil)
	if err := systemOpen(context.Background(), itemOf(t, plain), false, false); err != nil {
		t.Fatal(err)
	}
	if err := systemOpen(context.Background(), itemOf(t, plain), true, false); err != nil {
		t.Fatal(err)
	}
	if want := [][]string{{"/", "/usr/bin/open", plain}, {"/", "/usr/bin/open", "-R", plain}}; !slices.EqualFunc(*runs, want, slices.Equal) {
		t.Fatalf("ran %v", *runs)
	}

	for name, attr := range map[string]struct {
		key, why string
		val      []byte
	}{
		"openwith.txt":   {xattrOpenWith, "metadata", []byte("bplist00")},
		"bundle":         {xattrFinderInfo, "metadata", finderInfo("", finderHasBundle)},
		"downloaded.pdf": {xattrQuarantine, "downloaded", []byte("0081;00000000;Safari;")},
	} {
		p := filepath.Join(dir, name)
		if name == "bundle" {
			if err := unix.Mkdir(p, 0o755); err != nil {
				t.Fatal(err)
			}
		} else {
			writeFile(t, p, "x", 0o644)
		}
		if err := unix.Setxattr(p, attr.key, attr.val, 0); err != nil {
			t.Fatal(err)
		}
		var ask *openRuns
		if err := systemOpen(context.Background(), itemOf(t, p), false, false); !errors.As(err, &ask) || ask.Why != attr.why {
			t.Fatalf("%s: %v", name, err)
		}
		if err := systemOpen(context.Background(), itemOf(t, p), false, true); err != nil {
			t.Fatalf("%s with run: %v", name, err)
		}
	}
	if len(*runs) != 5 {
		t.Fatalf("ran %v", *runs)
	}
	gone := itemOf(t, plain)
	gone.ID = "0:0"
	if err := systemOpen(context.Background(), gone, false, false); err != errOpenChanged {
		t.Fatal(err)
	}
}
