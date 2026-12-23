package main

import (
	"encoding/json"
	"errors"
	"log"
	"net/http"
)

// cliStartModeRoute: GET reads the mode a CLI start that names none takes,
// per kind; PUT changes one kind's. A mode that loosens the agent's
// permissions is saved only for a request canGrant lets through, so an
// agent never picks its own over the CLI's socket; the mode that asks first
// is taken from any full client (the one way to change it with --no-auth).
const cliStartModeRoute = "/api/mux/cli-start-mode"

func (a *agentAPI) handleCLIStartMode(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		if msg := crossSiteRejection(a.allowed, r); msg != "" {
			jsonError(w, msg, http.StatusForbidden)
			return
		}
	case http.MethodPut:
	default:
		w.Header().Set("Allow", "GET, PUT")
		jsonError(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	if !requireWriteRole(w, r) {
		return
	}
	if a.cliStartMode == nil {
		writeCoded(w, errCLIStartModeUnavailable)
		return
	}
	if r.Method == http.MethodPut {
		a.putCLIStartMode(w, r)
		return
	}
	modes, err := a.cliStartMode.all()
	if err != nil {
		log.Printf("CLI start mode: %v", err)
		writeCoded(w, errCLIStartModeUnreadable)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	jsonOK(w, map[string]any{"modes": modes})
}

func (a *agentAPI) putCLIStartMode(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Kind string `json:"kind"`
		Mode string `json:"mode"`
	}
	r.Body = http.MaxBytesReader(w, r.Body, cliStartModeBody)
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		if errors.As(err, new(*http.MaxBytesError)) {
			jsonErrorCode(w, "too_large", "request body too large", http.StatusRequestEntityTooLarge)
		} else {
			jsonErrorCode(w, "invalid_request", "invalid JSON body", http.StatusBadRequest)
		}
		return
	}
	choices, ok := cliStartModeChoices[in.Kind]
	if !ok {
		jsonErrorCode(w, "invalid_kind", "kind must be claude", http.StatusBadRequest)
		return
	}
	if !choices[in.Mode] {
		writeCoded(w, errInvalidAgentMode)
		return
	}
	if modeLoosens(in.Kind, in.Mode) && !canGrant(r) {
		writeCoded(w, errModeRefused)
		return
	}
	if err := a.cliStartMode.put(in.Kind, in.Mode); err != nil {
		var ce *codedError
		if errors.As(err, &ce) {
			writeCoded(w, ce)
			return
		}
		log.Printf("CLI start mode: %v", err)
		jsonErrorCode(w, "start_mode_save_failed", "could not save the mode", http.StatusInternalServerError)
		return
	}
	by, via := auditWho(r)
	auditf("cli_start_mode", "kind", in.Kind, "mode", in.Mode, "by", by, "via", via)
	jsonOK(w, map[string]any{"ok": true, "kind": in.Kind, "mode": in.Mode})
}
