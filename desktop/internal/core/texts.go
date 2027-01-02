package core

import (
	"embed"
	"encoding/json"
	"strings"
)

// The app's own words, a file per language (texts/<locale>.json) that holds
// its texts by key, in two sections:
//
//   - native: the native dialogs and menu (native_text.go), the comments of
//     the .desktop files it writes (desktopComments), the pages the app
//     makes itself (offline, install, server action, update, app too old, the
//     app's own update) and the status messages they show. A page's text is
//     written into its HTML as it is, so it may hold markup: what fills it is
//     escaped first. A message (*.msg.*) is stored, then escaped as it is
//     shown: it holds no markup.
//   - notify: the notifications, with the words of pwa/public/notify-sw.js.
//
// English and Vietnamese are complete. Any other language may lack texts, and
// shows the English ones (lookupText); its file may come before the app offers
// it (locales in prefs.go). A text with verbs takes the same arguments in every
// language, in another order with indexed verbs (%[2]s), and holds the markup
// of its English and no other (texts_test.go).
//
//go:embed texts/*.json
var textFiles embed.FS

// nativeTexts and texts are the sections native and notify, by language.
var nativeTexts, texts = loadTexts()

// loadTexts reads the embedded files. They are the app's own, so one that
// cannot be read is a mistake in them, which stops the app at once.
func loadTexts() (native, notify map[string]map[string]string) {
	files, err := textFiles.ReadDir("texts")
	if err != nil {
		panic(err)
	}
	native, notify = map[string]map[string]string{}, map[string]map[string]string{}
	for _, f := range files {
		data, err := textFiles.ReadFile("texts/" + f.Name())
		if err != nil {
			panic(err)
		}
		var t struct{ Native, Notify map[string]string }
		if err := json.Unmarshal(data, &t); err != nil {
			panic("texts/" + f.Name() + ": " + err.Error())
		}
		lang := strings.TrimSuffix(f.Name(), ".json")
		native[lang], notify[lang] = t.Native, t.Notify
	}
	return native, notify
}

// lookupText is the text key of table in lang: the English one when lang has
// none or an empty one, and the key itself when English has none either, so
// that no title, button or notification is ever empty.
func lookupText(table map[string]map[string]string, lang, key string) string {
	for _, l := range []string{lang, "en"} {
		if s := table[l][key]; strings.TrimSpace(s) != "" {
			return s
		}
	}
	return key
}

// noteText is the text key of the notifications in lang.
func noteText(lang, key string) string { return lookupText(texts, lang, key) }
