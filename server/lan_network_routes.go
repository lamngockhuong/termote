package main

import (
	"errors"
	"log"
	"net"
	"net/http"
	"time"
)

// The networks --lan is trusted on, over the API of this server only: never
// forwarded to a machine (machineRouteRe), never reached over the bridge
// (machineForbidden). No answer, log or audit line holds a MAC.

const lanNetworkRoute = "/api/mux/lan-network"

// lanNetworkBody bounds the bodies: an id or a boolean.
const lanNetworkBody = 1 << 10

var (
	errLANUnsupported         = &codedError{code: "unsupported", msg: "LAN access is off here, or this system does not show Termote its networks", status: http.StatusNotImplemented}
	errLANNetworkChanged      = &codedError{code: "network_changed", msg: "the machine is not on that network any more, or it is trusted already", status: http.StatusConflict}
	errLANNetworkUnidentified = &codedError{code: "network_unidentified", msg: "the network cannot be identified: its router does not answer", status: http.StatusConflict}
	errLANLocalOnly           = &codedError{code: "network_local_only", msg: "without sign-in only this machine may change this", status: http.StatusForbidden}
	errLANSave                = &codedError{code: "network_save_failed", msg: "the trusted networks could not be saved", status: http.StatusInternalServerError}
)

type lanNetworkAPI struct {
	m       *lanMonitor // nil: LAN off, or the container
	allowed hostAllowlist
	// proxyHeader is the header a proxy of the user puts its client in.
	proxyHeader string
}

// here reports whether r comes from this machine itself: a local socket, a
// loopback address or one of its own. A request a proxy on this machine (such
// as tailscale serve) forwarded is its client's, not this machine's.
func (a *lanNetworkAPI) here(r *http.Request) bool {
	if isBridge(r.Context()) {
		return false
	}
	if isLocalSocket(r.Context()) || isDesktopSocket(r.Context()) {
		return true
	}
	for _, h := range []string{"Forwarded", "X-Forwarded-For", "X-Real-Ip", a.proxyHeader} {
		if h != "" && len(r.Header.Values(h)) > 0 {
			return false
		}
	}
	ta, err := net.ResolveTCPAddr("tcp", r.RemoteAddr)
	if err != nil {
		return false
	}
	src, ok := connAddrPort(ta)
	return ok && a.m != nil && a.m.addrs.ownerSince(src.Addr(), time.Now()) == addrThisMachine
}

// ref is the network to warn r's client about, nil for a view-only one and
// another Termote.
func (a *lanNetworkAPI) ref(r *http.Request) *LANNetworkRef {
	if a == nil || isViewOnly(r) || isBridge(r.Context()) {
		return nil
	}
	return a.m.ref(func() bool { return a.here(r) })
}

func registerLANNetworkRoutes(mux *http.ServeMux, a *lanNetworkAPI) {
	mux.HandleFunc(lanNetworkRoute, a.get)
	mux.HandleFunc(lanNetworkRoute+"/trust", a.trust)
	mux.HandleFunc(lanNetworkRoute+"/block", a.block)
	mux.HandleFunc(lanNetworkRoute+"/trusted/{id}", a.forget)
}

func (a *lanNetworkAPI) get(w http.ResponseWriter, r *http.Request) {
	if !requireMethod(w, r, http.MethodGet) || !requireWriteRole(w, r) {
		return
	}
	if msg := crossSiteRejection(a.allowed, r); msg != "" {
		jsonError(w, msg, http.StatusForbidden)
		return
	}
	if a.m == nil {
		writeCoded(w, errLANUnsupported)
		return
	}
	v := a.m.view(func() bool { return a.here(r) })
	if v.State == string(lanUnsupported) {
		// block: saved as on, without any effect here.
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(errLANUnsupported.status)
		jsonOK(w, map[string]any{"error": errLANUnsupported.msg, "code": errLANUnsupported.code, "block": v.Block, "fileUnusable": v.FileUnusable})
		return
	}
	jsonOK(w, v)
}

// mayWrite is the guard of every write, after the method.
func (a *lanNetworkAPI) mayWrite(w http.ResponseWriter, r *http.Request) bool {
	if !requireWriteRole(w, r) {
		return false
	}
	if a.m == nil {
		writeCoded(w, errLANUnsupported)
		return false
	}
	// Without sign-in any device on a strange network is a full one, and
	// would clear the warning about itself.
	if a.m.noAuth && !a.here(r) {
		writeCoded(w, errLANLocalOnly)
		return false
	}
	return true
}

func (a *lanNetworkAPI) trust(w http.ResponseWriter, r *http.Request) {
	var in struct {
		ID string `json:"id"`
	}
	if !requireMethod(w, r, http.MethodPost) || !a.mayWrite(w, r) || !decodeJSONMax(w, r, &in, lanNetworkBody) {
		return
	}
	ids, err := a.m.trust(r.Context(), in.ID)
	if err != nil {
		lanNetworkError(w, err)
		return
	}
	by, via := auditWho(r)
	for _, id := range ids {
		auditf("lan_network_trusted", "network", id, "by", by, "via", via, "from", requestIP(r))
	}
	jsonOK(w, a.m.view(func() bool { return a.here(r) }))
}

func (a *lanNetworkAPI) block(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Enabled *bool `json:"enabled"`
	}
	if !requireMethod(w, r, http.MethodPost) || !a.mayWrite(w, r) || !decodeJSONMax(w, r, &in, lanNetworkBody) {
		return
	}
	if in.Enabled == nil {
		jsonErrorCode(w, "invalid_request", "enabled is missing", http.StatusBadRequest)
		return
	}
	if err := a.m.setBlock(*in.Enabled); err != nil {
		lanNetworkError(w, err)
		return
	}
	by, via := auditWho(r)
	auditf("lan_network_block", "enabled", *in.Enabled, "by", by, "via", via, "from", requestIP(r))
	jsonOK(w, a.m.view(func() bool { return a.here(r) }))
}

func (a *lanNetworkAPI) forget(w http.ResponseWriter, r *http.Request) {
	if !requireMethod(w, r, http.MethodDelete) || !a.mayWrite(w, r) {
		return
	}
	id := r.PathValue("id")
	if !machineIDRe.MatchString(id) {
		writeCoded(w, errUnknownLANNetwork)
		return
	}
	if err := a.m.forget(id); err != nil {
		lanNetworkError(w, err)
		return
	}
	by, via := auditWho(r)
	auditf("lan_network_forgotten", "network", id, "by", by, "via", via, "from", requestIP(r))
	jsonOK(w, a.m.view(func() bool { return a.here(r) }))
}

func lanNetworkError(w http.ResponseWriter, err error) {
	var ce *codedError
	if !errors.As(err, &ce) {
		log.Printf("LAN networks: %v", err)
		ce = errLANSave
	}
	writeCoded(w, ce)
}
