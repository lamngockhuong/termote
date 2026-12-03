// Throwaway Wails v3 desktop spike (branch spike/desktop-wails, never
// merged). It serves the PWA build from disk, proxies /api/* and the sign-in
// pages to the termote server over `termote desktop-spike-link` (or a direct
// socket for a baseline), relays the terminal over Wails Streams, and runs
// a self test whose numbers go to SPIKE_REPORT.
package main

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"embed"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net/http"
	"net/http/cookiejar"
	"net/http/httputil"
	"net/url"
	"os"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/coder/websocket"
	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
	"github.com/wailsapp/wails/v3/pkg/services/notifications"
)

//go:embed selftest
var selftestFS embed.FS

type config struct {
	Port     string // the server's port: its Host and Origin
	Link     string // unix:<path> | cmd:<argv> | wsl:<distro>:<argv>
	PWADir   string // the PWA build
	Start    string // first URL: /spike/selftest.html or /
	Report   string // where the results go (JSON)
	PairCode string
	Smoke    bool   // after the self test, drive the PWA itself
	FakeTab  string // the fake Claude Code tab for the Chat view
	Machine  string // machine id for the machine terminal
	Quit     bool   // quit once the report is written
	Label    string // OS/target label in the report
	Shell    string // bash or pwsh: the commands the self test types
	Policy   string // strict: Sec-Fetch-Site + Origin only; token: also the injected secret
}

