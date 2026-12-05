package core

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"log"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// phoneStatus is a status --json answer with urls.
const phoneStatus = `{"running":true,"status":"ok","port":7680,"web":true,"lan":true,"auth":true,
 "urls":{"local":"http://127.0.0.1:7680","lan":["http://192.168.1.20:7680","http://172.17.0.1:7680","http://100.101.102.103:7680",
 "http://10.0.0.5:7680","http://127.0.0.2:7680","https://192.168.1.21:7680","http://[fe80::1]:7680","http://192.168.1.22:7680/x",
 "http://u@192.168.1.23:7680","http://box.local:7680"],
 "tailscale":"https://box.tail1234.ts.net","cloudflare":"https://term.example.com"}}`

// phoneIfaces names the interfaces of the fake computer.
var phoneIfaces = map[string]string{"192.168.1.20": "wlan0", "172.17.0.1": "docker0", "100.101.102.103": "tailscale0"}

func newTestPhone(status string, on func(argv []string) ([]byte, error)) (*Phone, *fakeRunner) {
	f := &fakeRunner{on: func(argv []string) ([]byte, error) {
		if has(argv, "status") {
			return []byte(status), nil
		}
		if on != nil {
			return on(argv)
		}
		return nil, errors.New("unexpected")
	}}
	p := &Phone{Run: f.run, Iface: func(ip netip.Addr) string { return phoneIfaces[ip.String()] }, WSLMode: func() string { return "" }}
	return p, f
}

// commands are the argvs f ran other than status.
func commands(f *fakeRunner) [][]string {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out [][]string
	for _, a := range f.ran {
		if !has(a, "status") {
			out = append(out, a)
		}
	}
	return out
}

func TestPhoneAddresses(t *testing.T) {
	p, _ := newTestPhone(phoneStatus, nil)
	a, err := p.Addresses(context.Background(), NativeTarget("termote"))
	if err != nil {
		t.Fatal(err)
	}
	want := []PhoneAddress{
		{URL: "http://192.168.1.20:7680", Kind: AddrLAN, Iface: "wlan0"},
		{URL: "http://100.101.102.103:7680", Kind: AddrTailnet, Iface: "tailscale0"},
		{URL: "http://10.0.0.5:7680", Kind: AddrLAN},
		{URL: "https://box.tail1234.ts.net", Kind: AddrTailscale},
		{URL: "https://term.example.com", Kind: AddrCloudflare},
	}
	if !a.Running || !a.Web || !a.LAN || !a.Auth || a.WSLNAT || a.Hidden != 1 || len(a.Addresses) != len(want) {
		t.Fatalf("got %+v", a)
	}
	for i, w := range want {
		if !strings.HasPrefix(a.Addresses[i].QR, "data:image/png;base64,") {
			t.Errorf("%d: no QR code", i)
		}
		a.Addresses[i].QR = ""
		if a.Addresses[i] != w {
			t.Errorf("%d: %+v, want %+v", i, a.Addresses[i], w)
		}
	}

	// Not running, web off, sign-in off, no answer.
	for _, tc := range []struct{ status, want string }{
		{`{"running":false,"status":"not running","web":true,"urls":{"lan":["http://192.168.1.20:7680"]}}`, `run=false web=true n=0`},
		{`{"running":true,"status":"ok","web":false,"urls":{"lan":[]}}`, `run=true web=false n=0`},
	} {
		p, _ := newTestPhone(tc.status, nil)
		a, err := p.Addresses(context.Background(), NativeTarget("termote"))
		if err != nil || a.Addresses == nil || len(a.Addresses) != 0 || a.Running != strings.Contains(tc.want, "run=true") || a.Web != strings.Contains(tc.want, "web=true") {
			t.Errorf("%s: %+v %v", tc.status, a, err)
		}
	}
	p, _ = newTestPhone(`{"running":true,"status":"ok","web":true,"auth":false,"urls":{}}`, nil)
	if a, _ := p.Addresses(context.Background(), NativeTarget("termote")); a.Auth {
		t.Errorf("sign-in off: %+v", a)
	}
	p, _ = newTestPhone(`{"running":true,"status":"ok","web":true,"urls":{}}`, nil)
	if a, _ := p.Addresses(context.Background(), NativeTarget("termote")); !a.Auth {
		t.Errorf("a Termote that does not say: %+v", a)
	}
	p, _ = newTestPhone(`not json`, nil)
	if _, err := p.Addresses(context.Background(), NativeTarget("termote")); err == nil {
		t.Error("no answer read")
	}
	// Without an interface reader, every LAN address is kept unnamed.
	p, _ = newTestPhone(phoneStatus, nil)
	p.Iface = nil
	if a, _ := p.Addresses(context.Background(), NativeTarget("termote")); a.Hidden != 0 || a.Addresses[1].Kind != AddrLAN || a.Addresses[1].Iface != "" {
		t.Errorf("no iface reader: %+v", a)
	}
}

