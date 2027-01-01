package core

import (
	"context"
	"errors"
	"net/http"
	"os"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestProxyStartOptions(t *testing.T) {
	p, h := newTestProxy(t, nil)
	body := func(s string) *strings.Reader { return strings.NewReader(s) }
	if w := do(h, http.MethodGet, "/desktop/start-options", nil, withToken()); w.Code != 503 || code(t, w) != "server_unsupported" {
		t.Fatalf("no backend: %d %s", w.Code, w.Body)
	}
	p.SetBackend(newFakeBackend(t, "serve"))
	if w := do(h, http.MethodGet, "/desktop/start-options", nil, withToken()); w.Code != 503 {
		t.Fatalf("no hooks: %d", w.Code)
	}
	var fail error
	var got []StartChange
	p.StartOptions = &StartOptionsAPI{
		Read: func(context.Context) (StartOptionsState, error) {
			return StartOptionsState{Options: StartOptionsInfo{Port: 7680, Mux: "tmux"}, GOOS: "linux", Busy: OpWeb, LastNames: RemoteNames{Tailscale: "last.ts.net"}}, fail
		},
		Preview: func(_ context.Context, c StartChange) (StartPreview, error) {
			got = append(got, c)
			return StartPreview{Next: StartOptionsInfo{Port: *c.Port}, Flags: []string{"--port=1"}}, fail
		},
		Apply: func(_ context.Context, c StartChange) (StartOptionsAnswer, error) {
			got = append(got, c)
			return StartOptionsAnswer{StartApplied: StartApplied{Applied: true, DevicesSignedOut: true}, Paired: true}, fail
		},
	}
	for _, hdr := range []map[string]string{nil, {TokenHeader: "nope"}, withToken("Origin", "https://evil.example"), withToken("Sec-Fetch-Site", "cross-site")} {
		for _, path := range []string{"/desktop/start-options", "/desktop/start-options/preview"} {
			if w := do(h, http.MethodPost, path, body(`{"port":7700}`), hdr); w.Code != 403 {
				t.Fatalf("%s %v: %d", path, hdr, w.Code)
			}
		}
	}
	if len(got) != 0 {
		t.Fatalf("ran without the token: %v", got)
	}
	// What is remembered, and leaving the network untrusted, are not the
	// page's to say, though it reads the last names.
	for _, b := range []string{`{"web":true,"remoteAccess":{"local":{}}}`, `{"web":true,"LeaveTrust":true}`, `{"port":7700,"lastNames":{"tailscale":"x.ts.net"}}`, `{"web":true,"webOff":{"lan":true}}`} {
		for _, path := range []string{"/desktop/start-options", "/desktop/start-options/preview"} {
			if w := do(h, http.MethodPost, path, body(b), withToken()); w.Code != 400 {
				t.Fatalf("%s %s: %d", path, b, w.Code)
			}
		}
	}
	if len(got) != 0 {
		t.Fatalf("ran: %v", got)
	}
	w := do(h, http.MethodGet, "/desktop/start-options", nil, withToken())
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"goos":"linux"`) || !strings.Contains(w.Body.String(), `"busy":"web"`) || !strings.Contains(w.Body.String(), `"port":7680`) ||
		!strings.Contains(w.Body.String(), `"lastNames":{"tailscale":"last.ts.net"}`) {
		t.Fatalf("get: %d %s", w.Code, w.Body)
	}
	if w := do(h, http.MethodGet, "/desktop/start-options/preview", nil, withToken()); w.Code != 405 || w.Header().Get("Allow") != "POST" {
		t.Fatalf("GET preview: %d %q", w.Code, w.Header().Get("Allow"))
	}
	if w := do(h, http.MethodPut, "/desktop/start-options", nil, withToken()); w.Code != 405 || w.Header().Get("Allow") != "GET, POST" {
		t.Fatalf("PUT: %d", w.Code)
	}
	w = do(h, http.MethodPost, "/desktop/start-options/preview", body(`{"port":7700}`), withToken())
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"port":7700`) || strings.Contains(w.Body.String(), "--port") {
		t.Fatalf("preview: %d %s", w.Code, w.Body)
	}
	w = do(h, http.MethodPost, "/desktop/start-options", body(`{"port":7700,"fresh":true}`), withToken())
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"applied":true`) || !strings.Contains(w.Body.String(), `"paired":true`) || !got[1].Fresh {
		t.Fatalf("apply: %d %s %+v", w.Code, w.Body, got)
	}
	w = do(h, http.MethodPost, "/desktop/start-options", body(`{"port":7700,"password":"my own secret"}`), withToken())
	if w.Code != 200 || got[2].Password == nil || *got[2].Password != "my own secret" || strings.Contains(w.Body.String(), "my own secret") {
		t.Fatalf("apply own password: %d %s %+v", w.Code, w.Body, got)
	}
	for _, b := range []string{`{"port":7700,"argv":["--lan"]}`, `{"port":"7700"}`, `{"port":7700} {}`, "{" + strings.Repeat(" ", startOptionsBodyMax) + "}", `nope`} {
		if w := do(h, http.MethodPost, "/desktop/start-options", body(b), withToken()); w.Code != 400 {
			t.Errorf("body %.40q: %d", b, w.Code)
		}
	}
	for _, c := range []struct {
		err    error
		status int
		code   string
	}{
		{&ErrBusy{Op: OpUpdate}, 409, "busy"},
		{badChange("port: 0"), 400, "bad_change"},
		{ErrStartOptionsOld, 426, "old"},
		{&CLIRefusal{Message: "invalid port: 0"}, 502, "cli_refused"},
		{errors.New("broke\nsecond line"), 502, "failed"},
	} {
		fail = c.err
		for _, req := range []struct{ method, path, body string }{
			{http.MethodGet, "/desktop/start-options", ""},
			{http.MethodPost, "/desktop/start-options/preview", `{"port":1}`},
			{http.MethodPost, "/desktop/start-options", `{"port":1}`},
		} {
			w := do(h, req.method, req.path, body(req.body), withToken())
			if w.Code != c.status || code(t, w) != c.code || strings.Contains(w.Body.String(), "second line") {
				t.Errorf("%v %s: %d %s", c.err, req.path, w.Code, w.Body)
			}
		}
	}
}

// Every termote argv the app builds is in cli_contract.txt, which the
// server's test checks against termote help.
func TestCLIContract(t *testing.T) {
	b, err := os.ReadFile("cli_contract.txt")
	if err != nil {
		t.Fatal(err)
	}
	contract := map[string][]string{}
	for line := range strings.SplitSeq(string(b), "\n") {
		if f := strings.Fields(line); len(f) > 0 && !strings.HasPrefix(f[0], "#") {
			contract[f[0]] = append(contract[f[0]], f[1:]...)
		}
	}
	check := func(args []string) {
		t.Helper()
		flags, ok := contract[args[0]]
		if !ok {
			t.Errorf("termote %s is not in the contract", args[0])
			return
		}
		for _, a := range args[1:] {
			name, _, _ := strings.Cut(a, "=")
			if strings.HasPrefix(name, "--") && !slices.Contains(flags, name) {
				t.Errorf("termote %s %s is not in the contract", args[0], name)
			}
		}
	}
	check([]string{"desktop-link"})
	check([]string{"status", "--json", "--no-probe"})
	check([]string{"stop"})
	check([]string{"restart", webFlag(true)})
	check([]string{"restart", webFlag(false)})
	check([]string{"start", "--web=false"})
	check([]string{"start", "--web=false", "--mux=herdr"})
	check([]string{"start", "--dry-run", "--json", "--web=false"})
	check(pairArgs("Desktop"))
	check(pairTextArgs("Desktop"))
	check(phonePairArgs(PhonePairRequest{Role: "view", Name: "Phone", Expires: "30d"}))
	check([]string{"update", "--check", "--json"})
	check([]string{"backend", "list", "--json"})
	check([]string{"backend", "install", "hc", "--yes"})
	check([]string{"machine", "status", "--json"})
	check([]string{"machine", "add", "box", "--scan-host-key", "--json"})
	q := MachineQuestion{Flag: "allow-install", Value: "2.0.0"}
	check([]string{"machine", "add", "box", "--label=Box", "--host-key=SHA256:x", "--dry-run", "--json", q.arg(),
		MachineQuestion{Flag: "allow-key"}.arg(), MachineQuestion{Flag: "allow-update", Value: "2.0.0"}.arg()})
	check([]string{"machine", "remove", "0123456789abcdef", "--yes"})
	check([]string{"machine", "remove", "0123456789abcdef", "--keep-remote-key"})
	check([]string{"machine", "disable", "0123456789abcdef"})
	check([]string{"machine", "enable", "0123456789abcdef"})
	check([]string{"machine", "user-key", "--json", "--create"})
	check([]string{"logs", "server", "--lines=200", "--max-bytes=1"})
	check([]string{"logs", "clean", "--json"})
	check([]string{"skills", "status", "--json"})
	check([]string{"skills", "install", "--agent=claude"})
	every := StartChange{
		Port: ptr(1), Web: ptr(false), LAN: ptr(true), NoAuth: ptr(true), Mux: ptr("hc"), Tailscale: ptr(""), Cloudflare: ptr(""),
		ProxyClientHeader: ptr(""), AllowHerdrNoAuth: ptr(true), AllowHcNoAuth: ptr(true), User: ptr("u"),
		AllowHosts: &[]string{"n"}, AllowPaths: &[]string{"/n"}, AllowLocalUsers: &[]string{"n"}, Fresh: true, Password: ptr("12345678"),
	}
	cur := StartOptionsInfo{Tailscale: "t", Cloudflare: "c", ProxyClientHeader: "h", AllowHosts: []string{"o"}, AllowPaths: []string{"/o"}, AllowLocalUsers: []string{"o"}}
	set := StartChange{Tailscale: ptr("t2"), Cloudflare: ptr("c2"), ProxyClientHeader: ptr("h2")}
	for _, cmd := range []string{"start", "restart"} {
		check(append([]string{cmd, "--dry-run", "--json"}, every.Flags(cur)...))
		check(append([]string{cmd}, set.Flags(StartOptionsInfo{})...))
		check(append([]string{cmd, "--dry-run", "--json"}, allRemote.Change().Flags(StartOptionsInfo{})...))
		check(append([]string{cmd}, restoreFlags(cur, every.Flags(cur))...))
	}
}

// PairAgain tries again while the restarted server cannot be reached.
func TestPairAgain(t *testing.T) {
	old := pairAgainGap
	pairAgainGap = time.Millisecond
	t.Cleanup(func() { pairAgainGap = old })
	a := NewAutoPairer(func(context.Context, []string) ([]byte, error) { return pairAnswer(goodCode, "full", "native"), nil })
	a.try, a.gap = 0, 0
	if ok, code := PairAgain(context.Background(), a, newFakeBackend(t, "fail")); ok || code != "unreachable" {
		t.Fatalf("unreachable: %v %q", ok, code)
	}
	if st := a.state[NativeTarget("termote").ID]; st == nil || st.count != 0 {
		t.Fatalf("minted while unreachable: %+v", st)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if ok, code := PairAgain(ctx, a, newFakeBackend(t, "fail")); ok || code != "unreachable" {
		t.Fatalf("cancelled: %v %q", ok, code)
	}
	if ok, code := PairAgain(context.Background(), a, newFakeBackend(t, "serve")); !ok || code != "" {
		t.Fatalf("paired: %v %q", ok, code)
	}
}

func TestStartConfirmText(t *testing.T) {
	cur := newFakeOptions().saved
	risky := []struct {
		name string
		next func(*StartOptionsInfo)
		want string
	}{
		{"no auth", func(n *StartOptionsInfo) { n.NoAuth = true }, "without a password"},
		{"lan", func(n *StartOptionsInfo) { n.LAN = true }, "Every device on your network"},
		{"tailscale", func(n *StartOptionsInfo) { n.Tailscale = "box.ts.net" }, "https://box.ts.net"},
		{"cloudflare", func(n *StartOptionsInfo) { n.Cloudflare = "t.example.com" }, "Cloudflare Access"},
		{"host", func(n *StartOptionsInfo) { n.AllowHosts = []string{"a.lan", "box.local"} }, "as box.local"},
		{"local user", func(n *StartOptionsInfo) { n.AllowLocalUsers = []string{"caddy"} }, "account caddy"},
		{"herdr", func(n *StartOptionsInfo) { n.AllowHerdrNoAuth = true }, "backend's socket"},
		{"hc", func(n *StartOptionsInfo) { n.AllowHcNoAuth = true }, "backend's socket"},
		{"header", func(n *StartOptionsInfo) { n.ProxyClientHeader = "X-Real-IP" }, "fake their address"},
		{"devices", func(n *StartOptionsInfo) { n.DevicesWillSignOut = true }, "pairs itself again"},
	}
	for _, c := range risky {
		next := cur
		c.next(&next)
		q := StartConfirmText("en", "This computer", StartPreview{Current: cur, Next: next})
		if !q.Risky || !strings.Contains(q.Message, c.want) || !strings.Contains(q.Message, "⚠") || !strings.Contains(q.Message, "restarts") {
			t.Errorf("%s: %+v", c.name, q)
		}
	}
	lan := cur
	lan.LAN = true
	for _, flags := range [][]string{{"--lan=true"}, {"--lan=true", "--trust-network"}} {
		q := StartConfirmText("en", "This computer", StartPreview{Current: cur, Next: lan, Flags: flags})
		if strings.Contains(q.Message, "become trusted") != (len(flags) == 2) {
			t.Errorf("%q:\n%s", flags, q.Message)
		}
	}
	next := cur
	next.AllowPaths, next.Mux, next.Port, next.Warnings = []string{"/home/u/notes"}, "herdr", 7700, []string{"LAN access is on"}
	own := StartConfirmText("en", "This computer", StartPreview{Current: cur, Next: cur, Fresh: true, OwnPassword: true, Password: "my own secret"})
	if !strings.Contains(own.Message, "The password you typed") || strings.Contains(own.Message, "show-password") || strings.Contains(own.Message, "my own secret") {
		t.Errorf("own password:\n%s", own.Message)
	}
	q := StartConfirmText("en", "This computer", StartPreview{Current: cur, Next: next, Fresh: true})
	for _, want := range []string{"/home/u/notes shows in Files", "belong to tmux", "Links to port 7680", "new password", "never shown", "Termote says: LAN access is on"} {
		if !strings.Contains(q.Message, want) {
			t.Errorf("plain change lacks %q:\n%s", want, q.Message)
		}
	}
	// Termote keeps only a hash: no command shows the new password.
	if strings.Contains(q.Message, "show-password") {
		t.Errorf("fresh points to show-password:\n%s", q.Message)
	}
	if q.Risky || strings.Contains(q.Message, "⚠") {
		t.Errorf("plain change marked risky:\n%s", q.Message)
	}
	// Saved without sign-in and with the web port off: opening the port
	// opens it without a password.
	offNoAuth := cur
	offNoAuth.NoAuth, offNoAuth.Web = true, false
	onNoAuth := offNoAuth
	onNoAuth.Web = true
	if q := StartConfirmText("en", "This computer", StartPreview{Current: offNoAuth, Next: onNoAuth}); !q.Risky || !strings.Contains(q.Message, "opens without sign-in") {
		t.Errorf("web on without sign-in: %+v", q)
	}
	cur.HasService = false
	if q := StartConfirmText("en", "WSL: Ubuntu", StartPreview{Current: cur, Next: cur}); !strings.Contains(q.Message, "starts with these options") {
		t.Errorf("first start: %s", q.Message)
	}
}
