package core

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"
)

// stubHostname makes the computer's name host (or err) for one test.
func stubHostname(t *testing.T, host string, err error) {
	t.Helper()
	old := hostname
	hostname = func() (string, error) { return host, err }
	t.Cleanup(func() { hostname = old })
}

func TestDeviceNameFor(t *testing.T) {
	long := strings.Repeat("é", 40) // 80 bytes
	for _, tc := range []struct{ host, want string }{
		{"studio", "Desktop (studio)"},
		{"Studio-MacBook-Pro.local", "Desktop (Studio-MacBook-Pro)"},
		{"box.example.com", "Desktop (box)"},
		{"  box \t", "Desktop (box)"},
		{"a\x1b[31mb\x07c‮d​e", "Desktop (a[31mbcde)"},
		{"bad\xffutf8�", "Desktop (badutf8)"},
		{"", "Desktop"},
		{".local", "Desktop"},
		{" ​\x00 ", "Desktop"},
		{long, "Desktop (" + strings.Repeat("é", 27) + ")"},
		{strings.Repeat("x", 53) + " é", "Desktop (" + strings.Repeat("x", 53) + ")"},
	} {
		got := deviceNameFor(tc.host)
		if got != tc.want {
			t.Errorf("deviceNameFor(%q) = %q, want %q", tc.host, got, tc.want)
		}
		// What `termote pair --name` accepts: 1-64 bytes of UTF-8, no
		// control or format characters, no space around it.
		if len(got) > maxDeviceName || !utf8.ValidString(got) || strings.TrimSpace(got) != got {
			t.Errorf("deviceNameFor(%q) = %q is not a valid name", tc.host, got)
		}
	}
}

func TestAppDeviceName(t *testing.T) {
	stubHostname(t, "studio.local", nil)
	if got := appDeviceName(); got != "Desktop (studio)" {
		t.Fatalf("name %q", got)
	}
	stubHostname(t, "studio", errors.New("no name"))
	if got := appDeviceName(); got != plainDeviceName {
		t.Fatalf("name on error %q", got)
	}
}

// A Termote that refuses the computer's name pairs as plain "Desktop"; any
// other refusal is not retried, and a plain name is never run twice.
func TestAutoPairNameFallback(t *testing.T) {
	b := newFakeBackend(t, "serve")
	stubHostname(t, "studio", nil)
	named := b.Target.Command(pairArgs("Desktop (studio)")...)
	plain := b.Target.Command(pairArgs(plainDeviceName)...)
	f := &fakeRunner{on: func(argv []string) ([]byte, error) {
		if has(argv, "--name=Desktop (studio)") {
			return nil, refused("--name must be 1-64 bytes, without control characters or spaces around it")
		}
		return pairAnswer(goodCode, "full", "native"), nil
	}}
	ans, minted := autoPair(context.Background(), f.run, b)
	if !ans.OK || !minted {
		t.Fatalf("fallback: %+v %v", ans, minted)
	}
	if len(f.ran) != 2 || !slices.Equal(f.ran[0], named) || !slices.Equal(f.ran[1], plain) {
		t.Fatalf("ran %q", f.ran)
	}

	// The plain name refused as well: the refusal is shown, no third run.
	f = &fakeRunner{on: func([]string) ([]byte, error) { return nil, refused("--name must be 1-64 bytes") }}
	if ans, _ := autoPair(context.Background(), f.run, b); ans.Error != "auto_refused" || len(f.ran) != 2 {
		t.Fatalf("both refused: %+v ran %q", ans, f.ran)
	}

	// The name split into arguments by whatever ran the CLI: the same.
	f = &fakeRunner{on: func(argv []string) ([]byte, error) {
		if has(argv, "--name=Desktop (studio)") {
			return nil, refused("pair takes no arguments (name the device with --name)")
		}
		return pairAnswer(goodCode, "full", "native"), nil
	}}
	if ans, _ := autoPair(context.Background(), f.run, b); !ans.OK || len(f.ran) != 2 {
		t.Fatalf("split name: %+v ran %q", ans, f.ran)
	}

	// Another refusal is not about the name: one run.
	f = &fakeRunner{on: func([]string) ([]byte, error) { return nil, refused("too many pairing codes waiting") }}
	if ans, _ := autoPair(context.Background(), f.run, b); ans.Error != "auto_too_many_codes" || len(f.ran) != 1 {
		t.Fatalf("other refusal: %+v ran %q", ans, f.ran)
	}

	// No usable computer name: plain "Desktop" from the start, run once.
	stubHostname(t, "", nil)
	f = &fakeRunner{on: func([]string) ([]byte, error) { return nil, refused("--name must be 1-64 bytes") }}
	if ans, _ := autoPair(context.Background(), f.run, b); ans.Error != "auto_refused" || len(f.ran) != 1 || !slices.Equal(f.ran[0], plain) {
		t.Fatalf("plain: %+v ran %q", ans, f.ran)
	}

	// A 2.38.x CLI (text) falls back the same way.
	stubHostname(t, "studio", nil)
	b238 := newFakeBackend(t, "v2.38")
	text := "  Code: " + goodCode + " (full access, works once, until 15:04)\n"
	f = &fakeRunner{on: func(argv []string) ([]byte, error) {
		switch {
		case has(argv, "status"):
			return []byte(`{"supervisor":"systemd"}`), nil
		case has(argv, "--json"):
			return nil, refused("flag provided but not defined: -json")
		case has(argv, "--name=Desktop (studio)"):
			return nil, refused("--name must be 1-64 bytes")
		}
		return []byte(text), nil
	}}
	ans, minted = autoPair(context.Background(), f.run, b238)
	if !ans.OK || !minted || len(f.ran) != 4 || !slices.Equal(f.ran[3], b238.Target.Command(pairTextArgs(plainDeviceName)...)) {
		t.Fatalf("2.38 fallback: %+v %v ran %q", ans, minted, f.ran)
	}
}
