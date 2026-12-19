package main

import (
	"bytes"
	"context"
	"errors"
	"log"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/lamngockhuong/termote/desktop/internal/core"
)

// connectHarness replaces the link's check, the WSL probe and the main
// window's navigation: urls gets each URL the main window was sent to.
type connectHarness struct {
	*testDesktop
	mu   sync.Mutex
	urls []string
}

func newConnectHarness(t *testing.T, check func(context.Context, *core.Backend) (string, error)) *connectHarness {
	t.Helper()
	h := &connectHarness{testDesktop: newTestDesktop(t)}
	origCheck, origProbe, origURL := linkCheck, probeWSL, setMainURL
	t.Cleanup(func() { linkCheck, probeWSL, setMainURL = origCheck, origProbe, origURL })
	linkCheck = check
	probeWSL = func(context.Context, string) error { return errors.New("no WSL in tests") }
	setMainURL = func(_ *desktop, url string) {
		h.mu.Lock()
		defer h.mu.Unlock()
		h.urls = append(h.urls, url)
	}
	return h
}

func (h *connectHarness) sent() []string {
	h.mu.Lock()
	defer h.mu.Unlock()
	return append([]string(nil), h.urls...)
}

// The target changed while the old one's check waited: its result neither
// writes the offline state nor sends the window anywhere.
func TestRefreshOfATargetLeftBehindChangesNothing(t *testing.T) {
	old := &core.Backend{Target: core.WSLTarget("Ubuntu")}
	release := make(chan struct{})
	h := newConnectHarness(t, func(_ context.Context, b *core.Backend) (string, error) {
		if b == old {
			<-release
		}
		return "", &core.LinkError{NotRunning: true, Message: "the Termote server is not running here"}
	})
	d := h.desktop
	d.backend = old
	b, seq := d.beginConnect()
	done := make(chan bool, 1)
	go func() { done <- d.refresh(b, seq) }()

	cur := &core.Backend{Target: core.NativeTarget("")}
	d.mu.Lock()
	d.backend, d.offline = cur, core.OfflineInfo{Target: cur.Target.Label}
	d.mu.Unlock()
	d.connect.Begin(cur.Target.ID, false)
	close(release)

	select {
	case reached := <-done:
		if reached {
			t.Fatal("reported reached")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("refresh did not end")
	}
	if urls := h.sent(); len(urls) != 0 {
		t.Fatalf("navigated: %q", urls)
	}
	if info := d.offlineInfo(); info.Target != cur.Target.Label {
		t.Fatalf("offline state of the old target: %+v", info)
	}
	if c := d.connect.Snapshot(); c.TargetID != core.LocalTarget || c.Step() != core.ConnectWaiting {
		t.Fatalf("connection state of the old target: %+v", c)
	}
}

// A WSL target's probe marks WSL up before the link greets.
func TestCheckRecordsWSLBeforeTheLink(t *testing.T) {
	linked := make(chan struct{})
	h := newConnectHarness(t, func(context.Context, *core.Backend) (string, error) {
		<-linked
		return "2.50.0", nil
	})
	probed := make(chan struct{})
	probeWSL = func(_ context.Context, distro string) error {
		if distro != "Ubuntu" {
			return errors.New("distro")
		}
		close(probed)
		return nil
	}
	d := h.desktop
	d.backend = &core.Backend{Target: core.WSLTarget("Ubuntu")}
	b, seq := d.beginConnect()
	done := make(chan error, 1)
	go func() { done <- d.check(context.Background(), b, seq) }()
	<-probed
	deadline := time.Now().Add(5 * time.Second)
	for d.connect.Snapshot().Step() != core.ConnectWSL {
		if time.Now().After(deadline) {
			t.Fatalf("no WSL step: %+v", d.connect.Snapshot())
		}
		time.Sleep(5 * time.Millisecond)
	}
	close(linked)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if c := d.connect.Snapshot(); c.Step() != core.ConnectLink || c.Version != "2.50.0" {
		t.Fatalf("%+v", c)
	}
	if !d.offlineInfo().Reached {
		t.Fatal("not reached")
	}
}

// The startup lines never carry the target's label or what the CLI wrote
// to stderr.
func TestCheckLogsNoLabelOrStderr(t *testing.T) {
	keepLog(t)
	var buf bytes.Buffer
	log.SetOutput(&buf)
	h := newConnectHarness(t, func(context.Context, *core.Backend) (string, error) {
		return "", &core.LinkError{NotRunning: true, Message: "STDERR-MARK the Termote server is not running here"}
	})
	d := h.desktop
	target := core.WSLTarget("LABEL-MARK")
	d.backend = &core.Backend{Target: target}
	d.connect = core.NewConnectState()
	b, seq := d.beginConnect()
	if err := d.check(context.Background(), b, seq); err == nil {
		t.Fatal("no error")
	}
	out := buf.String()
	if !strings.Contains(out, "startup: step=waiting") || !strings.Contains(out, "startup: step=failed") ||
		!strings.Contains(out, "fail=not_running") {
		t.Fatalf("lines %q", out)
	}
	if strings.Contains(out, "STDERR-MARK") || strings.Contains(out, "LABEL-MARK") {
		t.Fatalf("label or stderr in the log: %q", out)
	}
}
