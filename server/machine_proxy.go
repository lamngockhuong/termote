package main

import (
	"context"
	"errors"
	"io"
	"log"
	"mime"
	"net/http"
	"net/http/httptrace"
	"net/http/httputil"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// /api/machines/{id}/mux/{rest...} is /api/mux/{rest...} on machine id,
// forwarded over its bridge. It is a route of this server like any other:
// basicAuth, writeGuard (on the path with the prefix removed),
// securityHeaders and hostGuard ran before it. Because the machine no
// longer sees Origin or Sec-Fetch-*, the proxy runs the cross-site checks
// itself, then removes every credential and header of this server's, and
// sends the request's role (X-Termote-Role). Only an allowlist of routes is
// forwarded: never the devices, sign-ins, Web Push or sign-in links of the
// machine, which belong to whoever holds its own password.

// machinePathRe splits a proxied path: the machine id and the rest.
var machinePathRe = regexp.MustCompile(`^/api/machines/([0-9a-f]{16})/mux/(.+)$`)

// machineRest is p with /api/machines/{id}/mux/ replaced by /api/mux/: what
// the machine serves. Any other path is returned as it is.
func machineRest(p string) string {
	if m := machinePathRe.FindStringSubmatch(p); m != nil {
		return "/api/mux/" + m[2]
	}
	return p
}

// machineRouteRe is the allowlist of routes forwarded to a machine. Of the
// job ledger the list, one job, its ci route, and what the machine takes
// from this server's orchestrator (termote agents --machine) or browser
// only (machineForbidden there): a job's history and its finish, the CLI's;
// its grants, a finish's confirm and its run's approval and retry, a
// signed-in browser's (runs/approve, several approvals at once, too). Never this server's index of those jobs (remote-jobs).
// The dispatcher's settings, never turning it off without a browser
// (dispatch/off, the machine's local socket's). The schedules, their
// proposals, the pull request triggers, their proposals and what their form
// reads of GitHub: the machine takes a change, and such a read, from a browser
// signed in here only (canGrant), a proposal from this server's CLI.
// Of the orchestrator's questions the list, a review's files, an answer and a
// dismissal: adding, closing and reporting one are the machine's local
// socket's. The gate's load and queue are read (gate_routes.go); the machine takes
// a new number of slots from a browser signed in here only (canGrant). The terminal backend's update is read here and run as a task; the
// extra flags are read, and changed on the machine's desktop socket only. The
// mode of its CLI starts: the machine takes one that loosens from a browser
// signed in here only (canGrant). Of
// those reads only a GET is forwarded (machineReadRe).
// The usage of every session, plan limits (never the status line's report,
// the machine's local socket's), Claude Code questions' state and settings
// (never the hook's own route, the local socket's too), a repository's worktree setup and
// an agent's proposal of one (made over the machine's local socket only), herdr-core's
// restore_screen and its layout source: the machine takes a change of any
// from a browser signed in here only (canGrant, planMayChange).
var machineRouteRe = regexp.MustCompile(`^(?:snapshot|overview|activity|system|gate(?:/slots)?|stream-token|stream|health|uploads|files/places|usage|` +
	`jobs/runs/approve|jobs(?:/[^/]+(?:/(?:ci|event|finish(?:/(?:env|user))?|grants(?:/[^/]+)?|run/(?:approve|retry)))?)?|dispatch|` +
	`schedules(?:/[^/]+(?:/missed)?)?|schedule-preview|schedule-proposals(?:/[^/]+)?|pr-triggers(?:/[^/]+(?:/reviewers)?)?|pr-trigger-(?:proposals(?:/[^/]+)?|authors|matches)|asks(?:/[^/]+/(?:answer|dismiss|files/(?:content|raw)))?|` +
	`mux-update|agent-start-flags|cli-start-mode|` +
	`plan-limits(?:/(?:refresh|consent|statusline))?|claude-hook/(?:state|settings)|hc/(?:restore-screen|layout-source)|worktree-setup(?:/(?:suggest|rerun|runs/[^/]+(?:/log)?|proposal(?:/apply)?))?|` +
	`(?:tabs|panes|groups|worktrees|tasks|templates|recent-groups)(?:/.*)?)$`)

// machineResponseIdleWait and machineResponseBodyMost bound reading a
// machine's answer once its header came: machineConn has no read deadline (an
// ssh pipe), so a machine that sent a header and then stalled would hold one
// of machineMaxConns until the client left. Each read of the body gets the
// idle wait, the whole body the most, as a download from this server gets
// (downloadIdleTimeout, downloadMaxDuration). A WebSocket stream (101) is
// bounded by neither.
var (
	machineResponseIdleWait = downloadIdleTimeout
	machineResponseBodyMost = downloadMaxDuration
)

// machineGateWait bounds a question for a machine's load, answer and all: it is
// asked every few seconds, also of a machine that is stuck, and would else hold
// the connections its terminals and jobs need. Its clients wait less
// (gateMachineWait). The number of slots is asked the same way, but a change of
// it is a write like any other. A variable for tests.
var machineGateWait = 2 * gateMachineWait

// idleBody restarts idle each time a read returns bytes.
type idleBody struct {
	io.ReadCloser
	idle *time.Timer
}

func (b *idleBody) Read(p []byte) (int, error) {
	n, err := b.ReadCloser.Read(p)
	if n > 0 {
		b.idle.Reset(machineResponseIdleWait)
	}
	return n, err
}

// maxForwardedStreams bounds the terminal streams forwarded to machines,
// apart from this server's own maxStreams.
const maxForwardedStreams = 32

// forwardedStreamRecheck is how often a forwarded stream checks its device
// or session is still signed in (a revoke in another process, an expiry).
var forwardedStreamRecheck = 15 * time.Second

// machineFinishRe is a job's finish, its confirm, or the user's own, among
// the routes; machineFinishJobRe a finish an open question holds back, with
// the job's id; machineFinishEnvRe a confirm, whose machine alone knows
// whether the user started that finish (held back too) or an orchestrator
// did (the confirm answers the question), so it is told of one.
var (
	machineFinishRe    = regexp.MustCompile(`^jobs/[^/]+/finish(?:/(?:env|user))?$`)
	machineFinishJobRe = regexp.MustCompile(`^jobs/([^/]+)/finish(?:/user)?$`)
	machineFinishEnvRe = regexp.MustCompile(`^jobs/([^/]+)/finish/env$`)
)

// machineRunRe is a job's run approval or retry among the routes;
// machineScheduleRe a schedule, a proposal or a trigger, by its id.
var (
	machineRunRe      = regexp.MustCompile(`^jobs/[^/]+/run/(approve|retry)$`)
	machineScheduleRe = regexp.MustCompile(`^(schedules|schedule-proposals|pr-triggers|pr-trigger-proposals)/[^/]+(/missed|/reviewers)?$`)
)

// machineReadRe are the routes of the allowlist only a GET or a HEAD is
// forwarded to: a question is added over the machine's local socket, the
// extra flags change on its desktop socket, and the rest take no change.
var machineReadRe = regexp.MustCompile(`^(?:asks(?:/[^/]+/files/(?:content|raw))?|mux-update|agent-start-flags|gate)$`)

var (
	// errMachineMaybeSent: a write reached the machine, then its answer did
	// not come back: it may have taken effect, so it is checked before it is
	// sent again.
	errMachineMaybeSent      = &codedError{code: "machine_maybe_sent", msg: "the machine did not answer; the request may have gone through", status: http.StatusBadGateway}
	errMachineUnknown        = &codedError{code: "machine_unknown", msg: "no such machine", status: http.StatusNotFound}
	errMachineDisabled       = &codedError{code: "machine_disabled", msg: "the machine is disabled", status: http.StatusBadGateway}
	errMachineRouteForbidden = &codedError{code: "machine_route_forbidden", msg: "not available on another machine", status: http.StatusNotFound}
)

// machineErrorCode is the coded error a client gets for a machine that
// cannot be reached; what ssh said stays in the log.
func machineErrorCode(err error) *codedError {
	switch {
	case errors.Is(err, errMachineUnauthorized), errors.Is(err, errMachineHostKey):
		// A changed host key is never connected to: to a client it is a
		// machine that refuses until the CLI fixes it.
		return &codedError{code: "machine_unauthorized", msg: "the machine refused this server's connection", status: http.StatusBadGateway}
	case errors.Is(err, errMachineIncompatible):
		return &codedError{code: "machine_incompatible", msg: "the machine runs another release (see termote machine status)", status: http.StatusBadGateway}
	}
	return &codedError{code: "machine_offline", msg: "the machine is offline", status: http.StatusBadGateway}
}

func writeCoded(w http.ResponseWriter, e *codedError) { jsonErrorCode(w, e.code, e.msg, e.status) }

// machineBodyLimit is the largest body the edge takes for rest: the
// machine applies its own, exact one.
func machineBodyLimit(rest string) int64 {
	if isFilesUploadPath(rest) {
		return maxUploadFileSize
	}
	return max(int64(uploadMaxFile), int64(fileWriteBody), int64(agentMessageBody))
}

// machineStripHeaders are removed from every forwarded request: this
// server's credentials and cookies, the browser's site headers (checked
// here), any X-Termote-* a client sent, and what proxies in front set.
var machineStripHeaders = []string{"Cookie", "Authorization", "Origin", "Referer", "Forwarded"}

func stripMachineHeaders(h http.Header, proxyHeader string) {
	for _, k := range machineStripHeaders {
		h.Del(k)
	}
	if proxyHeader != "" {
		h.Del(proxyHeader)
	}
	for k := range h {
		lk := strings.ToLower(k)
		if strings.HasPrefix(lk, "sec-fetch-") || strings.HasPrefix(lk, "x-termote-") || strings.HasPrefix(lk, "x-forwarded-") ||
			lk == "cf-connecting-ip" || lk == "x-real-ip" {
			h.Del(k)
		}
	}
}

// machineTokenWindow is how long a stream token lives on the machine; a
// client asks at most machineTokenMax of them (machineViewTokenMax for the
// view role) per machine in that window. On the machine every forwarded
// token has the same (empty) device, so its own per-device cap cannot tell
// one client from another: without this, one client could push every other
// client's pending tokens out of the machine's store.
const (
	machineTokenWindow  = 30 * time.Second
	machineTokenMax     = 16
	machineViewTokenMax = maxViewStreamTokens
)

// tokenLimiter counts recent stream-token requests per client and machine.
type tokenLimiter struct {
	mu   sync.Mutex
	seen map[string][]time.Time
}

// allow records a request of key and reports whether it is within max.
func (t *tokenLimiter) allow(key string, max int, now time.Time) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	for k, ts := range t.seen {
		kept := ts[:0]
		for _, at := range ts {
			if now.Sub(at) < machineTokenWindow {
				kept = append(kept, at)
			}
		}
		if len(kept) == 0 {
			delete(t.seen, k)
		} else {
			t.seen[k] = kept
		}
	}
	if len(t.seen[key]) >= max {
		return false
	}
	t.seen[key] = append(t.seen[key], now)
	return true
}

