//go:build production

package core

import (
	"slices"
	"testing"
)

// A release build speaks only the languages it offers, whatever file it
// embeds.
func TestReleaseBuildOffersOnlyItsLanguages(t *testing.T) {
	addTestLanguage(t)
	if speaks("xx") || !speaks("en") || !speaks("vi") {
		t.Fatal("a production build takes a language it does not offer")
	}
	// Every file of texts/ that is not offered, as the page's choice: the
	// app's words stay English.
	for lang := range nativeTexts {
		if slices.Contains(locales, lang) {
			continue
		}
		p := &Prefs{}
		p.Restore(lang)
		if got := NativeText(p.Locale(), "menu.quit"); speaks(lang) || got != nativeTexts["en"]["menu.quit"] {
			t.Errorf("a production build shows %s: %q", lang, got)
		}
	}
}