func env(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

func loadConfig() config {
	return config{
		Port:     env("SPIKE_PORT", "7795"),
		Link:     env("SPIKE_LINK", ""),
		PWADir:   env("SPIKE_PWA_DIR", ""),
		Start:    env("SPIKE_START", "/spike/selftest.html"),
		Report:   env("SPIKE_REPORT", "spike-report.json"),
		PairCode: env("SPIKE_PAIR_CODE", ""),
		Smoke:    env("SPIKE_SMOKE", "1") == "1",
		FakeTab:  env("SPIKE_FAKE_TAB", "fake-claude-spike"),
		Machine:  env("SPIKE_MACHINE", ""),
		Quit:     env("SPIKE_QUIT", "1") == "1",
		Label:    env("SPIKE_LABEL", runtime.GOOS),
		Policy:   env("SPIKE_POLICY", "token"),
		Shell:    env("SPIKE_SHELL", "bash"),
	}
}

// appOrigin is the page's origin on this OS (Wails' asset server).
func appOrigin() string {
	if runtime.GOOS == "windows" {
		return "http://wails.localhost"
	}
	return "wails://localhost"
}

// --- request log (check 4) ---

type reqEntry struct {
	T        string `json:"t"`
	Method   string `json:"method"`
	Path     string `json:"path"`
	Probe    bool   `json:"probe,omitempty"`
	Origin   string `json:"origin"`
	Site     string `json:"secFetchSite"`
	Mode     string `json:"secFetchMode"`
	Dest     string `json:"secFetchDest"`
	CT       string `json:"contentType,omitempty"`
	Token    bool   `json:"token"`
	CL       int64  `json:"contentLength"`
	BodyIn   int64  `json:"bodyBytesIn"`
	Decision string `json:"decision"`
	Status   int    `json:"status"`
	Ms       int64  `json:"ms"`
}

type reqLog struct {
	mu sync.Mutex
	e  []reqEntry
	ua string
}

func (l *reqLog) add(e reqEntry) {
	l.mu.Lock()
	if len(l.e) < 5000 {
		l.e = append(l.e, e)
	}
	l.mu.Unlock()
}

func (l *reqLog) all() []reqEntry {
	l.mu.Lock()
	defer l.mu.Unlock()
	return append([]reqEntry(nil), l.e...)
}

type countingBody struct {
	io.ReadCloser
	n atomic.Int64
}

func (b *countingBody) Read(p []byte) (int, error) {
	n, err := b.ReadCloser.Read(p)
	b.n.Add(int64(n))
	return n, err
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (s *statusRecorder) WriteHeader(c int) { s.status = c; s.ResponseWriter.WriteHeader(c) }
func (s *statusRecorder) Write(b []byte) (int, error) {
	if s.status == 0 {
		s.status = 200
	}
	return s.ResponseWriter.Write(b)
}
func (s *statusRecorder) Unwrap() http.ResponseWriter { return s.ResponseWriter }

// --- the spike ---

type spike struct {
	cfg     config
	link    *linker
	target  *url.URL
	tr      *http.Transport
	jar     *cookiejar.Jar
	proxy   *httputil.ReverseProxy
	log     reqLog
	app     *application.App
	win     *application.WebviewWindow
	notify  *notifications.NotificationService
	results sync.Map // name → any
	order   []string
	orderMu sync.Mutex
	stageCh chan string

	// relay counters
	relayFromServer atomic.Int64
	relayToPage     atomic.Int64
	relayFrames     atomic.Int64
	relayDropped    atomic.Int64

	token    string
	injected atomic.Int64
	peakRSS  atomic.Int64
	pwaCSP   string
	sandbox  map[string]string // path → policy
	probeCSP map[string]string
}

var streamPathRe = regexp.MustCompile(`^/api/(mux|machines/[0-9a-f]{16}/mux)/stream$`)

func (s *spike) proxied(p string) bool {
	return strings.HasPrefix(p, "/api/") || p == "/login" || p == "/pair" || p == "/login/link"
}

// originOK: only the app's own page may reach the server. strict is the
// plan's rule; token (WebKitGTK sends neither header on the custom scheme)
// requires the secret Go injected into the main frame, and refuses a
// request whose headers, when present, name another site or origin.
func (s *spike) originOK(r *http.Request) bool { return s.allowed(r, s.cfg.Policy) }

// allowed applies policy to r: the proxy uses the one under test, the
// spike's own endpoints always the token (so a strict run still reports).
func (s *spike) allowed(r *http.Request, policy string) bool {
	site, origin := r.Header.Get("Sec-Fetch-Site"), r.Header.Get("Origin")
	if policy == "strict" {
		return site == "same-origin" && (origin == "" || origin == appOrigin())
	}
	if site != "" && site != "same-origin" || origin != "" && origin != appOrigin() {
		return false
	}
	got := r.Header.Get(tokenHeader)
	r.Header.Del(tokenHeader)
	return subtle.ConstantTimeCompare([]byte(got), []byte(s.token)) == 1
}

const tokenHeader = "X-Termote-Desktop"

func (s *spike) setServerHeaders(h http.Header, write bool) {
	h.Del("Cookie")
	for _, c := range s.jar.Cookies(s.target) {
		h.Add("Cookie", c.Name+"="+c.Value)
	}
	if h.Get("Origin") != "" || write {
		h.Set("Origin", "http://"+s.target.Host)
	}
	h.Set("Sec-Fetch-Site", "same-origin")
	h.Del("Referer")
}

func newSpike(cfg config) (*spike, error) {
	l, err := newLinker(cfg.Link)
	if err != nil {
		return nil, err
	}
	tok := make([]byte, 24)
	_, _ = rand.Read(tok)
	s := &spike{cfg: cfg, link: l, stageCh: make(chan string, 16), token: hex.EncodeToString(tok)}
	s.target = &url.URL{Scheme: "http", Host: "127.0.0.1:" + cfg.Port}
	s.jar, _ = cookiejar.New(nil)
	s.tr = &http.Transport{
		DialContext:         l.dial,
		MaxIdleConnsPerHost: 8,
		IdleConnTimeout:     90 * time.Second,
		DisableCompression:  true,
	}
	s.proxy = &httputil.ReverseProxy{
		Rewrite: func(pr *httputil.ProxyRequest) {
			pr.SetURL(s.target)
			pr.Out.Host = s.target.Host
			s.setServerHeaders(pr.Out.Header, pr.In.Method != http.MethodGet && pr.In.Method != http.MethodHead)
		},
		ModifyResponse: func(resp *http.Response) error {
			if cs := resp.Cookies(); len(cs) > 0 {
				s.jar.SetCookies(s.target, cs)
			}
			resp.Header.Del("Set-Cookie")
			if loc := resp.Header.Get("Location"); strings.HasPrefix(loc, "http://"+s.target.Host) {
				resp.Header.Set("Location", strings.TrimPrefix(loc, "http://"+s.target.Host))
			}
			return nil
		},
		Transport:     s.tr,
		FlushInterval: -1,
		ErrorHandler: func(w http.ResponseWriter, r *http.Request, err error) {
			log.Printf("proxy %s: %v", r.URL.Path, err)
			http.Error(w, "spike proxy: "+err.Error(), http.StatusBadGateway)
		},
	}
	return s, nil
}

func (s *spike) record(name string, v any) {
	s.orderMu.Lock()
	if _, ok := s.results.Load(name); !ok {
		s.order = append(s.order, name)
	}
	s.orderMu.Unlock()
	s.results.Store(name, v)
	s.writeReport()
}

func (s *spike) writeReport() {
	out := map[string]any{"label": s.cfg.Label, "goos": runtime.GOOS, "link": s.cfg.Link, "origin": appOrigin(),
		"written": time.Now().UTC().Format(time.RFC3339)}
	res := map[string]any{}
	s.orderMu.Lock()
	for _, k := range s.order {
		v, _ := s.results.Load(k)
		res[k] = v
	}
	s.orderMu.Unlock()
	out["results"] = res
	out["link"] = s.link.stats.snapshot()
	out["requests"] = s.log.all()
	out["relay"] = s.relayStats()
	b, _ := json.MarshalIndent(out, "", " ")
	_ = os.WriteFile(s.cfg.Report, b, 0o644)
}

func (s *spike) relayStats() map[string]any {
	return map[string]any{"fromServer": s.relayFromServer.Load(), "toPage": s.relayToPage.Load(),
		"frames": s.relayFrames.Load(), "dropped": s.relayDropped.Load(),
		"tokenInjections": s.injected.Load(), "selfRSS": selfRSS(), "treeRSS": treeRSS(), "peakTreeRSS": s.peakRSS.Load(), "heapSys": heapSys()}
}

func heapSys() uint64 {
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	return m.Sys
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	_ = json.NewEncoder(w).Encode(v)
}

// middleware runs before Wails' own handlers: the proxy, the spike's own
// endpoints, and the policy headers on static files.
func (s *spike) middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		p := r.URL.Path
		probe := r.URL.Query().Get("probe") == "1"
		e := reqEntry{T: start.Format("15:04:05.000"), Method: r.Method, Path: p, Probe: probe,
			Origin: r.Header.Get("Origin"), Site: r.Header.Get("Sec-Fetch-Site"),
			Mode: r.Header.Get("Sec-Fetch-Mode"), Dest: r.Header.Get("Sec-Fetch-Dest"),
			CT: r.Header.Get("Content-Type"), CL: r.ContentLength, Token: r.Header.Get(tokenHeader) != ""}
		if s.log.ua == "" {
			s.log.ua = r.Header.Get("User-Agent")
		}
		switch {
		case strings.HasPrefix(p, "/wails/"):
			// Logged only (held polls must keep their writer's interfaces),
			// except probe requests, whose answer is the measurement.
			e.Decision = "wails"
			if probe {
				rec := &statusRecorder{ResponseWriter: w}
				next.ServeHTTP(rec, r)
				e.Status, e.Ms = rec.status, time.Since(start).Milliseconds()
				s.log.add(e)
				return
			}
			if !strings.HasPrefix(p, "/wails/stream/poll") {
				s.log.add(e)
			}
			next.ServeHTTP(w, r)
			return
		case strings.HasPrefix(p, "/spike/"):
			if strings.HasSuffix(p, ".html") || strings.HasSuffix(p, ".js") {
				e.Decision = "spike-asset"
				s.log.add(e)
				s.serveSelftest(w, r)
				return
			}
			if !s.allowed(r, "token") {
				e.Decision, e.Status = "refused", 403
				s.log.add(e)
				http.Error(w, "refused", http.StatusForbidden)
				return
			}
			e.Decision = "spike-api"
			s.log.add(e)
			s.spikeAPI(w, r)
			return
		case s.proxied(p):
			if !s.originOK(r) {
				e.Decision, e.Status = "refused", 403
				s.log.add(e)
				http.Error(w, "refused by the desktop proxy", http.StatusForbidden)
				return
			}
			var body *countingBody
			if r.Body != nil && r.Body != http.NoBody {
				body = &countingBody{ReadCloser: r.Body}
				r.Body = body
			}
			rec := &statusRecorder{ResponseWriter: w}
			s.proxy.ServeHTTP(rec, r)
			e.Decision, e.Status, e.Ms = "proxied", rec.status, time.Since(start).Milliseconds()
			if body != nil {
				e.BodyIn = body.n.Load()
			}
			s.log.add(e)
			return
		}
		// Static files: the policies the server sets.
		h := w.Header()
		if pol, ok := s.sandbox[p]; ok {
			h.Set("Content-Security-Policy", pol)
			h.Set("X-Frame-Options", "SAMEORIGIN")
		} else {
			h.Set("Content-Security-Policy", s.pwaCSP)
			h.Set("X-Frame-Options", "DENY")
		}
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "no-referrer")
		e.Decision = "static"
		if p == "/" || strings.HasSuffix(p, ".html") {
			s.log.add(e)
		}
		next.ServeHTTP(w, r)
	})
}