// tokenClient names who asks for a token, apart from every other client.
func tokenClient(a authInfo) string {
	switch {
	case a.DeviceID != "":
		return "device:" + a.DeviceID
	case a.SessionID != "":
		return "session:" + a.SessionID
	}
	return "password"
}

func registerMachineProxy(mux *http.ServeMux, agent *agentAPI, fwd *streamHub, allowed hostAllowlist, proxyHeader string) {
	tokens := &tokenLimiter{seen: map[string][]time.Time{}}
	mux.HandleFunc("/api/machines/", func(w http.ResponseWriter, r *http.Request) {
		// The id and the route are read from the decoded path; the path is
		// forwarded as it was escaped (a tmux pane id holds a '%'), but
		// never with an escaped '/' or '\\' a segment check would miss.
		m := machinePathRe.FindStringSubmatch(r.URL.Path)
		esc := machinePathRe.FindStringSubmatch(r.URL.EscapedPath())
		if m == nil || esc == nil || strings.Contains(strings.ToLower(esc[2]), "%2f") || strings.Contains(strings.ToLower(esc[2]), "%5c") {
			writeCoded(w, errMachineRouteForbidden)
			return
		}
		id, rest, restEsc := m[1], m[2], esc[2]
		if strings.Contains("/"+rest+"/", "/../") || strings.Contains("/"+rest+"/", "/./") || strings.Contains(rest, "//") || !machineRouteRe.MatchString(rest) ||
			machineReadRe.MatchString(rest) && r.Method != http.MethodGet && r.Method != http.MethodHead {
			writeCoded(w, errMachineRouteForbidden)
			return
		}
		l := agent.machines.link(id)
		if l == nil {
			writeCoded(w, agent.machines.noLink(id))
			return
		}
		// The cross-site checks the machine can no longer make: every
		// method (a GET names what runs in every pane), the token route
		// never as a navigation, and a stream's Origin.
		if msg := crossSiteRejection(allowed, r); msg != "" {
			jsonError(w, msg, http.StatusForbidden)
			return
		}
		if rest == "stream-token" && !allowNonNavigationOnly(w, r) {
			return
		}
		if isWriteMethod(r.Method) && !requireWriteRole(w, r) {
			return
		}
		// A question to the user about a job of the machine's waits here,
		// in this server's asks: its finish waits for the answer, as a
		// finish of a job of this server's does.
		openAsk := func(re *regexp.Regexp) bool {
			m := re.FindStringSubmatch(rest)
			if m == nil || r.Method != http.MethodPost || agent.jobs == nil {
				return false
			}
			asks, _ := agent.jobs.asksList()
			return slices.ContainsFunc(asks, func(q ask) bool {
				return q.State == askOpen && q.Machine == id && q.Job == m[1]
			})
		}
		if openAsk(machineFinishJobRe) {
			writeCoded(w, errFinishOpenAsk)
			return
		}
		confirmHeld := openAsk(machineFinishEnvRe)
		a, signedIn := authFrom(r.Context())
		if rest == "stream-token" {
			max := machineTokenMax
			if isViewOnly(r) {
				max = machineViewTokenMax
			}
			if !tokens.allow(id+"|"+tokenClient(a), max, time.Now()) {
				jsonErrorCode(w, errTokensBusy.code, errTokensBusy.msg, errTokensBusy.status)
				return
			}
		}
		// Ending the request's context makes the transport close the
		// connection (and its ssh), which frees the slot.
		ctx, cancel := context.WithCancel(r.Context())
		defer cancel()
		if rest == "gate" || rest == "gate/slots" && !isWriteMethod(r.Method) {
			var stop context.CancelFunc
			ctx, stop = context.WithTimeout(ctx, machineGateWait)
			defer stop()
		}
		if isWriteMethod(r.Method) {
			auditf("machine-request", "id", id, "method", r.Method, "path", machineAuditPath(rest), "by", auditBy(a))
			limit := machineBodyLimit("/api/mux/" + rest)
			r.Body = http.MaxBytesReader(w, r.Body, limit)
			wait := uploadReadTimeout
			switch {
			case isFilesUploadPath("/api/mux/" + rest):
				wait = uploadMaxDuration
			case machineFinishRe.MatchString(rest):
				// A finish waits out the repository's teardown there.
				wait = machineFinishWait
				ctx = withHeaderWait(ctx, machineFinishWait)
			}
			_ = http.NewResponseController(w).SetReadDeadline(time.Now().Add(wait))
		}
		// Whether the whole request reached the machine: a write that
		// failed after it may have taken effect there.
		var wrote atomic.Bool
		ctx = httptrace.WithClientTrace(ctx, &httptrace.ClientTrace{WroteRequest: func(info httptrace.WroteRequestInfo) {
			if info.Err == nil {
				wrote.Store(true)
			}
		}})
		r = r.WithContext(ctx)
		var idle, most *time.Timer
		var drop *machineInterimDrop
		defer func() {
			if idle != nil {
				idle.Stop()
				most.Stop()
			}
		}()
		proxy := &httputil.ReverseProxy{
			Transport: l.transport,
			Rewrite: func(pr *httputil.ProxyRequest) {
				pr.Out.URL = &url.URL{Scheme: "http", Host: localSocketHost, Path: "/api/mux/" + rest, RawPath: "/api/mux/" + restEsc, RawQuery: r.URL.RawQuery}
				pr.Out.Host = localSocketHost
				stripMachineHeaders(pr.Out.Header, proxyHeader)
				pr.Out.Header.Set(bridgeRoleHeader, string(requestRole(r.Context())))
				if confirmHeld {
					pr.Out.Header.Set(bridgeOpenAskHeader, "1")
				}
				if origin := originAuth(a, signedIn, isLocalSocket(r.Context())); origin != "" {
					pr.Out.Header.Set(bridgeOriginAuthHeader, origin)
					if by := bridgeOriginBy(agent.instanceID, a, origin); by != "" {
						pr.Out.Header.Set(bridgeOriginByHeader, by)
					}
				}
			},
			ModifyResponse: func(resp *http.Response) error {
				confineMachineResponse(resp)
				// The HTML preview's policy, which securityHeaders set
				// already: sent once.
				drop.dropSame(resp.Header, "Content-Security-Policy")
				if resp.StatusCode != http.StatusSwitchingProtocols {
					idle = time.AfterFunc(machineResponseIdleWait, cancel)
					most = time.AfterFunc(machineResponseBodyMost, cancel)
					resp.Body = &idleBody{ReadCloser: resp.Body, idle: idle}
				}
				return nil
			},
			ErrorHandler: func(w http.ResponseWriter, r *http.Request, err error) {
				if errors.Is(err, context.Canceled) {
					return
				}
				st, lerr := l.state()
				if lerr == nil {
					lerr = err
				}
				log.Printf("machine %s: %s %s: %v (%s)", l.rec.Label, r.Method, machinePathClass(rest), err, st)
				if isWriteMethod(r.Method) && wrote.Load() {
					writeCoded(w, errMachineMaybeSent)
					return
				}
				writeCoded(w, machineErrorCode(lerr))
			},
			FlushInterval: -1,
		}
		l.begin()
		defer l.end()
		drop = newMachineInterimDrop(w)
		w = drop
		if rest != "stream" || !isWebSocket(r) {
			proxy.ServeHTTP(w, r)
			return
		}
		serveForwardedStream(w, r, proxy, fwd, a)
	})
}

