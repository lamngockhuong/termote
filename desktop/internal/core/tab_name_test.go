package core

import (
	"encoding/json"
	"os"
	"slices"
	"testing"
)

// The page (tab-auto-name.test.ts) and its service worker (notify-sw.test.ts)
// are held to the same cases.
func TestAutoTabNameAsThePage(t *testing.T) {
	raw, err := os.ReadFile("../../../pwa/src/utils/tab-auto-name-cases.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct {
		Name string      `json:"name"`
		Tab  snapshotTab `json:"tab"`
		Want string      `json:"want"`
	}
	if err := json.Unmarshal(raw, &cases); err != nil || len(cases) < 50 {
		t.Fatalf("%d cases: %v", len(cases), err)
	}
	for _, c := range cases {
		if got := autoTabName(c.Tab); got != c.Want {
			t.Errorf("%s: %q, want %q", c.Name, got, c.Want)
		}
	}
}

// What a title joined on one line never holds, and every way a cluster goes
// on or ends.
func TestGraphemes(t *testing.T) {
	for _, want := range [][]string{
		nil,
		{"a", "\r\n", "\n", "\r", "b"},
		{"\u0301", "\u200b", "\u0301"},
		{"🇻🇳", "🇻🇳", "🇻", "a"},
		{"각", "각", "가", "가"},
		{"\ua960\u1100\u1160\ud7b0\u11a8\ud7cb", "\u1100"},
		{"\u0600a", "\u0d4eക", "\u0600", "\n"},
		{"👍🏽", "👍", "a\u200d", "👍", "👍\u0301\u200d👍", "👍\u200d", "a"},
		{"क्\u200dक", "क\u200d", "क", "क्\u200c", "क", "क्\u0301ष", "a\u094d", "क"},
		{"का", "က", "ာ", "\u2065", "\U00016d67\U00016d67"},
	} {
		var s string
		for _, g := range want {
			s += g
		}
		if got := graphemes(s); !slices.Equal(got, want) {
			t.Errorf("%+q: %+q, want %+q", s, got, want)
		}
	}
}
