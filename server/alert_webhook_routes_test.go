package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
)

// webhookServer builds a server with a push dir (and devices) and returns
// its alert webhook.
func webhookServer(t *testing.T, cfg serveConfig) (http.Handler, *agentAPI) {
	t.Helper()
	h, hub, _, agent, err := buildServerWith(cfg, &fakeMux{snap: oneTabSnapshot()})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { hub.shutdown(context.Background()) })
	return h, agent
}

func webhookConfigFor(t *testing.T) serveConfig {
	t.Helper()
	cfg := testConfig(t)
	cfg.PushDir = filepath.Join(t.TempDir(), "push")
	cfg.DevicesDir = filepath.Join(t.TempDir(), "devices")
	return cfg
}

const slackBody = `{"preset":"slack","url":"` + testSlackURL + `","lang":"vi"}`

func TestAlertWebhookRouteRoundTrip(t *testing.T) {
	h, agent := webhookServer(t, webhookConfigFor(t))
	rec := serve(h, apiRequest("GET", "/api/mux/alerts/webhook", ""))
	if rec.Code != 200 || rec.Header().Get("Cache-Control") != "no-store" || decodeBody(t, rec)["configured"] != false {
		t.Fatalf("empty GET = %d %s", rec.Code, rec.Body)
	}
	rec = serve(h, apiRequest("PUT", "/api/mux/alerts/webhook", slackBody))
	if rec.Code != 200 || strings.Contains(rec.Body.String(), "SECRET") {
		t.Fatalf("PUT = %d %s", rec.Code, rec.Body)
	}
	rec = serve(h, apiRequest("GET", "/api/mux/alerts/webhook", ""))
	body := rec.Body.String()
	if rec.Code != 200 || strings.Contains(body, "SECRET") || strings.Contains(body, "/services/") || !strings.Contains(body, `"target":"hooks.slack.com/…"`) {
		t.Fatalf("GET = %d %s", rec.Code, body)
	}
	// The page at localhost gives the links a loopback base.
	if v := agent.webhook.view(); v.ReachableLink || v.Lang != "vi" {
		t.Fatalf("view = %+v", v)
	}
	rec = serve(h, apiRequest("PUT", "/api/mux/alerts/webhook", `{"preset":"slack","url":"https://evil.example/services/x"}`))
	if rec.Code != 400 || decodeBody(t, rec)["code"] != "invalid_webhook" {
		t.Fatalf("bad PUT = %d %s", rec.Code, rec.Body)
	}
	rec = serve(h, apiRequest("PUT", "/api/mux/alerts/webhook", `{"preset":"ntfy","url":"https://ntfy.sh/`+strings.Repeat("a", webhookBody)+`"}`))
	if rec.Code != 400 {
		t.Fatalf("oversized PUT = %d", rec.Code)
	}
	// The PWA's DELETE: JSON, with an empty object.
	rec = serve(h, apiRequest("DELETE", "/api/mux/alerts/webhook", "{}"))
	if rec.Code != 200 || agent.webhook.configured() {
		t.Fatalf("DELETE = %d %s", rec.Code, rec.Body)
	}
	rec = serve(h, apiRequest("POST", "/api/mux/alerts/webhook/test", "{}"))
	if rec.Code != 404 || decodeBody(t, rec)["code"] != "webhook_not_configured" {
		t.Fatalf("test unset = %d %s", rec.Code, rec.Body)
	}
	rec = serve(h, apiRequest("PATCH", "/api/mux/alerts/webhook", "{}"))
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("PATCH = %d", rec.Code)
	}
}

func TestAlertWebhookRouteTestFailureHidesAnswer(t *testing.T) {
	dest := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(500)
		w.Write([]byte("internal secret detail"))
	}))
	defer dest.Close()
	h, _ := webhookServer(t, webhookConfigFor(t))
	serve(h, apiRequest("PUT", "/api/mux/alerts/webhook", `{"preset":"json","url":"`+dest.URL+`/h"}`))
	rec := serve(h, apiRequest("POST", "/api/mux/alerts/webhook/test", "{}"))
	if rec.Code != http.StatusBadGateway || strings.Contains(rec.Body.String(), "secret detail") || strings.Contains(rec.Body.String(), dest.URL) {
		t.Fatalf("test = %d %s", rec.Code, rec.Body)
	}
	if b := decodeBody(t, rec); b["code"] != "webhook_failed" || !strings.Contains(b["error"].(string), "HTTP 500") {
		t.Fatalf("body = %v", b)
	}
}