// serveForwardedStream forwards a terminal stream while it is registered
// with fwd under the request's device and session: a revoke, a sign-out or
// an expiry (checked every forwardedStreamRecheck) closes it.
func serveForwardedStream(w http.ResponseWriter, r *http.Request, proxy *httputil.ReverseProxy, fwd *streamHub, a authInfo) {
	ctx, cancel := context.WithCancelCause(r.Context())
	defer cancel(nil)
	entry, err := fwd.addFor(cancel, requestRole(r.Context()), a.DeviceID, a.SessionID)
	if err != nil {
		switch {
		case errors.Is(err, errDeviceRevoked), errors.Is(err, errSessionRevoked):
			jsonError(w, "signed out", http.StatusUnauthorized)
		case errors.Is(err, errTooManyViewers):
			jsonError(w, "too many viewers", http.StatusTooManyRequests)
		default:
			jsonError(w, "server shutting down", http.StatusServiceUnavailable)
		}
		return
	}
	defer fwd.remove(entry)
	done := make(chan struct{})
	defer close(done)
	go func() {
		t := time.NewTicker(forwardedStreamRecheck)
		defer t.Stop()
		for {
			select {
			case <-done:
				return
			case <-ctx.Done():
				return
			case <-t.C:
				if err := fwd.recheck(entry); err != nil {
					cancel(err)
					return
				}
			}
		}
	}()
	proxy.ServeHTTP(w, r.WithContext(ctx))
}

