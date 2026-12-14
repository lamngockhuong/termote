package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strings"
)

// agentStartFlagsRoute: GET reads the extra flags (their tokens only for a
// request canGrant lets through, a count per kind for any other full
// client); PUT changes one kind's, from the desktop app only.
const agentStartFlagsRoute = "/api/mux/agent-start-flags"

var errStartFlagsUnavailable = &codedError{"flags_unavailable", "extra flags are not available on this server", http.StatusServiceUnavailable}

// startFlagsInput is a PUT's body: one kind's whole list, and the version
// it was read at (0 when it had none).
type startFlagsInput struct {
	Kind    string   `json:"kind"`
	Flags   []string `json:"flags"`
	Version int      `json:"version"`
}

func (a *agentAPI) handleStartFlags(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		a.getStartFlags(w, r)
	case http.MethodPut:
		a.putStartFlags(w, r)
	default:
		w.Header().Set("Allow", "GET, PUT")
		jsonError(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func (a *agentAPI) getStartFlags(w http.ResponseWriter, r *http.Request) {
	if msg := crossSiteRejection(a.allowed, r); msg != "" {
		jsonError(w, msg, http.StatusForbidden)
		return
	}
	if !requireWriteRole(w, r) {
		return
	}
	if a.startFlags == nil {
		writeCoded(w, errStartFlagsUnavailable)
		return
	}
	all, err := a.startFlags.all()
	if err != nil {
		log.Printf("agent start flags: %v", err)
		writeCoded(w, errStartFlagsUnreadable)
		return
	}
	// The tokens are the user's own, set from the desktop app; the CLI, the
	// local socket and another Termote's CLI learn only how many there are.
	full := canGrant(r)
	kinds := map[string]any{}
	for kind, e := range all {
		if full {
			kinds[kind] = map[string]any{"flags": e.Flags, "version": e.Version, "count": len(e.Flags)}
		} else {
			kinds[kind] = map[string]any{"count": len(e.Flags)}
		}
	}
	w.Header().Set("Cache-Control", "no-store")
	jsonOK(w, map[string]any{"kinds": kinds, "editable": full && isDesktopSocket(r.Context())})
}

// putStartFlags changes one kind's flags: on the desktop socket only (404
// anywhere else, as the desktop feed), from a full client canGrant lets
// through (the app pairs as a full device; never with --no-auth).
func (a *agentAPI) putStartFlags(w http.ResponseWriter, r *http.Request) {
	if !isDesktopSocket(r.Context()) {
		apiNotFound(w, r)
		return
	}
	if !requireWriteRole(w, r) {
		return
	}
	if !canGrant(r) {
		apiNotFound(w, r)
		return
	}
	if a.startFlags == nil {
		writeCoded(w, errStartFlagsUnavailable)
		return
	}
	var in startFlagsInput
	r.Body = http.MaxBytesReader(w, r.Body, agentStartFlagsBody)
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		if errors.As(err, new(*http.MaxBytesError)) {
			jsonErrorCode(w, "too_large", "request body too large", http.StatusRequestEntityTooLarge)
		} else {
			jsonErrorCode(w, "invalid_request", "invalid JSON body", http.StatusBadRequest)
		}
		return
	}
	if _, ok := agentStartArgs[in.Kind]; !ok {
		jsonErrorCode(w, "invalid_kind", "kind must be claude, codex or opencode", http.StatusBadRequest)
		return
	}
	version, err := a.startFlags.put(in.Kind, in.Flags, in.Version)
	var bad *startFlagError
	var ce *codedError
	switch {
	case errors.As(err, &bad):
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(bad.status)
		json.NewEncoder(w).Encode(map[string]any{"error": bad.msg, "code": bad.code, "index": bad.index})
		return
	case errors.As(err, &ce):
		writeCoded(w, ce)
		return
	case err != nil:
		log.Printf("agent start flags: %v", err)
		jsonErrorCode(w, "flags_save_failed", "could not save the flags", http.StatusInternalServerError)
		return
	}
	by, via := auditWho(r)
	auditf("agent_start_flags", "kind", in.Kind, "count", len(in.Flags), "sha256", startFlagsSum(in.Flags), "by", by, "via", via)
	jsonOK(w, map[string]any{"ok": true, "kind": in.Kind, "version": version})
}

// startFlagsSum is the SHA-256 of flags joined by NUL, for an audit line:
// it tells lists apart without writing a token.
func startFlagsSum(flags []string) string {
	sum := sha256.Sum256([]byte(strings.Join(flags, "\x00")))
	return hex.EncodeToString(sum[:])
}
