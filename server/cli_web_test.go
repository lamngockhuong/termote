package main

import (
	"errors"
	"net/http"
	"strings"
	"testing"
)

// A config written before --web existed has no key: the port stays on. Web
// off is saved, in both formats, and read back.
func TestNoWebSavedAndRead(t *testing.T) {
	for _, goos := range []string{"linux", "windows"} {
		tc := newTestCLI(t, goos)
		if goos == "windows" {
			stubDPAPI(t)
		}
		if err := tc.saveConfig(savedConfig{Port: 7700, PasswordHash: testHash("p")}); err != nil {
			t.Fatal(err)
		}
		data := string(mustRead(t, tc.configFile()))
		if strings.Contains(data, "NO_WEB") || strings.Contains(data, "NoWeb") {
			t.Errorf("%s: web on is written: %s", goos, data)
		}
		if cfg, err := tc.loadConfig(); err != nil || cfg.NoWeb || cfg.webOff() {
			t.Fatalf("%s: no key: %+v %v", goos, cfg, err)
		}
		if err := tc.saveConfig(savedConfig{Port: 7700, PasswordHash: testHash("p"), NoWeb: true}); err != nil {
			t.Fatal(err)
		}
		if cfg, err := tc.loadConfig(); err != nil || !cfg.NoWeb || !cfg.webOff() {
			t.Fatalf("%s: web off not read back: %+v %v", goos, cfg, err)
		}
	}
	// An older release's Unix config: no TERMOTE_NO_WEB line at all.
	cfg, err := parseUnixConfig([]byte("TERMOTE_LAN=\"false\"\nTERMOTE_PORT=\"7680\"\n"), func() string { return "" })
	if err != nil || cfg.NoWeb {
		t.Fatalf("older config: %+v %v", cfg, err)
	}
	if (*savedConfig)(nil).webOff() {
		t.Error("no config reported web off")
	}
}

// stubDPAPI makes the Windows format work on any OS.
func stubDPAPI(t *testing.T) {
	t.Helper()
	protect, unprotect := dpapiProtect, dpapiUnprotect
	dpapiProtect = func(b []byte) ([]byte, error) { return append([]byte("x"), b...), nil }
	dpapiUnprotect = func(b []byte) ([]byte, error) { return b[1:], nil }
	t.Cleanup(func() { dpapiProtect, dpapiUnprotect = protect, unprotect })
}

func TestStartWebFlag(t *testing.T) {
	tc := newTestCLI(t, "linux")
	o, set, err := tc.parseStartArgs([]string{"--web=false"})
	if err != nil || !o.noWeb || !set["web"] {
		t.Fatalf("--web=false: %+v %v %v", o, set, err)
	}
	if o, set, err := tc.parseStartArgs([]string{"--web"}); err != nil || o.noWeb || !set["web"] {
		t.Fatalf("--web: %+v %v %v", o, set, err)
	}
	if o, set, err := tc.parseStartArgs(nil); err != nil || o.noWeb || set["web"] {
		t.Fatalf("no flag: %+v %v %v", o, set, err)
	}
	// Not given: the saved mode; given: it wins.
	o = startOptions{}
	mergeSaved(&o, map[string]bool{}, &savedConfig{NoWeb: true})
	if !o.noWeb {
		t.Error("saved web off not kept")
	}
	o = startOptions{}
	mergeSaved(&o, map[string]bool{"web": true}, &savedConfig{NoWeb: true})
	if o.noWeb {
		t.Error("--web did not turn the saved web off on")
	}
	o = startOptions{noWeb: true}
	mergeSaved(&o, map[string]bool{"web": true}, &savedConfig{})
	if !o.noWeb {
		t.Error("--web=false lost on merge")
	}
}

// Web off is refused while anything still reaches the port from elsewhere,
// and the message names the flags that clear each.
func TestValidateStartWebOffConflicts(t *testing.T) {
	tc := newTestCLI(t, "linux")
	base := startOptions{user: adminUser, mux: "tmux", noWeb: true}
	if err := tc.validateStart(&base); err != nil {
		t.Fatalf("web off alone: %v", err)
	}
	for _, c := range []struct {
		set  func(*startOptions)
		want string
	}{
		{func(o *startOptions) { o.lan = true }, "--lan=false"},
		{func(o *startOptions) { o.tailscale = "box.ts.net" }, "--no-tailscale"},
		{func(o *startOptions) { o.proxy.cloudflare = "term.example.com" }, "--no-cloudflare"},
		{func(o *startOptions) { o.proxy.proxyHeader = "X-Real-Ip" }, "--no-proxy-client-header"},
	} {
		o := base
		c.set(&o)
		err := tc.validateStart(&o)
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("want a refusal naming %s, got %v", c.want, err)
		}
		// With web on the same option is fine.
		o.noWeb = false
		if got := webOffConflicts(o); got != nil {
			t.Errorf("web on reports conflicts: %v", got)
		}
	}
	o := base
	o.lan, o.tailscale = true, "box.ts.net"
	if got := strings.Join(webOffConflicts(o), " "); got != "--lan=false --no-tailscale" {
		t.Errorf("both conflicts: %q", got)
	}
}

