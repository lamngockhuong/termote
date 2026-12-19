package core

import (
	"net/http"
	"strings"
)

// GET /desktop/starting is the startup page: the main window shows it while
// a connection to the target takes longer than a moment (WSL starting). It
// only reads the connection's state (connect_state.go) and starts nothing.
// It reloads itself every second to show the next step, but never goes on
// to "/" by itself: Go sends the window on once the connection ended, so a
// deep link that came meanwhile is never lost. Once the connection is over
// and the window still shows it (WebView2 loads the last URL Go set again),
// it offers "Open Termote", which goes through /desktop/retry.

// ConnectPath is the startup page's path.
const ConnectPath = "/desktop/starting"

// connectRefresh is how often the startup page reloads, in seconds.
const connectRefresh = "1"

// ForgetPageKeys uses up the one-time keys of the offline page's buttons:
// another page, or another target, now shows.
func (p *Proxy) ForgetPageKeys() {
	p.installKey.Store(nil)
	p.serverKey.Store(nil)
}

// serveStarting answers the startup page: GET and HEAD only, no token, as
// the offline page.
func (p *Proxy) serveStarting(w http.ResponseWriter, r *http.Request) {
	if !getOnly(w, r) {
		return
	}
	// As a page of another state, it uses up the offline page's keys.
	p.ForgetPageKeys()
	var info ConnectInfo
	var t Target
	if p.Connect != nil {
		info, t = p.Connect()
	}
	writePage(w, connectPage(p.lang(), info, t))
}

// connectPage is the startup page in lang for connection info to target t:
// a state of another target (or none yet) shows as waiting. Everything
// put in it is text, escaped by pageShell.
func connectPage(lang string, info ConnectInfo, t Target) string {
	tr := func(key string, a ...any) string { return NativeText(lang, key, a...) }
	if info.TargetID != t.ID {
		info = ConnectInfo{TargetID: t.ID, WSL: t.Distro != ""}
	}
	failed := !info.FailedAt.IsZero()
	var rows []pageRow
	if t.Distro != "" {
		r := pageRow{Name: tr("row.wsl"), Detail: t.Distro, State: rowRunning, Status: tr("row.wslStarting")}
		switch {
		case !info.WSLAt.IsZero():
			r.State, r.Status = rowDone, tr("row.ready")
		case failed:
			r.State, r.Status = rowFailed, tr("row.failed")
		}
		rows = append(rows, r)
	}
	srv := serverRow(lang, t.Label, rowRunning, tr("row.connecting"))
	if info.Version != "" {
		srv.Detail = "v" + info.Version
	}
	switch {
	case !info.LinkAt.IsZero():
		srv.State, srv.Status = rowDone, tr("row.running")
	case failed:
		srv.State, srv.Status = rowFailed, tr("row.failed")
	case info.Waiting:
		srv.Status = tr("row.waitServer")
	case info.WSL && info.WSLAt.IsZero():
		srv.State, srv.Status = rowWaiting, tr("row.waiting")
	}
	rows = append(rows, srv)
	term := pageRow{Name: tr("row.terminals"), State: rowWaiting, Status: tr("row.waiting")}
	switch {
	case !info.HealthAt.IsZero():
		term = terminalsRow(lang, info.Backend, info.Health)
	case !info.DoneAt.IsZero():
		term = terminalsRow(lang, "", "")
	case failed:
		term.Status = tr("row.notRunning")
	case !info.LinkAt.IsZero():
		term.State, term.Status = rowRunning, tr("row.connecting")
	}
	rows = append(rows, term)
	if info.Over() {
		var body strings.Builder
		body.WriteString(`<p><a class="button" href="/desktop/retry">` + tr("starting.open") + `</a></p>`)
		return pageShell(lang, "", "", tr("starting.title"), rows, body.String())
	}
	return pageShell(lang, ConnectPath, connectRefresh, tr("starting.title"), rows, "")
}
