//go:build production

package core

import "testing"

// A release build speaks only the languages it offers, whatever file it
// embeds.
func TestReleaseBuildOffersOnlyItsLanguages(t *testing.T) {
	addTestLanguage(t)
	if speaks("xx") || !speaks("en") || !speaks("vi") {
		t.Fatal("a production build takes a language it does not offer")
	}
}
