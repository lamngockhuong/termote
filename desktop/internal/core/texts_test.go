package core

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"
)

// plainTexts are the texts never written into a page as HTML, whose English
// holds a character of HTML that is none of its markup: a native dialog's
// "Settings > Desktop app", and a message's "&&", escaped as it is shown. A
// translation holds as many of each.
var plainTexts = map[string]bool{"shortcut.failedBody": true, "update.msg.noBrew": true}

// scripts/i18n-rules.mjs repeats these rules: change both.
var (
	codeRe = regexp.MustCompile(`<code>([^<>]*)</code>`)
	tagRe  = regexp.MustCompile(`</?[a-zA-Z](?:[^<>"']|"[^"]*"|'[^']*')*>`)
	// urlRe: an address with its scheme, or a bare domain.
	urlRe = regexp.MustCompile(`(?i)(?:[a-z][a-z0-9+.-]*://|[a-z0-9-]+(?:\.[a-z0-9-]+)*\.(?:app|com|dev|io|net|org|sh)\b)[a-z0-9._~/?#@!$&*+,;=%\[\]:-]*`)
)

// explicitVerbs is s with each verb written by the argument it takes
// (%[2]s), as fmt counts them, and those verbs; bad names a % that is none.
func explicitVerbs(s string) (out string, verbs []string, bad string) {
	var b strings.Builder
	arg := 1
	for i := 0; i < len(s); {
		if s[i] != '%' {
			b.WriteByte(s[i])
			i++
			continue
		}
		start := i
		i++
		flags := i
		for i < len(s) && strings.IndexByte("+-# 0123456789.", s[i]) >= 0 {
			i++
		}
		mods := s[flags:i]
		if i < len(s) && s[i] == '[' {
			end := strings.IndexByte(s[i:], ']')
			n, err := 0, error(nil)
			if end > 0 {
				n, err = strconv.Atoi(s[i+1 : i+end])
			}
			if end < 0 || err != nil || n < 1 {
				return "", nil, s[start:]
			}
			arg = n
			i += end + 1
		}
		if i == len(s) {
			return "", nil, s[start:]
		}
		c, size := utf8.DecodeRuneInString(s[i:])
		i += size
		verb := "%%"
		switch {
		case c == '%' && s[start:i] == "%%":
		case strings.ContainsRune("vTtbcdoOqxXUeEfFgGsp", c):
			verb = fmt.Sprintf("%%%s[%d]%c", mods, arg, c)
			arg++
		default:
			return "", nil, s[start:i]
		}
		verbs = append(verbs, verb)
		b.WriteString(verb)
	}
	return b.String(), verbs, ""
}

// textParts are the parts of a text that are the same in every language.
type textParts struct {
	verbs, tags, code, urls, stray []string
}

// partsOf reads s's parts, and says what is wrong with s alone.
func partsOf(s string) (p textParts, problem string) {
	s, verbs, bad := explicitVerbs(s)
	if bad != "" {
		return p, fmt.Sprintf("a %% that is no verb: %q", bad)
	}
	p.verbs = verbs
	for _, m := range codeRe.FindAllStringSubmatch(s, -1) {
		p.code = append(p.code, m[1])
	}
	for _, u := range urlRe.FindAllString(s, -1) {
		p.urls = append(p.urls, strings.TrimRight(u, ".,:;!?"))
	}
	p.tags = tagRe.FindAllString(s, -1)
	// Each closing tag closes the last one open.
	var open []string
	for _, t := range p.tags {
		name := strings.ToLower(strings.FieldsFunc(t, func(r rune) bool { return strings.ContainsRune("</> \t\n", r) })[0])
		if !strings.HasPrefix(t, "</") {
			open = append(open, name)
		} else if len(open) == 0 || open[len(open)-1] != name {
			return p, t + " closes no open tag"
		} else {
			open = open[:len(open)-1]
		}
	}
	if len(open) > 0 {
		return p, fmt.Sprintf("%v left open", open)
	}
	for _, c := range tagRe.ReplaceAllString(codeRe.ReplaceAllString(s, ""), "") {
		if strings.ContainsRune("<>&", c) {
			p.stray = append(p.stray, string(c))
		}
	}
	for _, l := range [][]string{p.verbs, p.tags, p.code, p.urls, p.stray} {
		slices.Sort(l)
	}
	return p, ""
}

// textProblems is what is wrong with text, the one of key in some language,
// whose English is english. A page writes its texts into its HTML unescaped,
// so this is what keeps a translation from adding markup to one.
func textProblems(key, english, text string) (problems []string) {
	want, problem := partsOf(english)
	if problem != "" {
		return []string{"English: " + problem}
	}
	if strings.TrimSpace(text) == "" {
		return []string{"empty"}
	}
	got, problem := partsOf(text)
	if problem != "" {
		return []string{problem}
	}
	if !plainTexts[key] && len(got.stray) > 0 {
		problems = append(problems, fmt.Sprintf("holds %q outside a tag", got.stray))
	}
	for _, c := range []struct {
		name      string
		want, got []string
	}{
		{"verbs", want.verbs, got.verbs}, {"tags", want.tags, got.tags}, {"<code>", want.code, got.code},
		{"addresses", want.urls, got.urls}, {"< > &", want.stray, got.stray},
	} {
		if !slices.Equal(c.want, c.got) {
			problems = append(problems, fmt.Sprintf("%s %q, English %q", c.name, c.got, c.want))
		}
	}
	return problems
}