// machineInterimDrop passes on none of a machine's interim answers (1xx but
// 101): httputil.ReverseProxy sends one with every header the machine gave
// it, before ModifyResponse sees the final answer, then clears the header
// map, this server's own headers (its CSP, X-Frame-Options) with it. Those
// are put back in front of the final answer's.
type machineInterimDrop struct {
	http.ResponseWriter
	base    http.Header
	dropped bool
}

func newMachineInterimDrop(w http.ResponseWriter) *machineInterimDrop {
	return &machineInterimDrop{ResponseWriter: w, base: w.Header().Clone()}
}

func (d *machineInterimDrop) WriteHeader(code int) {
	if code >= 100 && code < 200 && code != http.StatusSwitchingProtocols {
		d.dropped = true
		return
	}
	if d.dropped {
		h := d.ResponseWriter.Header()
		for k, v := range d.base {
			h[k] = append(append([]string(nil), v...), h[k]...)
		}
		d.dropped = false
	}
	d.ResponseWriter.WriteHeader(code)
}

// dropSame removes key from h when this server's own headers hold exactly
// the same values, so the final answer carries them once.
func (d *machineInterimDrop) dropSame(h http.Header, key string) {
	if v := h.Values(key); len(v) > 0 && slices.Equal(v, d.base.Values(key)) {
		h.Del(key)
	}
}

