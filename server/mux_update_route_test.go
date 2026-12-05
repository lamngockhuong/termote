package main

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
)

// withMuxUpdater gives every backend the server builds u as its updater.
func withMuxUpdater(t *testing.T, u *muxUpdater) {
	t.Helper()
	saved := muxUpdaterFor
	t.Cleanup(func() { muxUpdaterFor = saved })
	muxUpdaterFor = func(Mux) *muxUpdater { return u }
}

// The herdr-core installer's update, as the fake reads it: a button for
// 0.1.23 while the manifest says so.
func hcButtonUpdater(t *testing.T) *muxFakeUpdater {
	t.Helper()
	f := newMuxFakeUpdater(t, "hc", muxTestEnv{goos: "linux", home: "/h"}, "/h/.local/bin/herdr-core", "hc 0.1.21")
	f.urls[muxHcManifestURL] = `{"version":"0.1.23","generation":1}`
	return f
}

// A same-site GET of a full client; never cached, never cross-site, never
// for a view-only device; the caps say so to a full client only.
func TestMuxUpdateRoute(t *testing.T) {
	f := hcButtonUpdater(t)
	withMuxUpdater(t, f.muxUpdater)
	h := tasksHandler(t, newTaskFake(t, t.TempDir()))

	rec := serve(h, apiRequest("GET", "/api/mux/mux-update", ""))
	body := decodeBody(t, rec)
	if rec.Code != 200 || body["backend"] != "hc" || body["kind"] != muxKindHcSelf || body["action"] != muxActionButton ||
		body["version"] != "0.1.21" || body["latest"] != "0.1.23" || body["newer"] != true ||
		body["command"] != "/h/.local/bin/herdr-core update --version 0.1.23 --json" {
		t.Fatalf("= %d %v", rec.Code, body)
	}
	if !strings.Contains(rec.Header().Get("Cache-Control"), "no-store") {
		t.Errorf("Cache-Control = %q", rec.Header().Get("Cache-Control"))
	}
	// The route reads the cache: a page cannot make the server ask more.
	serve(h, apiRequest("GET", "/api/mux/mux-update?fresh=1", ""))
	if f.got[muxHcManifestURL] != 1 {
		t.Errorf("manifest read %d times", f.got[muxHcManifestURL])
	}

	if rec := serve(h, apiRequest("POST", "/api/mux/mux-update", "{}")); rec.Code != http.StatusMethodNotAllowed {
		t.Errorf("POST = %d", rec.Code)
	}
	cross := apiRequest("GET", "/api/mux/mux-update", "")
	cross.Header.Set("Sec-Fetch-Site", "cross-site")
	if rec := serve(h, cross); rec.Code != http.StatusForbidden {
		t.Errorf("cross-site = %d", rec.Code)
	}
	view := apiRequest("GET", "/api/mux/mux-update", "")
	view.Header.Set(viewDeviceHeader, "d1")
	if rec := serve(h, view); rec.Code != http.StatusForbidden || decodeBody(t, rec)["code"] != "view_only" {
		t.Errorf("view-only = %d", rec.Code)
	}

	if snap := serve(h, apiRequest("GET", "/api/mux/snapshot", "")).Body.String(); !strings.Contains(snap, `"muxUpdate":true`) {
		t.Errorf("full caps: %s", snap)
	}
	snapView := apiRequest("GET", "/api/mux/snapshot", "")
	snapView.Header.Set(viewDeviceHeader, "d1")
	if snap := serve(h, snapView).Body.String(); strings.Contains(snap, `"muxUpdate"`) {
		t.Errorf("view caps: %s", snap)
	}
}

// A backend without an updater has no route and no cap.
func TestMuxUpdateRouteNone(t *testing.T) {
	withMuxUpdater(t, nil)
	h := tasksHandler(t, newTaskFake(t, t.TempDir()))
	if rec := serve(h, apiRequest("GET", "/api/mux/mux-update", "")); rec.Code != http.StatusNotFound {
		t.Errorf("= %d", rec.Code)
	}
	if snap := serve(h, apiRequest("GET", "/api/mux/snapshot", "")).Body.String(); strings.Contains(snap, `"muxUpdate"`) {
		t.Errorf("caps: %s", snap)
	}
	fx := newTaskFixture(t)
	if code, body := fx.run(t, map[string]any{"kind": "termote", "name": "mux-update", "root": ""}); code != http.StatusConflict || body["code"] != "update_unsupported" {
		t.Errorf("run = %d %v", code, body)
	}
}

// Requests wait for the evaluation in progress, one at a time.
func TestMuxUpdateRouteOneAtATime(t *testing.T) {
	f := hcButtonUpdater(t)
	var in, most atomic.Int32
	f.output = func(context.Context, string, ...string) ([]byte, error) {
		n := in.Add(1)
		defer in.Add(-1)
		for {
			m := most.Load()
			if n <= m || most.CompareAndSwap(m, n) {
				break
			}
		}
		return []byte("hc 0.1.21"), nil
	}
	rt := &muxUpdateRoute{u: f.muxUpdater}
	done := make(chan struct{})
	for range 8 {
		go func() {
			serve(http.HandlerFunc(rt.handle), apiRequest("GET", "/api/mux/mux-update", ""))
			done <- struct{}{}
		}()
	}
	for range 8 {
		<-done
	}
	if most.Load() != 1 {
		t.Errorf("%d evaluations at once", most.Load())
	}
}

