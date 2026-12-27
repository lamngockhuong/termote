package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
)

// GET and PUT /api/mux/gate/slots: how many heavy commands run at once on this
// machine, what its history advises, and the user's change of it. A change is
// the user's own say (canGrant): an agent here could run `termote gate config
// set slots`, but it is told not to, and nothing it reaches over the CLI's
// socket or with the password looks like the user's.

const gateSlotsBody = 1 << 10

var (
	errGateSlotsInvalid = &codedError{"gate_slots_invalid", "slots must be a whole number from 1 to 16, or null for the machine's default", http.StatusBadRequest}
	// The file is left as it is: it may hold more than this route knows of.
	errGateSettingsUnreadable = &codedError{"gate_settings_unreadable", "the gate's settings file cannot be read: nothing was changed", http.StatusConflict}
	errGateSlotsUserOnly      = &codedError{errRunUserOnly.code, "only you change the number of slots, from a browser signed in with the password or as a paired device", http.StatusForbidden}
)

// gateSlotsAnswer is what a client with full access reads. Advice is null when
// the history cannot be read.
type gateSlotsAnswer struct {
	Slots   int  `json:"slots"`
	Default int  `json:"default"`
	Custom  bool `json:"custom"` // the user set the number
	Max     int  `json:"max"`
	// CanChange: this client may set it.
	CanChange bool        `json:"canChange"`
	Advice    *gateAdvice `json:"advice"`
}

func registerGateSlotsRoute(mux *http.ServeMux, c *cli, boards *gateBoards, allowed hostAllowlist) {
	mux.HandleFunc("/api/mux/gate/slots", func(w http.ResponseWriter, r *http.Request) {
		var saved *gateSlotsAnswer // what a change has made
		switch r.Method {
		case http.MethodGet:
			if msg := crossSiteRejection(allowed, r); msg != "" {
				jsonError(w, msg, http.StatusForbidden)
				return
			}
			if !requireWriteRole(w, r) {
				return
			}
		case http.MethodPut: // writeGuard has seen where it comes from
			if !requireWriteRole(w, r) {
				return
			}
			if !canGrant(r) {
				writeCoded(w, errGateSlotsUserOnly)
				return
			}
			raw, ok := readGateSlots(http.MaxBytesReader(w, r.Body, gateSlotsBody))
			if !ok {
				writeCoded(w, errGateSlotsInvalid)
				return
			}
			s, _ := gateSettingNamed("slots")
			_, was, err := c.saveGateSetting("", s, raw)
			if err != nil {
				writeGateSlotsError(w, err)
				return
			}
			boards.changed()
			by, via := auditWho(r)
			auditf("gate_slots", "from", gateSlotsWord(s, was), "to", gateSlotsWord(s, raw), "by", by, "via", via)
			saved = &gateSlotsAnswer{Slots: gateDefaultSlots(), Default: gateDefaultSlots(), Custom: raw != nil, Max: gateMaxSlots}
			if raw != nil {
				if v, err := (gateFile{s.name: raw}).value(s); err == nil {
					saved.Slots = v.(int)
				}
			}
		default:
			w.Header().Set("Allow", "GET, PUT")
			jsonError(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		a, err := c.gateSlotsAnswer(r.Context(), boards.watch.sampler.bounds())
		if err != nil && saved == nil {
			writeGateSlotsError(w, err)
			return
		}
		if err != nil { // the change is made all the same
			log.Printf("gate slots: read after a change: %v", err)
			a = *saved
		}
		a.CanChange = canGrant(r)
		w.Header().Set("Cache-Control", "no-store")
		jsonOK(w, a)
	})
}

// readGateSlots reads {"slots": 3}, or {"slots": null}, which is no value.
// Nothing else is taken: a body without the key must not remove the setting. It
// is read by token, as a map keeps only the last of two values for one key.
func readGateSlots(body io.Reader) (json.RawMessage, bool) {
	d := json.NewDecoder(body)
	is := func(want json.Token) bool { t, err := d.Token(); return err == nil && t == want }
	var raw json.RawMessage
	if !is(json.Delim('{')) || !is("slots") || d.Decode(&raw) != nil || !is(json.Delim('}')) {
		return nil, false
	}
	if _, err := d.Token(); !errors.Is(err, io.EOF) {
		return nil, false
	}
	if string(raw) == "null" {
		return nil, true
	}
	s, _ := gateSettingNamed("slots")
	v, err := s.parse(string(raw)) // the text of a number: one in quotes is none
	if err != nil {
		return nil, false
	}
	return rawGateValue(v), true
}

// gateSlotsWord is a value of the settings file for the audit log.
func gateSlotsWord(s gateSetting, raw json.RawMessage) string {
	if raw == nil {
		return "default"
	}
	v, err := gateFile{s.name: raw}.value(s)
	if err != nil {
		return "invalid"
	}
	return formatGateValue(v)
}

func writeGateSlotsError(w http.ResponseWriter, err error) {
	var file *gateFileError
	if errors.As(err, &file) {
		why := file.err
		var system *gateUnreadableError
		if errors.As(why, &system) {
			why = system.cause
		}
		log.Printf("gate slots: the settings: %v", why)
		writeCoded(w, errGateSettingsUnreadable)
		return
	}
	log.Printf("gate slots: %v", err)
	jsonError(w, "could not read or save the number of slots", http.StatusInternalServerError)
}

// gateSlotsAnswer reads the settings and the history, for no longer than a
// board may take.
func (c *cli) gateSlotsAnswer(ctx context.Context, looks *gateLooks) (gateSlotsAnswer, error) {
	first, cancel := context.WithTimeout(ctx, gateBoardMost/2)
	defer cancel()
	set, err := gateTry(first, looks, "the gate's own settings", func() (gateResolved, error) { return c.ownGate(), nil })
	if err != nil {
		return gateSlotsAnswer{}, err
	}
	if set.userErr != nil {
		return gateSlotsAnswer{}, &gateFileError{c.gateConfigFile(), set.userErr}
	}
	a := gateSlotsAnswer{Slots: set.cfg.Slots, Default: gateDefaultSlots(), Custom: set.source["slots"] == "user", Max: gateMaxSlots}
	second, cancel := context.WithTimeout(ctx, gateBoardMost/2)
	defer cancel()
	if advice, err := c.readGateAdvice(second, looks, set); err == nil {
		a.Advice = &advice
	} else if ctx.Err() == nil {
		log.Printf("gate slots: the history: %v", err)
	}
	return a, nil
}
