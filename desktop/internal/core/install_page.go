package core

import (
	"html"
	"net/http"
	"strings"
)

// The routes of the install (install.go):
//
//   - GET /desktop/install?start=1&key=<k> (no token: the offline page's
//     Install button, a link): asks the app to install Termote on the
//     target, taken only while the offline page tells it is not installed
//     (Missing), with the one-time key of the offline page Go served last,
//     at most once per retryEvery. It never installs anything itself: the
//     app asks in a native dialog, and installs after yes, then the window
//     goes to the progress page; after no, back to the offline page.
//   - GET /desktop/install: the progress page of the target's last
//     install, no script, reloading itself while it runs.

func (p *Proxy) serveInstallPage(w http.ResponseWriter, r *http.Request) {
	if r.URL.RawQuery != "" {
		q := r.URL.Query()
		if r.Method == http.MethodGet && q.Get("start") == "1" && offlineMissing(p.offlineInfo()) &&
			takeKey(&p.installKey, q.Get("key")) && p.StartInstall != nil && due(&p.lastInstall) && p.StartInstall(r.Context()) {
			writeGoTo(w, "/desktop/install")
			return
		}
		writeGoTo(w, "/desktop/offline")
		return
	}
	st := InstallStatus{}
	if p.InstallStatus != nil {
		st = p.InstallStatus()
	}
	if st.State == InstallIdle {
		writeGoTo(w, "/desktop/offline")
		return
	}
	writePage(w, installPage(st))
}

// offlineMissing reports an offline page that tells the target's Termote
// is not installed.
func offlineMissing(info OfflineInfo) bool {
	return info.Target != "" && !info.Reached && info.Missing
}

// offlineButton is the offline page's button for info, with a new one-time
// key: Install while Termote is missing, Start while it is not running; ""
// when the app can do neither. Any other page clears both keys.
func (p *Proxy) offlineButton(info OfflineInfo) string {
	p.installKey.Store(nil)
	p.serverKey.Store(nil)
	switch {
	case offlineMissing(info) && p.StartInstall != nil:
		key := NewToken()[:32]
		p.installKey.Store(&key)
		return `<p><a class="button" href="/desktop/install?start=1&amp;key=` + html.EscapeString(key) + `">Install Termote</a> (the app asks first)</p>`
	case offlineNotRunning(info) && p.StartServer != nil:
		key := NewToken()[:32]
		p.serverKey.Store(&key)
		return `<p><a class="button" href="/desktop/server?start=1&amp;key=` + html.EscapeString(key) + `">Start Termote</a> (the app asks first)</p>`
	}
	return ""
}

// installPage shows the target's last install. Everything put in it is
// escaped.
func installPage(st InstallStatus) string {
	var b strings.Builder
	target := html.EscapeString(st.Target)
	switch st.State {
	case InstallConfirming:
		b.WriteString(pageHead("/desktop/install"))
		b.WriteString(`<h1>Install Termote on ` + target + `?</h1><p>Answer the app's dialog to go on.</p>`)
	case InstallRunning:
		b.WriteString(pageHead("/desktop/install"))
		b.WriteString(`<h1>Installing Termote on ` + target + `…</h1><p>The installer downloads the newest release and checks it. ` +
			`The app never stops it.</p>`)
	case InstallStarting:
		b.WriteString(pageHead("/desktop/install"))
		b.WriteString(`<h1>Termote is installed on ` + target + `. Starting it…</h1>`)
	case InstallDone:
		if st.Warning != "" {
			b.WriteString(pageHead(""))
			b.WriteString(`<h1>Termote is installed and running on ` + target + `.</h1><p>` + html.EscapeString(st.Warning) + `</p>` +
				`<p><a class="button" href="/desktop/retry">Open Termote</a></p>`)
		} else {
			b.WriteString(pageHead("/desktop/retry"))
			b.WriteString(`<h1>Termote is installed and running on ` + target + `.</h1><p><a class="button" href="/desktop/retry">Open Termote</a></p>`)
		}
	default:
		b.WriteString(pageHead(""))
		what := `Termote was not installed on ` + target + `.`
		if st.Installed {
			what = `Termote is installed on ` + target + `, but it did not start.`
		}
		b.WriteString(`<h1>` + what + `</h1><p>` + html.EscapeString(st.Message) + `</p>`)
	}
	if len(st.Lines) > 0 && st.State != InstallConfirming {
		b.WriteString(`<pre>` + html.EscapeString(strings.Join(st.Lines, "\n")) + `</pre>`)
	}
	if st.State == InstallFailed {
		b.WriteString(`<p><a href="/desktop/retry">Back</a></p>`)
	}
	b.WriteString(`</main></body></html>`)
	return b.String()
}
