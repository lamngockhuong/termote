package core

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"html"
	"log"
	"net/http"
	"net/http/httputil"
	"net/url"
	"path"
	"runtime"
	"strings"
	"sync/atomic"
	"time"
)

// The app's asset middleware (Wails AssetOptions.Middleware) runs before
// Wails' own handlers for every request of the webview:
//
//   - /api/*: forwarded to the target's server over the link, only with the
//     per-launch token the app put into the main frame (TokenHeader),
//     compared in constant time and removed before forwarding, and never with
//     an Origin or Sec-Fetch-Site of another page. /api/mux/desktop/* (the
//     app's own event feed) is refused to the webview.
//   - /desktop/*: the app's own routes (save, sign-in, preferences, the
//     icon's badge, the update check, starting the update of the target and
//     the app, the target's server and start options, opening it on a
//     phone and its password, its machines, logs and skill
//     (tools_page.go), the app's own settings (app_settings.go) and log
//     (app_log_page.go, needing no target; GET /desktop/app-log/view
//     is the same read as a page without script or token, which the
//     offline page links to), opening a
//     window, a page's title;
//     windows.go), the reply of a done notification that was not sent
//     (held_reply.go), opening a file of Files with the system's app
//     (open_file.go), an image of another host for a previewed Markdown file
//     (remote_image.go), with the token
//     too; /desktop/offline and /desktop/retry are pages the window is sent
//     to when the target cannot be reached (the offline page goes on to "/"
//     once the last check reached it), /desktop/starting the startup page
//     Go sends the window to while a connection takes long, and on from
//     (connect_page.go), /desktop/crashed the one when the
//     window's page kept stopping (renderer_gone.go), /desktop/app-old the one when
//     the server's API is newer than the app's page, and GET /desktop/update
//     the update's progress: GET only, and they take nothing but the
//     update's start from the old-termote page, the app's own from the
//     app-old page (?start=app) and the progress page's "Check again"
//     (update_page.go). GET /desktop/server is the progress page of
//     starting, stopping or restarting the target's server, and takes
//     nothing but the offline page's Start (?start=1 with its one-time
//     key, server_page.go). GET /desktop/install is the progress page of
//     installing Termote on the target, and takes nothing but the offline
//     page's Install (?start=1 with its one-time key, install_page.go).
//     GET /desktop/html-frame?key= is an HTML preview's frame, which never
//     holds the token: the page the one-time key was made for, by POST
//     /desktop/html-frame with the token (html_frame.go).
//   - /wails/*: Wails' runtime and Streams, refused to a page of another
//     origin (the Mermaid sandbox frame's is "null"); /wails/runtime only for
//     the calls the PWA makes (runtime_filter.go).
//   - anything else: the PWA's files, with the server's security headers; a
//     page route of the app (/login, /pair) gets index.html.

// TokenHeader carries the per-launch token (TOKEN_HEADER in
// pwa/src/utils/desktop-net.ts).
const TokenHeader = "X-Termote-Desktop"

// NewToken returns a new per-launch token: 32 random bytes, hex.
func NewToken() string {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		panic(err)
	}
	return hex.EncodeToString(b)
}

// AppOrigin is the page's origin on this OS (Wails' asset server).
func AppOrigin() string { return appOrigin(runtime.GOOS) }

func appOrigin(goos string) string {
	if goos == "windows" {
		return "http://wails.localhost"
	}
	return "wails://localhost"
}