// A saved LAN setting refuses a plain --web=false before anything is
// saved or stopped; clearing it in the same command is accepted.
func TestStartWebOffRefusesSavedLAN(t *testing.T) {
	tc := newTestCLI(t, "linux")
	tc.runner.paths["tmux"] = true
	tc.saveConfig(savedConfig{Port: 7700, LAN: true, PasswordHash: testHash("p"), Mux: "tmux"})
	tc.procs = func() ([]procInfo, error) { t.Fatal("services touched"); return nil, nil }
	if code := tc.main([]string{"start", "--web=false"}); code != 2 || !strings.Contains(tc.stderr.String(), "--lan=false") {
		t.Fatalf("code %d stderr %q", code, tc.stderr.String())
	}
	if cfg, _ := tc.loadConfig(); cfg.NoWeb || !cfg.LAN {
		t.Fatalf("config changed by a refused start: %+v", cfg)
	}
}

func TestContainerUpRefusesWeb(t *testing.T) {
	tc := newTestCLI(t, "linux")
	for _, arg := range []string{"--web=false", "--web"} {
		if _, _, err := tc.parseContainerArgs([]string{arg}); err == nil || !strings.Contains(err.Error(), "native server only") {
			t.Errorf("%s: %v", arg, err)
		}
	}
	if _, _, err := tc.parseContainerArgs(nil); err != nil {
		t.Fatalf("no flag: %v", err)
	}
}

func TestWebOffOn(t *testing.T) {
	s := &savedConfig{NoWeb: true, Port: 7700}
	if !s.webOffOn(7700, 7680) || s.webOffOn(7681, 7680) {
		t.Error("web off on the saved port only")
	}
	if !(&savedConfig{NoWeb: true}).webOffOn(7680, 7680) {
		t.Error("web off on the default port")
	}
	// A container saved on the same port may be the one listening there.
	s.Container = &containerConfig{Port: 7700}
	if s.webOffOn(7700, 7680) {
		t.Error("the container's port taken as web off")
	}
	if (&savedConfig{Port: 7700}).webOffOn(7700, 7680) {
		t.Error("web on reported off")
	}
	var none *savedConfig
	if none.webOffOn(7680, 7680) {
		t.Error("no config reported off")
	}
}

func TestNoWebDowngrade(t *testing.T) {
	off := &savedConfig{NoWeb: true}
	if err := noWebDowngrade(off, 7680, "2.37.0"); err == nil || !strings.Contains(err.Error(), "termote start --web") {
		t.Errorf("downgrade below %s with web off: %v", firstNoWebVersion, err)
	}
	for _, c := range []struct {
		saved  *savedConfig
		target string
	}{{off, firstNoWebVersion}, {off, "3.0.0"}, {&savedConfig{}, "1.0.0"}, {nil, "1.0.0"}} {
		if err := noWebDowngrade(c.saved, 7680, c.target); err != nil {
			t.Errorf("%+v -> %s refused: %v", c.saved, c.target, err)
		}
	}
}

// Sign-in links need a port to post the token to.
func TestSignInLinkWebOff(t *testing.T) {
	tc := newTestCLI(t, "linux")
	// resolveLink gives no link with web off.
	info := linkInfo{report: statusReport{Running: true, Auth: true, Web: false, Port: 7700}, appLink: "termote://open?group=g&tab=t"}
	if _, err := tc.loginLinkFile(info); !errors.Is(err, errWebOff) {
		t.Errorf("loginLinkFile: %v", err)
	}
	if _, err := tc.openApp(info); !errors.Is(err, errWebOff) {
		t.Errorf("openApp: %v", err)
	}
	if tc.runner.called("xdg-open") {
		t.Error("opened a browser with web off")
	}
}

// The panel shows web off and offers no link to open or copy.
func TestPanelWebOff(t *testing.T) {
	tc := newTestCLI(t, "linux")
	info := linkInfo{report: statusReport{Running: true, Status: "ok", Version: "1.0.0", Backend: "tmux", Web: false, URLs: accessURLs{LAN: []string{}}},
		appLink: "termote://open?group=g&tab=t"}
	tc.drawPanel(info, true, "")
	out := tc.stdout.String()
	if !strings.Contains(out, "Web: off") || strings.Contains(out, "o open") || strings.Contains(out, "Local:") || strings.Contains(out, "█") ||
		strings.Contains(out, "termote://") {
		t.Fatalf("panel with web off:\n%s", out)
	}
	if !strings.Contains(out, "x stop") {
		t.Errorf("panel lost its stop key:\n%s", out)
	}
}

