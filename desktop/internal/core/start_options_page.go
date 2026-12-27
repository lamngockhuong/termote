package core

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
)

// The routes of the start options (start_options.go), each with the token
// and the page's own Origin:
//
//   - GET /desktop/start-options: the options the current target's Termote
//     runs with ({options, goos, busy, lastNames}); goos is the OS it runs
//     on, whose backends the page offers; lastNames are the names Tailscale,
//     Cloudflare and the proxy header ran with last (remote_access.go), which
//     only the app writes.
//   - POST /desktop/start-options/preview {change}: the target's CLI checks
//     the change with --dry-run ({current, next, fresh}); nothing changes.
//   - POST /desktop/start-options {change}: the app checks it the same way,
//     asks the user in a native dialog, and applies it after yes; it answers
//     once it ended: {applied:false} after Cancel, {applied:true,
//     devicesSignedOut, paired, pairError} once it ran.
//
// A body is at most startOptionsBodyMax, with no field the change does not
// have. Errors: 400 bad_change (a value the app refuses), 409 busy (another
// change holds the target), 426 old (a Termote without --dry-run: update
// it), 502 cli_refused with the CLI's [ERROR] line, else 502 failed.

// startOptionsBodyMax bounds a change's body.
const startOptionsBodyMax = 8 << 10

// StartOptionsState is what GET /desktop/start-options answers.
type StartOptionsState struct {
	Options StartOptionsInfo `json:"options"`
	GOOS    string           `json:"goos"`
	Busy    string           `json:"busy"`
	// LastNames are shown beside the switches that are off.
	LastNames RemoteNames `json:"lastNames"`
}

// StartOptionsAnswer is how an apply ended, for the page.
type StartOptionsAnswer struct {
	StartApplied
	// Paired: the app paired itself again after the devices signed out;
	// PairError is the sign-in screen's code when it could not.
	Paired    bool   `json:"paired,omitempty"`
	PairError string `json:"pairError,omitempty"`
}

// StartOptionsAPI is what the routes run; nil answers them 503.
type StartOptionsAPI struct {
	Read    func(ctx context.Context) (StartOptionsState, error)
	Preview func(ctx context.Context, c StartChange) (StartPreview, error)
	Apply   func(ctx context.Context, c StartChange) (StartOptionsAnswer, error)
}

func (p *Proxy) serveStartOptions(w http.ResponseWriter, r *http.Request) {
	api := p.StartOptions
	if api == nil || p.backend() == nil {
		writeJSONCode(w, http.StatusServiceUnavailable, "server_unsupported", "the app cannot change this Termote")
		return
	}
	switch {
	case r.URL.Path == "/desktop/start-options" && r.Method == http.MethodGet:
		st, err := api.Read(r.Context())
		if err != nil {
			writeStartOptionsError(w, err)
			return
		}
		writeJSON(w, st)
	case r.Method != http.MethodPost:
		w.Header().Set("Allow", map[bool]string{true: "GET, POST", false: "POST"}[r.URL.Path == "/desktop/start-options"])
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
	default:
		c, ok := readStartChange(r)
		if !ok {
			writeJSONError(w, http.StatusBadRequest, "bad request body")
			return
		}
		if r.URL.Path == "/desktop/start-options/preview" {
			pv, err := api.Preview(r.Context(), c)
			if err != nil {
				writeStartOptionsError(w, err)
				return
			}
			writeJSON(w, pv)
			return
		}
		ans, err := api.Apply(r.Context(), c)
		if err != nil {
			writeStartOptionsError(w, err)
			return
		}
		writeJSON(w, ans)
	}
}

// readStartChange reads a change: at most startOptionsBodyMax, one JSON
// object of StartChange's fields only.
func readStartChange(r *http.Request) (StartChange, bool) {
	var c StartChange
	body, err := io.ReadAll(io.LimitReader(r.Body, startOptionsBodyMax+1))
	if err != nil || len(body) > startOptionsBodyMax {
		return c, false
	}
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.DisallowUnknownFields()
	if dec.Decode(&c) != nil || dec.More() {
		return c, false
	}
	return c, true
}

func writeStartOptionsError(w http.ResponseWriter, err error) {
	var bad *ErrStartChange
	var refused *CLIRefusal
	switch {
	case IsBusy(err):
		writeJSONCode(w, http.StatusConflict, "busy", err.Error())
	case errors.As(err, &bad):
		writeJSONCode(w, http.StatusBadRequest, "bad_change", bad.Msg)
	case errors.Is(err, ErrStartOptionsOld):
		writeJSONCode(w, http.StatusUpgradeRequired, "old", err.Error())
	case errors.As(err, &refused):
		writeJSONCode(w, http.StatusBadGateway, "cli_refused", refused.Message)
	default:
		writeJSONCode(w, http.StatusBadGateway, "failed", firstLine(err.Error()))
	}
}
