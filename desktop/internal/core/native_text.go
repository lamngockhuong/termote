package core

import "fmt"

// The app's native dialogs and menu speak the language the page chose
// (Prefs.Locale), as its notifications do (texts/<locale>.json, read by texts.go). What a CLI
// or a server answers (an error, a question of machine add) stays as it was
// written.

// localLabel is this computer's target label (NativeTarget), in English:
// the app's own words, unlike a WSL distro's name.
const localLabel = "This computer"

// NativeText is the text key of the native dialogs and menu in lang
// (English when lang has none), formatted with a when given. An argument
// that is this computer's label takes lang's words for it inside a sentence.
func NativeText(lang, key string, a ...any) string {
	s, ok := nativeTexts[lang][key]
	if !ok {
		s = nativeTexts["en"][key]
	}
	if len(a) == 0 {
		return s
	}
	for i, v := range a {
		if v == localLabel {
			a[i] = NativeText(lang, "target.localInText")
		}
	}
	return fmt.Sprintf(s, a...)
}

// TargetName is a target's label in lang standing alone (a menu item, a
// button): this computer's in lang's words, a WSL distro's as it is.
func TargetName(lang, label string) string {
	if label == localLabel {
		return NativeText(lang, "target.local")
	}
	return label
}

// langOf is the language lang reports; English when nil.
func langOf(lang func() string) string {
	if lang == nil {
		return "en"
	}
	return lang()
}
