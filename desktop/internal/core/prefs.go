package core

import (
	"encoding/json"
	"net/http"
	"slices"
	"sync"
)

// The page keeps its notification choices where the web build's service
// worker reads them (Cache Storage); the app's Go side cannot, so in the
// desktop build the page also posts them to /desktop/prefs, on load and on
// each change (pwa/src/utils/desktop-prefs.ts): the app's language, the
// workspaces hidden on this device (notified without their names), and which
// finished turns notify.

// maxPrefsBody bounds the preferences the page posts.
const maxPrefsBody = 64 << 10

// maxHidden bounds the hidden workspaces kept.
const maxHidden = 1024

// Prefs is what the page told of its choices; the zero value is English,
// every finished turn, nothing hidden.
type Prefs struct {
	mu         sync.Mutex
	locale     string
	notifyDone string
	hidden     map[string]bool
	// hiddenKnown: the page posted the hidden workspaces since its last
	// load (ForgetHidden): until then the list may be missing or the last
	// target's, and the waiting agents menu names nobody.
	hiddenKnown bool
	// OnHidden, when set, runs after the hidden workspaces or whether they
	// are known changed (the waiting agents menu is built again).
	OnHidden func()
	// OnLocale, when set, runs after the page changed the language (the
	// app saves it, its menu takes its words again).
	OnLocale func()
}

// prefsUpdate is a POST body: each field present replaces the choice.
type prefsUpdate struct {
	Locale     *string   `json:"locale"`
	NotifyDone *string   `json:"notifyDone"`
	Hidden     *[]string `json:"hidden"`
}

var (
	// locales are the languages the app offers, in the page's order: LOCALES
	// in pwa/src/i18n/languages.ts, whose tests read this line and hold the two
	// equal. Each has a file in texts/; a file may come before its language.
	locales     = []string{"en", "vi"}
	notifyModes = []string{"off", "long", "always"}
)

// speaks reports a language the app takes from the page or its settings: one
// it offers, and in a development build (previewLocales) any with a file in
// texts/, to try one before it is offered.
func speaks(locale string) bool { return speaksWith(locale, previewLocales) }

func speaksWith(locale string, preview bool) bool {
	_, written := nativeTexts[locale]
	return slices.Contains(locales, locale) || preview && written
}

func (p *Prefs) serveHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	var in prefsUpdate
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxPrefsBody)).Decode(&in); err != nil {
		writeJSONError(w, http.StatusBadRequest, "bad request")
		return
	}
	p.mu.Lock()
	changed := false
	if in.Locale != nil && speaks(*in.Locale) && *in.Locale != p.locale {
		// "en" is the zero value's language already.
		changed = p.locale != "" || *in.Locale != "en"
		p.locale = *in.Locale
	}
	if in.NotifyDone != nil && slices.Contains(notifyModes, *in.NotifyDone) {
		p.notifyDone = *in.NotifyDone
	}
	if in.Hidden != nil {
		p.hidden = map[string]bool{}
		for _, k := range *in.Hidden {
			if len(p.hidden) >= maxHidden {
				break
			}
			p.hidden[k] = true
		}
		p.hiddenKnown = true
	}
	onLocale, onHidden := p.OnLocale, p.OnHidden
	p.mu.Unlock()
	if changed && onLocale != nil {
		onLocale()
	}
	if in.Hidden != nil && onHidden != nil {
		onHidden()
	}
	w.WriteHeader(http.StatusNoContent)
}

// Restore takes back the language saved at the last run (SavedLocale), before
// the page says: OnLocale does not run.
func (p *Prefs) Restore(locale string) {
	if !speaks(locale) {
		return
	}
	p.mu.Lock()
	p.locale = locale
	p.mu.Unlock()
}

// Locale is the app's language: "en" until the page said.
func (p *Prefs) Locale() string {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.locale == "" {
		return "en"
	}
	return p.locale
}

// NotifyDone is which finished turns notify: "always" until the page said.
func (p *Prefs) NotifyDone() string {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.notifyDone == "" {
		return "always"
	}
	return p.notifyDone
}

// Hidden reports a workspace hidden on this device, by its key (the
// machine's id, NUL, its name: hiddenKey in pwa/src/utils/hidden-workspaces.ts).
func (p *Prefs) Hidden(key string) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.hidden[key]
}

// AnyHidden reports a workspace hidden on this device, on any machine.
func (p *Prefs) AnyHidden() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return len(p.hidden) > 0
}

// HiddenKnown reports that the page posted the hidden workspaces since it
// last loaded: the waiting agents menu names agents, and a notification
// calls a tab by its conversation's title, only then.
func (p *Prefs) HiddenKnown() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.hiddenKnown
}

// ForgetHidden tells that the page's word on the hidden workspaces no
// longer holds: the target changed, the page went offline, reloaded or its
// process ended. The list stays for the notifications, which show no
// conversation's title, and the waiting agents menu names nobody, until the
// page posts it again.
func (p *Prefs) ForgetHidden() {
	p.mu.Lock()
	was := p.hiddenKnown
	p.hiddenKnown = false
	onHidden := p.OnHidden
	p.mu.Unlock()
	if was && onHidden != nil {
		onHidden()
	}
}
