package core

import (
	"html"
	"net/http"
	"strings"
)

// The routes of the install (install.go):
//
//   - GET /desktop/install?start=1&key=<k> (no token: the offline page's
//     button and links that install): asks the app to install what the key
//     stands for on the target (OfflineChoice): Termote, taken only while
//     the offline page tells it is not installed (Missing), or a terminal
//     backend, only while it tells Termote is there and not running. The
//     key is one of the page Go served last, and is taken at most once per
//     retryEvery. It never installs anything itself: the app asks in a
//     native dialog, and installs after yes, then the window goes to the
//     progress page; after no, back to the offline page.
//   - GET /desktop/install: the progress page of the target's last
//     install, no script, reloading itself while it runs.

func (p *Proxy) serveInstallPage(w http.ResponseWriter, r *http.Request) {
	if r.URL.RawQuery != "" {
		q := r.URL.Query()
		if r.Method == http.MethodGet && q.Get("start") == "1" && p.StartInstall != nil {
			info := p.offlineInfo()
			c, ok := p.takeChoice(q.Get("key"), true)
			fits := c.Termote && offlineMissing(info) || !c.Termote && offlineNotRunning(info)
			if ok && fits && due(&p.lastInstall) && p.StartInstall(r.Context(), c) {
				p.writeGoTo(w, "/desktop/install")
				return
			}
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
	choices := ""
	if st.State == InstallFailed {
		choices = p.offlineChoices(p.offlineInfo(), &OfflineChoice{Mux: st.Mux})
	}
	writePage(w, installPage(p.lang(), st, choices))
}

// offlineMissing reports an offline page that tells the target's Termote
// is not installed.
func offlineMissing(info OfflineInfo) bool {
	return info.Target != "" && !info.Reached && info.Missing
}

// installPage shows the target's last install, in lang: Termote's, the
// terminal backend's, then the start. choices, after a failure, is the
// offline page's button and links (offlineChoices). Everything else put in
// it is escaped.
func installPage(lang string, st InstallStatus, choices string) string {
	tr := func(key string, a ...any) string { return NativeText(lang, key, a...) }
	var b strings.Builder
	open := `<p><a class="button" href="/desktop/retry">` + tr("page.open") + `</a></p>`
	install := pageRow{Name: tr("row.install"), Detail: "Termote", State: rowWaiting, Status: tr("row.waiting")}
	if st.Installed {
		install.State, install.Status = rowDone, tr("row.installed")
	}
	term := pageRow{Name: tr("row.terminals"), Detail: st.Backend, State: rowWaiting, Status: tr("row.waiting")}
	if st.BackendReady {
		term.State, term.Status = rowDone, tr("row.installed")
	}
	server := serverRow(lang, st.Target, rowWaiting, tr("row.waiting"))
	refresh := "/desktop/install"
	var title string
	switch st.State {
	case InstallConfirming:
		title = tr("install.page.confirming", st.Target)
		first := &install
		if st.Only {
			title = tr("install.page.confirmingBackend", st.Backend, st.Target)
			first = &term
		}
		first.Status = tr("row.answer")
		b.WriteString(`<p>` + tr("page.answerDialog") + `</p>`)
	case InstallRunning:
		title = tr("install.page.running", st.Target)
		install.State, install.Status = rowRunning, tr("row.installing")
		b.WriteString(`<p>` + tr("install.page.runningNote") + `</p>`)
	case InstallBackend:
		title = tr("install.page.runningBackend", st.Backend, st.Target)
		term.State, term.Status = rowRunning, tr("row.installing")
		b.WriteString(`<p>` + tr("install.page.runningNote") + `</p>`)
	case InstallStarting:
		title = tr("install.page.starting", st.Target)
		if st.Only {
			title = tr("server.page.start", st.Target)
		}
		server.State, server.Status = rowRunning, tr("row.action.start")
	case InstallDone:
		title = tr("install.page.done", st.Target)
		if st.Only {
			title = tr("server.page.running", st.Target)
		}
		term.State, term.Status = rowDone, tr("row.ready")
		server.State, server.Status = rowDone, tr("row.running")
		if st.Warning != "" {
			refresh = ""
			b.WriteString(`<p>` + html.EscapeString(st.Warning) + `</p>`)
		} else {
			refresh = "/desktop/retry"
		}
		b.WriteString(open)
	default:
		refresh = ""
		switch {
		case st.BackendFailed:
			title = tr("install.page.failedBackend", st.Backend, st.Target)
			term.State, term.Status = rowFailed, tr("row.failed")
		case st.Only:
			title = tr("server.page.failed.start", st.Target)
			server.State, server.Status = rowFailed, tr("row.failed")
		case st.Installed:
			title = tr("install.page.notStarted", st.Target)
			server.State, server.Status = rowFailed, tr("row.failed")
		default:
			title = tr("install.page.failed", st.Target)
			install.State, install.Status = rowFailed, tr("row.failed")
		}
		b.WriteString(`<p>` + html.EscapeString(st.Message) + `</p>`)
	}
	if len(st.Lines) > 0 && st.State != InstallConfirming {
		b.WriteString(`<pre>` + html.EscapeString(strings.Join(st.Lines, "\n")) + `</pre>`)
	}
	if st.State == InstallFailed {
		b.WriteString(choices + `<p><a href="/desktop/retry">` + tr("page.back") + `</a></p>`)
	}
	rows := []pageRow{install, term, server}
	if st.Only {
		rows = rows[1:]
	}
	return pageShell(lang, refresh, "", title, rows, b.String())
}
