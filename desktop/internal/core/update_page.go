package core

import (
	"context"
	"encoding/json"
	"errors"
	"html"
	"io"
	"net/http"
	"strings"
)

// The routes of the app's update:
//
//   - GET /desktop/update-check (token): the target's check (release.go),
//     with the app's own version and whether it can update itself (app).
//   - POST /desktop/update (token): the page asks the app to update. The
//     app asks the user in a native dialog first, and answers once they
//     did: 202 {"started":true,"choice","serverStep"} after a yes, 200
//     {"started":false} after Cancel (the page then stays where it was), 409
//     update_busy while one is asked or running, 409 update_ready while the
//     app's new version downloads or waits ready (shown again: Reveal) and
//     the server has nothing to update; with a server behind, its update
//     alone runs beside that version, which is kept. Its body is
//     ignored (optional, JSON). The server's part always runs through the
//     app's Updater (serverStep "updater"; "none": only the app is updated),
//     never as a task in a tab of the PWA, and the window stays on the PWA.
//   - GET /desktop/update-status (token): the update as the PWA's bar shows
//     it (UpdateStatusAnswer). POST /desktop/update-restart (token): swaps
//     the ready version in and quits for it (204; 409 update_not_ready).
//     POST /desktop/update-cancel (token): cancels the app's download (one
//     on its own also skips its version), hides a ready update (it still
//     installs on quit, unless it came on its own) or clears an update that
//     ended (204); 409 update_running during the server's part (never
//     stopped) or a restart. Both take an empty or {} body.
//   - GET /desktop/update: the update's progress and output (the bar's
//     "Details"), a page without script that reloads itself while it goes
//     on. With ?restart=1&key=<k> (its "Restart now", a link) it swaps a
//     ready update in, taken only with the page's one-time key while the
//     update waits ready. With ?start=1 (the old-termote
//     page's button, a link: no token there) it first asks the app to start
//     one, taken only while the target is reachable by no other way (its
//     Termote is older than desktop-link, from a release that checks
//     signatures), then, once the user answered, sends the window to itself
//     after yes (its reload never starts another) or back to the
//     old-termote page (/desktop/offline) after no: a page that reloads
//     there at once (writeGoTo), never a 3xx, which the webviews do not
//     follow from the app's scheme handler. With ?check=1 (the page's own
//     "Check again", after the wait for the server ran out) the app reads
//     the server's version again; it starts nothing new. Nothing runs
//     before the user's yes in the native dialog; one run at a time, starts
//     at least updateGap apart.
//   - GET /desktop/app-old: the page shown instead of the PWA when the
//     server's API is newer than the app's page (?termote=older: older).
//     With ?start=app&key=<k> (its button, a link) the app updates itself
//     to the newest release the target's kept check reports (or the
//     server's version, when newer), taken only with the one-time key of the
//     page Go served last (not a link any content of the window loads, such
//     as an image), when the app reads the target's health itself at that
//     moment and finds a signed release newer than the app to go to
//     (nothing of the request counts), the app is a release build, updateGap passed
//     and no update runs; it then asks in the native dialog first. While the
//     app's own update runs or waits ready, the page sends the window to
//     /desktop/update instead (a release that bumps the API leaves the PWA
//     for this page once the server restarts): its progress and restart stay
//     reachable.

// releasesURL is where a newer desktop app is found (shown as text: the
// app's own pages have no script to open the system browser).
const releasesURL = "https://github.com/lamngockhuong/termote/releases"

// UpdateRequest is the body of POST /desktop/update (nothing it holds is
// read).
type UpdateRequest struct{}

// UpdateAnswer is what POST /desktop/update answers.
type UpdateAnswer struct {
	Started    bool   `json:"started"`
	Choice     string `json:"choice,omitempty"`
	ServerStep string `json:"serverStep,omitempty"`
	// Ready: refused because the app's new version waits ready.
	Ready bool `json:"-"`
}

