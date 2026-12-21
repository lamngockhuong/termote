package core

import (
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestConnectPageSteps(t *testing.T) {
	wsl := WSLTarget("Ubuntu")
	at := time.Unix(1000, 0)
	for _, tc := range []struct {
		name string
		info ConnectInfo
		want []string
		over bool
	}{
		{name: "nothing yet", info: ConnectInfo{TargetID: wsl.ID, WSL: true},
			want: []string{`class="running"`, "WSL", "Ubuntu", "Starting…", "Termote server", "Waiting"}},
		{name: "WSL up", info: ConnectInfo{TargetID: wsl.ID, WSL: true, WSLAt: at},
			want: []string{"Ready", "Connecting…"}},
		{name: "linked", info: ConnectInfo{TargetID: wsl.ID, WSL: true, WSLAt: at, LinkAt: at, Version: "2.50.0"},
			want: []string{"v2.50.0", "Running"}},
		{name: "health", info: ConnectInfo{TargetID: wsl.ID, WSL: true, WSLAt: at, LinkAt: at, HealthAt: at, Backend: "tmux", Health: "ok"},
			want: []string{"tmux", "Ready"}},
		{name: "done without health", info: ConnectInfo{TargetID: wsl.ID, WSL: true, WSLAt: at, LinkAt: at, DoneAt: at},
			want: []string{"Terminals", "Ready", "Open Termote"}, over: true},
		{name: "done", info: ConnectInfo{TargetID: wsl.ID, WSL: true, WSLAt: at, LinkAt: at, HealthAt: at, DoneAt: at, Backend: "herdr"},
			want: []string{"herdr", `href="/desktop/retry"`, "Open Termote"}, over: true},
		{name: "failed", info: ConnectInfo{TargetID: wsl.ID, WSL: true, FailedAt: at, Fail: FailTimeout},
			want: []string{`class="failed"`, "Failed", "Open Termote"}, over: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			page := connectPage("en", tc.info, wsl)
			for _, w := range tc.want {
				if !strings.Contains(page, w) {
					t.Errorf("no %q in %s", w, page)
				}
			}
			// It never goes on to "/" by itself: only to itself, while not over.
			refresh := strings.Contains(page, `http-equiv="refresh" content="1;url=/desktop/starting"`)
			if refresh == tc.over || strings.Contains(page, "url=/\"") || strings.Contains(page, "<script") {
				t.Errorf("refresh %v over %v: %s", refresh, tc.over, page)
			}
		})
	}
}

func TestConnectPageOfAnotherTargetIsWaiting(t *testing.T) {
	local := NativeTarget("")
	at := time.Unix(1000, 0)
	page := connectPage("en", ConnectInfo{TargetID: "wsl:Ubuntu", WSL: true, FailedAt: at, Fail: FailOther}, local)
	if strings.Contains(page, "Failed") || strings.Contains(page, "WSL") || strings.Contains(page, "Open Termote") {
		t.Fatalf("%s", page)
	}
	if !strings.Contains(page, "Connecting…") {
		t.Fatalf("%s", page)
	}
	// No connection yet at all: waiting too, never failed.
	if page := connectPage("en", ConnectInfo{}, local); strings.Contains(page, "Failed") {
		t.Fatalf("%s", page)
	}
}

func TestConnectPageEscapes(t *testing.T) {
	evil := `<meta http-equiv="refresh" content="0;url=https://x">`
	tg := Target{ID: "wsl:" + evil, Label: evil, Distro: evil}
	page := connectPage("vi", ConnectInfo{TargetID: tg.ID, WSL: true}, tg)
	if strings.Contains(page, evil) || strings.Contains(page, `content="0;url=https://x"`) {
		t.Fatalf("not escaped: %s", page)
	}
	if !strings.Contains(page, "Đang khởi động Termote…") {
		t.Fatalf("not in Vietnamese: %s", page)
	}
}

func TestServeStarting(t *testing.T) {
	p, h := newTestProxy(t, nil)
	tg := WSLTarget("Ubuntu")
	p.Connect = func() (ConnectInfo, Target) { return ConnectInfo{TargetID: tg.ID, WSL: true}, tg }
	key := "k"
	p.serverKey.Store(&key)
	p.installKey.Store(&key)
	w := do(h, http.MethodGet, ConnectPath, nil, nil)
	if w.Code != http.StatusOK || w.Header().Get("Content-Security-Policy") != pagePolicy || !strings.Contains(w.Body.String(), "Ubuntu") {
		t.Fatalf("%d %v %s", w.Code, w.Header(), w.Body.String())
	}
	// It uses up the offline page's one-time keys.
	if p.serverKey.Load() != nil || p.installKey.Load() != nil {
		t.Fatal("keys kept")
	}
	if w := do(h, http.MethodHead, ConnectPath, nil, nil); w.Code != http.StatusOK {
		t.Fatalf("HEAD %d", w.Code)
	}
	if w := do(h, http.MethodPost, ConnectPath, nil, nil); w.Code != http.StatusMethodNotAllowed {
		t.Fatalf("POST %d", w.Code)
	}
	// Without the app's state: a page waiting, never an error.
	p.Connect = nil
	if w := do(h, http.MethodGet, ConnectPath, nil, nil); w.Code != http.StatusOK || strings.Contains(w.Body.String(), "Failed") {
		t.Fatalf("%d %s", w.Code, w.Body.String())
	}
}
