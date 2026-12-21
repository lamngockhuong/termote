package main

import (
	"errors"
	"flag"
	"io"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// stubPorts makes the ports busy says true for in use, every other one free,
// and the OS hand out osPort.
func stubPorts(t *testing.T, busy func(int) bool, osPort int) {
	t.Helper()
	oldFree, oldOS, oldOwner := portFreeFunc, osPortFunc, listenerOwnerOf
	t.Cleanup(func() { portFreeFunc, osPortFunc, listenerOwnerOf = oldFree, oldOS, oldOwner })
	// The stand-in holders of busy ports are this user's.
	listenerOwnerOf = func(int) listenerOwner { return listenerTrustedOwner }
	portFreeFunc = func(_ string, p int) error {
		if busy(p) {
			return errors.New("address already in use")
		}
		return nil
	}
	osPortFunc = func(string) (int, error) {
		if osPort == 0 {
			return 0, errors.New("no port")
		}
		return osPort, nil
	}
}

func busyPorts(ports ...int) func(int) bool {
	return func(p int) bool { return slices.Contains(ports, p) }
}

func TestPortCandidates(t *testing.T) {
	for def, want := range map[int][]int{
		7680:  {7680, 17680, 27680, 37680, 47680},
		7690:  {7690, 17690, 27690, 37690, 47690},
		60000: {60000},
		30000: {30000, 40000, 50000, 60000},
	} {
		if got := portCandidates(def); !slices.Equal(got, want) {
			t.Errorf("portCandidates(%d) = %v, want %v", def, got, want)
		}
	}
}

func TestPickPort(t *testing.T) {
	for _, c := range []struct {
		name    string
		current int
		busy    []int
		skip    []int
		osPort  int
		want    int
		wantErr bool
	}{
		{name: "default busy", current: 7680, busy: []int{7680}, want: 17680},
		{name: "two busy", current: 7680, busy: []int{7680, 17680}, want: 27680},
		{name: "a moved port busy goes back to the default", current: 17680, busy: []int{17680}, want: 7680},
		{name: "skipped", current: 7680, busy: []int{7680}, skip: []int{17680}, want: 27680},
		{name: "all candidates busy", current: 7680, busy: portCandidates(7680), osPort: 51234, want: 51234},
		{name: "the OS port is ruled out", current: 7680, busy: portCandidates(7680), skip: []int{51234}, osPort: 51234, wantErr: true},
		{name: "nothing free", current: 7680, busy: portCandidates(7680), wantErr: true},
	} {
		t.Run(c.name, func(t *testing.T) {
			stubPorts(t, busyPorts(c.busy...), c.osPort)
			got, err := pickPort("127.0.0.1", c.current, 7680, busyPorts(c.skip...))
			if c.wantErr {
				if err == nil || !strings.Contains(err.Error(), "7680, 17680, 27680, 37680, 47680") {
					t.Fatalf("got %d, err %v", got, err)
				}
				return
			}
			if err != nil || got != c.want {
				t.Fatalf("got %d, err %v, want %d", got, err, c.want)
			}
		})
	}
}

// The OS really hands out a free port.
func TestOSAssignedPort(t *testing.T) {
	p, err := osAssignedPort("127.0.0.1")
	if err != nil || p < 1 || p > 65535 {
		t.Fatalf("port %d err %v", p, err)
	}
}

func TestPortFlag(t *testing.T) {
	for _, c := range []struct {
		arg  string
		port int
		auto bool
		bad  bool
	}{
		{arg: "auto", auto: true},
		{arg: "0"},
		{arg: "7700", port: 7700},
		{arg: "65535", port: 65535},
		{arg: "70000", bad: true},
		{arg: "-1", bad: true},
		{arg: "abc", bad: true},
		{arg: "Auto", bad: true},
	} {
		var port int
		var auto bool
		fs := flag.NewFlagSet("t", flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		fs.Var(portFlag{&port, &auto}, "port", "")
		err := fs.Parse([]string{"--port", c.arg})
		if c.bad {
			if err == nil {
				t.Errorf("%s: accepted", c.arg)
			}
			continue
		}
		if err != nil || port != c.port || auto != c.auto {
			t.Errorf("%s: port %d auto %v err %v", c.arg, port, auto, err)
		}
	}
	if (portFlag{}).String() != "" {
		t.Error("zero portFlag has a value")
	}
}

func TestMergePort(t *testing.T) {
	for _, c := range []struct {
		name        string
		port        int
		auto, set   bool
		savedPort   int
		savedPinned bool
		wantPort    int
		wantPinned  bool
	}{
		{name: "nothing saved", wantPort: 0},
		{name: "saved moved port stays", savedPort: 17680, wantPort: 17680},
		{name: "saved pinned port stays pinned", savedPort: 9000, savedPinned: true, wantPort: 9000, wantPinned: true},
		{name: "--port pins", port: 7680, set: true, savedPort: 17680, wantPort: 7680, wantPinned: true},
		{name: "--port 0 pins the default", set: true, savedPort: 17680, wantPort: 0, wantPinned: true},
		{name: "auto keeps a moved port", auto: true, set: true, savedPort: 17680, wantPort: 17680},
		{name: "auto drops a pinned port", auto: true, set: true, savedPort: 9000, savedPinned: true, wantPort: 0},
		{name: "auto without a saved port", auto: true, set: true, wantPort: 0},
	} {
		port, pinned := mergePort(c.port, c.auto, c.set, c.savedPort, c.savedPinned)
		if port != c.wantPort || pinned != c.wantPinned {
			t.Errorf("%s: port %d pinned %v, want %d %v", c.name, port, pinned, c.wantPort, c.wantPinned)
		}
	}
}

func TestAutoPortAllowed(t *testing.T) {
	if !autoPortAllowed(false, proxyFlags{}) {
		t.Error("an unpinned port without a tunnel may move")
	}
	if autoPortAllowed(true, proxyFlags{}) {
		t.Error("a pinned port moved")
	}
	if autoPortAllowed(false, proxyFlags{cloudflare: "t.example.com"}) {
		t.Error("a port a Cloudflare Tunnel points at moved")
	}
	if autoPortAllowed(false, proxyFlags{proxyHeader: "X-Real-Ip"}) {
		t.Error("a port a proxy points at moved")
	}
}

// PortPinned is saved on both sides and read back; a config saved before
// it existed pins a port other than the default, the default stays free to
// move.
func TestPortPinnedConfig(t *testing.T) {
	for _, goos := range []string{"linux", "windows"} {
		t.Run(goos, func(t *testing.T) {
			tc := newTestCLI(t, goos)
			def := tc.defaultPort()
			tc.saveConfig(savedConfig{Port: 17680, PortPinned: false, Container: &containerConfig{Port: 9000, PortPinned: true}})
			cfg, err := tc.loadConfig()
			if err != nil || cfg.Port != 17680 || cfg.PortPinned || cfg.Container.Port != 9000 || !cfg.Container.PortPinned {
				t.Fatalf("round trip: %+v %+v %v", cfg, cfg.Container, err)
			}
			for _, c := range []struct {
				native, container int
				pinned, ccPinned  bool
			}{
				{native: def, container: containerPort},
				{native: 9000, container: 9001, pinned: true, ccPinned: true},
				{native: 0, container: 0},
			} {
				var data string
				if goos == "windows" {
					data = `{"Lan":false,"NoAuth":false,"Port":` + strconv.Itoa(c.native) + `,"Tailscale":"","EncryptedPass":"","SavedAt":"","Container":{"Lan":false,"NoAuth":false,"Port":` + strconv.Itoa(c.container) + `}}`
				} else {
					data = "TERMOTE_PORT=\"" + strconv.Itoa(c.native) + "\"\nTERMOTE_CONTAINER_PORT=\"" + strconv.Itoa(c.container) + "\"\n"
				}
				writeFile(t, tc.configFile(), data)
				cfg, err := tc.loadConfig()
				if err != nil || cfg.PortPinned != c.pinned || cfg.Container.PortPinned != c.ccPinned {
					t.Errorf("old config %d/%d: pinned %v/%v, want %v/%v (%v)", c.native, c.container, cfg.PortPinned, cfg.Container.PortPinned, c.pinned, c.ccPinned, err)
				}
			}
		})
	}
}

// A version that does not know the new keys still reads the config: the
// Unix parser skips keys it does not know, JSON fields it does not know.
func TestConfigUnknownKeysIgnored(t *testing.T) {
	cfg, err := parseUnixConfig([]byte("TERMOTE_PORT=\"7700\"\nTERMOTE_SOME_LATER_KEY=\"true\"\n"), func() string { return "" })
	if err != nil || cfg.Port != 7700 {
		t.Fatalf("unix: %+v %v", cfg, err)
	}
	cfg, err = parseWindowsConfig([]byte(`{"Port":7700,"SomeLaterKey":true}`))
	if err != nil || cfg.Port != 7700 {
		t.Fatalf("windows: %+v %v", cfg, err)
	}
}

// start --dry-run reports the port it would move to, and every case that
// keeps a port in use refuses instead.
func TestStartDryRunPortMoves(t *testing.T) {
	newCLI := func(t *testing.T, saved *savedConfig) *testCLI {
		tc := newTestCLI(t, "linux")
		tc.runner.paths["tmux"] = true
		if saved != nil {
			tc.saveConfig(*saved)
		}
		return tc
	}
	stubPorts(t, busyPorts(7680), 0)

	r := dryRun(t, newCLI(t, nil), "start", "--dry-run", "--json")
	if r.Port != 17680 || !r.PortMoved || r.PreviousPort != 7680 {
		t.Fatalf("default port busy: %+v", r)
	}
	// A moved port stays, though the default is busy or not.
	r = dryRun(t, newCLI(t, &savedConfig{Port: 17680, PasswordHash: testHash("p")}), "start", "--dry-run", "--json")
	if r.Port != 17680 || r.PortMoved || r.PreviousPort != 0 {
		t.Fatalf("moved port: %+v", r)
	}
	// --port auto lets a pinned port move.
	r = dryRun(t, newCLI(t, &savedConfig{Port: 7680, PortPinned: true, PasswordHash: testHash("p")}), "start", "--dry-run", "--json", "--port", "auto")
	if r.Port != 17680 || !r.PortMoved {
		t.Fatalf("--port auto: %+v", r)
	}
	// The text form says it too.
	tc := newCLI(t, nil)
	if code := tc.main([]string{"start", "--dry-run"}); code != 0 || !strings.Contains(tc.stdout.String(), "Port 7680 is in use; using 17680. Pin one with --port <port>") {
		t.Fatalf("text: %d %s %s", code, tc.stdout.String(), tc.stderr.String())
	}

	for _, c := range []struct {
		name  string
		saved *savedConfig
		args  []string
		want  string
	}{
		{name: "--port given", args: []string{"--port", "7680"}, want: "stop it or choose --port"},
		{name: "pinned before", saved: &savedConfig{Port: 7680, PortPinned: true, PasswordHash: testHash("p")}, want: "stop it or choose --port"},
		{name: "cloudflare", args: []string{"--cloudflare", "t.example.com"}, want: "Cloudflare Tunnel points at it"},
		{name: "proxy header", args: []string{"--proxy-client-header", "X-Real-Ip"}, want: "proxy you run points at it"},
	} {
		tc := newCLI(t, c.saved)
		if code := tc.main(append([]string{"start", "--dry-run", "--json"}, c.args...)); code != 1 || !strings.Contains(tc.stderr.String(), c.want) {
			t.Errorf("%s: code %d stderr %q", c.name, code, tc.stderr.String())
		}
	}
}

// The running server's own port is free only once it stops, so neither
// the dry run nor the plan moves it while it runs.
func TestStartDryRunKeepsTheRunningServersPort(t *testing.T) {
	tc := newTestCLI(t, "linux")
	tc.runner.paths["tmux"] = true
	tc.saveConfig(savedConfig{Port: 7680, PasswordHash: testHash("p"), Mux: "tmux"})
	// Running: Status reports it (no real listener needed).
	tc.testSupervisors = []supervisor{&fakeService{c: tc.cli, port: 7680, srv: &http.Server{}}}
	stubPorts(t, busyPorts(7680), 0)
	r := dryRun(t, tc, "start", "--dry-run", "--json")
	if r.Port != 7680 || r.PortMoved {
		t.Fatalf("%+v", r)
	}
}

// The native server never moves to the container's saved port: the CLI
// sends the container's password there.
func TestStartSkipsTheContainersPort(t *testing.T) {
	tc := newTestCLI(t, "linux")
	tc.runner.paths["tmux"] = true
	tc.saveConfig(savedConfig{Container: &containerConfig{Port: 17680}})
	stubPorts(t, busyPorts(7680), 0)
	r := dryRun(t, tc, "start", "--dry-run", "--json")
	if r.Port != 27680 || !r.PortMoved {
		t.Fatalf("%+v", r)
	}
}

// container up moves a port it was not given that is in use (the native
// server holds 7680) and saves it unpinned; one given with --port is
// refused as before.
func TestContainerUpPortMoves(t *testing.T) {
	cc := newContainerCLI(t)
	free := freePort(t)
	// Every candidate is busy, so the port is the OS's: one really free,
	// which the fake container listens on.
	stubPorts(t, busyPorts(portCandidates(containerPort)...), free)
	if code := cc.main([]string{"container", "up"}); code != 0 {
		t.Fatalf("code %d stderr %q", code, cc.stderr.String())
	}
	if p := cc.runArgs[slices.Index(cc.runArgs, "-p")+1]; p != "127.0.0.1:"+strconv.Itoa(free)+":7680" {
		t.Fatalf("published %s", p)
	}
	if !strings.Contains(cc.stdout.String(), "Port 7680 is in use; using "+strconv.Itoa(free)) {
		t.Errorf("move not reported: %s", cc.stdout.String())
	}
	cfg, _ := cc.loadConfig()
	if cfg.Container.Port != free || cfg.Container.PortPinned {
		t.Fatalf("saved %+v", cfg.Container)
	}

	cc = newContainerCLI(t)
	cc.stderr.Reset()
	if code := cc.main([]string{"container", "up", "--port", "7680"}); code != 1 || !strings.Contains(cc.stderr.String(), "is the native server running?") {
		t.Fatalf("pinned: code %d stderr %q", code, cc.stderr.String())
	}
	if cc.runArgs != nil {
		t.Fatal("container started on a busy pinned port")
	}
}

// On Windows the registered native server's saved port is skipped by a port
// that may move, and refused when given with --port.
func TestContainerUpSkipsTheNativePortOnWindows(t *testing.T) {
	cc := newContainerCLI(t)
	cc.goos = "windows"
	free := freePort(t)
	cc.saveConfig(savedConfig{Port: 7680, PortPinned: true})
	cc.testSupervisors = []supervisor{&fakeService{c: cc.cli, port: 7680}}
	// 17680 to 47680 are busy, so the port is the OS's.
	stubPorts(t, busyPorts(portCandidates(containerPort)[1:]...), free)
	if code := cc.main([]string{"container", "up", "--port", "7680"}); code != 2 || !strings.Contains(cc.stderr.String(), "registered native server's") {
		t.Fatalf("pinned: code %d stderr %q", code, cc.stderr.String())
	}
	cc.stderr.Reset()
	if code := cc.main([]string{"container", "up"}); code != 0 {
		t.Fatalf("code %d stderr %q", code, cc.stderr.String())
	}
	if p := cc.runArgs[slices.Index(cc.runArgs, "-p")+1]; p != "127.0.0.1:"+strconv.Itoa(free)+":7680" {
		t.Fatalf("published %s", p)
	}
}

// A port another user's process listens on is not moved off: links and
// the installed app would still open it and reach that process.
func TestPortHeldByAnotherUserIsNotMoved(t *testing.T) {
	stubPorts(t, busyPorts(7680), 0)
	listenerOwnerOf = func(p int) listenerOwner {
		if p == 7680 {
			return listenerOtherOwner
		}
		return listenerNoneSeen
	}
	tc := newTestCLI(t, "linux")
	tc.runner.paths["tmux"] = true
	if code := tc.main([]string{"start", "--dry-run", "--json"}); code != 1 || !strings.Contains(tc.stderr.String(), "held by a process of another user") {
		t.Fatalf("code %d stderr %q", code, tc.stderr.String())
	}
	cc := newContainerCLI(t)
	if code := cc.main([]string{"container", "up"}); code != 1 || !strings.Contains(cc.stderr.String(), "held by a process of another user") {
		t.Fatalf("container: code %d stderr %q", code, cc.stderr.String())
	}
	if cc.runArgs != nil {
		t.Fatal("container started")
	}
}

// After rm -f, the old container's own port still in use moves, and the
// Tailscale mapping follows it from the old port.
func TestContainerUpMovesItsOwnPortAfterRemove(t *testing.T) {
	old := containerPortRelease
	t.Cleanup(func() { containerPortRelease = old })
	containerPortRelease = 0
	cc := newContainerCLI(t)
	own, free := 47123, freePort(t)
	cc.saveConfig(savedConfig{Container: &containerConfig{Port: own, Tailscale: "box.ts.net", Mux: "tmux"}})
	cc.runner.paths["tailscale"] = true
	cc.runner.outputs["tailscale serve status --json"] = `{"Web":{"box.ts.net:443":{"Handlers":{"/":{"Proxy":"http://127.0.0.1:` + strconv.Itoa(own) + `"}}}}}`
	serve := "tailscale serve --bg --https=443 http://127.0.0.1:" + strconv.Itoa(free)
	cc.runner.outputs[serve] = ""
	stubPorts(t, busyPorts(append(portCandidates(containerPort), own)...), free)
	if code := cc.main([]string{"container", "up"}); code != 0 {
		t.Fatalf("code %d stderr %q", code, cc.stderr.String())
	}
	if !cc.runner.called(serve) {
		t.Errorf("Tailscale not moved to %d", free)
	}
	if !cc.runner.called("docker rm -f termote") {
		t.Error("old container not removed")
	}
	if cfg, _ := cc.loadConfig(); cfg.Container.Port != free {
		t.Fatalf("saved %+v", cfg.Container)
	}
}

// On every OS the container never moves to the native server's saved port.
func TestContainerUpSkipsTheNativeSavedPort(t *testing.T) {
	cc := newContainerCLI(t)
	free := freePort(t)
	cc.saveConfig(savedConfig{Port: 17680})
	stubPorts(t, busyPorts(7680, 27680, 37680, 47680), free)
	if code := cc.main([]string{"container", "up"}); code != 0 {
		t.Fatalf("code %d stderr %q", code, cc.stderr.String())
	}
	if p := cc.runArgs[slices.Index(cc.runArgs, "-p")+1]; p != "127.0.0.1:"+strconv.Itoa(free)+":7680" {
		t.Fatalf("published %s", p)
	}
}