// UpdateStatusAnswer is GET /desktop/update-status: State is idle,
// confirming, server, app, cancelling, ready, restarting, done or failed;
// Done and Total (-1: unknown) in app, and in server while termote update
// tells its download (absent otherwise); Message in done and failed;
// Details when /desktop/update has more to show.
type UpdateStatusAnswer struct {
	State   string `json:"state"`
	To      string `json:"to,omitempty"`
	Done    int64  `json:"done,omitempty"`
	Total   int64  `json:"total,omitempty"`
	Message string `json:"message,omitempty"`
	Details bool   `json:"details,omitempty"`
}

// AppUpdateInfo is the app's part of the update check: its version,
// whether it can update itself here, and why not; the version "Update the
// app" takes ("" for none, always sent: an app before it sends none, and
// the PWA then keeps its own rule), and whether that version is past the
// server's.
type AppUpdateInfo struct {
	Version       string `json:"version"`
	CanUpdate     bool   `json:"canUpdate"`
	Reason        string `json:"reason,omitempty"`
	UpdateTo      string `json:"updateTo"`
	AheadOfServer bool   `json:"aheadOfServer,omitempty"`
	// Store: a packaged copy, which the Microsoft Store updates.
	Store bool `json:"store,omitempty"`
}

// updateCheckAnswer is the check, with the app's part computed at each
// answer (never kept with the target's).
type updateCheckAnswer struct {
	ReleaseInfo
	App *AppUpdateInfo `json:"app,omitempty"`
}

// updateBodyMax bounds POST /desktop/update's body.
const updateBodyMax = 1 << 10

func (p *Proxy) serveUpdateCheck(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", http.MethodGet)
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	// The app's part after the check: it reads the check just kept.
	info := ReleaseInfo{Failed: true}
	if b := p.backend(); b != nil && p.Releases != nil {
		info = p.Releases.Check(r.Context(), b.Target, r.URL.Query().Get("force") == "1")
	}
	// Before the answer: the page reads the app's update once it has it.
	if p.OnChecked != nil {
		p.OnChecked(info)
	}
	var app *AppUpdateInfo
	if p.AppInfo != nil {
		a := p.AppInfo()
		app = &a
	}
	writeJSON(w, updateCheckAnswer{ReleaseInfo: info, App: app})
}

func (p *Proxy) serveUpdateStart(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	var req UpdateRequest
	body, err := io.ReadAll(io.LimitReader(r.Body, updateBodyMax+1))
	if err != nil || len(body) > updateBodyMax || len(strings.TrimSpace(string(body))) > 0 && json.Unmarshal(body, &req) != nil {
		writeJSONError(w, http.StatusBadRequest, "bad request body")
		return
	}
	if p.StartUpdate == nil || p.backend() == nil {
		writeJSONCode(w, http.StatusServiceUnavailable, "update_unsupported", "the app cannot update this termote")
		return
	}
	ans, ok := p.StartUpdate(r.Context(), req)
	if !ok && ans.Ready {
		writeJSONCode(w, http.StatusConflict, "update_ready", "the app's new version waits for a restart")
		return
	}
	if !ok {
		writeJSONCode(w, http.StatusConflict, "update_busy", "an update is already asked or running")
		return
	}
	if !ans.Started {
		writeJSON(w, UpdateAnswer{})
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusAccepted)
	_ = json.NewEncoder(w).Encode(ans)
}

// updateStatus is the update as the PWA's bar shows it: the app's own,
// else the Updater's run on the target.
func (p *Proxy) updateStatus() UpdateStatusAnswer {
	var server UpdateStatus
	if b := p.backend(); b != nil && p.Updates != nil {
		server = p.Updates.Status(b.Target)
	}
	if p.Self != nil {
		self := p.Self.Status()
		a := UpdateStatusAnswer{State: string(self.State), To: self.To}
		switch self.State {
		case SelfIdle:
			a.State = ""
		case SelfApp:
			a.Done, a.Total = self.Done, self.Total
			if a.Total == 0 {
				a.Total = -1
			}
		case SelfServer:
			a.Done, a.Total = server.Done, server.Total
		case SelfReady:
			// Hidden: the bar shows nothing, not the Updater's run that
			// came before it.
			if self.Hidden {
				return UpdateStatusAnswer{State: "idle"}
			}
			a.Message = self.Message // why a restart did not go on
		case SelfDone, SelfFailed:
			a.Message = self.Message
		}
		a.Details = self.State == SelfFailed || self.Step == StepUpdater && len(server.Lines) > 0
		if a.State != "" {
			return a
		}
	}
	a := UpdateStatusAnswer{Message: server.Message, Details: len(server.Lines) > 0 || server.State == UpdateFailed}
	switch server.State {
	case UpdateConfirming:
		a.State, a.Message, a.Details = "confirming", "", false
	case UpdateRunning:
		a.State, a.Message = "server", ""
		a.Done, a.Total = server.Done, server.Total
	case UpdateDone:
		a.State = "done"
	case UpdateFailed:
		a.State = "failed"
	default:
		return UpdateStatusAnswer{State: "idle"}
	}
	return a
}