// Unwrap lets http.ResponseController reach the connection (flush, hijack).
func (d *machineInterimDrop) Unwrap() http.ResponseWriter { return d.ResponseWriter }

// machineResponseKeep are the headers of a machine's answer passed on, in
// canonical form; every other one is dropped. A header can act on this
// server's origin on behalf of another computer (Set-Cookie, a service
// worker's scope, Clear-Site-Data, NEL and Report-To sending later requests'
// URLs elsewhere, WWW-Authenticate asking for a password in this origin's
// name) or send the browser elsewhere (Refresh, Location), and a list of
// those kept missing some. Termote answers no route a machine serves with
// a redirect or a challenge. The machine's own Content-Security-Policy is
// dropped too: its report-uri or report-to would send this origin's
// violation reports, with their URLs, to a host the machine names, and the
// sandbox policy set in its place is stricter than any a route needs.
var machineResponseKeep = map[string]bool{
	"Content-Type": true, "Content-Length": true, "Content-Disposition": true, "Content-Encoding": true,
	"Content-Range": true, "Accept-Ranges": true,
	"Cache-Control": true, "Pragma": true, "Etag": true, "Last-Modified": true, "Vary": true,
	"Allow": true, "Retry-After": true, "Date": true, "X-Content-Type-Options": true,
}

