package core

import (
	"bytes"
	"encoding/binary"
)

// What makes a system run an item whose name reads as a document, beside
// the name and the mode bits the server checks (openMayRun): macOS
// metadata, Linux content. Pure functions, so every OS's tests read them.

// The macOS extended attributes the opener reads (open_file_darwin.go).
const (
	xattrFinderInfo   = "com.apple.FinderInfo"
	xattrResourceFork = "com.apple.ResourceFork"
	xattrOpenWith     = "com.apple.LaunchServices.OpenWith"
	xattrQuarantine   = "com.apple.quarantine"
)

// Finder flags (FinderInfo, big-endian at byte 8 of a file's or a
// folder's): a bundle bit makes LaunchServices take a folder for an app, an
// alias opens what it names.
const (
	finderIsAlias   = 0x8000
	finderHasBundle = 0x2000
)

// macMetaRuns tells why macOS may run the item whose extended attributes
// are attrs (value by name) though its name reads as a document: "metadata"
// for Finder information with a bundle or alias flag (or, on a file, a type
// or creator code: a classic "APPL" is an app), a resource fork, or an
// "open with" of its own; "downloaded" for the quarantine of a file from
// the internet (Gatekeeper asks only of what it takes for a program); ""
// when none. A short Finder information counts: it cannot be read.
func macMetaRuns(attrs map[string][]byte, dir bool) string {
	if fi, ok := attrs[xattrFinderInfo]; ok {
		if len(fi) < 10 {
			return "metadata"
		}
		flags := binary.BigEndian.Uint16(fi[8:10])
		if flags&(finderIsAlias|finderHasBundle) != 0 {
			return "metadata"
		}
		// A folder's first 8 bytes are its window's place, not codes
		if !dir && !bytes.Equal(fi[:8], make([]byte, 8)) {
			return "metadata"
		}
	}
	if len(attrs[xattrResourceFork]) > 0 {
		return "metadata"
	}
	if _, ok := attrs[xattrOpenWith]; ok {
		return "metadata"
	}
	if _, ok := attrs[xattrQuarantine]; ok {
		return "downloaded"
	}
	return ""
}

// contentSniffMax is how much of a file contentRuns reads.
const contentSniffMax = 4096

// contentRuns names the type of a file whose first bytes are head when the
// system may run it as a program or a launcher whatever its name
// (application/x-executable, application/x-shellscript, application/x-desktop
// and the like, as shared-mime-info's magic finds them), else "": a desktop
// opener may pick the app by the content as well as the name.
func contentRuns(head []byte) string {
	switch {
	case bytes.HasPrefix(head, []byte("\x7fELF")):
		return "application/x-executable"
	case bytes.HasPrefix(head, []byte("#!")):
		return "application/x-shellscript"
	case bytes.HasPrefix(head, []byte("MZ")):
		// Wine runs it
		return "application/x-ms-dos-executable"
	case bytes.HasPrefix(head, []byte("\xca\xfe\xba\xbe")):
		return "application/x-java"
	}
	// A launcher's group may follow comments and blank lines; the first
	// group is the one that counts
	for line := range bytes.Lines(head) {
		line = bytes.TrimSpace(bytes.TrimPrefix(line, []byte("\xef\xbb\xbf")))
		if len(line) == 0 || line[0] == '#' {
			continue
		}
		switch {
		case bytes.HasPrefix(line, []byte("[Desktop Entry]")),
			bytes.HasPrefix(line, []byte("[KDE Desktop Entry]")),
			bytes.HasPrefix(line, []byte("[Desktop Action")):
			return "application/x-desktop"
		case bytes.HasPrefix(line, []byte("[Flatpak Ref]")),
			bytes.HasPrefix(line, []byte("[Flatpak Repo]")):
			return "application/vnd.flatpak.ref"
		}
		return ""
	}
	return ""
}