func (p *Proxy) serveUpdateStatus(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", http.MethodGet)
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	writeJSON(w, p.updateStatus())
}

// emptyBody reads a body that must be empty or a JSON object, at most
// updateBodyMax bytes.
func emptyBody(r *http.Request) bool {
	body, err := io.ReadAll(io.LimitReader(r.Body, updateBodyMax+1))
	if err != nil || len(body) > updateBodyMax {
		return false
	}
	var v struct{}
	return len(strings.TrimSpace(string(body))) == 0 || json.Unmarshal(body, &v) == nil
}

// updateAction takes the bar's POST: false (answered) when it is no
// POST with an empty body.
func updateAction(w http.ResponseWriter, r *http.Request) bool {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return false
	}
	if !emptyBody(r) {
		writeJSONError(w, http.StatusBadRequest, "bad request body")
		return false
	}
	return true
}

func (p *Proxy) serveUpdateRestart(w http.ResponseWriter, r *http.Request) {
	if !updateAction(w, r) {
		return
	}
	if p.Self == nil {
		writeJSONCode(w, http.StatusConflict, "update_not_ready", "no update waits for a restart")
		return
	}
	switch err := p.Self.Restart(); {
	case errors.Is(err, ErrUpdateNotReady):
		writeJSONCode(w, http.StatusConflict, "update_not_ready", "no update waits for a restart")
	case errors.Is(err, ErrRestartDeclined):
		writeJSONCode(w, http.StatusConflict, "restart_declined", "the restart was declined")
	case err != nil:
		// The status tells why (the bar reads it).
		writeJSONCode(w, http.StatusConflict, "update_failed", "the restart failed")
	default:
		w.WriteHeader(http.StatusNoContent)
	}
}

