package core

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
)

// The routes of Open on your phone (phone.go), each with the token and the
// page's own Origin, answered no-store:
//
//   - GET /desktop/phone/addresses: where a phone reaches the current
//     target's Termote (PhoneAddresses).
//   - POST /desktop/phone/pair {address, role, name, expires}: a code for
//     the address at that index, after the user said yes in a native
//     dialog: {made:false} after Cancel, else the code, its link and QR.
//   - POST /desktop/password {}: the native server's username and password
//     after a native dialog: {shown:false} after Cancel.
//
// A body is at most phoneBodyMax, with no other field. Errors are
// {error, code}: PhoneError's code and status, cli_refused (502) with the
// CLI's line, else failed (502). Neither the code nor the password is ever
// logged.

// PhoneAPI is what the routes run; nil answers them 503.
type PhoneAPI struct {
	Addresses func(ctx context.Context) (PhoneAddresses, error)
	Pair      func(ctx context.Context, r PhonePairRequest) (PhonePairAnswer, error)
	Password  func(ctx context.Context) (PhonePassword, error)
}

func (p *Proxy) servePhone(w http.ResponseWriter, r *http.Request) {
	api := p.Phone
	if api == nil || p.backend() == nil {
		writeJSONCode(w, http.StatusServiceUnavailable, "server_unsupported", "the app cannot reach this Termote")
		return
	}
	want := http.MethodPost
	if r.URL.Path == "/desktop/phone/addresses" {
		want = http.MethodGet
	}
	if r.Method != want {
		w.Header().Set("Allow", want)
		writeJSONError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	switch r.URL.Path {
	case "/desktop/phone/addresses":
		a, err := api.Addresses(r.Context())
		if err != nil {
			writePhoneError(w, err)
			return
		}
		writeJSON(w, a)
	case "/desktop/phone/pair":
		var req PhonePairRequest
		if !readPhoneBody(r, &req) {
			writeJSONError(w, http.StatusBadRequest, "bad request body")
			return
		}
		ans, err := api.Pair(r.Context(), req)
		if err != nil {
			writePhoneError(w, err)
			return
		}
		writeJSON(w, ans)
	default: // /desktop/password
		var req struct{}
		if !readPhoneBody(r, &req) {
			writeJSONError(w, http.StatusBadRequest, "bad request body")
			return
		}
		ans, err := api.Password(r.Context())
		if err != nil {
			writePhoneError(w, err)
			return
		}
		writeJSON(w, ans)
	}
}

// readPhoneBody reads one JSON object of v's fields only, at most
// phoneBodyMax.
func readPhoneBody(r *http.Request, v any) bool {
	body, err := io.ReadAll(io.LimitReader(r.Body, phoneBodyMax+1))
	if err != nil || len(body) > phoneBodyMax {
		return false
	}
	dec := json.NewDecoder(bytes.NewReader(body))
	dec.DisallowUnknownFields()
	return dec.Decode(v) == nil && !dec.More()
}

func writePhoneError(w http.ResponseWriter, err error) {
	var pe *PhoneError
	var refused *CLIRefusal
	switch {
	case errors.As(err, &pe):
		writeJSONCode(w, pe.Status, pe.Code, pe.Msg)
	case errors.As(err, &refused):
		writeJSONCode(w, http.StatusBadGateway, "cli_refused", refused.Message)
	default:
		writeJSONCode(w, http.StatusBadGateway, "failed", firstLine(cleanMessage(err.Error())))
	}
}
