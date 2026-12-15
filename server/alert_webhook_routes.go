package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"time"
)

// errWebhookFailed is a test the destination did not take; errText is
// fixed words (webhookResult), never the destination's answer.
func errWebhookFailed(errText string) *codedError {
	return &codedError{"webhook_failed", "the destination did not take the test: " + errText, http.StatusBadGateway}
}

// registerAlertWebhookRoutes mounts /api/mux/alerts/webhook. a is nil when
// the server has no push dir; every route then answers 503
// alerts_unavailable. Every route, the read included, needs a client that
// may write: a view-only device has no need to know where the alerts go. No
// route ever returns the URL or the token.
func registerAlertWebhookRoutes(mux *http.ServeMux, a *alertWebhook, allowed hostAllowlist) {
	mux.HandleFunc("/api/mux/alerts/webhook", func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			// writeGuard lets GETs by: another site's page gets nothing.
			if msg := crossSiteRejection(allowed, r); msg != "" {
				jsonError(w, msg, http.StatusForbidden)
				return
			}
			if !requireWriteRole(w, r) {
				return
			}
			if a == nil {
				webhookError(w, errAlertsUnavailable)
				return
			}
			w.Header().Set("Cache-Control", "no-store")
			jsonOK(w, a.view())
		case http.MethodPut:
			var in webhookInput
			if !requireWriteRole(w, r) || !decodeJSONMax(w, r, &in, webhookBody) {
				return
			}
			if a == nil {
				webhookError(w, errAlertsUnavailable)
				return
			}
			who, _ := authFrom(r.Context())
			owner := ""
			if who.Kind == authDevice {
				owner = who.DeviceID
			}
			v, err := a.save(in, owner, r.Header.Get("Origin"))
			if err != nil {
				webhookError(w, err)
				return
			}
			auditf("alert-webhook-saved", "preset", v.Preset, "by", auditBy(who))
			w.Header().Set("Cache-Control", "no-store")
			jsonOK(w, v)
		case http.MethodDelete:
			if !requireWriteRole(w, r) {
				return
			}
			if a == nil {
				webhookError(w, errAlertsUnavailable)
				return
			}
			if err := a.remove(); err != nil {
				webhookError(w, err)
				return
			}
			who, _ := authFrom(r.Context())
			auditf("alert-webhook-removed", "by", auditBy(who))
			jsonOK(w, map[string]bool{"ok": true})
		default:
			w.Header().Set("Allow", "GET, PUT, DELETE")
			jsonError(w, "method not allowed", http.StatusMethodNotAllowed)
		}
	})
	mux.HandleFunc("/api/mux/alerts/webhook/test", func(w http.ResponseWriter, r *http.Request) {
		if !requireMethod(w, r, http.MethodPost) {
			return
		}
		var body struct{}
		if !requireWriteRole(w, r) || !decodeJSONMax(w, r, &body, webhookBody) {
			return
		}
		if a == nil {
			webhookError(w, errAlertsUnavailable)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), webhookTimeout+5*time.Second)
		defer cancel()
		res, err := a.test(ctx)
		if err != nil {
			webhookError(w, err)
			return
		}
		who, _ := authFrom(r.Context())
		auditf("alert-webhook-test", "by", auditBy(who), "ok", res.ok)
		if !res.ok {
			webhookError(w, errWebhookFailed(res.errText))
			return
		}
		jsonOK(w, map[string]bool{"ok": true})
	})
}

// webhookError answers a codedError as it is, anything else (a failed
// write) with a generic 500, logged without the destination.
func webhookError(w http.ResponseWriter, err error) {
	var ce *codedError
	if errors.As(err, &ce) {
		jsonErrorCode(w, ce.code, ce.msg, ce.status)
		return
	}
	log.Printf("alert webhook: %v", err)
	jsonError(w, "could not save the alert destination", http.StatusInternalServerError)
}