// machineUpgradeKeep are the headers a WebSocket upgrade answers with.
var machineUpgradeKeep = map[string]bool{
	"Connection": true, "Upgrade": true, "Sec-Websocket-Accept": true,
	"Sec-Websocket-Protocol": true, "Sec-Websocket-Extensions": true, "Date": true,
}

// confineMachineResponse keeps a machine's answer from acting as a page of
// this origin: only the headers it needs pass, and what it serves runs
// sandboxed (an opaque origin, no script), as this server's own downloads
// do, so a machine that turned hostile cannot reach this server's routes or
// the other machines with the user's cookies. A WebSocket upgrade carries
// no page.
func confineMachineResponse(resp *http.Response) {
	keep := machineResponseKeep
	if resp.StatusCode == http.StatusSwitchingProtocols {
		keep = machineUpgradeKeep
	}
	for k := range resp.Header {
		if !keep[http.CanonicalHeaderKey(k)] {
			delete(resp.Header, k)
		}
	}
	if resp.StatusCode == http.StatusSwitchingProtocols {
		return
	}
	// Trailers too: a proxy in front (tailscale serve, cloudflared) may pass
	// them on as headers. The transport fills resp.Trailer as the body ends,
	// so they are dropped again once it is closed, before ReverseProxy copies
	// them.
	resp.Trailer = nil
	if resp.Body != nil {
		resp.Body = &machineTrailerDrop{ReadCloser: resp.Body, resp: resp}
	}
	confineMachineImageType(resp)
	if scripts, ok := machineHTMLPreview(resp); ok {
		resp.Header.Set("Content-Security-Policy", htmlPreviewPolicy(scripts))
	} else {
		resp.Header.Set("Content-Security-Policy", svgPolicy)
	}
	resp.Header.Set("X-Content-Type-Options", "nosniff")
}