// English and Vietnamese have every text; another language may lack some,
// but has no unknown or empty one. Each text, English too, holds the verbs,
// the markup and the addresses of its English and no others.
func TestTextsComplete(t *testing.T) {
	for section, table := range map[string]map[string]map[string]string{"native": nativeTexts, "notify": texts} {
		english := table["en"]
		for lang, own := range table {
			if (lang == "en" || lang == "vi") && len(own) == 0 {
				t.Errorf("%s: no %s texts", lang, section)
			}
			for key, text := range own {
				en, ok := english[key]
				if !ok {
					t.Errorf("%s: %s %q is not an English key", lang, section, key)
					continue
				}
				for _, p := range textProblems(key, en, text) {
					t.Errorf("%s: %s %q: %s", lang, section, key, p)
				}
			}
			if lang != "en" && lang != "vi" {
				continue
			}
			for key := range english {
				if _, ok := own[key]; !ok {
					t.Errorf("%s: %s %q has no text", lang, section, key)
				}
			}
		}
		for _, lang := range locales {
			if _, ok := table[lang]; !ok {
				t.Errorf("%s is offered and has no %s texts", lang, section)
			}
		}
	}
}

// A file has the two sections and no other, and no key twice: the later one
// would win in silence.
func TestTextFiles(t *testing.T) {
	files, err := textFiles.ReadDir("texts")
	if err != nil || len(files) < len(locales) {
		t.Fatal(files, err)
	}
	for _, f := range files {
		data, err := textFiles.ReadFile("texts/" + f.Name())
		if err != nil {
			t.Fatal(err)
		}
		if p := fileProblem(data); p != "" {
			t.Errorf("%s: %s", f.Name(), p)
		}
	}
	for _, c := range readTextCases(t).Files {
		if p := fileProblem([]byte(c.Source)); (p == "") != c.OK {
			t.Errorf("%s: %q, want fine %v", c.Name, p, c.OK)
		}
	}
}

func fileProblem(data []byte) string {
	if !json.Valid(data) {
		return "no JSON"
	}
	d := json.NewDecoder(bytes.NewReader(data))
	var at []map[string]bool
	key := true
	sections := map[string]bool{}
	for {
		tok, err := d.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return err.Error()
		}
		switch v := tok.(type) {
		case json.Delim:
			if v == '{' {
				at = append(at, map[string]bool{})
			} else {
				at = at[:len(at)-1]
			}
			key = true
		case string:
			if !key {
				key = true
				continue
			}
			if at[len(at)-1][v] {
				return fmt.Sprintf("%q twice", v)
			}
			at[len(at)-1][v] = true
			if len(at) == 1 {
				sections[v] = true
			} else {
				key = false
			}
		}
	}
	if !maps.Equal(sections, map[string]bool{"native": true, "notify": true}) {
		return fmt.Sprintf("sections %v", slices.Sorted(maps.Keys(sections)))
	}
	return ""
}

// textCases are texts and files the checks above let through or refuse.
// scripts/i18n-rules.mjs has the same rules for the release, and its test
// (tests/test-i18n-status.mjs) reads the same file.
type textCases struct {
	Texts []struct {
		Name, Key, English, Text string
		OK                       bool
	}
	Files []struct {
		Name, Source string
		OK           bool
	}
}

func readTextCases(t *testing.T) (c textCases) {
	t.Helper()
	data, err := os.ReadFile("testdata/text-cases.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, &c); err != nil {
		t.Fatal(err)
	}
	if len(c.Texts) == 0 || len(c.Files) == 0 {
		t.Fatal("no cases")
	}
	return c
}

// What the check of a translation lets through, and what it refuses.
func TestTextProblems(t *testing.T) {
	for _, c := range readTextCases(t).Texts {
		if p := textProblems(c.Key, c.English, c.Text); (len(p) == 0) != c.OK {
			t.Errorf("%s: %q: %v, want fine %v", c.Name, c.Text, p, c.OK)
		}
	}
}

// The arguments the test reads are those fmt takes.
func TestExplicitVerbs(t *testing.T) {
	args := []any{"a", "b", "c"}
	for _, s := range []string{"%s %s %s", "%[3]s %[1]s %s", "%[2]q, %s and %[1]v", "%% %5s %-3s %s"} {
		got, _, bad := explicitVerbs(s)
		if bad != "" || fmt.Sprintf(got, args...) != fmt.Sprintf(s, args...) {
			t.Errorf("%q reads %q (%q)", s, got, bad)
		}
	}
}

