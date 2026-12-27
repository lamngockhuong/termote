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

var allRemote = RemoteAccess{LAN: true, RemoteNames: RemoteNames{Tailscale: "box.ts.net:8443", Cloudflare: "term.example.com", ProxyClientHeader: "X-Real-IP"}}

// webOff is a change that turned web access off with r on.
func webOff(r RemoteAccess) StartPreview {
	return StartPreview{Current: StartOptionsInfo{Web: true, LAN: r.LAN, Tailscale: r.Tailscale, Cloudflare: r.Cloudflare, ProxyClientHeader: r.ProxyClientHeader}}
}

// What was on when web access went off and the last names are kept per
// target, apart, and survive the app's other settings changing.
func TestRemoteAccessStore(t *testing.T) {
	dir := t.TempDir()
	s := NewSettingsStore(dir)
	local, wsl := NativeTarget("/opt/termote"), WSLTarget("Ubuntu")
	if _, ok := s.WebOffAccess(local); ok || s.LastNames(local) != (RemoteNames{}) {
		t.Fatal("remembered out of nothing")
	}
	keep := func(tg Target, p StartPreview) {
		t.Helper()
		if err := s.KeepRemoteAccess(tg, p); err != nil {
			t.Fatal(err)
		}
	}
	check := func(what string, tg Target, off RemoteAccess, names RemoteNames) {
		t.Helper()
		if r, ok := s.WebOffAccess(tg); r != off || ok != (off != RemoteAccess{}) || s.LastNames(tg) != names {
			t.Fatalf("%s: %+v %v, names %+v", what, r, ok, s.LastNames(tg))
		}
	}
	keep(local, webOff(allRemote))
	ubuntu := RemoteAccess{RemoteNames: RemoteNames{Tailscale: "wsl.ts.net"}}
	keep(wsl, webOff(ubuntu))
	if err := s.SetZoom(1.25); err != nil {
		t.Fatal(err)
	}
	// Another start of the app reads the same.
	s = NewSettingsStore(dir)
	check("off", local, allRemote, allRemote.RemoteNames)
	check("wsl", wsl, ubuntu, ubuntu.RemoteNames)
	// Another option changed with web access off: nothing else does.
	keep(local, StartPreview{})
	check("still off", local, allRemote, allRemote.RemoteNames)
	// On again with one other name: the names not used stay.
	names := allRemote.RemoteNames
	names.Tailscale = "new.ts.net"
	keep(local, StartPreview{Next: StartOptionsInfo{Web: true, Tailscale: names.Tailscale}})
	check("on", local, RemoteAccess{}, names)
	// One switch off alone, then web access with LAN only.
	keep(local, StartPreview{Current: StartOptionsInfo{Web: true, Tailscale: names.Tailscale}, Next: StartOptionsInfo{Web: true}})
	check("one off", local, RemoteAccess{}, names)
	keep(local, webOff(RemoteAccess{LAN: true}))
	check("off with LAN", local, RemoteAccess{LAN: true}, names)
	if err := s.ForgetWebOff(local); err != nil {
		t.Fatal(err)
	}
	check("forgotten", local, RemoteAccess{}, names)
	check("wsl kept", wsl, ubuntu, ubuntu.RemoteNames)
}

// A hand-edited file, or one of a build before this shape, gives nothing the
// app would not send, and does not lose the other settings; a bad name does
// not take the good ones with it.
func TestRemoteAccessValidated(t *testing.T) {
	for name, c := range map[string]struct {
		file  string
		names RemoteNames
	}{
		"flag as host":  {`{"local":{"webOff":{"lan":true,"tailscale":"--no-auth"},"lastNames":{"tailscale":"--no-auth","cloudflare":"t.example.com"}}}`, RemoteNames{Cloudflare: "t.example.com"}},
		"url":           {`{"local":{"webOff":{"cloudflare":"https://x.example.com"},"lastNames":{"cloudflare":"https://x.example.com"}}}`, RemoteNames{}},
		"new line":      {`{"local":{"webOff":{"tailscale":"box.ts.net\nTurn on"},"lastNames":{"tailscale":"box.ts.net\nx"}}}`, RemoteNames{}},
		"port":          {`{"local":{"webOff":{"tailscale":"box.ts.net:99999"},"lastNames":{"tailscale":"box.ts.net:99999"}}}`, RemoteNames{}},
		"header":        {`{"local":{"webOff":{"proxyClientHeader":"X Real"},"lastNames":{"proxyClientHeader":"X Real","tailscale":"a.net"}}}`, RemoteNames{Tailscale: "a.net"}},
		"earlier shape": {`{"local":{"lan":true,"tailscale":"box.ts.net"}}`, RemoteNames{}},
		"empty":         {`{"local":{}}`, RemoteNames{}},
		"null":          {`{"local":null}`, RemoteNames{}},
		"wrong types":   {`{"local":{"webOff":["lan"],"lastNames":7}}`, RemoteNames{}},
		"not an object": {`"x"`, RemoteNames{}},
		"a list":        {`{"local":["lan"]}`, RemoteNames{}},
	} {
		dir := t.TempDir()
		b := `{"remoteAccess":` + c.file + `,"target":"local","locale":"vi"}`
		if err := os.WriteFile(filepath.Join(dir, "settings.json"), []byte(b), 0o600); err != nil {
			t.Fatal(err)
		}
		s := NewSettingsStore(dir)
		if r, ok := s.WebOffAccess(optTarget); ok || s.LastNames(optTarget) != c.names {
			t.Errorf("%s: %+v, names %+v", name, r, s.LastNames(optTarget))
		}
		if SavedLocale(dir) != "vi" {
			t.Errorf("%s: the other settings were lost", name)
		}
		// The next change writes over it.
		if err := s.KeepRemoteAccess(optTarget, webOff(allRemote)); err != nil {
			t.Fatal(err)
		}
		if r, _ := s.WebOffAccess(optTarget); r != allRemote || SavedLocale(dir) != "vi" {
			t.Errorf("%s: then %+v", name, r)
		}
	}
}

// The app's settings route neither sets nor shows it to the page.
func TestRemoteAccessNotTheAppSettings(t *testing.T) {
	store, _, call := appSettingsProxy(t, "linux", true)
	call(http.MethodPost, `{"closeToBackground":true,"remoteAccess":{"local":{"webOff":{"lan":true},"lastNames":{"tailscale":"a.net"}}}}`, withToken())
	if _, ok := store.WebOffAccess(optTarget); ok || store.LastNames(optTarget) != (RemoteNames{}) {
		t.Fatal("the page set it")
	}
	if err := store.KeepRemoteAccess(optTarget, webOff(allRemote)); err != nil {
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
		{RemoteAccess{RemoteNames: RemoteNames{Tailscale: "box.ts.net"}}, []string{"--web=true", "--tailscale=box.ts.net"}},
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
