package core

import (
	"context"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

var allRemote = RemoteAccess{LAN: true, Tailscale: "box.ts.net:8443", Cloudflare: "term.example.com", ProxyClientHeader: "X-Real-IP"}

// What turning web access off cleared is kept per target, replaced by the
// next one, dropped alone, and survives the app's other settings changing.
func TestRemoteAccessStore(t *testing.T) {
	dir := t.TempDir()
	s := NewSettingsStore(dir)
	local, wsl := NativeTarget("/opt/termote"), WSLTarget("Ubuntu")
	if _, ok := s.RemoteAccess(local); ok {
		t.Fatal("remembered out of nothing")
	}
	if err := s.KeepRemoteAccess(local, allRemote); err != nil {
		t.Fatal(err)
	}
	if err := s.KeepRemoteAccess(wsl, RemoteAccess{Tailscale: "wsl.ts.net"}); err != nil {
		t.Fatal(err)
	}
	if err := s.SetZoom(1.25); err != nil {
		t.Fatal(err)
	}
	// Another start of the app reads the same.
	s = NewSettingsStore(dir)
	if r, ok := s.RemoteAccess(local); !ok || r != allRemote {
		t.Fatalf("local: %+v %v", r, ok)
	}
	if r, ok := s.RemoteAccess(wsl); !ok || r != (RemoteAccess{Tailscale: "wsl.ts.net"}) {
		t.Fatalf("wsl: %+v %v", r, ok)
	}
	if err := s.KeepRemoteAccess(local, RemoteAccess{LAN: true}); err != nil {
		t.Fatal(err)
	}
	if r, _ := s.RemoteAccess(local); r != (RemoteAccess{LAN: true}) {
		t.Fatalf("not replaced: %+v", r)
	}
	if err := s.ForgetRemoteAccess(local); err != nil {
		t.Fatal(err)
	}
	if _, ok := s.RemoteAccess(local); ok {
		t.Fatal("not dropped")
	}
	if _, ok := s.RemoteAccess(wsl); !ok {
		t.Fatal("dropped another target's")
	}
}

// A hand-edited file gives nothing the app would not send, and does not
// lose the other settings.
func TestRemoteAccessValidated(t *testing.T) {
	for name, v := range map[string]string{
		"flag as host":    `{"local":{"lan":true,"tailscale":"--no-auth"}}`,
		"url":             `{"local":{"cloudflare":"https://x.example.com"}}`,
		"new line":        `{"local":{"tailscale":"box.ts.net\nTurn on"}}`,
		"port":            `{"local":{"tailscale":"box.ts.net:99999"}}`,
		"header":          `{"local":{"proxyClientHeader":"X Real"}}`,
		"empty":           `{"local":{}}`,
		"null":            `{"local":null}`,
		"not an object":   `"x"`,
		"entry of a list": `{"local":["lan"]}`,
	} {
		dir := t.TempDir()
		b := `{"remoteAccess":` + v + `,"target":"local","locale":"vi"}`
		if err := os.WriteFile(filepath.Join(dir, "settings.json"), []byte(b), 0o600); err != nil {
			t.Fatal(err)
		}
		if r, ok := NewSettingsStore(dir).RemoteAccess(optTarget); ok || r != (RemoteAccess{}) {
			t.Errorf("%s: %+v", name, r)
		}
		if SavedLocale(dir) != "vi" {
			t.Errorf("%s: the other settings were lost", name)
		}
	}
}

// The app's settings route neither sets nor shows them to the page.
func TestRemoteAccessNotThePages(t *testing.T) {
	store, _, call := appSettingsProxy(t, "linux", true)
	body := `{"closeToBackground":true,"remoteAccess":{"local":{"lan":true}}}`
	call(http.MethodPost, body, withToken())
	if _, ok := store.RemoteAccess(optTarget); ok {
		t.Fatal("the page set it")
	}
	if err := store.KeepRemoteAccess(optTarget, allRemote); err != nil {
		t.Fatal(err)
	}
	if _, _, out := call(http.MethodGet, "", withToken()); out["remoteAccess"] != nil {
		t.Fatalf("the page reads it: %v", out)
	}
}

// Opening as before turns on only what was cleared, and never trusts the
// network, which turning LAN on in Settings does.
func TestRemoteAccessChange(t *testing.T) {
	cur := newFakeOptions().saved
	cur.Web, cur.SupportsTrustNetwork = false, true
	for _, c := range []struct {
		r    RemoteAccess
		want []string
	}{
		{allRemote, []string{"--web=true", "--lan=true", "--tailscale=box.ts.net:8443", "--cloudflare=term.example.com", "--proxy-client-header=X-Real-IP"}},
		{RemoteAccess{LAN: true}, []string{"--web=true", "--lan=true"}},
		{RemoteAccess{Tailscale: "box.ts.net"}, []string{"--web=true", "--tailscale=box.ts.net"}},
	} {
		if got := c.r.Change().Flags(cur); !slices.Equal(got, c.want) {
			t.Errorf("%+v: %q", c.r, got)
		}
	}
	// It is what WebOffChange cleared, all of it.
	on := applyFlags(cur, allRemote.Change().Flags(cur))
	off, _ := WebOffChange(on)
	if got := applyFlags(on, off.Flags(on)); RemoteAccessOf(got) != (RemoteAccess{}) || RemoteAccessOf(on) != allRemote {
		t.Fatalf("on %+v, off %+v", on, got)
	}
}

// The question lists what opens again, the port (moved or not) and what
// else the change does, in both languages.
func TestWebRestoreText(t *testing.T) {
	next := StartOptionsInfo{Port: 7680, Web: true, Mux: "tmux", LAN: true, Tailscale: "box.ts.net"}
	s := ServerStatus{Port: 7680}
	text := WebRestoreText("en", s, StartPreview{Next: next}, false)
	for _, want := range []string{"• LAN (other devices on your network)", "• Tailscale: box.ts.net", "port 7680"} {
		if !strings.Contains(text, want) {
			t.Errorf("lacks %q:\n%s", want, text)
		}
	}
	for _, not := range []string{"tunnel", "in use", "⚠", "trust", "Yes opens", "%!"} {
		if strings.Contains(text, not) {
			t.Errorf("has %q:\n%s", not, text)
		}
	}
	next.Cloudflare, next.SupportsTrustNetwork, next.NoAuth, next.DevicesWillSignOut = "t.example.com", true, true, true
	next.Port, next.PortMoved, next.PreviousPort, next.Warnings = 17680, true, 7680, []string{"careful"}
	for lang, wants := range map[string][]string{
		"en": {"Port 7680 is in use", "port 17680 instead", "without sign-in", "has to pair again", "does not trust the network",
			"start the tunnel", "Termote says: careful", "Yes opens them again"},
		"vi": {"đang dùng cổng 7680", "cổng 17680 thay thế", "không cần đăng nhập", "phải ghép cặp lại", "không tự tin cậy mạng",
			"chạy lại cả tunnel", "Termote báo: careful", "Chọn Yes"},
	} {
		text := WebRestoreText(lang, s, StartPreview{Next: next}, true)
		for _, want := range wants {
			if !strings.Contains(text, want) {
				t.Errorf("%s lacks %q:\n%s", lang, want, text)
			}
		}
		if strings.Contains(text, "%!") {
			t.Errorf("%s: %s", lang, text)
		}
	}
	refused := WebRestoreRefusedText("en", errors.New("port 7680 is in use"), s, StartOptionsInfo{})
	if !strings.Contains(refused, "as before: port 7680 is in use") || !strings.Contains(refused, "Turn web access on?") {
		t.Errorf("refused:\n%s", refused)
	}
}

// Off, then on as before: the options come back through one checked change;
// a server that does not come back leaves web access off.
func TestRemoteAccessRestoreFlow(t *testing.T) {
	ctx := context.Background()
	for _, neverUp := range []bool{false, true} {
		f := newFakeOptions()
		f.saved.Web, f.saved.SupportsTrustNetwork = false, true
		s := newTestOptions(f)
		p, err := s.Preview(ctx, optTarget, allRemote.Change())
		if err != nil {
			t.Fatal(err)
		}
		f.neverUp = neverUp
		done, err := s.Apply(ctx, optTarget, p, func(StartPreview) bool { return true })
		want := allRemote
		if neverUp {
			want = RemoteAccess{}
		}
		if (err != nil) != neverUp || !done.Applied || f.saved.Web == neverUp || RemoteAccessOf(f.saved) != want {
			t.Fatalf("neverUp %v: %+v %v %+v", neverUp, done, err, f.saved)
		}
		if strings.Contains(strings.Join(f.calls, "|"), "trust-network") {
			t.Fatalf("trusted: %q", f.calls)
		}
	}
}

// The question in Settings says what only opening as before does apart from
// what the user's change does either way, each once, in both languages.
func TestStartRestoreText(t *testing.T) {
	cur := StartOptionsInfo{Port: 7680, Mux: "tmux", NoAuth: true, HasService: true, SupportsTrustNetwork: true}
	next := cur
	next.Web, next.Port, next.PreviousPort, next.PortMoved, next.Warnings = true, 17680, 7680, true, []string{"both"}
	as := next
	as.LAN, as.Tailscale, as.Cloudflare, as.ProxyClientHeader = true, "box.ts.net", "t.example.com", "X-Real-IP"
	as.Warnings = []string{"both", "only then"}
	p := StartPreview{Current: cur, Next: next, Fresh: true}
	before := StartPreview{Current: cur, Next: as, Fresh: true}
	for lang, c := range map[string]struct {
		either       string
		only, always []string
	}{
		"en": {"\n\nEither way:\n\n",
			[]string{"⚠ Every device on your network", "https://box.ts.net", "https://t.example.com", "address from X-Real-IP", "Termote says: only then", "does not trust the network", "start the tunnel"},
			[]string{"⚠ The web port opens without sign-in", "Port 7680 is in use", "A new password is set", "Termote says: both", "Termote on Local restarts"}},
		"vi": {"\n\nDù chọn cách nào:\n\n",
			[]string{"⚠ Mọi thiết bị trong mạng", "https://box.ts.net", "https://t.example.com", "từ X-Real-IP", "Termote báo: only then", "không tự tin cậy mạng", "chạy lại cả tunnel"},
			[]string{"⚠ Cổng web mở mà không cần đăng nhập", "đang dùng cổng 7680", "mật khẩu ngẫu nhiên mới", "Termote báo: both", "Termote trên Local sẽ khởi động lại"}},
	} {
		text := StartRestoreText(lang, "Local", p, before, false)
		first, second, ok := strings.Cut(text, c.either)
		if !ok || strings.Contains(text, "%!") || strings.Contains(text, "Yes") {
			t.Fatalf("%s:\n%s", lang, text)
		}
		for _, want := range c.only {
			if !strings.Contains(first, want) || strings.Contains(second, want) {
				t.Errorf("%s: %q is not said of as before alone:\n%s", lang, want, text)
			}
		}
		for _, want := range c.always {
			if strings.Contains(first, want) || strings.Count(second, want) != 1 {
				t.Errorf("%s: %q is not said once of either way:\n%s", lang, want, text)
			}
		}
		if !strings.Contains(StartRestoreText(lang, "Local", p, before, true), "Yes") {
			t.Errorf("%s: no yes or no", lang)
		}
	}
}