// addTestLanguage adds the language xx with one text of a dialog, one of a
// page and one of a notification, and an empty one of each section, for the
// test's run.
func addTestLanguage(t *testing.T) {
	t.Helper()
	nativeTexts["xx"] = map[string]string{"cancel": "XX-cancel", "server.confirm.stop": "XX-stop %[1]s?", "page.retry": "XX-retry", "menu.reload": ""}
	texts["xx"] = map[string]string{"blocked": "XX-blocked", "done": " "}
	t.Cleanup(func() { delete(nativeTexts, "xx"); delete(texts, "xx") })
}

// A language with some texts shows them, and English for the rest: in a
// dialog, the menu, a page, a notification and the answers to one.
func TestTextFallback(t *testing.T) {
	addTestLanguage(t)
	if got := ServerConfirmText("xx", localLabel, ActionStop); got != "XX-stop This computer?" {
		t.Errorf("dialog %q", got)
	}
	if got, want := ServerConfirmText("xx", localLabel, ActionRestart), ServerConfirmText("en", localLabel, ActionRestart); got != want {
		t.Errorf("dialog %q, English %q", got, want)
	}
	if got := NativeText("xx", "menu.reload"); got != "Reload" {
		t.Errorf("an empty text shows %q", got)
	}
	page := offlinePage("xx", OfflineInfo{Target: "T", Missing: true}, false)
	if !strings.Contains(page, "XX-retry") {
		t.Errorf("page: %s", page)
	}
	if got, want := strings.NewReplacer("XX-retry", NativeText("en", "page.retry"), `lang="xx"`, `lang="en"`).Replace(page),
		offlinePage("en", OfflineInfo{Target: "T", Missing: true}, false); got != want {
		t.Errorf("page differs from English by more than its text:\n%s\n%s", got, want)
	}

	f, b := newTestFeed(t, "serve")
	f.proxy.Prefs.locale = "xx"
	n, ok := f.compose(context.Background(), b, feedEvent{Kind: "blocked", GroupID: "$1", TabID: "@1", PaneID: "%1"})
	if !ok || n.Title != "XX-blocked" {
		t.Errorf("notification %+v", n)
	}
	for kind, title := range map[string]string{"done": "Agent finished", "settings": "An agent proposes settings changes", "schedule_missed": "A scheduled run did not start"} {
		n, ok := f.compose(context.Background(), b, feedEvent{Kind: kind, GroupID: "$1", TabID: "@1", PaneID: "%1"})
		if !ok || n.Title != title {
			t.Errorf("%s: %+v", kind, n)
		}
	}
	if got := WaitingLabel("xx", WaitingAgent{}); got != "Agent — "+NativeText("en", "menu.waitingDone") {
		t.Errorf("waiting agent %q", got)
	}
	agent := newFakeAgent()
	a, notes, _ := testAnswers(agent)
	a.lang = func() string { return "xx" }
	a.answer(context.Background(), "no such token", 0)
	r, replies, _, _ := testReplies(agent)
	r.lang = func() string { return "xx" }
	r.reply(context.Background(), "no such token", "x")
	if len(*notes) != 1 || (*notes)[0].Title != "XX-blocked" || (*notes)[0].Body == "" {
		t.Errorf("answer: %+v", *notes)
	}
	if len(*replies) != 1 || (*replies)[0].Title != "Agent finished" || (*replies)[0].Body == "" {
		t.Errorf("reply: %+v", *replies)
	}
}

// No key, of the code's own or a language's, shows nothing.
func TestTextNeverEmpty(t *testing.T) {
	for _, lang := range []string{"", "en", "vi", "fr"} {
		if NativeText(lang, "no.such.key") == "" || noteText(lang, "noSuchKey") == "" {
			t.Errorf("%q: an unknown key shows nothing", lang)
		}
	}
	for _, heads := range []map[string]string{jobHeads, scheduleHeads} {
		for kind, key := range heads {
			if texts["en"][key] == "" {
				t.Errorf("%s has no text %q", kind, key)
			}
		}
	}
}

// The page cannot pick a language the app does not speak, nor can a file
// edited by hand; a development build also takes one that has a file.
func TestSpeaks(t *testing.T) {
	addTestLanguage(t)
	for _, c := range []struct {
		locale         string
		release, devel bool
	}{{"en", true, true}, {"vi", true, true}, {"xx", false, true}, {"fr", false, false}, {"", false, false}, {"../en", false, false}} {
		if speaksWith(c.locale, false) != c.release || speaksWith(c.locale, true) != c.devel {
			t.Errorf("%q: release %v, development %v", c.locale, speaksWith(c.locale, false), speaksWith(c.locale, true))
		}
	}
	p := &Prefs{OnLocale: func() { t.Error("a language the app does not speak was taken") }}
	w := httptest.NewRecorder()
	p.serveHTTP(w, httptest.NewRequest(http.MethodPost, "/desktop/prefs", strings.NewReader(`{"locale":"fr"}`)))
	if w.Code != http.StatusNoContent || p.Locale() != "en" {
		t.Errorf("fr: %d, %s", w.Code, p.Locale())
	}
}
