package core

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"html"
	"slices"
	"strings"
	"time"
)

// The terminal backends of a target that was never started: the app asks
// its CLI which are there (`termote backend list --json`), shows them on the
// offline page, and installs one after the user's yes (`termote backend
// install <id> --yes`). The CLI does the work: which installer runs, what it
// checks and where it writes is its own (server/cli_backend_install.go).
// Only the ids of muxChoices ever reach its argv.

// backendsTimeout bounds one read of the backends, the user's PATH
// included: the offline page waits for it.
const backendsTimeout = 20 * time.Second

// backendTextMax is the most characters of the CLI's words about a backend
// a page shows.
const backendTextMax = 200

// BackendWay is how a backend gets onto the target: "button" (the CLI
// installs it; Command is what it runs, for a package manager's), "command"
// (Command, for the user to run), or "none" (Reason why, URL to read).
type BackendWay struct {
	Action  string `json:"action"`
	Command string `json:"command"`
	URL     string `json:"url"`
	Reason  string `json:"reason"`
}

// BackendState is one backend on the target.
type BackendState struct {
	ID string `json:"id"`
	// Installed: its program is there; Usable: start takes it, else Problem
	// says why not.
	Installed   bool        `json:"installed"`
	Usable      bool        `json:"usable"`
	Version     string      `json:"version"`
	Problem     string      `json:"problem"`
	Recommended bool        `json:"recommended"`
	Install     *BackendWay `json:"install"`
}

// CanInstall reports a backend the CLI can install there.
func (b BackendState) CanInstall() bool {
	return !b.Usable && b.Install != nil && b.Install.Action == "button"
}

// BackendList is what the CLI tells of the backends of a target that was
// never started.
type BackendList struct {
	Configured bool `json:"configured"`
	// Pick is the usable one a first start takes, "" without one.
	Pick     string         `json:"pick"`
	Backends []BackendState `json:"backends"`
}

// Find is backend id in l; false when l (nil too) has none.
func (l *BackendList) Find(id string) (BackendState, bool) {
	if l != nil {
		for _, b := range l.Backends {
			if b.ID == id {
				return b, true
			}
		}
	}
	return BackendState{}, false
}

// Backends reads which backends t has, before its first start. Nil when t
// was started before (its backend is saved, and nothing here changes it),
// when its Termote has no `backend` command, and when it does not answer in
// time: the start then goes as it did before.
func (s *ServerControl) Backends(ctx context.Context, t Target) *BackendList {
	ctx, cancel := context.WithTimeout(ctx, backendsTimeout)
	defer cancel()
	st, err := ReadStatus(ctx, s.Run, t)
	if err != nil || st.nativeAnswers() || st.Configured || st.Supervisor != "" {
		return nil
	}
	argv, env := t.StartCommand(s.userPath(ctx, t).Path, "backend", "list", "--json")
	out, err := s.RunEnv(ctx, argv, env)
	var l BackendList
	if err != nil || len(out) > commandOutMax || json.Unmarshal(out, &l) != nil || l.Configured {
		return nil
	}
	var known []BackendState
	for _, b := range l.Backends {
		if !slices.Contains(muxChoices(TargetGOOS(t)), b.ID) || slices.ContainsFunc(known, func(k BackendState) bool { return k.ID == b.ID }) {
			continue
		}
		b.Version, b.Problem = cutText(firstLine(b.Version), backendTextMax), cutText(firstLine(b.Problem), backendTextMax)
		if w := b.Install; w != nil {
			w.Command, w.URL, w.Reason = cutText(firstLine(w.Command), backendTextMax), cutText(firstLine(w.URL), backendTextMax), cutText(firstLine(w.Reason), backendTextMax)
		}
		known = append(known, b)
	}
	if len(known) == 0 {
		return nil
	}
	l.Backends = known
	if b, ok := l.Find(l.Pick); !ok || !b.Usable {
		l.Pick = ""
	}
	return &l
}

// BackendInstallCommand is the argv and environment that install backend
// mux on t, with the PATH a start runs with.
func (s *ServerControl) BackendInstallCommand(ctx context.Context, t Target, mux string) (argv, env []string, err error) {
	if !slices.Contains(muxChoices(TargetGOOS(t)), mux) {
		return nil, nil, errors.New("unknown terminal backend")
	}
	argv, env = t.StartCommand(s.userPath(ctx, t).Path, "backend", "install", mux, "--yes")
	return argv, env, nil
}