func (s *spike) serveSelftest(w http.ResponseWriter, r *http.Request) {
	name := "selftest/" + strings.TrimPrefix(r.URL.Path, "/spike/")
	b, err := selftestFS.ReadFile(name)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	h := w.Header()
	if strings.HasSuffix(name, ".js") {
		h.Set("Content-Type", "text/javascript; charset=utf-8")
	} else {
		h.Set("Content-Type", "text/html; charset=utf-8")
	}
	if pol, ok := s.probeCSP[r.URL.Path]; ok {
		h.Set("Content-Security-Policy", pol)
		h.Set("X-Frame-Options", "SAMEORIGIN")
	} else {
		h.Set("Content-Security-Policy", appPolicy(nil))
	}
	h.Set("Cache-Control", "no-store")
	_, _ = w.Write(b)
}

func (s *spike) spikeAPI(w http.ResponseWriter, r *http.Request) {
	switch r.URL.Path {
	case "/spike/info":
		writeJSON(w, map[string]any{"policy": s.cfg.Policy, "label": s.cfg.Label, "goos": runtime.GOOS, "origin": appOrigin(),
			"pairCode": s.cfg.PairCode, "port": s.cfg.Port, "link": s.cfg.Link, "fakeTab": s.cfg.FakeTab,
			"machine": s.cfg.Machine, "shell": s.cfg.Shell, "only": os.Getenv("SPIKE_ONLY"), "ua": r.Header.Get("User-Agent")})
	case "/spike/stats":
		writeJSON(w, map[string]any{"relay": s.relayStats(), "link": s.link.stats.snapshot()})
	case "/spike/peak-reset":
		s.peakRSS.Store(treeRSS())
		writeJSON(w, map[string]any{"treeRSS": s.peakRSS.Load()})
	case "/spike/log":
		writeJSON(w, s.log.all())
	case "/spike/result":
		var v struct {
			Name string          `json:"name"`
			Data json.RawMessage `json:"data"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 8<<20)).Decode(&v); err != nil || v.Name == "" {
			http.Error(w, "bad result", 400)
			return
		}
		log.Printf("result %s: %s", v.Name, truncate(string(v.Data), 400))
		s.record(v.Name, v.Data)
		select {
		case s.stageCh <- v.Name:
		default:
		}
		writeJSON(w, map[string]bool{"ok": true})
	case "/spike/notify":
		writeJSON(w, s.sendNotification())
	case "/spike/resize":
		var v struct{ W, H int }
		_ = json.NewDecoder(r.Body).Decode(&v)
		application.InvokeSync(func() { s.win.SetSize(v.W, v.H) })
		writeJSON(w, map[string]bool{"ok": true})
	case "/spike/next":
		writeJSON(w, map[string]bool{"ok": true})
		go s.afterSelftest()
	default:
		http.NotFound(w, r)
	}
}

func truncate(s string, n int) string {
	if len(s) > n {
		return s[:n] + "…"
	}
	return s
}

// --- terminal relay over Wails Streams ---

const (
	kBin   = 0
	kText  = 1
	kURL   = 2
	kOpen  = 3
	kClose = 4
)

func (s *spike) handleTerm(c *application.StreamConn) {
	defer c.Close()
	first, err := c.Receive()
	if err != nil || len(first) < 2 || first[0] != kURL {
		return
	}
	u, err := url.Parse(string(first[1:]))
	if err != nil || u.Host != "" || u.Scheme != "" || !streamPathRe.MatchString(u.Path) {
		log.Printf("relay: refused %q", truncate(string(first[1:]), 120))
		_ = c.Send(closeFrame(4403, "refused"))
		return
	}
	h := http.Header{}
	s.setServerHeaders(h, false)
	h.Set("Origin", "http://"+s.target.Host)
	ctx, cancel := context.WithCancel(c.Context())
	defer cancel()
	ws, resp, err := websocket.Dial(ctx, "ws://"+s.target.Host+u.RequestURI(), &websocket.DialOptions{
		HTTPClient: &http.Client{Transport: s.tr}, HTTPHeader: h, CompressionMode: websocket.CompressionDisabled,
	})
	if err != nil {
		code := 1006
		if resp != nil {
			code = 4000 + resp.StatusCode
		}
		log.Printf("relay dial: %v", err)
		_ = c.Send(closeFrame(code, "dial failed"))
		return
	}
	ws.SetReadLimit(64 << 20)
	defer ws.CloseNow()
	if err := c.Send([]byte{kOpen}); err != nil {
		return
	}
	go func() {
		defer cancel()
		for {
			typ, data, err := ws.Read(ctx)
			if err != nil {
				code := int(websocket.CloseStatus(err))
				if code <= 0 {
					code = 1006
				}
				_ = c.Send(closeFrame(code, ""))
				return
			}
			s.relayFromServer.Add(int64(len(data)))
			kind := byte(kBin)
			if typ == websocket.MessageText {
				kind = kText
			}
			out := make([]byte, len(data)+1)
			out[0] = kind
			copy(out[1:], data)
			if err := c.Send(out); err != nil {
				s.relayDropped.Add(int64(len(data)))
				return
			}
			s.relayToPage.Add(int64(len(data)))
			s.relayFrames.Add(1)
		}
	}()
	for {
		f, err := c.Receive()
		if err != nil {
			return
		}
		if len(f) == 0 {
			continue
		}
		typ := websocket.MessageBinary
		if f[0] == kText {
			typ = websocket.MessageText
		}
		if err := ws.Write(ctx, typ, f[1:]); err != nil {
			return
		}
	}
}

func closeFrame(code int, reason string) []byte {
	return append([]byte{kClose, byte(code >> 8), byte(code)}, reason...)
}

// --- notifications (check 10) ---

func (s *spike) sendNotification() map[string]any {
	out := map[string]any{}
	if s.notify == nil {
		out["error"] = "service not started"
		return out
	}
	// Authorization may wait for a person to answer (macOS): bounded.
	type auth struct {
		ok  bool
		err error
	}
	ch := make(chan auth, 1)
	go func() {
		ok, err := s.notify.RequestNotificationAuthorization()
		ch <- auth{ok, err}
	}()
	select {
	case a := <-ch:
		out["authorized"] = a.ok
		if a.err != nil {
			out["authError"] = a.err.Error()
		}
	case <-time.After(15 * time.Second):
		out["authError"] = "no answer in 15 s"
	}
	t0 := time.Now()
	sent := make(chan error, 1)
	go func() {
		sent <- s.notify.SendNotification(notifications.NotificationOptions{
			ID: fmt.Sprintf("spike-%d", time.Now().UnixNano()), Title: "Termote spike",
			Body: "Agent needs attention (" + s.cfg.Label + ")",
		})
	}()
	var err error
	select {
	case err = <-sent:
	case <-time.After(15 * time.Second):
		err = fmt.Errorf("SendNotification: no answer in 15 s")
	}
	out["ms"] = time.Since(t0).Milliseconds()
	if err != nil {
		out["error"] = err.Error()
	} else {
		out["sent"] = true
	}
	return out
}

// --- the PWA smoke (check 9): stages injected into the PWA page ---

type stage struct {
	name string
	url  string // "" keeps the page
}

func (s *spike) afterSelftest() {
	if s.cfg.Smoke {
		smoke, _ := selftestFS.ReadFile("selftest/smoke.js")
		stages := []stage{
			{"smoke.terminal", "/"},
			{"smoke.resize", ""},
			{"smoke.files", "/"},
		}
		if s.cfg.FakeTab != "none" {
			stages = append(stages, stage{"smoke.chat", "/"})
		}
		stages = append(stages, stage{"smoke.agents", "/"})
		if s.cfg.Machine != "" {
			stages = append(stages, stage{"smoke.machine", "/?machine=" + s.cfg.Machine})
		}
		for _, st := range stages {
			if st.url != "" {
				u := st.url
				application.InvokeSync(func() { s.win.SetURL(u) })
				time.Sleep(4 * time.Second)
			}
			cfgJS, _ := json.Marshal(map[string]string{"stage": st.name, "fakeTab": s.cfg.FakeTab, "shell": s.cfg.Shell})
			js := "window.__spike=" + string(cfgJS) + ";" + string(smoke)
			s.win.ExecJS(js)
			if !s.waitStage(st.name, 120*time.Second) {
				s.record(st.name, map[string]any{"ok": false, "error": "no result in 120 s"})
			}
		}
	}
	s.record("final.stats", s.relayStats())
	if s.cfg.Quit {
		time.Sleep(time.Second)
		s.app.Quit()
	}
}

func (s *spike) waitStage(name string, d time.Duration) bool {
	timeout := time.After(d)
	for {
		select {
		case got := <-s.stageCh:
			if got == name {
				return true
			}
		case <-timeout:
			return false
		}
	}
}

func main() {
	cfg := loadConfig()
	if f := os.Getenv("SPIKE_LOGFILE"); f != "" {
		if lf, err := os.Create(f); err == nil {
			log.SetOutput(lf)
			os.Stderr = lf
			os.Stdout = lf
		}
	}
	if len(os.Args) > 1 && os.Args[1] == "bench" {
		runBench(cfg, os.Args[2:])
		return
	}
	s, err := newSpike(cfg)
	if err != nil {
		log.Fatal(err)
	}
	var pwa fs.FS = os.DirFS(cfg.PWADir)
	s.pwaCSP = appPolicy(inlineScriptHashes(pwa, "index.html"))
	s.sandbox = map[string]string{}
	for p, h := range mermaidSandboxScripts(pwa) {
		s.sandbox[p] = sandboxPolicy(h)
	}
	s.probeCSP = probePolicies()

	go func() {
		for range time.Tick(5 * time.Second) {
			s.writeReport()
		}
	}()
	go func() {
		for range time.Tick(100 * time.Millisecond) {
			if v := treeRSS(); v > s.peakRSS.Load() {
				s.peakRSS.Store(v)
			}
		}
	}()

	app := application.New(application.Options{
		Name:        "Termote Spike",
		Description: "Wails desktop spike",
		Assets: application.AssetOptions{
			Handler:    application.AssetFileServerFS(pwa),
			Middleware: s.middleware,
		},
		Mac: application.MacOptions{ApplicationShouldTerminateAfterLastWindowClosed: true},
	})
	s.app = app
	app.HandleStream("term", s.handleTerm)
	s.notify = notifications.New()
	go func() {
		// Started by hand: the service is not registered, so nothing of it
		// is bound for the page to call.
		time.Sleep(2 * time.Second)
		if err := s.notify.ServiceStartup(context.Background(), application.ServiceOptions{}); err != nil {
			s.record("notify.startup", map[string]string{"error": err.Error()})
		}
	}()
	s.win = app.Window.NewWithOptions(application.WebviewWindowOptions{
		Title:  "Termote Spike (" + cfg.Label + ")",
		Width:  1200,
		Height: 800,
		URL:    cfg.Start,
	})
	// The secret goes to the main frame only (ExecJS), each time a page has
	// loaded the runtime: a sandboxed frame cannot read it.
	s.win.OnWindowEvent(events.Common.WindowRuntimeReady, func(*application.WindowEvent) {
		s.injected.Add(1)
		s.win.ExecJS("window.__termoteDesktopToken=" + strconv.Quote(s.token) +
			";window.dispatchEvent(new Event('termote-desktop-token'))")
	})
	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
	s.writeReport()
}