// Proxy is the app's asset middleware.
type Proxy struct {
	token    string
	origin   string
	policies *Policies
	current  atomic.Pointer[Backend]
	rp       *httputil.ReverseProxy
	// Save asks where to save a file (the system's save dialog, on window
	// sender, 0 when unknown); "" when cancelled.
	Save func(sender uint, name string) (string, error)
	// Prefs keeps what the page tells of its notification choices.
	Prefs *Prefs
	// Badge shows the page's count on the app's icon (nil: the route
	// answers 404).
	Badge *Badge
	// RemoteImages reads an image of another host for a previewed Markdown
	// file, once the user asked for that file's (nil: the route answers
	// 404).
	RemoteImages *RemoteImages
	// AutoPair pairs the app automatically (nil: never).
	AutoPair *AutoPairer
	// Settings keeps the targets the app signed in to (nil: none kept).
	Settings *SettingsStore
	// OnSignedIn runs after the app signed in (the event feed starts
	// again with the new cookie).
	OnSignedIn func()
	// Offline describes the target that cannot be reached, for the offline
	// page.
	Offline func() OfflineInfo
	// Connect is the current connection's state and the target, for the
	// startup page (connect_page.go).
	Connect func() (ConnectInfo, Target)
	// Retry tries to reach the target again; nil when it is reached, with
	// where r's window goes on to: a deep link that waited for the startup
	// page, "" for "/".
	Retry func(r *http.Request) (string, error)
	// lastRetry is when Retry, RecheckUpdate or StartAppUpdate last ran
	// (unix nanoseconds), each from a link any page of the window can load.
	lastRetry atomic.Int64
	// appOldKey is the one-time key of the app-old page's "Update the app"
	// link: only the page Go served last can start it, not a link any
	// content of the window loads (an image).
	appOldKey atomic.Pointer[string]
	// offlineKeys are the one-time keys of the offline page's button and
	// links, likewise, with what each asks for (backends.go). lastServerStart
	// and lastInstall are when a link that starts, or installs, was last
	// taken.
	offlineKeys     atomic.Pointer[map[string]OfflineChoice]
	lastServerStart atomic.Int64
	lastInstall     atomic.Int64
	// StartInstall asks the user, in a native dialog, to install what the
	// choice says on the current target, Termote or a backend (the offline
	// page's button or links): true once they said yes and it started (it
	// runs on, InstallStatus tells how it goes).
	StartInstall func(ctx context.Context, c OfflineChoice) bool
	// InstallStatus is the current target's last install.
	InstallStatus func() InstallStatus
	// ServerInfo reads the current target's status (server_page.go); nil
	// answers the server routes 503.
	ServerInfo func(ctx context.Context) (ServerInfo, error)
	// ServerAction starts, stops or restarts the current target's server
	// for the page, asking the user first where it must, and answers once
	// it ended.
	ServerAction func(ctx context.Context, action string) (ServerAnswer, error)
	// BackendOffer is what the current target can move to, and
	// SwitchBackend moves it, asking the user first (backend_switch.go).
	BackendOffer  func(ctx context.Context) BackendOffer
	SwitchBackend func(ctx context.Context, to string) (SwitchAnswer, error)
	// StartServer asks the user, in a native dialog, to start the current
	// target's server (the offline page's button): true once they said yes
	// and it started (it runs on, ServerOp tells how it goes).
	StartServer func(ctx context.Context, c OfflineChoice) bool
	// ServerOp is the current target's last server action.
	ServerOp func() ServerOpStatus
	// StartOptions reads and changes the current target's start options
	// (start_options_page.go); nil answers its routes 503.
	StartOptions *StartOptionsAPI
	// Phone lists where a phone reaches the current target, makes its
	// pairing code and shows the password (phone_page.go); nil answers its
	// routes 503.
	Phone *PhoneAPI
	// Tools lists, adds and removes the current target's machines, reads
	// and empties its logs and installs its skill (tools_page.go); nil
	// answers their routes 503.
	Tools *ToolsAPI
	// Releases checks the target for a newer Termote (nil: never).
	Releases *ReleaseChecker
	// OnChecked runs after each update check the page asked for, with its
	// result, before the page is answered: the app may start to download its
	// own new version then, and the page reads that right after the answer.
	// It must only start work, never wait for it (nil: nothing).
	OnChecked func(info ReleaseInfo)
	// Updates holds the app's own updates of a target (nil: none).
	Updates *Updater
	// Self holds the update of the app itself (nil: none).
	Self *SelfUpdater
	// AppInfo is the app's part of the update check (nil: none).
	AppInfo func() AppUpdateInfo
	// StartUpdate asks the user, in a native dialog, to update the current
	// target (and the app with it), starts what they chose and answers
	// once they did; false when one is already asked or running, or one
	// was asked just now.
	StartUpdate func(ctx context.Context, req UpdateRequest) (UpdateAnswer, bool)
	// StartAppUpdate asks the user to update the app alone to the current
	// target's version, after reading that version itself: true once they
	// said yes and it started.
	StartAppUpdate func(ctx context.Context) bool
	// RecheckUpdate reads the target's version again for an update whose
	// wait for the server ran out.
	RecheckUpdate func()
	// Held keeps the replies of done notifications that were not sent
	// (held_reply.go); nil answers its route 404.
	Held *HeldReplies
	// AppSettings serves the app's own settings (app_settings.go); nil
	// answers its route 404.
	AppSettings *AppSettingsAPI
	// AppLog serves the app's own log (app_log_page.go); nil answers 404.
	AppLog *AppLogAPI
	// OpenFile opens a file of Files with the system's app, or shows it in
	// the file manager (open_file.go); nil answers its route 404.
	OpenFile *FileOpener
	// OpenWindow, OpenInMain, SetTitle and SetUnsaved serve the window routes
	// (windows.go); nil answers them 404.
	OpenWindow WindowOpener
	OpenInMain MainOpener
	SetTitle   TitleSetter
	SetUnsaved UnsavedSetter
	// runtime keeps the parts of split runtime calls.
	runtime runtimeFilter
	// htmlFrames are the HTML preview frame's keys (html_frame.go).
	htmlFrames htmlFrameKeys
}

