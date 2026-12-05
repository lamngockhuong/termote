package core

import (
	"crypto/subtle"
	"encoding/json"
	"html"
	"io"
	"net/http"
	"strings"
	"sync/atomic"
)

// The routes of server control (server_control.go):
//
//   - GET /desktop/server-status (token): the current target's status
//     (status --json, kept 2 s) and the kind of operation holding it, ""
//     for none.
//   - POST /desktop/server (token) {"action":"start"|"stop"|"restart"}: the
//     page asks the app to start, stop or restart the current target's
//     server; any other action is refused (400), a body over
//     serverBodyMax too. Stop and restart ask the user in a native dialog
//     first, since every device connected loses its terminals. It answers
//     once the action ended: 200 {"started":false} after Cancel, 200
//     {"started":true,"warning"} once it ran, 409 {"code":"busy"} while
//     another operation holds the target, 502 {"code":"server_failed"}
//     with the CLI's first line when it failed.
//   - GET /desktop/server?start=1&key=<k> (no token: the offline page's
//     button, a link): asks the app to start the target's server, taken
//     only while the offline page tells it is not running (not missing,
//     not too old), with the one-time key of the offline page Go served
//     last, at most once per retryEvery. It never starts anything itself:
//     the app asks in a native dialog, and starts after yes, then the
//     window goes to the progress page; after no, back to the offline page.
//   - GET /desktop/server: the progress page of the target's last action,
//     no script, reloading itself while it runs.

// serverBodyMax bounds POST /desktop/server's body.
const serverBodyMax = 1 << 10

// ServerInfo is what GET /desktop/server-status answers.
type ServerInfo struct {
	ServerStatus
	// Busy is the kind of operation holding the target, "" for none.
	Busy string `json:"busy"`
}

// ServerAnswer is what the app did with an action.
type ServerAnswer struct {
	Started bool   `json:"started"`
	Warning string `json:"warning,omitempty"`
}

// serverMessageMax bounds the CLI's line a failed action answers.
const serverMessageMax = 300

// firstLine is the first line of msg, bounded.
func firstLine(msg string) string {
	line, _, _ := strings.Cut(strings.TrimSpace(msg), "\n")
	if r := []rune(line); len(r) > serverMessageMax {
		line = string(r[:serverMessageMax]) + "…"
	}
	return line
}

func (p *Proxy) serveServerStatus(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.Header().Set("Allow", http.MethodGet)
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	if p.ServerInfo == nil || p.backend() == nil {
		writeJSONCode(w, http.StatusServiceUnavailable, "server_unsupported", "the app cannot control this Termote")
		return
	}
	info, err := p.ServerInfo(r.Context())
	if err != nil && info.Status == "" {
		writeJSONCode(w, http.StatusBadGateway, "server_failed", firstLine(err.Error()))
		return
	}
	writeJSON(w, info)
}

func (p *Proxy) serveServerAction(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	var req struct {
		Action string `json:"action"`
	}
	body, err := io.ReadAll(io.LimitReader(r.Body, serverBodyMax+1))
	if err != nil || len(body) > serverBodyMax || json.Unmarshal(body, &req) != nil {
		writeJSONError(w, http.StatusBadRequest, "bad request body")
		return
	}
	if !ValidAction(req.Action) {
		writeJSONCode(w, http.StatusBadRequest, "bad_action", "unknown action")
		return
	}
	if p.ServerAction == nil || p.backend() == nil {
		writeJSONCode(w, http.StatusServiceUnavailable, "server_unsupported", "the app cannot control this Termote")
		return
	}
	ans, err := p.ServerAction(r.Context(), req.Action)
	switch {
	case IsBusy(err):
		writeJSONCode(w, http.StatusConflict, "busy", err.Error())
	case err != nil:
		writeJSONCode(w, http.StatusBadGateway, "server_failed", firstLine(err.Error()))
	default:
		writeJSON(w, ans)
	}
}

