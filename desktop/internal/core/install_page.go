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
			p.writeGoTo(w, "/desktop/install")
			return
		}
		p.writeGoTo(w, "/desktop/offline")
		return
	}
	st := InstallStatus{}
	if p.InstallStatus != nil {
		st = p.InstallStatus()
	}
	if st.State == InstallIdle {
		p.writeGoTo(w, "/desktop/offline")
		return
	}
	writePage(w, installPage(p.lang(), st))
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
		return `<p><a class="button" href="/desktop/install?start=1&amp;key=` + html.EscapeString(key) + `">` +
			NativeText(p.lang(), "offline.installButton") + `</a> ` + NativeText(p.lang(), "page.asksFirst") + `</p>`
	case offlineNotRunning(info) && p.StartServer != nil:
		key := NewToken()[:32]
		p.serverKey.Store(&key)
		return `<p><a class="button" href="/desktop/server?start=1&amp;key=` + html.EscapeString(key) + `">` +
			NativeText(p.lang(), "offline.startButton") + `</a> ` + NativeText(p.lang(), "page.asksFirst") + `</p>`
	}
	return ""
}

// installPage shows the target's last install, in lang. Everything put in
// it is escaped.
func installPage(lang string, st InstallStatus) string {
	tr := func(key string, a ...any) string { return NativeText(lang, key, a...) }
	var b strings.Builder
	open := `<p><a class="button" href="/desktop/retry">` + tr("page.open") + `</a></p>`
	install := pageRow{Name: tr("row.install")}
	server := serverRow(lang, st.Target, rowWaiting, tr("row.waiting"))
	refresh := ""
	var title string
	switch st.State {
	case InstallConfirming:
		refresh = "/desktop/install"
		title = tr("install.page.confirming", st.Target)
		install.State, install.Status = rowWaiting, tr("row.answer")
		b.WriteString(`<p>` + tr("page.answerDialog") + `</p>`)
	case InstallRunning:
		refresh = "/desktop/install"
		title = tr("install.page.running", st.Target)
		install.State, install.Status = rowRunning, tr("row.installing")
		b.WriteString(`<p>` + tr("install.page.runningNote") + `</p>`)
	case InstallStarting:
		refresh = "/desktop/install"
		title = tr("install.page.starting", st.Target)
		install.State, install.Status = rowDone, tr("row.installed")
		server.State, server.Status = rowRunning, tr("row.action.start")
	case InstallDone:
		title = tr("install.page.done", st.Target)
		install.State, install.Status = rowDone, tr("row.installed")
		server.State, server.Status = rowDone, tr("row.running")
		if st.Warning != "" {
			b.WriteString(`<p>` + html.EscapeString(st.Warning) + `</p>` + open)
		} else {
			refresh = "/desktop/retry"
			b.WriteString(open)
		}
	default:
		title = tr("install.page.failed", st.Target)
		install.State, install.Status = rowFailed, tr("row.failed")
		if st.Installed {
			title = tr("install.page.notStarted", st.Target)
			install.State, install.Status = rowDone, tr("row.installed")
			server.State, server.Status = rowFailed, tr("row.failed")
		}
		b.WriteString(`<p>` + html.EscapeString(st.Message) + `</p>`)
	}
	if len(st.Lines) > 0 && st.State != InstallConfirming {
		b.WriteString(`<pre>` + html.EscapeString(strings.Join(st.Lines, "\n")) + `</pre>`)
	}
	if st.State == InstallFailed {
		b.WriteString(`<p><a href="/desktop/retry">` + tr("page.back") + `</a></p>`)
	}
	return pageShell(lang, refresh, "", title, []pageRow{install, server}, b.String())
}
