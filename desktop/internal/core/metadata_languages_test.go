package core

import (
	"encoding/xml"
	"fmt"
	"io"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"
)

// The system shows a few words of the app itself: macOS's dialogs and menu
// items (in the languages Info.plist names), the Windows setup, and the
// comments of the Linux entries. Each place names its languages on its own, so
// these tests read the files and hold each list equal to locales.

// systemLanguage is how macOS and NSIS name a language. To offer one, add its
// row here, then what the tests say is missing.
type systemLanguage struct {
	mac  string // CFBundleLocalizations
	nsis string // MUI_LANGUAGE; upper-cased, LangString's ${LANG_<name>}
}

var systemLanguages = map[string]systemLanguage{
	"en": {"en", "English"},
	"vi": {"vi", "Vietnamese"},
}

// metadataPaths are the files by the name the problems give them, and
// writtenEntries the entries the app writes (the text of each comment).
var (
	metadataPaths = map[string]string{
		"Info.plist":                      "../../build/darwin/Info.plist",
		"installer.nsi":                   "../../build/windows/installer.nsi",
		"termote-desktop.desktop":         "../../build/linux/termote-desktop.desktop",
		"termote-desktop-package.desktop": "../../build/linux/termote-desktop-package.desktop",
	}
	writtenEntries = map[string]string{"autostart entry": "entry.autostart", "link entry": "entry.link"}
)

func readMetadata(t *testing.T) map[string]string {
	t.Helper()
	files := map[string]string{}
	for name, path := range metadataPaths {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		files[name] = strings.ReplaceAll(string(data), "\r\n", "\n")
	}
	for name, key := range writtenEntries {
		files[name] = "[Desktop Entry]\n" + desktopComments(key)
	}
	return files
}

// metadataProblems is where files differ from the languages langs.
func metadataProblems(langs []string, names map[string]systemLanguage, files map[string]string) (problems []string) {
	bad := func(format string, a ...any) { problems = append(problems, fmt.Sprintf(format, a...)) }
	var mac, nsis, comments []string
	for _, lang := range langs {
		n, ok := names[lang]
		if !ok {
			bad("%s has no row in systemLanguages", lang)
			continue
		}
		mac, nsis = append(mac, n.mac), append(nsis, n.nsis)
		if lang == "en" {
			comments = append(comments, "Comment")
		} else {
			comments = append(comments, "Comment["+strings.ReplaceAll(lang, "-", "_")+"]")
		}
	}

	if got := plistStrings(files["Info.plist"], "CFBundleLocalizations"); !slices.Equal(got, mac) {
		bad("Info.plist: CFBundleLocalizations %q, want %q", got, mac)
	}
	for name, data := range files {
		if strings.HasSuffix(name, ".desktop") || strings.HasSuffix(name, " entry") {
			if p := commentProblem(data, comments); p != "" {
				bad("%s: %s", name, p)
			}
		}
	}

	nsi := files["installer.nsi"]
	var setup []string
	for _, m := range regexp.MustCompile(`(?m)^!insertmacro MUI_LANGUAGE "(\w+)"$`).FindAllStringSubmatch(nsi, -1) {
		setup = append(setup, m[1])
	}
	if !slices.Equal(setup, nsis) {
		bad("installer.nsi: MUI_LANGUAGE %q, want %q", setup, nsis)
	}
	// The texts of each name, by language: one each, or one per !if branch.
	texts := map[string]map[string][]string{}
	langStrings := regexp.MustCompile(`(?m)^\s*LangString (\w+) \$\{LANG_(\w+)\} "(.+)"$`).FindAllStringSubmatch(nsi, -1)
	if n := strings.Count(nsi, "LangString "); n == 0 || n != len(langStrings) {
		bad("installer.nsi: %d LangString lines, %d read", n, len(langStrings))
	}
	for _, m := range langStrings {
		if texts[m[1]] == nil {
			texts[m[1]] = map[string][]string{}
		}
		texts[m[1]][m[2]] = append(texts[m[1]][m[2]], m[3])
	}
	for name, own := range texts {
		for _, n := range nsis {
			if got, want := len(own[strings.ToUpper(n)]), len(own["ENGLISH"]); got != want || got == 0 {
				bad("installer.nsi: %s has %d texts in %s, %d in English", name, got, n, want)
			}
		}
		if len(own) != len(nsis) {
			bad("installer.nsi: %s is in %d languages, want %d", name, len(own), len(nsis))
		}
	}
	// Both tell the user to choose an item of the app's own menu.
	for _, name := range []string{"Running", "Pending"} {
		for _, lang := range langs {
			quit := nativeTexts[lang]["menu.quit"]
			for _, text := range texts[name][strings.ToUpper(names[lang].nsis)] {
				if quit == "" || !strings.Contains(text, quit) {
					bad("installer.nsi: %s in %s does not name the menu's %q", name, lang, quit)
				}
			}
		}
	}
	return problems
}