// The backend's update is the mux-update task: its line built by the
// server from a fresh read, in a tab of its own; Termote's update and it
// share one run, so neither starts beside the other.
func TestTaskRunMuxUpdate(t *testing.T) {
	f := hcButtonUpdater(t)
	withMuxUpdater(t, f.muxUpdater)
	fx := newTaskFixture(t)
	saved, savedDir := serverUpdateSteps, updateTabDir
	t.Cleanup(func() { serverUpdateSteps, updateTabDir = saved, savedDir })
	updateTabDir = func() (string, error) { return fx.root, nil }
	serverUpdateSteps = [][]string{{"/data/current/bin/termote", "update"}}

	code, body := fx.run(t, map[string]any{"kind": "termote", "name": "mux-update", "root": ""})
	if code != 200 || body["tabId"] != "t1" {
		t.Fatalf("run = %d %v", code, body)
	}
	nonce, runID := body["nonce"].(string), body["runId"].(string)
	want := buildTaskLine(shellPOSIX, "'/h/.local/bin/herdr-core' 'update' '--version' '0.1.23' '--json'", nonce)
	if typed := fx.m.typedLines(); len(typed) != 1 || typed[0] != "%1 "+want {
		t.Fatalf("typed %q", typed)
	}
	if fx.m.tabNames[0] != "task:termote:mux-update" {
		t.Errorf("tab name = %q", fx.m.tabNames[0])
	}
	if f.got[muxHcManifestURL] != 1 {
		t.Errorf("the run read the manifest %d times", f.got[muxHcManifestURL])
	}
	// Termote's update waits for the backend's, and the backend's for
	// itself.
	for _, name := range []string{"update", "mux-update"} {
		code, body = fx.run(t, map[string]any{"kind": "termote", "name": name, "root": "", "newTab": true})
		if code != http.StatusConflict || body["code"] != "task_running" || body["runId"] != runID {
			t.Fatalf("%s beside it = %d %v", name, code, body)
		}
	}
	// Once it ended (a run checks its last run afresh), Termote's update
	// runs, in a tab of its own name; the backend's then waits for it.
	fx.m.finish("%1", nonce, "0")
	code, body = fx.run(t, map[string]any{"kind": "termote", "name": "update", "root": ""})
	if code != 200 || body["reused"] != false || body["tabId"] == "t1" || fx.m.tabNames[len(fx.m.tabNames)-1] != "task:termote:update" {
		t.Fatalf("update = %d %v, tabs %q", code, body, fx.m.tabNames)
	}
	updateID := body["runId"].(string)
	code, body = fx.run(t, map[string]any{"kind": "termote", "name": "mux-update", "root": ""})
	if code != http.StatusConflict || body["code"] != "task_running" || body["runId"] != updateID {
		t.Fatalf("mux-update beside update = %d %v", code, body)
	}
}

// No button now (current, a manifest of another generation, a control
// character in a path): 409 update_unsupported, nothing typed.
func TestTaskRunMuxUpdateRefused(t *testing.T) {
	f := hcButtonUpdater(t)
	withMuxUpdater(t, f.muxUpdater)
	fx := newTaskFixture(t)
	savedDir := updateTabDir
	t.Cleanup(func() { updateTabDir = savedDir })
	updateTabDir = func() (string, error) { return fx.root, nil }
	for _, set := range []func(){
		func() { f.urls[muxHcManifestURL] = `{"version":"0.1.21","generation":1}` },
		func() { f.urls[muxHcManifestURL] = `{"version":"0.2.0","generation":2}` },
		func() { f.errs[muxHcManifestURL] = errors.New("offline") },
		func() {
			delete(f.errs, muxHcManifestURL)
			f.urls[muxHcManifestURL] = `{"version":"0.1.23","generation":1}`
			f.resolve = func() (string, error) { return "/h/a\x1bb/herdr-core", nil }
			f.env.getenv = func(k string) string {
				if k == "HC_INSTALL_DIR" {
					return "/h/a\x1bb"
				}
				return ""
			}
		},
	} {
		set()
		if code, body := fx.run(t, map[string]any{"kind": "termote", "name": "mux-update", "root": ""}); code != http.StatusConflict || body["code"] != "update_unsupported" {
			t.Errorf("= %d %v", code, body)
		}
	}
	if len(fx.m.typedLines()) != 0 || fx.m.tabs != 0 {
		t.Fatalf("typed %q, %d tabs", fx.m.typedLines(), fx.m.tabs)
	}
}

// A stepper that gives an empty step is refused as well.
func TestTaskResolveEmptyStep(t *testing.T) {
	ta := &tasksAPI{muxUpdate: stepperFunc(func(context.Context) [][]string { return [][]string{{}} })}
	if _, err := ta.resolve(context.Background(), taskRunRequest{Kind: taskKindTermote, Name: taskNameMuxUpdate}, ""); !errors.Is(err, errUpdateUnsupported) {
		t.Errorf("= %v", err)
	}
}

// A run evaluates under its own bound, not its request's: an expired
// request still gets its line.
func TestTaskResolveMuxUpdateOwnBound(t *testing.T) {
	ta := &tasksAPI{muxUpdate: stepperFunc(func(ctx context.Context) [][]string {
		if ctx.Err() != nil {
			return nil
		}
		return [][]string{{"/h/.local/bin/herdr", "update"}}
	})}
	ctx, cancel := context.WithTimeout(context.Background(), -1)
	defer cancel()
	if _, err := ta.resolve(ctx, taskRunRequest{Kind: taskKindTermote, Name: taskNameMuxUpdate}, ""); err != nil {
		t.Errorf("= %v", err)
	}
}

type stepperFunc func(context.Context) [][]string

func (f stepperFunc) steps(ctx context.Context) [][]string { return f(ctx) }
