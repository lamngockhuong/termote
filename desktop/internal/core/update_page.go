package core

import (
	"html"
	"net/http"
	"strings"
)

// The routes of the app's update:
//
//   - GET /desktop/update-check (token): the target's check (release.go).
//   - POST /desktop/update (token): the page asks the app to update the
//     target itself, when its own task cannot run (a shell it cannot type
//     into); the app asks the user first. It answers once the user did:
//     202 {"started":true} after yes, 200 {"started":false} after no (the
//     page then stays where it was).
//   - GET /desktop/update: the run's progress, a page without script that
//     reloads itself while the run goes on. With ?start=1 (the old-termote
//     page's button, a link: no token there) it first asks the app to start
//     one, taken only while the target is reachable by no other way (its
//     Termote is older than desktop-link, from a release that checks
//     signatures), then, once the user answered, sends the window to itself
//     after yes (its reload never starts another) or back to the
//     old-termote page (/desktop/offline) after no: a page that reloads
//     there at once (writeGoTo), never a 3xx, which the webviews do not
//     follow from the app's scheme handler. Nothing runs before the user's yes in the native dialog; one
//     run at a time, starts at least updateGap apart (Updater.Begin).
//   - GET /desktop/app-old: the page shown instead of the PWA when the
//     server's API is newer than the app's page (?termote=older: older).

// releasesURL is where a newer desktop app is found (shown as text: the
// app's own pages have no script to open the system browser).
const releasesURL = "https://github.com/lamngockhuong/termote/releases"

func (p *Proxy) serveUpdateCheck(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", http.MethodGet)
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	b := p.backend()
	if b == nil || p.Releases == nil {
		writeJSON(w, ReleaseInfo{Failed: true})
		return
	}
	writeJSON(w, p.Releases.Check(r.Context(), b.Target, r.URL.Query().Get("force") == "1"))
}

func (p *Proxy) serveUpdateStart(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	b := p.backend()
	if p.StartUpdate == nil || b == nil {
		writeJSONCode(w, http.StatusServiceUnavailable, "update_unsupported", "the app cannot update this termote")
		return
	}
	if !p.StartUpdate() {
		writeJSONCode(w, http.StatusConflict, "update_busy", "an update is already asked or running")
		return
	}
	w.Header().Set("Content-Type", "application/json")
	if !p.answered(r, b.Target) {
		_, _ = w.Write([]byte(`{"started":false}` + "\n"))
		return
	}
	w.WriteHeader(http.StatusAccepted)
	_, _ = w.Write([]byte(`{"started":true}` + "\n"))
}

// answered waits for the user's answer to the dialog just shown for t: true
// after yes (or when the app keeps no updates to wait on).
func (p *Proxy) answered(r *http.Request, t Target) bool {
	return p.Updates == nil || p.Updates.Answered(r.Context(), t)
}

func (p *Proxy) serveUpdatePage(w http.ResponseWriter, r *http.Request) {
	if r.URL.RawQuery != "" {
		info := p.offlineInfo()
		if r.Method != http.MethodGet || r.URL.Query().Get("start") != "1" || !info.Old || versionBefore(info.Version, signedUpdateVersion) || p.StartUpdate == nil {
			writeGoTo(w, backFrom(info))
			return
		}
		// A start refused (already asked, running, or just asked) shows
		// that run's page all the same; a no goes back to the old-termote
		// page it was asked from.
		b := p.backend()
		if p.StartUpdate() && b != nil && !p.answered(r, b.Target) {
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
	target := "this computer"
	if b := p.backend(); b != nil {
		target = b.Target.Label
	}
	writePage(w, appOldPage(target, r.URL.Query().Get("termote") == "older"))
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

// appOldPage tells that the app's page and Termote on target speak two
// versions of the API: the app is older, or Termote is (termoteOlder).
func appOldPage(target string, termoteOlder bool) string {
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