// DefaultBackend is the backend installed with Termote on t when it has
// none: herdr-core, and Herdr on Windows on ARM, where herdr-core has no
// build.
func DefaultBackend(t Target) string { return defaultBackend(TargetGOOS(t), hostArch()) }

func defaultBackend(goos, arch string) string {
	if goos == "windows" && arch == "arm64" {
		return "herdr"
	}
	return "hc"
}

// BackendName is how a person knows backend mux on a target running goos.
func BackendName(goos, mux string) string {
	if mux == "hc" {
		return "herdr-core"
	}
	return MuxLabel(goos, mux)
}

// backendNote says in lang what installing hc or herdr on goos means: whose
// installer runs, where the files come from and go to, and what is worth
// knowing first.
func backendNote(lang, goos, mux string) string {
	key, dir := "backend.note."+mux, "~/.local/bin"
	if goos == "windows" {
		dir = map[string]string{"hc": `%LOCALAPPDATA%\Programs\herdr-core`, "herdr": `%USERPROFILE%\.herdr`}[mux]
	}
	if mux == "hc" && goos != "darwin" {
		key += "." + goos
	}
	return NativeText(lang, key, dir)
}

// BackendConfirmText is the question the app asks, in lang, before it
// installs b on t, where Termote already is, and starts Termote with it.
func BackendConfirmText(lang string, t Target, b BackendState) string {
	goos := TargetGOOS(t)
	name := BackendName(goos, b.ID)
	note := ""
	if b.ID == "hc" || b.ID == "herdr" {
		note = backendNote(lang, goos, b.ID)
	} else if b.Install != nil {
		note = NativeText(lang, "backend.note.command", b.Install.Command)
		if goos == "windows" {
			note = joinSentences(lang, note, NativeText(lang, "backend.note.winget"))
		}
	}
	return NativeText(lang, "backend.confirm", name, t.Label, note)
}

// withBackendText is what the question before Termote's install adds: the
// backend that comes with it. mux is the one the user pressed, "" for the
// main button's, which installs one only when none is there.
func withBackendText(lang, goos, arch, mux string) string {
	key := "install.confirm.with"
	if mux == "" {
		key, mux = "install.confirm.withNone", defaultBackend(goos, arch)
	}
	return NativeText(lang, key, BackendName(goos, mux), backendNote(lang, goos, mux))
}

// OfflineChoice is what a button or link of the offline page asks for. Go
// makes it and keeps it under the link's one-time key: the page only ever
// sends the key back.
type OfflineChoice struct {
	// Termote: install Termote first.
	Termote bool
	// Mux is the backend to start with; "" for the one start picks, or with
	// Termote the one there, else DefaultBackend.
	Mux string
	// Install: Mux is not there yet, install it first.
	Install bool
}

// installs reports a choice that installs something.
func (c OfflineChoice) installs() bool { return c.Termote || c.Install }

type offlineOffer struct {
	choice OfflineChoice
	label  string
}

// offlineOffers are the choices for info, the main button first; none when
// the app can do nothing about it.
func offlineOffers(lang string, info OfflineInfo, canInstall, canStart bool) []offlineOffer {
	tr := func(key string, a ...any) string { return NativeText(lang, key, a...) }
	name := func(mux string) string { return BackendName(info.GOOS, mux) }
	switch {
	case offlineMissing(info):
		if !canInstall {
			return nil
		}
		offers := []offlineOffer{{OfflineChoice{Termote: true}, tr("offline.installButton")}}
		if info.Default != "herdr" {
			offers = append(offers, offlineOffer{OfflineChoice{Termote: true, Mux: "herdr"}, tr("offline.installWith", name("herdr"))})
		}
		return offers
	case !offlineNotRunning(info):
		return nil
	case info.Backends == nil:
		if !canStart {
			return nil
		}
		return []offlineOffer{{OfflineChoice{}, tr("offline.startButton")}}
	}
	var main, others []offlineOffer
	for _, b := range info.Backends.Backends {
		switch {
		case b.Usable && canStart && b.ID == info.Backends.Pick:
			main = append(main, offlineOffer{OfflineChoice{Mux: b.ID}, tr("offline.startButton")})
		case b.Usable && canStart:
			others = append(others, offlineOffer{OfflineChoice{Mux: b.ID}, tr("offline.startWith", name(b.ID))})
		case b.CanInstall() && canInstall:
			o := offlineOffer{OfflineChoice{Mux: b.ID, Install: true}, tr("offline.installStart", name(b.ID))}
			if b.Recommended && info.Backends.Pick == "" {
				main = append(main, o)
			} else {
				others = append(others, o)
			}
		}
	}
	return append(main, others...)
}

