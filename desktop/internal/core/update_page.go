package core

import (
	"context"
	"crypto/subtle"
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
//     while one is asked or running. Its body (optional, JSON) tells
//     whether the page can run the update task itself ({"task":true}): the
//     answer's serverStep "task" then has it run, "updater" means the app
//     runs `termote update` itself, "none" that only the app is updated.
//     {"fallback":true} tells that the task could not run (a shell it
//     cannot type into): the server's part moves to the app's Updater,
//     without a second dialog when one was just answered.
//   - GET /desktop/update: the update's progress, a page without script
//     that reloads itself while it goes on. With ?start=1 (the old-termote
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
//     to the server's version, taken only with the one-time key of the page
//     Go served last (not a link any content of the window loads, such as
//     an image), when the app reads the target's health
//     itself at that moment and finds a server newer than the app (nothing
//     of the request counts), the app is a release build, updateGap passed
//     and no update runs; it then asks in the native dialog first.

// releasesURL is where a newer desktop app is found (shown as text: the
// app's own pages have no script to open the system browser).
const releasesURL = "https://github.com/lamngockhuong/termote/releases"

// UpdateRequest is the body of POST /desktop/update.
type UpdateRequest struct {
	// Task: the page can run the update task in a tab of the target.
	Task bool `json:"task,omitempty"`
	// Fallback: the task could not run; the app runs the update itself.
	Fallback bool `json:"fallback,omitempty"`
}

// UpdateAnswer is what POST /desktop/update answers.
type UpdateAnswer struct {
	Started    bool   `json:"started"`
	Choice     string `json:"choice,omitempty"`
	ServerStep string `json:"serverStep,omitempty"`
}

// AppUpdateInfo is the app's part of the update check: its version,
// whether it can update itself here, and why not.
type AppUpdateInfo struct {
	Version   string `json:"version"`
	CanUpdate bool   `json:"canUpdate"`
	Reason    string `json:"reason,omitempty"`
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
	var app *AppUpdateInfo
	if p.AppInfo != nil {
		info := p.AppInfo()
		app = &info
	}
	b := p.backend()
	if b == nil || p.Releases == nil {
		writeJSON(w, updateCheckAnswer{ReleaseInfo: ReleaseInfo{Failed: true}, App: app})
		return
	}
	writeJSON(w, updateCheckAnswer{ReleaseInfo: p.Releases.Check(r.Context(), b.Target, r.URL.Query().Get("force") == "1"), App: app})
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
	if r.URL.RawQuery == "check=1" && r.Method == http.MethodGet {
		if p.RecheckUpdate != nil && p.retryDue() {
			p.RecheckUpdate()
		}
		writeGoTo(w, "/desktop/update")
		return
	}
	if r.URL.RawQuery != "" {
		info := p.offlineInfo()
		if r.Method != http.MethodGet || r.URL.Query().Get("start") != "1" || !info.Old || versionBefore(info.Version, signedUpdateVersion) || p.StartUpdate == nil {
			writeGoTo(w, backFrom(info))
			return
		}
		// A start refused (already asked, running, or just asked) shows
		// that run's page all the same; a no goes back to the old-termote
		// page it was asked from.
		if started, err := p.startFromPage(r.Context()); err == nil && !started {
			// Read again: the answer can come minutes later.
			writeGoTo(w, backFrom(p.offlineInfo()))
			return
		}
		writeGoTo(w, "/desktop/update")
		return
	}
	st := UpdateStatus{}
	if b := p.backend(); b != nil && p.Updates != nil {
		st = p.Updates.Status(b.Target)
	}
	if p.Self != nil {
		if self := p.Self.Status(); self.State != SelfIdle {
			writePage(w, selfUpdatePage(self, st))
			return
		}
	}
	writePage(w, updatePage(st, p.offlineInfo().Old))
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
	if q := r.URL.Query(); q.Get("start") == "app" {
		if r.Method == http.MethodGet && p.takeAppOldKey(q.Get("key")) && p.StartAppUpdate != nil && p.retryDue() && p.StartAppUpdate(r.Context()) {
			writeGoTo(w, "/desktop/update")
			return
		}
		writeGoTo(w, "/")
		return
	}
	target := "this computer"
	if b := p.backend(); b != nil {
		target = b.Target.Label
	}
	canSelf := p.AppInfo != nil && p.AppInfo().CanUpdate && p.StartAppUpdate != nil
	older := r.URL.Query().Get("termote") == "older"
	key := ""
	if canSelf && !older {
		key = NewToken()[:32]
		p.appOldKey.Store(&key)
	} else {
		p.appOldKey.Store(nil)
	}
	writePage(w, appOldPage(target, older, key))
}

// pageHead starts one of the app's pages, refresh naming the page it
// reloads to after a second ("" for none).
func pageHead(refresh string) string { return pageHeadAfter(refresh, "1") }

// pageHeadAfter is pageHead reloading after seconds.
func pageHeadAfter(refresh, seconds string) string {
	var b strings.Builder
	b.WriteString(`<!DOCTYPE html><html><head><meta charset="utf-8"><title>Termote</title>`)
	if refresh != "" {
		b.WriteString(`<meta http-equiv="refresh" content="` + seconds + `;url=` + html.EscapeString(refresh) + `">`)
	}
	b.WriteString(`<style>body{font:15px/1.5 system-ui,sans-serif;margin:0;display:grid;place-items:center;min-height:100vh;background:#111;color:#ddd}` +
		`main{max-width:40rem;padding:2rem}code{background:#222;padding:.15rem .4rem;border-radius:4px;color:#fff}` +
		`pre{background:#222;padding:.75rem 1rem;border-radius:6px;white-space:pre-wrap;max-height:50vh;overflow:auto}a{color:#7cc4ff}` +
		`a.button{display:inline-block;padding:.4rem .9rem;border-radius:6px;background:#2563eb;color:#fff;text-decoration:none}` +
		`@media (prefers-color-scheme:light){body{background:#fafafa;color:#222}code,pre{background:#eee;color:#111}a{color:#0a58ca}a.button{color:#fff}}</style>`)
	b.WriteString(`</head><body><main>`)
	return b.String()
}

// updatePage shows the app's update of the target; old: the target is still
// too old for the app, so a new try starts from here. Everything put in it
// is escaped.
func updatePage(st UpdateStatus, old bool) string {
	var b strings.Builder
	switch st.State {
	case UpdateConfirming, UpdateRunning:
		b.WriteString(pageHead("/desktop/update"))
	default:
		b.WriteString(pageHead(""))
	}
	target := html.EscapeString(st.Target)
	switch st.State {
	case UpdateIdle:
		b.WriteString(`<h1>No update is running.</h1><p><a href="/">Back to Termote</a></p>`)
	case UpdateConfirming:
		b.WriteString(`<h1>Update Termote on ` + target + `?</h1><p>Answer the app's dialog to go on.</p>`)
	case UpdateRunning:
		b.WriteString(`<h1>Updating Termote on ` + target + `…</h1>`)
		if st.Slow {
			b.WriteString(`<p>This is taking long. The app keeps waiting: it never stops an update, which rolls itself back when it fails.</p>`)
		}
	case UpdateDone:
		b.WriteString(`<h1>` + html.EscapeString(st.Message) + `</h1><p><a class="button" href="/">Open Termote</a></p>`)
	case UpdateFailed:
		b.WriteString(`<h1>Termote on ` + target + ` was not updated.</h1><p>` + html.EscapeString(st.Message) + `</p>`)
	}
	if len(st.Lines) > 0 && st.State != UpdateConfirming {
		b.WriteString(`<pre>` + html.EscapeString(strings.Join(st.Lines, "\n")) + `</pre>`)
	}
	if st.State == UpdateFailed {
		if st.Retry && old {
			b.WriteString(`<p><a class="button" href="/desktop/update?start=1">Try again</a> (the app asks first)</p>`)
		}
		b.WriteString(`<p><a href="/">Back to Termote</a></p>`)
	}
	b.WriteString(`</main></body></html>`)
	return b.String()
}

// takeAppOldKey reports whether key is the app-old page's current one, and
// uses it up.
func (p *Proxy) takeAppOldKey(key string) bool {
	cur := p.appOldKey.Load()
	if cur == nil || len(key) != len(*cur) || subtle.ConstantTimeCompare([]byte(key), []byte(*cur)) != 1 {
		return false
	}
	return p.appOldKey.CompareAndSwap(cur, nil)
}

// appOldPage tells that the app's page and Termote on target speak two
// versions of the API: the app is older, or Termote is (termoteOlder).
// key, when set, offers the app's own update through a link carrying it.
func appOldPage(target string, termoteOlder bool, key string) string {
	var b strings.Builder
	b.WriteString(pageHead(""))
	t := html.EscapeString(target)
	if termoteOlder {
		b.WriteString(`<h1>Termote on ` + t + ` is older than this app.</h1>` +
			`<p>Termote there speaks an older version of its API than the page this app carries. Update Termote there: ` +
			`<code>termote update</code> (installed with Homebrew: <code>brew upgrade termote &amp;&amp; termote restart</code>).</p>`)
	} else {
		b.WriteString(`<h1>This app is older than Termote on ` + t + `.</h1>` +
			`<p>Termote there speaks a newer version of its API than the page this app carries. Update the desktop app; ` +
			`its releases are at <code>` + releasesURL + `</code>.</p>`)
		if key != "" {
			b.WriteString(`<p><a class="button" href="/desktop/app-old?start=app&amp;key=` + html.EscapeString(key) + `">Update the app</a> (the app asks first)</p>`)
		}
	}
	b.WriteString(`<p><a href="/">Try again</a></p></main></body></html>`)
	return b.String()
}

// UpdateConfirmText is the question the app asks before it updates
// Termote on target (from: its version, when known).
func UpdateConfirmText(target, from string, homebrew bool) string {
	what := "Update Termote on " + target
	if from != "" {
		what += " from v" + from
	}
	what += " to the newest release"
	if homebrew {
		what += " with Homebrew (brew upgrade termote, then termote restart)"
	}
	return what + "? The server restarts; open terminals reconnect. When the new Termote is much newer, " +
		"the desktop app may need an update too."
}

// BrewConfirmText is the question the app asks when update said the
// install is Homebrew's.
func BrewConfirmText(target string) string {
	return "Termote on " + target + " was installed with Homebrew. Update it with brew upgrade termote, then termote restart?"
}

// selfUpdatePage shows the update of the app with its target's server;
// server is the Updater's run, shown while it is the server's part.
// Everything put in it is escaped.
func selfUpdatePage(st SelfStatus, server UpdateStatus) string {
	var b strings.Builder
	switch st.State {
	case SelfConfirming, SelfServer, SelfApp, SelfRestarting:
		b.WriteString(pageHeadAfter("/desktop/update", "2"))
	default:
		b.WriteString(pageHead(""))
	}
	target := html.EscapeString(st.Target)
	app := html.EscapeString(st.App)
	switch st.State {
	case SelfConfirming:
		b.WriteString(`<h1>Update Termote and the app?</h1><p>Answer the app's dialog to go on.</p>`)
	case SelfServer:
		b.WriteString(`<h1>Updating Termote on ` + target + `…</h1><p>The app (v` + app + `) follows once Termote there runs its new version.</p>`)
		if st.Step == StepTask {
			b.WriteString(`<p>The update runs in a new tab of Termote on ` + target + `; see there what it says.</p>`)
		}
	case SelfApp:
		b.WriteString(`<h1>Updating the app from v` + app + ` to v` + html.EscapeString(st.To) + `…</h1>`)
		if st.Doing != "" {
			b.WriteString(`<p>` + html.EscapeString(st.Doing) + `…</p>`)
		}
	case SelfRestarting:
		b.WriteString(`<h1>The app restarts as v` + html.EscapeString(st.To) + `.</h1><p>Its windows close and open again in a moment.</p>`)
	case SelfDone:
		b.WriteString(`<h1>` + html.EscapeString(st.Message) + `</h1><p><a class="button" href="/">Open Termote</a></p>`)
	case SelfFailed:
		b.WriteString(`<h1>The update did not complete.</h1><p>` + html.EscapeString(st.Message) + `</p>`)
		if st.Recheck {
			b.WriteString(`<p><a class="button" href="/desktop/update?check=1">Check again</a></p>`)
		}
	}
	if st.Step == StepUpdater && st.State != SelfConfirming && len(server.Lines) > 0 {
		b.WriteString(`<pre>` + html.EscapeString(strings.Join(server.Lines, "\n")) + `</pre>`)
	}
	if st.State == SelfFailed {
		b.WriteString(`<p><a href="/">Back to Termote</a></p>`)
	}
	b.WriteString(`</main></body></html>`)
	return b.String()
}

// SelfConfirmText is the question the app asks before it updates itself
// with Termote on target: its own version app, the server's from, and the
// choices o offers.
func SelfConfirmText(target, app, from string, o SelfOptions) string {
	var b strings.Builder
	if o.Both {
		b.WriteString("Update Termote on " + target)
		if from != "" {
			b.WriteString(" from v" + from)
		}
		b.WriteString(" to the newest release, then this app (v" + app + ") to the same version? " +
			"The server restarts first: open terminals, browsers and phones connected to it reconnect after a moment. ")
	} else {
		b.WriteString("Update this app from v" + app + " to v" + o.AppTo + ", the version of Termote on " + target + "? ")
	}
	b.WriteString("The app then closes its windows and opens again as the new version; close its other windows first. " +
		"Your settings and sign-ins stay.")
	return b.String()
}
