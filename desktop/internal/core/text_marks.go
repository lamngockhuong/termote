package core

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// textMarks are the marks a language writes where the code joins two texts,
// the desktop's part of LANGUAGES in pwa/src/i18n/languages.ts. An entry not
// given there is as in English.
type textMarks struct {
	// colon stands between a name and what it is.
	colon string
	// sentenceGap stands between two sentences: none after a full-width 。
	sentenceGap string
	// listComma stands between the names of a list.
	listComma string
	// parens stand around what follows a name: "name (x)".
	parens [2]string
	// quotes stand around a value a text quotes (%q).
	quotes [2]string
	// spacesLatin: Chinese characters and Latin letters or digits stand
	// apart, so a text's value gets a space where its edge meets the other
	// script.
	spacesLatin bool
}

var (
	latinMarks    = textMarks{colon: ": ", sentenceGap: " ", listComma: ", ", parens: [2]string{" (", ")"}, quotes: [2]string{`"`, `"`}}
	languageMarks = map[string]textMarks{
		"zh-CN": {colon: "：", listComma: "、", parens: [2]string{"（", "）"}, quotes: [2]string{"“", "”"}, spacesLatin: true},
	}
)

// marksOf are lang's marks; English's for a language without its own.
func marksOf(lang string) textMarks {
	if m, ok := languageMarks[lang]; ok {
		return m
	}
	return latinMarks
}

// InParens is s in lang's parentheses, as it follows a name.
func InParens(lang, s string) string {
	p := marksOf(lang).parens
	return p[0] + s + p[1]
}

// textVerbRe is a verb of a text, with its argument's number when it names
// one (texts_test.go holds the texts to these).
var textVerbRe = regexp.MustCompile(`%([-+# 0-9.]*)(?:\[([0-9]+)\])?([a-zA-Z%])`)

// formatText is fmt.Sprintf of text with lang's marks: where the language
// spaces the scripts, each value gets a space at an edge that meets the other
// one, and %q quotes in its marks. Any other language is Sprintf alone.
func formatText(lang, text string, a ...any) string {
	m := marksOf(lang)
	if !m.spacesLatin {
		return fmt.Sprintf(text, a...)
	}
	var out string
	add := func(s string) { out += scriptGap(out, s) + s }
	arg, end := 1, 0
	for _, v := range textVerbRe.FindAllStringSubmatchIndex(text, -1) {
		add(text[end:v[0]])
		end = v[1]
		flags, verb := text[v[2]:v[3]], text[v[6]:v[7]]
		if verb == "%" {
			out += "%"
			continue
		}
		if v[4] >= 0 {
			arg, _ = strconv.Atoi(text[v[4]:v[5]])
		}
		if arg < 1 || arg > len(a) {
			// A mistake in the text: fmt says which.
			return fmt.Sprintf(text, a...)
		}
		s := fmt.Sprintf("%"+flags+verb, a[arg-1])
		if verb == "q" && len(s) > 1 && s[0] == '"' {
			s = m.quotes[0] + s[1:len(s)-1] + m.quotes[1]
		}
		add(s)
		arg++
	}
	add(text[end:])
	return out
}

// scriptGap is the space between before and after where a Chinese character
// meets a Latin letter or a digit, as gap in pwa/src/i18n/translate.ts; ""
// anywhere else.
func scriptGap(before, after string) string {
	l, _ := utf8.DecodeLastRuneInString(before)
	r, _ := utf8.DecodeRuneInString(after)
	han := func(c rune) bool { return unicode.Is(unicode.Han, c) }
	latin := func(c rune) bool { return unicode.Is(unicode.Latin, c) || unicode.IsDigit(c) }
	if han(l) && latin(r) || latin(l) && han(r) {
		return " "
	}
	return ""
}

// joinSentences puts lang's gap between sentences.
func joinSentences(lang string, s ...string) string {
	return strings.Join(s, marksOf(lang).sentenceGap)
}