// The server refuses a web-off config that still names something reaching
// the port, and web off with no socket dir.
func TestValidateConfigWebOff(t *testing.T) {
	base := serveConfig{User: "admin", Pass: "p", NoWeb: true}
	if err := validateConfig(base); err != nil {
		t.Fatalf("web off alone: %v", err)
	}
	for name, set := range map[string]func(*serveConfig){
		"lan":       func(c *serveConfig) { c.AllowLocalAddr = true },
		"tailscale": func(c *serveConfig) { c.Tailscale = "box.ts.net" },
		"cf":        func(c *serveConfig) { c.Cloudflare = "term.example.com" },
		"header":    func(c *serveConfig) { c.ProxyClientHeader = "X-Real-Ip" },
	} {
		c := base
		set(&c)
		if err := validateConfig(c); err == nil || !strings.Contains(err.Error(), "--web=false") {
			t.Errorf("%s: %v", name, err)
		}
	}
	if cfg := serveConfigFromSaved(savedConfig{NoWeb: true}, 7680); !cfg.NoWeb {
		t.Error("NoWeb not carried to the server")
	}
	s, err := serveSockets(&http.Server{}, serveConfig{NoWeb: true}, "7680", func() { t.Error("onOpen ran without a socket") })
	if err == nil {
		t.Error("web off without a socket dir accepted")
	}
	s.cleanup()
	<-s.done
	// Web on without a socket dir runs on TCP alone.
	opened := false
	if s, err := serveSockets(&http.Server{}, serveConfig{}, "7680", func() { opened = true }); err != nil || !opened {
		t.Errorf("web on without a socket dir: %v (onOpen %v)", err, opened)
	} else {
		<-s.done
	}
}

func TestShowAccessInfoWebOff(t *testing.T) {
	tc := newTestCLI(t, "linux")
	tc.showAccessInfo(startOptions{port: 7680, mux: "tmux", noWeb: true}, authResult{})
	out := tc.stdout.String()
	if !strings.Contains(out, "Web: off") || strings.Contains(out, "Local: http") || !strings.Contains(out, "termote start --web") {
		t.Fatalf("access info with web off:\n%s", out)
	}
}

func TestHelpListsWeb(t *testing.T) {
	tc := newTestCLI(t, "linux")
	tc.main([]string{"help"})
	if !strings.Contains(tc.stdout.String(), "--web[=false]") {
		t.Fatalf("help does not list --web:\n%s", tc.stdout.String())
	}
	if !strings.Contains(agentGuide, "--web=false") || !strings.Contains(agentGuide, "`web`") {
		t.Error("agent guide does not document web off")
	}
	// url's termote:// link with web off, and the status field that says so.
	if !strings.Contains(tc.stdout.String(), "termote://open?") || !strings.Contains(agentGuide, "termote://open?") || !strings.Contains(agentGuide, "`appLink`") {
		t.Error("help or agent guide does not document url's termote:// link")
	}
}

// update refuses a release that would ignore web off and open the port,
// before anything is downloaded or stopped.
func TestUpdateRefusesBelowNoWebVersion(t *testing.T) {
	tc, _, svc := setupUpdate(t)
	cfg, _ := tc.loadConfig()
	cfg.NoWeb = true
	tc.saveConfig(*cfg)
	if code := tc.main([]string{"update", "--version", "0.1.0"}); code != 1 || !strings.Contains(tc.stderr.String(), "termote start --web") {
		t.Fatalf("code %d\n%s", code, tc.stderr.String())
	}
	if len(svc.calls) != 0 || tc.currentVersion() != "1.0.0" || fileExists(tc.versionBinary("0.1.0")) {
		t.Fatalf("update went ahead: calls %v, current %s", svc.calls, tc.currentVersion())
	}
}

// restart --web=false refuses a saved LAN, Tailscale, Cloudflare or proxy
// header, and a password it cannot read, before the server stops, naming
// the restart that turns them off with it.
func TestRestartWebOffRefusals(t *testing.T) {
	for _, c := range []struct {
		cfg  savedConfig
		want string
	}{
		{savedConfig{Port: 7700, LAN: true, PasswordHash: testHash("p"), Mux: "tmux"}, "--lan=false"},
		{savedConfig{Port: 7700, Tailscale: "box.ts.net", PasswordHash: testHash("p"), Mux: "tmux"}, "--no-tailscale"},
		{savedConfig{Port: 7700, Cloudflare: "t.example.com", ProxyClientHeader: "CF-Connecting-IP", PasswordHash: testHash("p"), Mux: "tmux"}, "--no-cloudflare --no-proxy-client-header"},
	} {
		tc := newTestCLI(t, "linux")
		tc.saveConfig(c.cfg)
		svc := &fakeService{c: tc.cli}
		tc.testSupervisors = []supervisor{svc}
		hint := "termote restart --web=false " + c.want
		if code := tc.main([]string{"restart", "--web=false"}); code != 2 || !strings.Contains(tc.stderr.String(), hint) {
			t.Errorf("%+v: code %d stderr %q", c.cfg, code, tc.stderr.String())
		}
		// The command the refusal names passes the checks.
		tc.stderr.Reset()
		args := append([]string{"restart", "--dry-run", "--web=false"}, strings.Fields(c.want)...)
		if code := tc.main(args); code != 0 {
			t.Errorf("%v: code %d stderr %q", args, code, tc.stderr.String())
		}
		if cfg, _ := tc.loadConfig(); cfg.NoWeb {
			t.Errorf("%+v: config changed by a refused restart", c.cfg)
		}
		if len(svc.calls) != 0 {
			t.Errorf("%+v: service touched: %v", c.cfg, svc.calls)
		}
	}
}
