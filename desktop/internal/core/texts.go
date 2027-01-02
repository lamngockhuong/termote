package core

import (
	"embed"
	"encoding/json"
	"strings"
)

// The app's own words, a file per language (texts/<locale>.json) that holds
// its texts by key, in two sections:
//
//   - native: the native dialogs and menu (native_text.go), the pages the app
//     makes itself (offline, install, server action, update, app too old, the
//     app's own update) and the status messages they show. A page's text is
//     written into its HTML as it is, so it may hold markup: what fills it is
//     escaped first. A message (*.msg.*) is stored, then escaped as it is
//     shown: it holds no markup.
//   - notify: the notifications, with the words of pwa/public/notify-sw.js.
//
// A text with verbs takes the same arguments, in the same order, in every
// language.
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