// retryEvery is the least time between two starts of the target that the
// offline page asks for: any page of the window can load /desktop/retry,
// which starts a process.
const retryEvery = 2 * time.Second

// NewProxy returns the middleware for a page of origin that sends token,
// serving the files whose headers policies holds.
func NewProxy(token, origin string, policies *Policies) *Proxy {
	p := &Proxy{token: token, origin: origin, policies: policies, Prefs: &Prefs{}}
	p.rp = &httputil.ReverseProxy{
		Rewrite:        p.rewrite,
		ModifyResponse: p.modifyResponse,
		Transport:      backendTransport{p},
		// The event-like answers (an agent's progress) go out as they come.
		FlushInterval: -1,
		ErrorHandler: func(w http.ResponseWriter, r *http.Request, err error) {
			log.Printf("proxy: %s", ErrKind(err))
			writeJSONCode(w, http.StatusBadGateway, "desktop_unreachable", "the Termote server cannot be reached")
		},
	}
	return p
}

// Token is the launch's token, which the app puts into the main frame.
func (p *Proxy) Token() string { return p.token }

// SetBackend makes b the target the proxy reaches; nil reaches none.
func (p *Proxy) SetBackend(b *Backend) { p.current.Store(b) }

func (p *Proxy) backend() *Backend { return p.current.Load() }

// backendTransport sends a forwarded request over the current backend's
// link.
type backendTransport struct{ p *Proxy }

func (t backendTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	b := t.p.backend()
	if b == nil {
		return nil, errNoBackend
	}
	return b.transport.RoundTrip(r)
}

// rewrite turns the webview's request into a same-origin request of the
// server's own page: its Host, the app's cookies, none of the page's.
func (p *Proxy) rewrite(pr *httputil.ProxyRequest) {
	pr.SetURL(&url.URL{Scheme: "http", Host: serverHost})
	pr.Out.Host = serverHost
	write := pr.In.Method != http.MethodGet && pr.In.Method != http.MethodHead
	if b := p.backend(); b != nil {
		b.setServerHeaders(pr.Out.Header, write)
	} else {
		pr.Out.Header.Del("Cookie")
	}
}

// modifyResponse keeps the cookies the server sets and gives the page none,
// and keeps WebView2 from caching an answer that says nothing of it.
func (p *Proxy) modifyResponse(res *http.Response) error {
	if b := p.backend(); b != nil {
		if err := b.Cookies.Update(res.Cookies()); err != nil {
			log.Printf("proxy: cannot keep the cookies: %v", ErrKind(err))
		}
	}
	res.Header.Del("Set-Cookie")
	if res.Header.Get("Cache-Control") == "" {
		res.Header.Set("Cache-Control", "no-store")
	}
	if loc := res.Header.Get("Location"); strings.HasPrefix(loc, serverOrigin+"/") {
		res.Header.Set("Location", strings.TrimPrefix(loc, serverOrigin))
	}
	return nil
}

// sameOrigin reports whether r's Origin and Sec-Fetch-Site, when present,
// name the app's own page. Their absence is normal: no engine sends
// Sec-Fetch-Site on the app's scheme, and Origin only on some requests.
func (p *Proxy) sameOrigin(r *http.Request) bool {
	if o := r.Header.Get("Origin"); o != "" && o != p.origin {
		return false
	}
	site := r.Header.Get("Sec-Fetch-Site")
	return site == "" || site == "same-origin"
}