// commentProblem is what is wrong with the comments of a .desktop file, whose
// keys are to be keys, one after the other.
func commentProblem(data string, keys []string) string {
	if !utf8.ValidString(data) {
		return "not UTF-8"
	}
	var got []string
	last := -1
	for i, line := range strings.Split(data, "\n") {
		if !strings.HasPrefix(line, "Comment") {
			continue
		}
		key, text, ok := strings.Cut(line, "=")
		if !ok || strings.TrimSpace(text) == "" {
			return fmt.Sprintf("%q has no text", line)
		}
		if last >= 0 && i != last+1 {
			return key + " is not next to the other comments"
		}
		got, last = append(got, key), i
	}
	if !slices.Equal(got, keys) {
		return fmt.Sprintf("comments %q, want %q", got, keys)
	}
	return ""
}

// plistStrings are the strings of the array key holds at the top of a property
// list; nil when there is none.
func plistStrings(data, key string) (out []string) {
	dec := xml.NewDecoder(strings.NewReader(data))
	depth, el, last, in := 0, "", "", false
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			return out
		}
		if err != nil {
			return []string{err.Error()}
		}
		switch v := tok.(type) {
		case xml.StartElement:
			depth++
			el = v.Name.Local
			if depth == 3 {
				in = el == "array" && last == key
			}
		case xml.EndElement:
			depth--
			el = ""
		case xml.CharData:
			if el == "key" && depth == 3 {
				last = string(v)
			} else if el == "string" && depth == 4 && in {
				out = append(out, string(v))
			}
		}
	}
}

func TestMetadataLanguages(t *testing.T) {
	for _, p := range metadataProblems(locales, systemLanguages, readMetadata(t)) {
		t.Error(p)
	}
}

// A language offered without its entries is told for every place, and so is an
// entry left out, or the menu's item under another name.
func TestMetadataLanguagesMissing(t *testing.T) {
	files := readMetadata(t)
	more := append(slices.Clone(locales), "xx")
	if p := metadataProblems(more, systemLanguages, files); !slices.Contains(p, "xx has no row in systemLanguages") {
		t.Errorf("no row: %q", p)
	}
	names := map[string]systemLanguage{"xx": {"xx", "Xish"}}
	for lang, n := range systemLanguages {
		names[lang] = n
	}
	got := strings.Join(metadataProblems(more, names, files), "\n")
	places := []string{"Info.plist: ", "installer.nsi: MUI_LANGUAGE", "installer.nsi: Running has 0 texts in Xish"}
	for name := range files {
		if name != "Info.plist" && name != "installer.nsi" {
			places = append(places, name+": comments")
		}
	}
	for _, place := range places {
		if !strings.Contains(got, place) {
			t.Errorf("a new language: nothing about %q in\n%s", place, got)
		}
	}

	for _, tc := range []struct{ name, file, old, new string }{
		{"no macOS language", "Info.plist", "\t\t<string>vi</string>\n", ""},
		{"no macOS list", "Info.plist", "CFBundleLocalizations", "Other"},
		{"no comment", "termote-desktop.desktop", "Comment[vi]=", "X-Comment[vi]="},
		{"an empty comment", "termote-desktop-package.desktop", "Comment[vi]=", "Comment[vi]=\nX-Old="},
		{"a comment apart", "termote-desktop.desktop", "Comment[vi]=", "Terminal=false\nComment[vi]="},
		{"another encoding", "termote-desktop.desktop", "ổ", "\xf4"},
		{"no setup language", "installer.nsi", "!insertmacro MUI_LANGUAGE \"Vietnamese\"\n", ""},
		{"no setup text", "installer.nsi", "LangString UnInfo ${LANG_VIETNAMESE}", "; "},
		{"another menu item", "installer.nsi", "Hãy chọn Thoát Termote", "Hãy chọn Đóng Termote"},
		{"another English menu item", "installer.nsi", "then choose Quit Termote", "then choose Exit Termote"},
	} {
		changed := map[string]string{}
		for name, data := range files {
			changed[name] = data
		}
		changed[tc.file] = strings.Replace(files[tc.file], tc.old, tc.new, 1)
		if changed[tc.file] == files[tc.file] {
			t.Errorf("%s: %q is not in %s", tc.name, tc.old, tc.file)
		} else if len(metadataProblems(locales, systemLanguages, changed)) == 0 {
			t.Errorf("%s: passes", tc.name)
		}
	}
}