func TestAlertWebhookRouteGuards(t *testing.T) {
	h, _ := webhookServer(t, webhookConfigFor(t))
	view := pairDevice(t, h, "view")
	for _, c := range []struct{ method, path, body string }{
		{"GET", "/api/mux/alerts/webhook", ""},
		{"PUT", "/api/mux/alerts/webhook", slackBody},
		{"DELETE", "/api/mux/alerts/webhook", ""},
		{"POST", "/api/mux/alerts/webhook/test", "{}"},
	} {
		if rec := serve(h, asDevice(c.method, c.path, c.body, view)); rec.Code != http.StatusForbidden {
			t.Errorf("view-only %s %s = %d", c.method, c.path, rec.Code)
		}
		cross := apiRequest(c.method, c.path, c.body)
		cross.Header.Set("Sec-Fetch-Site", "cross-site")
		if rec := serve(h, cross); rec.Code != http.StatusForbidden {
			t.Errorf("cross-site %s %s = %d", c.method, c.path, rec.Code)
		}
		bridged := apiRequest(c.method, c.path, c.body)
		bridged.Header.Set(bridgeRoleHeader, "full")
		bridged = bridged.WithContext(context.WithValue(bridged.Context(), bridgeKey{}, true))
		if rec := serve(h, bridged); rec.Code != http.StatusForbidden {
			t.Errorf("machine bridge %s %s = %d", c.method, c.path, rec.Code)
		}
	}
}

func TestAlertWebhookRouteUnavailable(t *testing.T) {
	h, agent := webhookServer(t, testConfig(t))
	if agent.webhook != nil {
		t.Fatal("a webhook without a push dir")
	}
	for _, m := range []string{"GET", "PUT", "DELETE"} {
		rec := serve(h, apiRequest(m, "/api/mux/alerts/webhook", slackBody))
		if rec.Code != 503 || decodeBody(t, rec)["code"] != "alerts_unavailable" {
			t.Errorf("%s = %d %s", m, rec.Code, rec.Body)
		}
	}
	var snap Snapshot
	json.Unmarshal(serve(h, apiRequest("GET", "/api/mux/snapshot", "")).Body.Bytes(), &snap)
	if snap.Caps.AlertWebhook || snap.AlertWebhookOn {
		t.Fatalf("caps = %+v", snap.Caps)
	}
}

func TestAlertWebhookEndsWithItsDevice(t *testing.T) {
	h, agent := webhookServer(t, webhookConfigFor(t))
	full := pairDevice(t, h, "full")
	if rec := serve(h, asDevice("PUT", "/api/mux/alerts/webhook", slackBody, full)); rec.Code != 200 {
		t.Fatalf("device PUT = %d %s", rec.Code, rec.Body)
	}
	// The password flips a switch: the device still owns it.
	serve(h, apiRequest("PUT", "/api/mux/alerts/webhook", `{"preset":"slack","events":{"blocked":true,"done":"off"}}`))
	if !agent.webhook.configured() {
		t.Fatal("lost on a switch")
	}
	list := decodeBody(t, serve(h, apiRequest("GET", "/api/mux/devices", "")))
	id := list["devices"].([]any)[0].(map[string]any)["id"].(string)
	if rec := serve(h, apiRequest("DELETE", "/api/mux/devices/"+id, "")); rec.Code != http.StatusOK {
		t.Fatalf("revoke = %d %s", rec.Code, rec.Body)
	}
	if agent.webhook.configured() {
		t.Fatal("the revoked device's destination stayed")
	}
}

func TestAlertWebhookGoneAfterPasswordChange(t *testing.T) {
	cfg := webhookConfigFor(t)
	h, _ := webhookServer(t, cfg)
	serve(h, apiRequest("PUT", "/api/mux/alerts/webhook", slackBody))
	_, same := webhookServer(t, cfg)
	if !same.webhook.configured() {
		t.Fatal("lost across a restart")
	}
	cfg.Pass = "another"
	_, other := webhookServer(t, cfg)
	if other.webhook.configured() {
		t.Fatal("kept with a new password")
	}
}

func TestAlertWebhookSnapshotFields(t *testing.T) {
	h, _ := webhookServer(t, webhookConfigFor(t))
	serve(h, apiRequest("PUT", "/api/mux/alerts/webhook", slackBody))
	read := func(r *http.Request) Snapshot {
		t.Helper()
		rec := serve(h, r)
		if rec.Code != 200 {
			t.Fatalf("snapshot = %d %s", rec.Code, rec.Body)
		}
		var s Snapshot
		json.Unmarshal(rec.Body.Bytes(), &s)
		return s
	}
	if s := read(apiRequest("GET", "/api/mux/snapshot", "")); !s.Caps.AlertWebhook || !s.AlertWebhookOn {
		t.Fatalf("full: caps %v, on %v", s.Caps.AlertWebhook, s.AlertWebhookOn)
	}
	view := pairDevice(t, h, "view")
	if s := read(asDevice("GET", "/api/mux/snapshot", "", view)); s.Caps.AlertWebhook || s.AlertWebhookOn {
		t.Fatal("a view-only device sees the destination")
	}
	// The machine poll: a view client over the bridge.
	r := httptest.NewRequest("GET", "/api/mux/snapshot?peek=1", nil)
	r.Host = "localhost:7680"
	r.Header.Set(bridgeRoleHeader, "view")
	r = r.WithContext(context.WithValue(r.Context(), bridgeKey{}, true))
	if s := read(r); !s.AlertWebhookOn || s.Caps.AlertWebhook {
		t.Fatalf("bridge: on %v, caps %v", s.AlertWebhookOn, s.Caps.AlertWebhook)
	}
}