// tokenOK reports whether r carries the launch's token, and removes it.
func (p *Proxy) tokenOK(r *http.Request) bool {
	got := r.Header.Get(TokenHeader)
	r.Header.Del(TokenHeader)
	return got != "" && subtle.ConstantTimeCompare([]byte(got), []byte(p.token)) == 1
}

// Middleware wraps next, Wails' own handler.
func (p *Proxy) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		pth := r.URL.Path
		switch {
		case strings.HasPrefix(pth, "/wails/"):
			if !p.sameOrigin(r) {
				refuse(w)
				return
			}
			if pth == "/wails/runtime" {
				p.serveRuntime(next, w, r)
				return
			}
			next.ServeHTTP(w, r)
		case strings.HasPrefix(pth, "/api/"):
			p.serveAPI(w, r)
		case pth == "/desktop/offline" || pth == "/desktop/retry":
			p.servePage(w, r)
		case pth == ConnectPath:
			p.serveStarting(w, r)
		case pth == AppLogViewPath:
			p.serveAppLogView(w, r)
		case pth == "/desktop/crashed":
			p.serveCrashed(w, r)
		case pth == "/desktop/app-old":
			p.serveAppOld(w, r)
		case pth == "/desktop/update" && (r.Method == http.MethodGet || r.Method == http.MethodHead):
			p.serveUpdatePage(w, r)
		case pth == "/desktop/server" && (r.Method == http.MethodGet || r.Method == http.MethodHead):
			p.serveServerPage(w, r)
		case pth == "/desktop/install" && (r.Method == http.MethodGet || r.Method == http.MethodHead):
			p.serveInstallPage(w, r)
		case pth == HTMLFramePath && (r.Method == http.MethodGet || r.Method == http.MethodHead):
			p.serveHTMLFrame(w, r)
		case strings.HasPrefix(pth, "/desktop/"):
			p.serveOwn(w, r)
		default:
			p.serveFile(next, w, r)
		}
	})
}

func refuse(w http.ResponseWriter) {
	writeJSONCode(w, http.StatusForbidden, "desktop_refused", "refused by the desktop app")
}

func (p *Proxy) serveAPI(w http.ResponseWriter, r *http.Request) {
	if !p.tokenOK(r) || !p.sameOrigin(r) {
		refuse(w)
		return
	}
	// The app's own feed: its Go side reads it, never the page.
	if r.URL.Path == "/api/mux/desktop" || strings.HasPrefix(r.URL.Path, "/api/mux/desktop/") {
		writeJSONCode(w, http.StatusNotFound, "not_found", "not found")
		return
	}
	// The terminal goes over Streams: the asset server cannot upgrade.
	if r.Header.Get("Upgrade") != "" {
		writeJSONCode(w, http.StatusNotImplemented, "unsupported", "no WebSocket here")
		return
	}
	p.rp.ServeHTTP(w, r)
}

