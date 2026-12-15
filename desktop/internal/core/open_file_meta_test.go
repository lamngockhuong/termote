package core

import "testing"

// finderInfo is a 32-byte Finder information with codes (a file's type
// and creator, or a folder's window place) and flags.
func finderInfo(codes string, flags uint16) []byte {
	b := make([]byte, 32)
	copy(b, codes)
	b[8], b[9] = byte(flags>>8), byte(flags)
	return b
}

// macOS: a bundle or alias flag, a file's type or creator, a resource
// fork, an "open with" of its own ask as metadata; a quarantine as
// downloaded; a color label, a folder's window place, an empty resource
// fork or nothing at all do not.
func TestMacMetaRuns(t *testing.T) {
	for _, c := range []struct {
		name  string
		attrs map[string][]byte
		dir   bool
		want  string
	}{
		{"none", map[string][]byte{}, false, ""},
		{"color label", map[string][]byte{xattrFinderInfo: finderInfo("", 0x000e)}, false, ""},
		{"folder window", map[string][]byte{xattrFinderInfo: finderInfo("\x00\x10\x00\x20\x01\x00\x02\x00", 0)}, true, ""},
		{"bundle folder", map[string][]byte{xattrFinderInfo: finderInfo("", finderHasBundle)}, true, "metadata"},
		{"alias", map[string][]byte{xattrFinderInfo: finderInfo("", finderIsAlias)}, false, "metadata"},
		{"app type", map[string][]byte{xattrFinderInfo: finderInfo("APPL????", 0)}, false, "metadata"},
		{"creator", map[string][]byte{xattrFinderInfo: finderInfo("\x00\x00\x00\x00ttxt", 0)}, false, "metadata"},
		{"short", map[string][]byte{xattrFinderInfo: {1, 2}}, false, "metadata"},
		{"resource fork", map[string][]byte{xattrResourceFork: {0}}, false, "metadata"},
		{"empty fork", map[string][]byte{xattrResourceFork: {}}, false, ""},
		{"open with", map[string][]byte{xattrOpenWith: nil}, false, "metadata"},
		{"quarantine", map[string][]byte{xattrQuarantine: nil}, false, "downloaded"},
		{"metadata first", map[string][]byte{xattrQuarantine: nil, xattrOpenWith: nil}, false, "metadata"},
	} {
		if got := macMetaRuns(c.attrs, c.dir); got != c.want {
			t.Fatalf("%s: %q", c.name, got)
		}
	}
}

// Linux: a program, a script, a Windows program, a Java class, a launcher
// or a Flatpak reference by content; text, an image, an INI file or a
// launcher group after another group are not.
func TestContentRuns(t *testing.T) {
	for head, want := range map[string]string{
		"\x7fELF\x02\x01\x01":                       "application/x-executable",
		"#!/usr/bin/env python3\n":                  "application/x-shellscript",
		"MZ\x90\x00":                                "application/x-ms-dos-executable",
		"\xca\xfe\xba\xbe\x00":                      "application/x-java",
		"[Desktop Entry]\nExec=x\n":                 "application/x-desktop",
		"\xef\xbb\xbf# c\n\n  [Desktop Entry]\n":    "application/x-desktop",
		"[KDE Desktop Entry]\n":                     "application/x-desktop",
		"[Desktop Action new]\n":                    "application/x-desktop",
		"[Flatpak Ref]\nUrl=x\n":                    "application/vnd.flatpak.ref",
		"[Flatpak Repo]\n":                          "application/vnd.flatpak.ref",
		"":                                          "",
		"hello\n":                                   "",
		"\x89PNG\r\n":                               "",
		"# only comments\n\n":                       "",
		"[core]\nbare = false\n[Desktop Entry]\n":   "",
		" #! not first\n":                           "",
		"%PDF-1.7\n":                                "",
		"\xef\xbb\xbf[Settings]\n[Desktop Entry]\n": "",
	} {
		if got := contentRuns([]byte(head)); got != want {
			t.Fatalf("%q: %q", head, got)
		}
	}
	if (&openRuns{Why: "content"}).Error() == "" {
		t.Fatal("no message")
	}
}