// machineHTMLPreview reports whether resp is a 2xx of a machine's HTML
// preview route (files/html), and whether this server asked it for
// scripts: the query is the one this server forwarded, the browser's, so
// the machine never picks the policy. Its type is set to text/html, with
// charset=utf-8 only when the machine sent exactly that; a refusal (JSON)
// keeps its type and svgPolicy.
func machineHTMLPreview(resp *http.Response) (scripts, ok bool) {
	if resp.Request == nil || resp.Request.URL == nil || resp.StatusCode/100 != 2 ||
		!isHTMLPreviewPath(resp.Request.URL.Path) {
		return false, false
	}
	ct := "text/html"
	if resp.Header.Get("Content-Type") == "text/html; charset=utf-8" {
		ct = "text/html; charset=utf-8"
	}
	resp.Header.Set("Content-Type", ct)
	return htmlPreviewScripts(resp.Request.URL.Query()), true
}

// confineMachineImageType sets the type of an image a machine serves
// (files/raw, a review's too) to one this server's own files/raw sends, without parameters,
// else to application/octet-stream: the PWA picks how to show an image by
// its type, and a type with parameters or in another case could make an SVG
// it should show as a data: URL a blob: one, a document of this origin. A
// refusal (JSON) keeps its type.
func confineMachineImageType(resp *http.Response) {
	if resp.Request == nil || resp.Request.URL == nil || resp.StatusCode/100 != 2 ||
		!strings.HasSuffix(resp.Request.URL.Path, "/files/raw") {
		return
	}
	mt, _, err := mime.ParseMediaType(resp.Header.Get("Content-Type"))
	if err != nil || (mt != svgType && !isUploadType(mt)) {
		mt = "application/octet-stream"
	}
	resp.Header.Set("Content-Type", mt)
}

// machineTrailerDrop is a machine's response body that empties the
// response's trailers when closed.
type machineTrailerDrop struct {
	io.ReadCloser
	resp *http.Response
}

func (b *machineTrailerDrop) Close() error {
	err := b.ReadCloser.Close()
	b.resp.Trailer = nil
	return err
}

// originAuth names how a request signed in here, for the machine's audit
// and for what it lets a browser do there (a permission dialog's options,
// cliMayChoose): a browser signed in with the password or a paired device,
// or any client of a server without sign-in ("none"), apart from the CLI
// (the local socket, or Basic auth).
func originAuth(a authInfo, signedIn, socket bool) string {
	switch {
	case socket:
		return "socket"
	case !signedIn:
		return "none"
	}
	switch a.Kind {
	case authDevice:
		return "device"
	case authSession:
		return "password"
	case authBasic:
		return "basic"
	case authLocal:
		return "socket"
	}
	return ""
}

// machineAuditPath is rest for the audit log: a run's approval or retry, a
// schedule, a pull request trigger or a proposal of one with the id left out, a
// worktree setup's proposal whole (it holds none), else machinePathClass.
func machineAuditPath(rest string) string {
	if m := machineRunRe.FindStringSubmatch(rest); m != nil {
		return "jobs/*/run/" + m[1]
	}
	switch rest {
	case "gate/slots", "jobs/runs/approve", "pr-triggers/legacy", "pr-trigger-proposals/reviewers", "worktree-setup/proposal", "worktree-setup/proposal/apply":
		return rest
	}
	if m := machineScheduleRe.FindStringSubmatch(rest); m != nil {
		return m[1] + "/*" + m[2]
	}
	return machinePathClass(rest)
}

// machinePathClass is the first segment of rest, for logs: never an id or
// a file name.
func machinePathClass(rest string) string {
	if i := strings.IndexByte(rest, '/'); i >= 0 {
		return rest[:i]
	}
	return rest
}