func (p *Proxy) serveOwn(w http.ResponseWriter, r *http.Request) {
	if !p.tokenOK(r) || !p.sameOrigin(r) {
		refuse(w)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	switch r.URL.Path {
	case "/desktop/save":
		p.serveSave(w, r)
	case "/desktop/signin":
		p.serveSignin(w, r)
	case "/desktop/prefs":
		p.Prefs.serveHTTP(w, r)
	case "/desktop/badge":
		if p.Badge == nil {
			writeJSONCode(w, http.StatusNotFound, "not_found", "not found")
			return
		}
		p.Badge.serveHTTP(w, r)
	case "/desktop/update-check":
		p.serveUpdateCheck(w, r)
	case "/desktop/update":
		p.serveUpdateStart(w, r)
	case "/desktop/update-status":
		p.serveUpdateStatus(w, r)
	case "/desktop/update-restart":
		p.serveUpdateRestart(w, r)
	case "/desktop/update-cancel":
		p.serveUpdateCancel(w, r)
	case "/desktop/server-status":
		p.serveServerStatus(w, r)
	case "/desktop/server":
		p.serveServerAction(w, r)
	case BackendPath:
		p.serveBackend(w, r)
	case "/desktop/start-options", "/desktop/start-options/preview":
		p.serveStartOptions(w, r)
	case "/desktop/phone/addresses", "/desktop/phone/pair":
		p.servePhone(w, r)
	case "/desktop/machines", "/desktop/machines/scan", "/desktop/machines/check", "/desktop/machines/add",
		"/desktop/machines/remove", "/desktop/machines/enabled", "/desktop/machines/user-key", "/desktop/machines/hosts", "/desktop/logs", "/desktop/logs/clean", "/desktop/skills":
		p.serveTools(w, r)
	case "/desktop/window":
		p.serveWindow(w, r)
	case "/desktop/window/main":
		p.serveWindowMain(w, r)
	case "/desktop/title":
		p.serveTitle(w, r)
	case "/desktop/unsaved":
		p.serveUnsaved(w, r)
	case AppSettingsPath:
		p.serveAppSettings(w, r)
	case AppLogPath, AppLogOpenPath, AppLogDumpPath:
		p.serveAppLog(w, r)
	case "/desktop/image":
		if p.RemoteImages == nil {
			writeJSONCode(w, http.StatusNotFound, "not_found", "not found")
			return
		}
		p.RemoteImages.serveHTTP(w, r)
	case HTMLFramePath:
		p.serveHTMLFrameKey(w, r)
	case HeldReplyPath:
		p.serveHeldReply(w, r)
	case OpenFilePath:
		p.serveOpenFile(w, r)
	default:
		writeJSONCode(w, http.StatusNotFound, "not_found", "not found")
	}
}

// serveFile serves the PWA's files with their security headers. A page
// route of the app (a path without an extension: /login, /pair) gets
// index.html: the PWA shows its sign-in screen there.
func (p *Proxy) serveFile(next http.Handler, w http.ResponseWriter, r *http.Request) {
	if (r.Method == http.MethodGet || r.Method == http.MethodHead) && isPageRoute(r.URL.Path) {
		r2 := r.Clone(r.Context())
		r2.URL.Path, r2.URL.RawPath = "/", ""
		r = r2
	}
	p.policies.Apply(w.Header(), r.URL.Path)
	next.ServeHTTP(w, r)
}

// isPageRoute reports a path the PWA routes itself: not the root, and
// without a file extension.
func isPageRoute(p string) bool {
	if p == "/" || p == "" || strings.HasSuffix(p, "/") {
		return false
	}
	return !strings.Contains(path.Base(p), ".")
}

// OfflineInfo is what the offline page tells: the target, and why it cannot
// be reached.
type OfflineInfo struct {
	Target string
	// GOOS is the OS the target's Termote runs on (TargetGOOS): the page
	// shows its installer's command.
	GOOS string
	// Reached: the last check reached the target (no page is offline).
	Reached bool
	Missing bool
	// Old: the target's Termote (Version) predates desktop-link.
	Old     bool
	Version string
	Message string
	// Distro is a WSL target's distro, WSLUp whether it answered.
	Distro string
	WSLUp  bool
	// Backends are the target's terminal backends, nil when they are not
	// known (it was started before, or its Termote cannot tell); Default is
	// the one installed with Termote (DefaultBackend).
	Backends *BackendList
	Default  string
}

// signedUpdateVersion is the first Termote whose update checks the
// release's signature: an older one is told to run the installer instead.
const signedUpdateVersion = "1.10.0"

// servePage answers the offline page and its retry: GET only, and neither
// carries anything of the target. The offline page loaded once the last
// check reached the target goes on to "/": WebView2, through Wails, loads
// the last URL Go set again when the page's process ends, which may be the
// offline page long after the window left it for the PWA.
func (p *Proxy) servePage(w http.ResponseWriter, r *http.Request) {
	if !getOnly(w, r) {
		return
	}
	if r.URL.Path == "/desktop/retry" && p.Retry != nil && p.retryDue() {
		if to, err := p.Retry(r); err == nil {
			if to == "" || !ValidLink(to) {
				to = "/"
			}
			p.writeGoTo(w, to)
			return
		}
	}
	info := p.offlineInfo()
	if r.URL.Path == "/desktop/offline" && info.Reached {
		// As a page of another state, it uses up the keys of the
		// offline page's buttons.
		p.ForgetPageKeys()
		p.writeGoTo(w, "/")
		return
	}
	writePage(w, offlinePageWith(p.lang(), info, p.StartUpdate != nil, p.offlineChoices(info, nil)))
}

// getOnly answers 405 to anything but GET and HEAD: false then.
func getOnly(w http.ResponseWriter, r *http.Request) bool {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return false
	}
	return true
}