func (p *Proxy) serveUpdateCancel(w http.ResponseWriter, r *http.Request) {
	if !updateAction(w, r) {
		return
	}
	if p.cancelUpdate() {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	writeJSONCode(w, http.StatusConflict, "update_running", "this part of the update cannot be stopped")
}

// cancelUpdate cancels the app's download, hides its ready update, or
// clears an update that ended: false while the server's part (never
// stopped) or a restart goes on.
func (p *Proxy) cancelUpdate() bool {
	st := p.updateStatus()
	switch st.State {
	case "app", "ready":
		return p.Self != nil && p.Self.CancelApp()
	case "done", "failed":
		if p.Self != nil {
			p.Self.Clear()
		}
		if b := p.backend(); b != nil && p.Updates != nil {
			p.Updates.Clear(b.Target)
		}
		return true
	case "idle":
		return true
	}
	return false
}

// errUpdateRefused is a start the app did not take.
var errUpdateRefused = errors.New("update refused")

// startFromPage asks the app to start an update for a page without a
// token (a link): false after Cancel; errUpdateRefused when it was not
// taken (one is asked or runs, or one was just asked).
func (p *Proxy) startFromPage(ctx context.Context) (bool, error) {
	ans, ok := p.StartUpdate(ctx, UpdateRequest{})
	if !ok {
		return false, errUpdateRefused
	}
	return ans.Started, nil
}

func (p *Proxy) serveUpdatePage(w http.ResponseWriter, r *http.Request) {
	if q := r.URL.Query(); q.Get("restart") == "1" && r.Method == http.MethodGet {
		if key := q.Get("key"); key != "" && p.Self != nil {
			_ = p.Self.RestartWith(key)
		}
		p.writeGoTo(w, "/desktop/update")
		return
	}
	if r.URL.RawQuery == "check=1" && r.Method == http.MethodGet {
		if p.RecheckUpdate != nil && p.retryDue() {
			p.RecheckUpdate()
		}
		p.writeGoTo(w, "/desktop/update")
		return
	}
	if r.URL.RawQuery != "" {
		info := p.offlineInfo()
		if r.Method != http.MethodGet || r.URL.Query().Get("start") != "1" || !info.Old || versionBefore(info.Version, signedUpdateVersion) || p.StartUpdate == nil {
			p.writeGoTo(w, backFrom(info))
			return
		}
		// A start refused (already asked, running, or just asked) shows
		// that run's page all the same; a no goes back to the old-termote
		// page it was asked from.
		if started, err := p.startFromPage(r.Context()); err == nil && !started {
			// Read again: the answer can come minutes later.
			p.writeGoTo(w, backFrom(p.offlineInfo()))
			return
		}
		p.writeGoTo(w, "/desktop/update")
		return
	}
	st := UpdateStatus{}
	if b := p.backend(); b != nil && p.Updates != nil {
		st = p.Updates.Status(b.Target)
	}
	if p.Self != nil {
		if self := p.Self.Status(); self.State != SelfIdle {
			writePage(w, selfUpdatePage(p.lang(), self, st, p.Self.RestartKey()))
			return
		}
	}
	writePage(w, updatePage(p.lang(), st, p.offlineInfo().Old))
}

// selfUpdating reports the app's own update running or waiting ready: the
// window then belongs on its page.
func (p *Proxy) selfUpdating() bool {
	if p.Self == nil {
		return false
	}
	switch p.Self.Status().State {
	case SelfServer, SelfApp, SelfCancelling, SelfReady, SelfRestarting:
		return true
	}
	return false
}

// backFrom is where the old-termote page's button goes back to: that page
// while the target is still too old for the app (/ shows the PWA, which
// cannot reach it), else Termote.
func backFrom(info OfflineInfo) string {
	if info.Old {
		return "/desktop/offline"
	}
	return "/"
}

func (p *Proxy) serveAppOld(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if p.selfUpdating() {
		// The API changed under the PWA during the app's own update: its
		// progress and restart stay reachable, with no loop through "/".
		p.writeGoTo(w, "/desktop/update")
		return
	}
	if q := r.URL.Query(); q.Get("start") == "app" {
		if r.Method == http.MethodGet && p.takeAppOldKey(q.Get("key")) && p.StartAppUpdate != nil && p.retryDue() && p.StartAppUpdate(r.Context()) {
			p.writeGoTo(w, "/desktop/update")
			return
		}
		p.writeGoTo(w, "/")
		return
	}
	target := localLabel
	if b := p.backend(); b != nil {
		target = b.Target.Label
	}
	var info AppUpdateInfo
	if p.AppInfo != nil {
		info = p.AppInfo()
	}
	canSelf := info.CanUpdate && p.StartAppUpdate != nil
	older := r.URL.Query().Get("termote") == "older"
	key := ""
	if canSelf && !older {
		key = NewToken()[:32]
		p.appOldKey.Store(&key)
	} else {
		p.appOldKey.Store(nil)
	}
	writePage(w, appOldPage(p.lang(), target, older, info.Store, key))
}

// updatePage shows the app's update of the target in lang; old: the target
// is still too old for the app, so a new try starts from here. Everything
// put in it is escaped.
func updatePage(lang string, st UpdateStatus, old bool) string {
	tr := func(key string, a ...any) string { return NativeText(lang, key, a...) }
	refresh := ""
	if st.State == UpdateConfirming || st.State == UpdateRunning {
		refresh = "/desktop/update"
	}
	var title string
	var b strings.Builder
	switch st.State {
	case UpdateIdle:
		title = tr("update.page.idle")
		b.WriteString(`<p><a href="/">` + tr("page.backToTermote") + `</a></p>`)
	case UpdateConfirming:
		title = tr("update.page.confirming", st.Target)
		b.WriteString(`<p>` + tr("page.answerDialog") + `</p>`)
	case UpdateRunning:
		title = tr("update.page.running", st.Target)
		if st.Slow {
			b.WriteString(`<p>` + tr("update.page.slow") + `</p>`)
		}
		b.WriteString(serverDownload(lang, st))
	case UpdateDone:
		title = st.Message
		b.WriteString(`<p><a class="button" href="/">` + tr("page.open") + `</a></p>`)
	case UpdateFailed:
		title = tr("update.page.failed", st.Target)
		b.WriteString(`<p>` + html.EscapeString(st.Message) + `</p>`)
	}
	if len(st.Lines) > 0 && st.State != UpdateConfirming {
		b.WriteString(`<pre>` + html.EscapeString(strings.Join(st.Lines, "\n")) + `</pre>`)
	}
	if st.State == UpdateFailed {
		if st.Retry && old {
			b.WriteString(`<p><a class="button" href="/desktop/update?start=1">` + tr("page.retry") + `</a>` + marksOf(lang).sentenceGap + tr("page.asksFirst") + `</p>`)
		}
		b.WriteString(`<p><a href="/">` + tr("page.backToTermote") + `</a></p>`)
	}
	return pageShell(lang, refresh, "", title, nil, b.String())
}

// serverDownload is the line of the server's download under way, in lang; ""
// while none is known.
func serverDownload(lang string, st UpdateStatus) string {
	pct := updateProgressText(st.Done, st.Total)
	if pct == "" {
		return ""
	}
	return `<p>` + NativeText(lang, "update.page.download", pct) + `</p>`
}

// takeAppOldKey reports whether key is the app-old page's current one, and
// uses it up.
func (p *Proxy) takeAppOldKey(key string) bool { return takeKey(&p.appOldKey, key) }

// appOldPage tells, in lang, that the app's page and Termote on target
// speak two versions of the API: the app is older, or Termote is
// (termoteOlder). key, when set, offers the app's own update through a link
// carrying it; a packaged copy (store) is told the Store updates it.
func appOldPage(lang, target string, termoteOlder, store bool, key string) string {
	tr := func(key string, a ...any) string { return NativeText(lang, key, a...) }
	var title string
	var b strings.Builder
	if termoteOlder {
		title = tr("appold.termoteOlder", target)
		b.WriteString(`<p>` + tr("appold.termoteOlderBody") + `</p>`)
	} else if store {
		title = tr("appold.appOlder", target)
		b.WriteString(`<p>` + tr("appold.appOlderStoreBody") + `</p>`)
	} else {
		title = tr("appold.appOlder", target)
		b.WriteString(`<p>` + tr("appold.appOlderBody", html.EscapeString(releasesURL)) + `</p>`)
		if key != "" {
			b.WriteString(`<p><a class="button" href="/desktop/app-old?start=app&amp;key=` + html.EscapeString(key) + `">` +
				tr("appold.updateButton") + `</a>` + marksOf(lang).sentenceGap + tr("page.asksFirst") + `</p>`)
		}
	}
	b.WriteString(`<p><a href="/">` + tr("page.retry") + `</a></p>`)
	return pageShell(lang, "", "", title, nil, b.String())
}

// UpdateConfirmText is the question the app asks, in lang, before it
// updates Termote on target (from: its version, when known); a packaged copy
// (store) warns that it waits for the Store's update of the app.
func UpdateConfirmText(lang, target, from string, homebrew, store bool) string {
	brew := ""
	if homebrew {
		brew = NativeText(lang, "update.withBrew")
	}
	text := NativeText(lang, "update.confirm", target, fromText(lang, from), brew)
	if store {
		text += NativeText(lang, "update.storeWarn")
	}
	return text
}

// fromText names the version an update starts from; "" when unknown.
func fromText(lang, from string) string {
	if from == "" {
		return ""
	}
	return NativeText(lang, "update.from", from)
}

// BrewConfirmText is the question the app asks, in lang, when update said
// the install is Homebrew's.
func BrewConfirmText(lang, target string) string {
	return NativeText(lang, "update.brewConfirm", target)
}

// selfUpdatePage shows, in lang, the update of the app with its target's
// server; server is the Updater's run, shown while it is the server's part;
// key, when ready, is the one-time key of its "Restart now". Everything put
// in it is escaped.
func selfUpdatePage(lang string, st SelfStatus, server UpdateStatus, key string) string {
	tr := func(key string, a ...any) string { return NativeText(lang, key, a...) }
	refresh := ""
	switch st.State {
	case SelfConfirming, SelfServer, SelfApp, SelfCancelling, SelfRestarting:
		refresh = "/desktop/update"
	}
	var title string
	var b strings.Builder
	switch st.State {
	case SelfConfirming:
		title = tr("self.page.confirming")
		b.WriteString(`<p>` + tr("page.answerDialog") + `</p>`)
	case SelfServer:
		title = tr("self.page.server", st.Target)
		b.WriteString(`<p>` + tr("self.page.serverNote", html.EscapeString(st.App)) + `</p>`)
		b.WriteString(serverDownload(lang, server))
	case SelfApp:
		title = tr("self.page.app", st.App, st.To)
		if st.Doing != "" {
			pct := updateProgressText(st.Done, st.Total)
			if pct != "" {
				pct = " " + pct
			}
			b.WriteString(`<p>` + html.EscapeString(st.Doing) + `…` + pct + `</p>`)
		}
	case SelfCancelling:
		title = tr("self.page.cancelling")
	case SelfReady:
		title = tr("self.page.ready", st.To)
		if st.Message != "" {
			b.WriteString(`<p>` + html.EscapeString(st.Message) + `</p>`)
		}
		if key != "" {
			b.WriteString(`<p><a class="button" href="/desktop/update?restart=1&amp;key=` + html.EscapeString(key) + `">` + tr("self.page.restartNow") + `</a></p>`)
		}
		b.WriteString(`<p>` + tr("self.page.onQuit") + `</p>`)
	case SelfRestarting:
		title = tr("self.page.restarting", st.To)
		b.WriteString(`<p>` + tr("self.page.restartNote") + `</p>`)
	case SelfDone:
		title = st.Message
		b.WriteString(`<p><a class="button" href="/">` + tr("page.open") + `</a></p>`)
	case SelfFailed:
		title = tr("self.page.failed")
		b.WriteString(`<p>` + html.EscapeString(st.Message) + `</p>`)
		if st.Recheck {
			b.WriteString(`<p><a class="button" href="/desktop/update?check=1">` + tr("self.page.recheck") + `</a></p>`)
		}
	}
	if st.Step == StepUpdater && st.State != SelfConfirming && len(server.Lines) > 0 {
		b.WriteString(`<pre>` + html.EscapeString(strings.Join(server.Lines, "\n")) + `</pre>`)
	}
	if st.State == SelfFailed {
		b.WriteString(`<p><a href="/">` + tr("page.backToTermote") + `</a></p>`)
	}
	return pageShell(lang, refresh, "2", title, nil, b.String())
}

// SelfConfirmText is the question the app asks, in lang, before it updates
// itself with Termote on target: its own version app, the server's from, and
// the choices o offers. When the app alone would go past the server, it
// says the server stays on its version.
func SelfConfirmText(lang, target, app, from string, o SelfOptions) string {
	var q string
	switch {
	case o.Both:
		q = NativeText(lang, "update.selfBoth", target, fromText(lang, from), app)
		switch {
		case o.AppOnly && o.AppAhead:
			q = joinSentences(lang, q, NativeText(lang, "update.selfAlsoPast", NativeText(lang, "update.yesAppOnly"), o.AppTo, target))
		case o.AppOnly:
			q = joinSentences(lang, q, NativeText(lang, "update.selfAlso", NativeText(lang, "update.yesAppOnly"), o.AppTo))
		}
	case o.AppAhead:
		q = joinSentences(lang, NativeText(lang, "update.selfAppNew", app, o.AppTo), NativeText(lang, "update.selfAhead", target))
	default:
		q = NativeText(lang, "update.selfApp", app, o.AppTo, target)
	}
	return joinSentences(lang, q, NativeText(lang, "update.selfAfter"))
}