func TestPhoneAddressesWSL(t *testing.T) {
	wsl := WSLTarget("Ubuntu")
	if wsl.Distro == "" {
		t.Fatal("the WSL target has no distro")
	}
	p, _ := newTestPhone(phoneStatus, nil)
	a, err := p.Addresses(context.Background(), wsl)
	if err != nil || !a.WSLNAT || a.Hidden != 4 || len(a.Addresses) != 2 || a.Addresses[0].Kind != AddrTailscale {
		t.Fatalf("NAT: %+v %v", a, err)
	}
	p.WSLMode = func() string { return " Mirrored " }
	if a, _ := p.Addresses(context.Background(), wsl); a.WSLNAT || len(a.Addresses) != 5 {
		t.Fatalf("mirrored: %+v", a)
	}
	p.WSLMode = nil
	if a, _ := p.Addresses(context.Background(), wsl); !a.WSLNAT {
		t.Fatalf("no reader: %+v", a)
	}
	// A native target never reads .wslconfig's mode.
	p.WSLMode = func() string { t.Fatal("read"); return "" }
	if a, _ := p.Addresses(context.Background(), NativeTarget("termote")); a.WSLNAT {
		t.Fatalf("native: %+v", a)
	}
}

func TestParseWSLConfigMode(t *testing.T) {
	for in, want := range map[string]string{
		"":                     "",
		"[wsl2]\nmemory=4GB\n": "",
		"\ufeff[WSL2]\nNetworkingMode = mirrored\n":                     "mirrored",
		"[wsl2]\nnetworkingMode=\"mirrored\" # yes\n":                   "mirrored",
		"[wsl2]\n; networkingMode=mirrored\n":                           "",
		"[experimental]\nnetworkingMode=mirrored\n":                     "",
		"[wsl2]\nnetworkingMode=NAT ; default\n":                        "NAT",
		"[wsl2]\nnetworkingMode=mirrored\n[wsl2]\nnetworkingMode=nat\n": "nat",
		"[wsl2]\nnot a key\n":                                           "",
	} {
		if got := parseWSLConfigMode(bufio.NewScanner(strings.NewReader(in))); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
	// The user's own file is read without failing, whatever it holds.
	_ = wslNetworkingMode()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("USERPROFILE", t.TempDir())
	if got := wslNetworkingMode(); got != "" {
		t.Errorf("no file: %q", got)
	}
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	if err := os.WriteFile(filepath.Join(home, ".wslconfig"), []byte("[wsl2]\nnetworkingMode=mirrored\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := wslNetworkingMode(); got != "mirrored" {
		t.Errorf("file: %q", got)
	}
}

func TestPhoneURL(t *testing.T) {
	for _, tc := range []struct {
		raw, scheme, want string
	}{
		{"http://192.168.1.20:7680", "http", "http://192.168.1.20:7680"},
		{"http://192.168.1.20:7680/", "http", "http://192.168.1.20:7680"},
		{"http://0.0.0.0:7680", "http", ""},
		{"http://169.254.1.1:7680", "http", ""},
		{"http://box.local:7680", "http", ""},
		{"https://box.ts.net", "https", "https://box.ts.net"},
		{"https://localhost", "https", ""},
		{"https://a.localhost", "https", ""},
		{"https://127.0.0.1", "https", ""},
		{"https://box.ts.net?x=1", "https", ""},
		{"https://box.ts.net#x", "https", ""},
		{"https://box.ts.net\x00", "https", ""},
		{"https://", "https", ""},
		{"", "https", ""},
		{"::", "https", ""},
	} {
		if got, _, _ := phoneURL(tc.raw, tc.scheme); got != tc.want {
			t.Errorf("%q: %q, want %q", tc.raw, got, tc.want)
		}
	}
	if qrDataURL(strings.Repeat("x", 8000)) != "" {
		t.Error("a QR code of 8000 bytes")
	}
	if !virtualIface("vEthernet (WSL)") || !virtualIface("br-1234") || virtualIface("wlan0") || virtualIface("Wi-Fi") || virtualIface("en0") {
		t.Error("virtualIface")
	}
	// This computer's loopback is never another interface's.
	if got := localIface(netip.MustParseAddr("192.0.2.123")); got != "" {
		t.Errorf("TEST-NET address on %q", got)
	}
	_ = localIface(netip.MustParseAddr("127.0.0.1"))
	if NewPhone().Run == nil {
		t.Error("NewPhone has no runner")
	}
}

func TestPhonePairRequestValidate(t *testing.T) {
	ok := PhonePairRequest{Role: "full", Expires: "30d"}
	if err := ok.Validate(); err != nil || ok.Name != phoneDefaultName {
		t.Fatalf("default name: %v %q", err, ok.Name)
	}
	for _, r := range []PhonePairRequest{
		{Role: "admin", Expires: "30d"},
		{Role: "view", Expires: "5y"},
		{Role: "view", Expires: "30d", Name: " Phone"},
		{Role: "view", Expires: "30d", Name: "Ph\none"},
		{Role: "view", Expires: "30d", Name: strings.Repeat("a", 65)},
		{Role: "view", Expires: "30d", Name: "\xff"},
	} {
		var pe *PhoneError
		if err := r.Validate(); !errors.As(err, &pe) || pe.Status != 400 {
			t.Errorf("%+v: %v", r, err)
		}
	}
	got := phonePairArgs(PhonePairRequest{Role: "view", Name: "--role=full", Expires: "7d"})
	if strings.Join(got, " ") != "pair --json --role=view --name=--role=full --expires=7d" {
		t.Fatalf("argv %q", got)
	}
}

func TestPhoneConfirmText(t *testing.T) {
	full := PhoneConfirmText("en", "this computer", "http://192.168.1.20:7680", PhonePairRequest{Role: "full", Name: "Phone", Expires: "30d"})
	if !full.Risky || !strings.Contains(full.Message, "full access") || !strings.Contains(full.Message, "for 30 days") ||
		!strings.Contains(full.Message, "http://192.168.1.20:7680") || !strings.Contains(full.Message, "⚠") {
		t.Fatalf("full: %+v", full)
	}
	view := PhoneConfirmText("en", "WSL: Ubuntu", "https://box.ts.net", PhonePairRequest{Role: "view", Name: "Tablet", Expires: "never"})
	if view.Risky || !strings.Contains(view.Message, "view only") || !strings.Contains(view.Message, "no time limit") || strings.Contains(view.Message, "⚠") {
		t.Fatalf("view: %+v", view)
	}
	// The page names the device: the dialog quotes it, so a name cannot pass
	// for the dialog's own words.
	spoof := PhoneConfirmText("en", "this computer", "http://192.168.1.20:7680", PhonePairRequest{Role: "full", Name: "Phone) with view only (", Expires: "1d"})
	if !strings.Contains(spoof.Message, `device named "Phone) with view only (", with full access`) {
		t.Fatalf("spoof: %q", spoof.Message)
	}
	if !strings.Contains(PasswordConfirmText("en", "this computer"), "Show the password of Termote on this computer?") {
		t.Fatal("password text")
	}
}

func fullOK(context.Context) error { return nil }

func TestPhonePair(t *testing.T) {
	ctx := context.Background()
	tgt := NativeTarget("termote")
	exp := time.Date(2026, 1, 1, 0, 5, 0, 0, time.UTC)
	answer := func(role, target string) func([]string) ([]byte, error) {
		return func(argv []string) ([]byte, error) {
			return []byte(`{"code":"` + goodCode + `","role":"` + role + `","name":"Phone","expiresAt":"2026-01-01T00:05:00Z","validFor":2592000,"target":"` + target + `"}`), nil
		}
	}
	yes := func(q PhoneConfirm) bool { return true }

	p, f := newTestPhone(phoneStatus, answer("view", "native"))
	p.now = func() time.Time { return exp.Add(-4 * time.Minute) }
	var asked []PhoneConfirm
	ans, err := p.Pair(ctx, tgt, fullOK, PhonePairRequest{Address: 3, Role: "view", Expires: "30d"}, func(q PhoneConfirm) bool {
		asked = append(asked, q)
		return true
	})
	wantURL := "https://box.tail1234.ts.net/pair?" + url.Values{"code": {goodCode}}.Encode()
	if err != nil || !ans.Made || ans.Code != goodCode || ans.Role != "view" || ans.ExpiresIn != 240 || ans.ValidFor != 2592000 ||
		ans.URL != wantURL || !strings.HasPrefix(ans.QR, "data:image/png;base64,") {
		t.Fatalf("view: %+v %v", ans, err)
	}
	if len(asked) != 1 || !strings.Contains(asked[0].Message, "https://box.tail1234.ts.net") || asked[0].Risky {
		t.Fatalf("asked %+v", asked)
	}
	if got := commands(f); len(got) != 1 || strings.Join(got[0], " ") != strings.Join(tgt.Command("pair", "--json", "--role=view", "--name=Phone", "--expires=30d"), " ") {
		t.Fatalf("ran %q", got)
	}

	// An expiry already past, or past the code's life, counts down from 5 minutes.
	p.now = func() time.Time { return exp.Add(time.Minute) }
	if ans, _ := p.Pair(ctx, tgt, fullOK, PhonePairRequest{Address: 0, Role: "view", Expires: "30d"}, yes); ans.ExpiresIn != 300 {
		t.Fatalf("past: %+v", ans)
	}

	// Refused before any dialog or command: a bad index, a bad value, a
	// session that is not full, sign-in off.
	for name, tc := range map[string]struct {
		status string
		full   func(context.Context) error
		req    PhonePairRequest
		code   string
	}{
		"index":       {phoneStatus, fullOK, PhonePairRequest{Address: 5, Role: "view", Expires: "30d"}, "bad_request"},
		"negative":    {phoneStatus, fullOK, PhonePairRequest{Address: -1, Role: "view", Expires: "30d"}, "bad_request"},
		"role":        {phoneStatus, fullOK, PhonePairRequest{Role: "root", Expires: "30d"}, "bad_request"},
		"not full":    {phoneStatus, func(context.Context) error { return errPhoneNotFull }, PhonePairRequest{Role: "view", Expires: "30d"}, "not_full"},
		"signin off":  {`{"running":true,"status":"ok","web":true,"auth":false,"urls":{"tailscale":"https://box.ts.net"}}`, fullOK, PhonePairRequest{Role: "view", Expires: "30d"}, "signin_off"},
		"no address":  {`{"running":true,"status":"ok","web":false,"urls":{}}`, fullOK, PhonePairRequest{Role: "view", Expires: "30d"}, "bad_request"},
		"status lost": {`nope`, fullOK, PhonePairRequest{Role: "view", Expires: "30d"}, ""},
	} {
		p, f := newTestPhone(tc.status, answer("view", "native"))
		_, err := p.Pair(ctx, tgt, tc.full, tc.req, func(PhoneConfirm) bool { t.Fatalf("%s: asked", name); return true })
		var pe *PhoneError
		if err == nil || (tc.code != "" && (!errors.As(err, &pe) || pe.Code != tc.code)) || len(commands(f)) != 0 {
			t.Errorf("%s: %v ran %q", name, err, commands(f))
		}
	}

	// Cancel: no command, nothing counted.
	p, f = newTestPhone(phoneStatus, answer("full", "native"))
	for range phoneMintMax + 2 {
		if ans, err := p.Pair(ctx, tgt, fullOK, PhonePairRequest{Role: "full", Expires: "never"}, func(q PhoneConfirm) bool { return !q.Risky }); err != nil || ans.Made {
			t.Fatalf("cancel: %+v %v", ans, err)
		}
	}
	if len(commands(f)) != 0 {
		t.Fatalf("cancelled ran %q", commands(f))
	}

	// At most phoneMintMax codes a window, then a refusal without a dialog.
	now := exp
	p.now = func() time.Time { return now }
	for i := range phoneMintMax {
		if ans, err := p.Pair(ctx, tgt, fullOK, PhonePairRequest{Role: "full", Expires: "never"}, yes); err != nil || !ans.Made {
			t.Fatalf("code %d: %+v %v", i, ans, err)
		}
	}
	var pe *PhoneError
	if _, err := p.Pair(ctx, tgt, fullOK, PhonePairRequest{Role: "full", Expires: "never"}, func(PhoneConfirm) bool { t.Fatal("asked past the limit"); return true }); !errors.As(err, &pe) || pe.Code != "limit" {
		t.Fatalf("limit: %v", err)
	}
	now = now.Add(phoneMintWindow)
	if ans, err := p.Pair(ctx, tgt, fullOK, PhonePairRequest{Role: "full", Expires: "never"}, yes); err != nil || !ans.Made {
		t.Fatalf("after the window: %+v %v", ans, err)
	}
	// Automatic pairing's count is its own: another target, too.
	if ans, err := p.Pair(ctx, WSLTarget("Ubuntu"), fullOK, PhonePairRequest{Role: "full", Expires: "never"}, yes); err != nil || ans.Made {
		// WSL in NAT mode has the Tailscale and Cloudflare addresses only.
		if err != nil {
			t.Fatalf("other target: %v", err)
		}
	}

	// A code of another role, a container's, an answer that is no code.
	for name, tc := range map[string]struct {
		on   func([]string) ([]byte, error)
		code string
	}{
		"role":      {answer("full", "native"), ""},
		"container": {answer("view", "container"), "container"},
		"garbage":   {func([]string) ([]byte, error) { return []byte("x"), nil }, ""},
		"codes": {func([]string) ([]byte, error) {
			return nil, refused("too many pairing codes waiting; use one or wait 5 minutes")
		}, "too_many_codes"},
		"refused": {func([]string) ([]byte, error) {
			return nil, &CommandError{Message: "x", Stderr: "[ERROR] Termote is not running on port 7680"}
		}, ""},
		"timeout": {func([]string) ([]byte, error) { return nil, context.DeadlineExceeded }, ""},
	} {
		p, _ := newTestPhone(phoneStatus, tc.on)
		ans, err := p.Pair(ctx, tgt, fullOK, PhonePairRequest{Role: "view", Expires: "1d"}, yes)
		if err == nil || ans.Made || (tc.code != "" && (!errors.As(err, &pe) || pe.Code != tc.code)) {
			t.Errorf("%s: %+v %v", name, ans, err)
		}
		if name == "refused" && (!IsCLIRefusal(err) || err.Error() != "Termote is not running on port 7680") {
			t.Errorf("refused: %v", err)
		}
	}
}

func TestPhoneOneDialogAtATime(t *testing.T) {
	ctx := context.Background()
	tgt := NativeTarget("termote")
	p, _ := newTestPhone(phoneStatus, nil)
	open, release := make(chan struct{}), make(chan struct{})
	done := make(chan struct{})
	go func() {
		defer close(done)
		_, _ = p.Pair(ctx, tgt, fullOK, PhonePairRequest{Role: "view", Expires: "1d"}, func(PhoneConfirm) bool {
			close(open)
			<-release
			return false
		})
	}()
	<-open
	var pe *PhoneError
	if _, err := p.Password(ctx, tgt, fullOK, func() bool { t.Fatal("second dialog"); return true }); !errors.As(err, &pe) || pe.Code != "busy" {
		t.Fatalf("while asking: %v", err)
	}
	close(release)
	<-done
	if _, err := p.Password(ctx, tgt, fullOK, func() bool { return false }); err != nil {
		t.Fatalf("after: %v", err)
	}
}

func TestPhonePassword(t *testing.T) {
	ctx := context.Background()
	tgt := NativeTarget("termote")
	pass := "Pw-" + "Test-01"
	p, f := newTestPhone(phoneStatus, func(argv []string) ([]byte, error) {
		return []byte(`{"user":"admin","native":"` + pass + `","container":"other"}`), nil
	})
	if _, err := p.Password(ctx, tgt, func(context.Context) error { return errPhoneNotFull }, func() bool { t.Fatal("asked"); return true }); err != errPhoneNotFull {
		t.Fatalf("not full: %v", err)
	}
	if ans, err := p.Password(ctx, tgt, fullOK, func() bool { return false }); err != nil || ans.Shown || ans.Password != "" {
		t.Fatalf("cancel: %+v %v", ans, err)
	}
	if len(commands(f)) != 0 {
		t.Fatalf("ran without yes: %q", commands(f))
	}
	ans, err := p.Password(ctx, tgt, fullOK, func() bool { return true })
	if err != nil || !ans.Shown || ans.User != "admin" || ans.Password != pass {
		t.Fatalf("shown: %+v %v", ans, err)
	}
	if got := commands(f); len(got) != 1 || strings.Join(got[0], " ") != strings.Join(tgt.Command("show-password", "--json"), " ") {
		t.Fatalf("ran %q", got)
	}
	for name, tc := range map[string]struct {
		out  string
		err  error
		code string
	}{
		"none":    {`{"user":"admin","native":"","container":"x"}`, nil, "no_password"},
		"old":     {"", refused("flag provided but not defined: -json"), "old"},
		"garbage": {"x", nil, ""},
		"refused": {"", &CommandError{Message: "no saved config", Stderr: "[ERROR] no saved config"}, ""},
	} {
		p, _ := newTestPhone(phoneStatus, func([]string) ([]byte, error) { return []byte(tc.out), tc.err })
		ans, err := p.Password(ctx, tgt, fullOK, func() bool { return true })
		var pe *PhoneError
		if err == nil || ans.Password != "" || (tc.code != "" && (!errors.As(err, &pe) || pe.Code != tc.code)) {
			t.Errorf("%s: %+v %v", name, ans, err)
		}
	}
}

func TestSessionFull(t *testing.T) {
	b := newFakeBackend(t, "serve")
	ctx := context.Background()
	var pe *PhoneError
	if err := SessionFull(ctx, b); !errors.As(err, &pe) || pe.Code != "signed_out" {
		t.Fatalf("no cookie: %v", err)
	}
	for value, want := range map[string]string{"dev1": "", "view": "not_full", "noauth": "signin_off", "teapot": "?"} {
		_ = b.Cookies.Update([]*http.Cookie{{Name: "termote_dev", Value: value, MaxAge: 60}})
		err := SessionFull(ctx, b)
		switch want {
		case "":
			if err != nil {
				t.Errorf("%s: %v", value, err)
			}
		case "?":
			if err == nil || errors.As(err, &pe) {
				t.Errorf("%s: %v", value, err)
			}
		default:
			if !errors.As(err, &pe) || pe.Code != want {
				t.Errorf("%s: %v", value, err)
			}
		}
	}
	cctx, cancel := context.WithCancel(ctx)
	cancel()
	if err := SessionFull(cctx, b); err == nil {
		t.Error("cancelled")
	}
}

func TestProxyPhone(t *testing.T) {
	p, h := newTestProxy(t, nil)
	body := func(s string) *strings.Reader { return strings.NewReader(s) }
	if w := do(h, http.MethodGet, "/desktop/phone/addresses", nil, withToken()); w.Code != 503 || code(t, w) != "server_unsupported" {
		t.Fatalf("no backend: %d %s", w.Code, w.Body)
	}
	p.SetBackend(newFakeBackend(t, "serve"))
	if w := do(h, http.MethodPost, "/desktop/password", body(`{}`), withToken()); w.Code != 503 {
		t.Fatalf("no hooks: %d", w.Code)
	}
	secret := "Pw-" + "Route-02"
	var fail error
	var got []PhonePairRequest
	var passwords int
	p.Phone = &PhoneAPI{
		Addresses: func(context.Context) (PhoneAddresses, error) {
			return PhoneAddresses{Running: true, Addresses: []PhoneAddress{{URL: "http://192.168.1.20:7680", Kind: AddrLAN}}}, fail
		},
		Pair: func(_ context.Context, r PhonePairRequest) (PhonePairAnswer, error) {
			got = append(got, r)
			return PhonePairAnswer{Made: true, Code: goodCode}, fail
		},
		Password: func(context.Context) (PhonePassword, error) {
			passwords++
			return PhonePassword{Shown: true, User: "admin", Password: secret}, fail
		},
	}
	var logs bytes.Buffer
	prev := log.Writer()
	log.SetOutput(&logs)
	t.Cleanup(func() { log.SetOutput(prev) })

	for _, hdr := range []map[string]string{nil, {TokenHeader: "nope"}, withToken("Origin", "https://evil.example"), withToken("Sec-Fetch-Site", "cross-site")} {
		if w := do(h, http.MethodPost, "/desktop/phone/pair", body(`{"address":0,"role":"view","expires":"1d"}`), hdr); w.Code != 403 {
			t.Fatalf("pair %v: %d", hdr, w.Code)
		}
		if w := do(h, http.MethodPost, "/desktop/password", body(`{}`), hdr); w.Code != 403 {
			t.Fatalf("password %v: %d", hdr, w.Code)
		}
	}
	if len(got) != 0 || passwords != 0 {
		t.Fatalf("ran without the token: %v %d", got, passwords)
	}
	w := do(h, http.MethodGet, "/desktop/phone/addresses", nil, withToken())
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"url":"http://192.168.1.20:7680"`) || w.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("addresses: %d %s", w.Code, w.Body)
	}
	for path, method := range map[string]string{"/desktop/phone/addresses": http.MethodPost, "/desktop/phone/pair": http.MethodGet, "/desktop/password": http.MethodGet} {
		if w := do(h, method, path, nil, withToken()); w.Code != 405 || w.Header().Get("Allow") == method {
			t.Fatalf("%s %s: %d", method, path, w.Code)
		}
	}
	for _, b := range []string{``, `{"address":0,"url":"http://evil"}`, `{"address":0}{}`, `{"address":0,"name":"` + strings.Repeat("a", phoneBodyMax) + `"}`} {
		if w := do(h, http.MethodPost, "/desktop/phone/pair", body(b), withToken()); w.Code != 400 {
			t.Fatalf("pair body %.40q: %d", b, w.Code)
		}
	}
	if w := do(h, http.MethodPost, "/desktop/password", body(`{"x":1}`), withToken()); w.Code != 400 {
		t.Fatalf("password body: %d", w.Code)
	}
	w = do(h, http.MethodPost, "/desktop/phone/pair", body(`{"address":0,"role":"view","name":"Phone","expires":"1d"}`), withToken())
	if w.Code != 200 || !strings.Contains(w.Body.String(), goodCode) || w.Header().Get("Cache-Control") != "no-store" || len(got) != 1 || got[0].Role != "view" {
		t.Fatalf("pair: %d %s %v", w.Code, w.Body, got)
	}
	w = do(h, http.MethodPost, "/desktop/password", body(`{}`), withToken())
	if w.Code != 200 || !strings.Contains(w.Body.String(), secret) || w.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("password: %d %s", w.Code, w.Body)
	}
	for _, tc := range []struct {
		err    error
		status int
		code   string
	}{
		{errPhoneNotFull, 403, "not_full"},
		{errPhoneLimit, 429, "limit"},
		{&CLIRefusal{Message: "nope"}, 502, "cli_refused"},
		{errors.New("broken\nsecond line"), 502, "failed"},
	} {
		fail = tc.err
		for _, req := range []struct{ method, path, body string }{
			{http.MethodGet, "/desktop/phone/addresses", ""},
			{http.MethodPost, "/desktop/phone/pair", `{"address":0,"role":"view","expires":"1d"}`},
			{http.MethodPost, "/desktop/password", `{}`},
		} {
			w := do(h, req.method, req.path, body(req.body), withToken())
			if w.Code != tc.status || code(t, w) != tc.code || strings.Contains(w.Body.String(), "second line") {
				t.Errorf("%v %s: %d %s", tc.err, req.path, w.Code, w.Body)
			}
		}
	}
	if strings.Contains(logs.String(), secret) || strings.Contains(logs.String(), goodCode) {
		t.Fatalf("logged: %s", logs.String())
	}
}