// serveCrashed answers the page the main window is sent to when its page
// kept stopping (macOS, renderer_gone.go): GET only, the app's own words and
// a link to "/", nothing of the target.
func (p *Proxy) serveCrashed(w http.ResponseWriter, r *http.Request) {
	if !getOnly(w, r) {
		return
	}
	writePage(w, crashedPage(p.lang()))
}

// crashedPage tells, in lang, that the app stopped reloading the window's
// page, with a link that loads the app's start again.
func crashedPage(lang string) string {
	tr := func(key string) string { return NativeText(lang, key) }
	return pageShell(lang, "", "", tr("crash.title"), nil,
		`<p>`+tr("crash.body")+`</p><p><a class="button" href="/">`+tr("crash.reload")+`</a></p>`)
}

// lang is the language the page chose, for the app's own pages.
func (p *Proxy) lang() string {
	if p.Prefs == nil {
		return "en"
	}
	return p.Prefs.Locale()
}

func (p *Proxy) offlineInfo() OfflineInfo {
	if p.Offline == nil {
		return OfflineInfo{}
	}
	return p.Offline()
}

// writePage answers one of the app's own pages: no script, no frame.
func writePage(w http.ResponseWriter, page string) {
	writePageStatus(w, http.StatusOK, page)
}

// writePageStatus is writePage with status.
func writePageStatus(w http.ResponseWriter, status int, page string) {
	h := w.Header()
	h.Set("Content-Security-Policy", pagePolicy)
	h.Set("X-Frame-Options", "DENY")
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Cache-Control", "no-store")
	h.Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	_, _ = w.Write([]byte(page))
}

// writeGoTo sends the window on to to (a path of the app) with a page that
// reloads there at once. Never a redirect: the webviews do not follow a 3xx
// answered by the app's scheme handler (WebKitGTK shows its body, "See
// Other.", as the page), and a page with a meta refresh goes on in every one.
func (p *Proxy) writeGoTo(w http.ResponseWriter, to string) {
	writePage(w, goToPage(p.lang(), to))
}

// goToPage is writeGoTo's page, in lang. The webview keeps showing it until
// the next page paints, a second or two for the PWA, so it looks like the
// pages around it. Only "/" (alone, or with a deep link after it) opens
// Termote: any other path is a page of the app's own, which says itself what
// goes on. The link, for a reload that does not work, shows late.
func goToPage(lang, to string) string {
	title := "page.opening"
	if strings.HasPrefix(to, "/desktop/") {
		title = "page.moment"
	}
	return pageShell(lang, to, "0", NativeText(lang, title), nil,
		`<p class="late"><a href="`+html.EscapeString(to)+`">`+NativeText(lang, "page.continue")+`</a></p>`)
}

// retryDue reports whether Retry may run now, and marks it run.
func (p *Proxy) retryDue() bool { return due(&p.lastRetry) }

// due reports whether retryEvery passed since the time last holds (unix
// nanoseconds), and marks now.
func due(last *atomic.Int64) bool {
	now := time.Now().UnixNano()
	prev := last.Load()
	return now-prev >= int64(retryEvery) && last.CompareAndSwap(prev, now)
}

// installCommand is the line that runs Termote's installer on goos, with
// nothing HTML has to escape.
func installCommand(goos string) string {
	if goos == "windows" {
		return "irm https://termote.ohnice.app/install.ps1 | iex"
	}
	return "curl -fsSL https://termote.ohnice.app/install.sh | sh"
}

// offlinePage tells, in lang, how to start Termote on the target;
// canUpdate offers the app's own update to a Termote too old for the app.
// Everything put in it is escaped.
func offlinePage(lang string, info OfflineInfo, canUpdate bool) string {
	return offlinePageWith(lang, info, canUpdate, "")
}

