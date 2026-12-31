package core

import (
	"context"
	"testing"
	"time"
)

// A server whose terminal backend is stopped answers "degraded" until a page
// asks for its panes, and the app opens that page only once the start ended:
// waiting for "ok" would wait for itself. So degraded counts as started.
func TestServerControlDegradedIsStarted(t *testing.T) {
	setWindows(t, false)
	ctx := context.Background()
	tg := NativeTarget("/opt/termote")
	for _, action := range []string{ActionStart, ActionRestart} {
		f := &fakeServerCLI{supervisor: "systemd", configured: true, upStatus: "degraded"}
		s := newTestControl(f, UserPath{Full: true})
		if _, err := s.Do(ctx, tg, action); err != nil {
			t.Errorf("%s with the backend stopped: %v", action, err)
		}
	}
	f := &fakeServerCLI{upStatus: "degraded"}
	if _, err := newTestControl(f, UserPath{Full: true}).DoStart(ctx, tg, "hc"); err != nil {
		t.Errorf("first start with hc stopped: %v", err)
	}
}

// The start options and the web toggle wait the same way.
func TestDegradedServerAnswers(t *testing.T) {
	run := func(context.Context, []string) ([]byte, error) {
		return []byte(`{"running":true,"status":"degraded","web":true,"port":7680,"backend":"hc"}`), nil
	}
	tg := NativeTarget("/opt/termote")
	o := &StartOptions{Run: run, Wait: 20 * time.Millisecond, Poll: time.Millisecond}
	if !o.waitFor(context.Background(), tg, StartOptionsInfo{Web: true, Port: 7680}, true) {
		t.Error("start options: a degraded server taken as one that did not come back")
	}
	w := NewWebToggle(tg)
	w.Run, w.Wait, w.Poll = run, 20*time.Millisecond, time.Millisecond
	if !w.waitFor(context.Background(), true) {
		t.Error("web toggle: a degraded server taken as one that did not come back")
	}
	for _, status := range []string{"not running", "unauthorized", "untrusted listener", ""} {
		if (ServerStatus{Running: true, Status: status}).answers() {
			t.Errorf("status %q counts as answering", status)
		}
	}
	if (ServerStatus{Status: "degraded"}).answers() {
		t.Error("a server that does not run counts as answering")
	}
}