// offlineNotRunning reports an offline page that tells the target's
// Termote is installed and recent enough, but cannot be reached.
func offlineNotRunning(info OfflineInfo) bool {
	return info.Target != "" && !info.Reached && !info.Missing && !info.Old
}

func (p *Proxy) serveServerPage(w http.ResponseWriter, r *http.Request) {
	if r.URL.RawQuery != "" {
		q := r.URL.Query()
		if r.Method == http.MethodGet && q.Get("start") == "1" && offlineNotRunning(p.offlineInfo()) &&
			takeKey(&p.serverKey, q.Get("key")) && p.StartServer != nil && p.serverDue() && p.StartServer(r.Context()) {
			writeGoTo(w, "/desktop/server")
			return
		}
		writeGoTo(w, "/desktop/offline")
		return
	}
	op := ServerOpStatus{}
	if p.ServerOp != nil {
		op = p.ServerOp()
	}
	if op.State == OpIdle {
		writeGoTo(w, "/desktop/offline")
		return
	}
	writePage(w, serverPage(op))
}

// serverDue reports whether a start from the offline page may be asked
// now, and marks it asked.
func (p *Proxy) serverDue() bool { return due(&p.lastServerStart) }

// takeKey reports whether key is the one cur holds, and uses it up.
func takeKey(cur *atomic.Pointer[string], key string) bool {
	k := cur.Load()
	if k == nil || len(key) != len(*k) || subtle.ConstantTimeCompare([]byte(key), []byte(*k)) != 1 {
		return false
	}
	return cur.CompareAndSwap(k, nil)
}

// startServerButton is the offline page's button that asks the app to start
// the target's server, with a new one-time key; "" when the app cannot.
func (p *Proxy) startServerButton(info OfflineInfo) string {
	if !offlineNotRunning(info) || p.StartServer == nil {
		p.serverKey.Store(nil)
		return ""
	}
	key := NewToken()[:32]
	p.serverKey.Store(&key)
	return `<p><a class="button" href="/desktop/server?start=1&amp;key=` + html.EscapeString(key) + `">Start Termote</a> (the app asks first)</p>`
}

// serverPage shows the target's last action. Everything put in it is
// escaped.
func serverPage(op ServerOpStatus) string {
	var b strings.Builder
	target := html.EscapeString(op.Target)
	switch {
	case op.State == OpRunning:
		b.WriteString(pageHead("/desktop/server"))
		b.WriteString(`<h1>` + map[string]string{
			ActionStart:   "Starting Termote on ",
			ActionStop:    "Stopping Termote on ",
			ActionRestart: "Restarting Termote on ",
		}[op.Action] + target + `…</h1><p>This can take a few seconds.</p>`)
	case op.State == OpDone && op.Action == ActionStop:
		b.WriteString(pageHead(""))
		b.WriteString(`<h1>Termote on ` + target + ` was stopped.</h1><p><a href="/desktop/offline">Back</a></p>`)
	case op.State == OpDone && op.Warning != "":
		b.WriteString(pageHead(""))
		b.WriteString(`<h1>Termote on ` + target + ` is running.</h1><p>` + html.EscapeString(op.Warning) + `</p>` +
			`<p><a class="button" href="/desktop/retry">Open Termote</a></p>`)
	case op.State == OpDone:
		b.WriteString(pageHead("/desktop/retry"))
		b.WriteString(`<h1>Termote on ` + target + ` is running.</h1><p><a class="button" href="/desktop/retry">Open Termote</a></p>`)
	default:
		b.WriteString(pageHead(""))
		b.WriteString(`<h1>Termote on ` + target + ` did not ` + html.EscapeString(op.Action) + `.</h1><p>Termote said:</p><pre>` +
			html.EscapeString(op.Message) + `</pre><p><a href="/desktop/offline">Back</a></p>`)
	}
	b.WriteString(`</main></body></html>`)
	return b.String()
}