// offlinePageWith is offlinePage with button, the one that installs a
// Termote missing or starts one not running (offlineButton; "" for none).
func offlinePageWith(lang string, info OfflineInfo, canUpdate bool, button string) string {
	tr := func(key string, a ...any) string { return NativeText(lang, key, a...) }
	what := tr("offline.notRunning", info.Target)
	row := serverRow(lang, info.Target, rowWaiting, tr("row.notRunning"))
	switch {
	case info.Missing:
		what = tr("offline.missing", info.Target)
		row.State, row.Status = rowFailed, tr("row.notInstalled")
	case info.Old:
		what = tr("offline.old", info.Target, info.Version, linkFirstVersion)
		row.State, row.Status = rowFailed, tr("row.tooOld", info.Version)
	}
	var b strings.Builder
	switch {
	case info.Missing:
		if button != "" {
			b.WriteString(button + `<p>` + tr("offline.orInstall") + `</p>`)
		} else {
			b.WriteString(`<p>` + tr("offline.install") + `</p>`)
		}
		b.WriteString(`<pre>` + installCommand(info.GOOS) + "\ntermote start --web=false</pre>")
	case info.Old && versionBefore(info.Version, signedUpdateVersion):
		// Its own update checks no release signature: the installer does.
		b.WriteString(`<p>` + tr("offline.installer") + `</p><pre>` + installCommand(info.GOOS) +
			"\ntermote restart</pre>")
	case info.Old:
		if canUpdate {
			b.WriteString(`<p><a class="button" href="/desktop/update?start=1">` + tr("offline.updateButton") + `</a>` + marksOf(lang).sentenceGap + tr("page.asksFirst") +
				`</p><p>` + tr("offline.orUpdate") + `</p>`)
		} else {
			b.WriteString(`<p>` + tr("offline.update") + `</p>`)
		}
		b.WriteString(`<pre>termote update</pre>` +
			`<p>` + tr("offline.homebrew") + `</p><pre>brew upgrade termote &amp;&amp; termote restart</pre>`)
	case button != "":
		b.WriteString(button)
		// Without a backend, start would only refuse.
		if info.Backends == nil || info.Backends.Pick != "" {
			b.WriteString(`<p>` + tr("offline.orStart") + `</p><pre>termote start --web=false</pre>`)
		}
	default:
		b.WriteString(`<p>` + tr("offline.start") + `</p><pre>termote start --web=false</pre>`)
	}
	// Never started: the page says so, and its button does what this would
	// have the user do in a terminal.
	if info.Message != "" && !strings.Contains(info.Message, neverStartedText) {
		b.WriteString(`<p>` + tr("page.termoteSaid") + marksOf(lang).sentenceGap + `<code>` + html.EscapeString(info.Message) + `</code></p>`)
	}
	b.WriteString(`<p><a href="/desktop/retry">` + tr("page.retry") + `</a> · <a href="` + AppLogViewPath + `">` +
		tr("offline.showLog") + `</a></p>`)
	return pageShell(lang, "", "", what, offlineRows(lang, info, row), b.String())
}

// offlineRows are the offline page's rows, the startup page's in the same
// order: WSL for a distro, server (made by the caller), then the terminal
// backend.
func offlineRows(lang string, info OfflineInfo, server pageRow) []pageRow {
	tr := func(key string) string { return NativeText(lang, key) }
	var rows []pageRow
	if info.Distro != "" {
		r := pageRow{Name: tr("row.wsl"), Detail: info.Distro, State: rowDone, Status: tr("row.ready")}
		if !info.WSLUp {
			r.State, r.Status = rowFailed, tr("row.failed")
		}
		rows = append(rows, r)
	}
	term := pageRow{Name: tr("row.terminals"), State: rowWaiting, Status: tr("row.notRunning")}
	if l := info.Backends; l != nil {
		if l.Pick != "" {
			term.Detail, term.State, term.Status = BackendName(info.GOOS, l.Pick), rowDone, tr("row.installed")
		} else {
			term.State, term.Status = rowFailed, tr("row.notInstalled")
		}
	}
	return append(rows, server, term)
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(v)
}

// writeJSONCode answers an error as the server does: {"error", "code"}.
func writeJSONCode(w http.ResponseWriter, status int, code, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": msg, "code": code})
}

func writeJSONError(w http.ResponseWriter, status int, msg string) {
	writeJSONCode(w, status, "bad_request", msg)
}
