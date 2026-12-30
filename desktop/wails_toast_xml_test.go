package main

import (
	"regexp"
	"testing"
)

// A Windows toast whose title, body or button holds an emoji needs a fix
// Wails v3.2.0 lacks, on the fork go.mod replaces it with: go-ole counts
// runes where Windows takes UTF-16 units, so the toast's XML lost its end
// and was refused. Fails when the linked Wails does not have it.
func TestWailsToastKeepsEmoji(t *testing.T) {
	requireForkBase(t, "the toast's emoji fix")
	src := linkedWails(t, "../services/notifications/notifications_windows.go")
	if !regexp.MustCompile(`return xml\.Header \+ escapeNonBMP\(`).MatchString(src) {
		t.Error("the linked Wails does not escape a toast's characters above U+FFFF: a notification with an emoji " +
			"never shows on Windows (see the replace in go.mod)")
	}
}