// offlineByHand are the lines for the backends the app cannot offer: the
// command to run, or why not, in lang. HTML, escaped here.
func offlineByHand(lang string, info OfflineInfo) []string {
	if !offlineNotRunning(info) || info.Backends == nil {
		return nil
	}
	marks := marksOf(lang)
	var lines []string
	for _, b := range info.Backends.Backends {
		if b.Usable || b.CanInstall() {
			continue
		}
		name := BackendName(info.GOOS, b.ID)
		switch w := b.Install; {
		case w != nil && w.Action == "command" && w.Command != "":
			lines = append(lines, NativeText(lang, "offline.byHand", name)+marks.sentenceGap+`<code>`+html.EscapeString(w.Command)+`</code>`)
		case b.Problem != "":
			lines = append(lines, name+marks.colon+html.EscapeString(b.Problem))
		case w != nil && w.Reason != "":
			lines = append(lines, strings.TrimSpace(name+marks.colon+html.EscapeString(w.Reason)+` `+codeText(w.URL)))
		}
	}
	return lines
}

// codeText is s as code, escaped; "" for "".
func codeText(s string) string {
	if s == "" {
		return ""
	}
	return `<code>` + html.EscapeString(s) + `</code>`
}

// offlineChoices is the offline page's button and links for info, each with
// a new one-time key; any page made without it uses up the keys of the one
// before. After a failure, tried is what the user pressed last: it is the
// main button again, to try again. "" when the app can do nothing.
func (p *Proxy) offlineChoices(info OfflineInfo, tried *OfflineChoice) string {
	p.offlineKeys.Store(nil)
	lang := p.lang()
	tr := func(key string, a ...any) string { return NativeText(lang, key, a...) }
	offers := offlineOffers(lang, info, p.StartInstall != nil, p.StartServer != nil)
	if tried != nil {
		if i := slices.IndexFunc(offers, func(o offlineOffer) bool { return o.choice.Mux == tried.Mux }); i >= 0 {
			again := offers[i]
			again.label = tr("page.retry") + marksOf(lang).colon + again.label
			offers = append([]offlineOffer{again}, slices.Delete(offers, i, i+1)...)
		}
	}
	byHand := offlineByHand(lang, info)
	if len(offers) == 0 && len(byHand) == 0 {
		return ""
	}
	keys := map[string]OfflineChoice{}
	link := func(o offlineOffer, class string) string {
		key := NewToken()[:32]
		keys[key] = o.choice
		path := "/desktop/server"
		if o.choice.installs() {
			path = "/desktop/install"
		}
		return `<a` + class + ` href="` + path + `?start=1&amp;key=` + html.EscapeString(key) + `">` + html.EscapeString(o.label) + `</a>`
	}
	var b strings.Builder
	if info.Backends != nil && info.Backends.Pick == "" && offlineNotRunning(info) {
		b.WriteString(`<p>` + tr("offline.noBackend") + `</p>`)
	}
	if len(offers) > 0 {
		b.WriteString(`<p>` + link(offers[0], ` class="button"`) + marksOf(lang).sentenceGap + tr("page.asksFirst") + `</p>`)
		offers = offers[1:]
	}
	if len(offers)+len(byHand) > 0 {
		b.WriteString(`<p>` + tr("offline.others") + `</p><ul>`)
		for _, o := range offers {
			b.WriteString(`<li>` + link(o, "") + `</li>`)
		}
		for _, line := range byHand {
			b.WriteString(`<li>` + line + `</li>`)
		}
		b.WriteString(`</ul>`)
	}
	p.offlineKeys.Store(&keys)
	return b.String()
}

// takeChoice is the choice key stands for on the page Go served last, and
// uses up every key of that page; false for another key, or one of the
// other route (install).
func (p *Proxy) takeChoice(key string, install bool) (OfflineChoice, bool) {
	keys := p.offlineKeys.Load()
	if keys == nil {
		return OfflineChoice{}, false
	}
	for k, c := range *keys {
		if len(key) == len(k) && subtle.ConstantTimeCompare([]byte(key), []byte(k)) == 1 && c.installs() == install {
			return c, p.offlineKeys.CompareAndSwap(keys, nil)
		}
	}
	return OfflineChoice{}, false
}
