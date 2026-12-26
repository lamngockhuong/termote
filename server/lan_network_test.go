package main

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

const (
	testMACHome  = "02:00:5e:10:00:01"
	testMACOther = "02:00:5e:20:00:02"
)

func testLink(index int, name, addr, gw string) lanLink {
	p := netip.MustParsePrefix(addr)
	l := lanLink{Index: index, Name: name, Addr: p.Addr(), Subnet: p.Masked()}
	if gw != "" {
		l.Gateway = netip.MustParseAddr(gw)
	}
	return l
}

func testNet(gw, mac, subnet string) lanNetwork {
	return lanNetwork{Gateway: netip.MustParseAddr(gw), MAC: mac, Subnet: netip.MustParsePrefix(subnet)}
}

// fakeLAN is a system whose links and gateways a test sets. A gateway answers
// with the MAC in macs, by card name; "" is silent.
type fakeLAN struct {
	mu        sync.Mutex
	supported bool
	supErr    error
	list      []lanLink
	linksErr  error
	macs      map[string]string
	// cached is the MAC an unasked neighbour table still holds, with when it
	// was confirmed.
	cached  map[string]lanSeen
	noTable bool
	reads   int
	asks    map[string]int
	// onLinks runs in each read of the links, unlocked.
	onLinks func()
}

func newFakeLAN(links ...lanLink) *fakeLAN {
	return &fakeLAN{supported: true, list: links, macs: map[string]string{}, cached: map[string]lanSeen{}, asks: map[string]int{}}
}

func (f *fakeLAN) set(change func()) {
	f.mu.Lock()
	defer f.mu.Unlock()
	change()
}

func (f *fakeLAN) counts(name string) (reads, asks int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.reads, f.asks[name]
}

func (f *fakeLAN) system() lanSystem {
	return lanSystem{
		supported: func() (bool, error) {
			f.mu.Lock()
			defer f.mu.Unlock()
			return f.supported, f.supErr
		},
		links: func() ([]lanLink, error) {
			f.mu.Lock()
			f.reads++
			on, list, err := f.onLinks, slices.Clone(f.list), f.linksErr
			f.mu.Unlock()
			if on != nil {
				on()
			}
			return list, err
		},
		table: func(l lanLink) string {
			f.mu.Lock()
			defer f.mu.Unlock()
			if f.noTable {
				return ""
			}
			return f.macs[l.Name]
		},
		confirm: func(_ context.Context, l lanLink, since time.Time) (string, time.Time, bool) {
			f.mu.Lock()
			defer f.mu.Unlock()
			f.asks[l.Name]++
			if mac := f.macs[l.Name]; mac != "" {
				// Past the tick the reader began at: Windows' clock is
				// coarse, and only a later confirmation counts.
				return mac, time.Now().Add(time.Millisecond), true
			}
			if c, ok := f.cached[l.Name]; ok {
				return c.mac, c.at, true
			}
			return "", time.Time{}, false
		},
	}
}

func testReader(f *fakeLAN) *lanReader {
	r := newLANReader(f.system())
	r.wait, r.otherWait = 300*time.Millisecond, 50*time.Millisecond
	return r
}

func homeLAN() *fakeLAN {
	f := newFakeLAN(testLink(2, "eth0", "192.0.2.10/24", "192.0.2.1"))
	f.macs["eth0"] = testMACHome
	return f
}

var testHome = testNet("192.0.2.1", testMACHome, "192.0.2.0/24")

func TestLANNetworkConclude(t *testing.T) {
	other := testNet("192.0.2.1", testMACOther, "192.0.2.0/24")
	link := testLink(3, "tun0", "198.51.100.2/32", "")
	for name, c := range map[string]struct {
		r    lanReading
		want lanState
	}{
		"unsupported":         {lanReading{Unsupported: true, Networks: []lanNetwork{other}}, lanUnsupported},
		"strange":             {lanReading{Networks: []lanNetwork{other}}, lanUnknown},
		"strange beside home": {lanReading{Networks: []lanNetwork{testHome, other}}, lanUnknown},
		"home":                {lanReading{Networks: []lanNetwork{testHome}}, lanTrusted},
		"home and a VPN":      {lanReading{Networks: []lanNetwork{testHome}, Unidentified: []lanLink{link}}, lanTrusted},
		"only unidentified":   {lanReading{Unidentified: []lanLink{link}}, lanUnidentified},
		"failed":              {lanReading{Failed: true}, lanUnidentified},
		"nothing":             {lanReading{}, lanOffline},
	} {
		if got := concludeLAN(c.r, func(n lanNetwork) bool { return n == testHome }); got != c.want {
			t.Errorf("%s: %s, want %s", name, got, c.want)
		}
	}
}

func TestLANNetworkLinksOf(t *testing.T) {
	pre := func(s ...string) (out []netip.Prefix) {
		for _, p := range s {
			out = append(out, netip.MustParsePrefix(p))
		}
		return out
	}
	gw := netip.MustParseAddr("192.0.2.1")
	links := linksOf([]lanCard{
		{Index: 1, Name: "docker0", Prefixes: pre("172.17.0.1/16")},
		{Index: 2, Name: "eth0", Real: true, Prefixes: pre("192.0.2.10/24", "198.51.100.10/24"), Gateways: []netip.Addr{gw}, Default: true},
		{Index: 3, Name: "wlan0", Real: true, Prefixes: pre("203.0.113.5/24")},
		{Index: 4, Name: "tun0", Default: true, Prefixes: pre("198.51.100.77/32")},
		{Index: 5, Name: "eth9", Real: true, Prefixes: pre("169.254.3.4/16", "127.0.0.5/8", "2001:db8::1/64")},
		{Index: 6, Name: "ppp0", Prefixes: pre("198.51.100.9/32"), Gateways: []netip.Addr{gw}},
	})
	want := []lanLink{
		testLink(2, "eth0", "192.0.2.10/24", "192.0.2.1"),
		testLink(2, "eth0", "198.51.100.10/24", ""),
		testLink(3, "wlan0", "203.0.113.5/24", ""),
		testLink(4, "tun0", "198.51.100.77/32", ""),
		testLink(6, "ppp0", "198.51.100.9/32", "192.0.2.1"),
	}
	if !slices.Equal(links, want) {
		t.Errorf("links:\n%v\nwant\n%v", links, want)
	}
}

func TestLANNetworkIPv4Prefixes(t *testing.T) {
	got := ipv4Prefixes([]net.Addr{
		&net.IPNet{IP: net.ParseIP("192.0.2.10"), Mask: net.CIDRMask(24, 32)},
		&net.IPNet{IP: net.ParseIP("192.0.2.11"), Mask: net.CIDRMask(120, 128)},
		&net.IPNet{IP: net.ParseIP("2001:db8::1"), Mask: net.CIDRMask(64, 128)},
		&net.IPNet{IP: net.ParseIP("192.0.2.12"), Mask: net.IPMask{255, 0, 255, 0}},
		&net.IPNet{IP: net.ParseIP("192.0.2.13"), Mask: net.CIDRMask(8, 128)},
		&net.TCPAddr{},
	})
	want := []netip.Prefix{netip.MustParsePrefix("192.0.2.10/24"), netip.MustParsePrefix("192.0.2.11/24")}
	if !slices.Equal(got, want) {
		t.Errorf("prefixes: %v", got)
	}
}

func TestLANNetworkMAC(t *testing.T) {
	for _, bad := range [][]byte{nil, {1, 2, 3}, {0, 0, 0, 0, 0, 0}, {255, 255, 255, 255, 255, 255}, {1, 0, 0x5e, 0, 0, 1}, make([]byte, 8)} {
		if got := lanMAC(bad); got != "" {
			t.Errorf("lanMAC(%v) = %q", bad, got)
		}
	}
	if got := lanMAC([]byte{2, 0, 0x5e, 0x10, 0, 1}); got != testMACHome {
		t.Errorf("lanMAC = %q", got)
	}
}

func TestLANNetworkShownLinkName(t *testing.T) {
	for in, want := range map[string]string{
		"eth0": "eth0", "Wi-Fi": "Wi-Fi", "enx02005e100001": "enx…", "": "",
	} {
		if got := shownLinkName(in); got != want {
			t.Errorf("shownLinkName(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestLANNetworkRead(t *testing.T) {
	f := homeLAN()
	r := testReader(f)
	for range 3 {
		got := r.read(context.Background(), false)
		if !slices.Equal(got.Networks, []lanNetwork{testHome}) || len(got.Unidentified) != 0 {
			t.Fatalf("read: %+v", got)
		}
	}
	if _, asks := f.counts("eth0"); asks != 1 {
		t.Errorf("a MAC just confirmed was asked for %d times", asks)
	}
	// Two cards on one network are one network.
	f.set(func() {
		f.list = append(f.list, testLink(3, "wlan0", "192.0.2.11/24", "192.0.2.1"))
		f.macs["wlan0"] = testMACHome
	})
	if got := r.read(context.Background(), false); !slices.Equal(got.Networks, []lanNetwork{testHome}) {
		t.Errorf("two cards: %+v", got)
	}
	// Another home: same gateway address and subnet, another router.
	f.set(func() { f.macs["wlan0"] = testMACOther })
	if got := r.read(context.Background(), false); len(got.Networks) != 2 {
		t.Errorf("two routers with one address: %+v", got)
	}
}

// A MAC left over from another network, confirmed before the links changed,
// never counts: not trusted until the gateway of now is confirmed.
func TestLANNetworkOldMACNotTaken(t *testing.T) {
	f := homeLAN()
	r := testReader(f)
	r.read(context.Background(), false)
	f.set(func() {
		// Same gateway address and subnet, another lease; the gateway is
		// silent and the table keeps home's MAC.
		f.list = []lanLink{testLink(2, "eth0", "192.0.2.99/24", "192.0.2.1")}
		f.macs["eth0"] = ""
		f.cached["eth0"] = lanSeen{testMACHome, time.Now().Add(-time.Second)}
	})
	if got := r.read(context.Background(), false); len(got.Networks) != 0 || len(got.Unidentified) != 1 {
		t.Fatalf("the MAC of the network before counted: %+v", got)
	}
	f.set(func() { f.macs["eth0"] = testMACOther })
	got := r.read(context.Background(), false)
	if len(got.Networks) != 1 || got.Networks[0].MAC != testMACOther {
		t.Errorf("new gateway: %+v", got)
	}
}

// The system uses another MAC for the gateway now: the one confirmed a moment
// ago is not used, even for a connection.
func TestLANNetworkTableChanged(t *testing.T) {
	f := homeLAN()
	r := testReader(f)
	r.read(context.Background(), false)
	f.set(func() { f.macs["eth0"] = testMACOther })
	if got := r.read(context.Background(), true); len(got.Networks) != 1 || got.Networks[0].MAC != testMACOther {
		t.Errorf("after the table changed: %+v", got)
	}
}

// What was read a second before an eight-hour sleep is not used after it: the
// wall clock went on, the monotonic one may not have.
func TestLANNetworkSleep(t *testing.T) {
	f := homeLAN()
	r := testReader(f)
	now := time.Now()
	r.now = func() time.Time { return now }
	r.lastLook = now
	r.forgetLocked(now.Add(-time.Second))
	if got := r.read(context.Background(), false); len(got.Networks) != 1 {
		t.Fatalf("before: %+v", got)
	}
	f.set(func() {
		f.macs["eth0"] = ""
		f.noTable = true
	})
	now = now.Add(time.Second)
	if got := r.read(context.Background(), true); len(got.Networks) != 1 {
		t.Fatalf("a second later: %+v", got)
	}
	now = now.Add(8 * time.Hour)
	if got := r.read(context.Background(), true); len(got.Networks) != 0 {
		t.Errorf("after a sleep: %+v", got)
	}
}

func TestLANNetworkSlept(t *testing.T) {
	for name, c := range map[string]struct {
		mono, wall time.Duration
		want       bool
	}{
		"a tick":                  {3 * time.Second, 3 * time.Second, false},
		"both clocks ran on":      {time.Minute, time.Minute, true},
		"the monotonic stopped":   {time.Second, 10 * time.Second, true},
		"the clock was set back":  {time.Second, -time.Hour, true},
		"the clock was corrected": {time.Second, 1500 * time.Millisecond, false},
	} {
		if got := lanClocksApart(c.mono, c.wall); got != c.want {
			t.Errorf("%s: slept = %v", name, got)
		}
	}
}

// A silent gateway beside an identified network holds nothing up, and is not
// asked again for a connection until the links change.
func TestLANNetworkSilentGateway(t *testing.T) {
	f := homeLAN()
	f.set(func() { f.list = append([]lanLink{testLink(1, "vpn0", "198.51.100.2/24", "198.51.100.1")}, f.list...) })
	r := testReader(f)
	r.wait = 10 * time.Second
	start := time.Now()
	got := r.read(context.Background(), false)
	if len(got.Networks) != 1 || len(got.Unidentified) != 1 || got.Unidentified[0].Name != "vpn0" {
		t.Fatalf("read: %+v", got)
	}
	if d := time.Since(start); d > 5*time.Second {
		t.Errorf("a silent gateway held the reading up for %s", d)
	}
	_, before := f.counts("vpn0")
	r.read(context.Background(), true)
	if _, asks := f.counts("vpn0"); asks != before {
		t.Error("a connection asked a silent gateway again")
	}
	// A regular read asks once more, without waiting.
	start = time.Now()
	r.read(context.Background(), false)
	if _, asks := f.counts("vpn0"); asks != before+1 || time.Since(start) > time.Second {
		t.Errorf("a regular read asked %d times more in %s", asks-before, time.Since(start))
	}
	f.set(func() { f.macs["vpn0"] = testMACOther })
	if got := r.read(context.Background(), false); len(got.Networks) != 2 {
		t.Errorf("once it answers: %+v", got)
	}
}

// A MAC confirmed a while ago still counts for a minute when the gateway
// misses one question, and no longer.
func TestLANNetworkConfirmedAge(t *testing.T) {
	f := homeLAN()
	f.noTable = true
	r := testReader(f)
	r.read(context.Background(), false)
	f.set(func() { f.macs["eth0"] = "" })
	l := f.list[0]
	r.seen[l] = lanSeen{testMACHome, time.Now().Add(-30 * time.Second)}
	if got := r.read(context.Background(), false); len(got.Networks) != 1 {
		t.Errorf("30 seconds old: %+v", got)
	}
	r.seen[l] = lanSeen{testMACHome, time.Now().Add(-lanConfirmMaxAge)}
	if got := r.read(context.Background(), false); len(got.Networks) != 0 {
		t.Errorf("a minute old: %+v", got)
	}
	// One the system says was confirmed that long ago does not count either.
	r.forgetLocked(time.Now().Add(-time.Hour))
	f.set(func() { f.cached["eth0"] = lanSeen{testMACHome, time.Now().Add(-lanConfirmMaxAge)} })
	if got := r.read(context.Background(), false); len(got.Networks) != 0 {
		t.Errorf("confirmed a minute ago by the system: %+v", got)
	}
}

// Links that change while a gateway is asked: the answer is about the network
// before.
func TestLANNetworkChangedWhileAsking(t *testing.T) {
	f := homeLAN()
	sys := f.system()
	var r *lanReader
	sys.confirm = func(context.Context, lanLink, time.Time) (string, time.Time, bool) {
		r.mu.Lock()
		at := time.Now()
		r.forgetLocked(at.Add(time.Nanosecond))
		r.mu.Unlock()
		return testMACHome, at, true
	}
	r = newLANReader(sys)
	r.wait = 50 * time.Millisecond
	if got := r.read(context.Background(), false); len(got.Networks) != 0 {
		t.Errorf("read: %+v", got)
	}
}

// A sleep noticed while a gateway is looked at: the MAC confirmed before it
// does not count, however lately that was.
func TestLANNetworkSleptWhileReading(t *testing.T) {
	for _, age := range []time.Duration{0, 30 * time.Second} {
		f := homeLAN()
		r := testReader(f)
		r.read(context.Background(), false)
		f.set(func() { f.macs["eth0"] = "" })
		r.seen[f.list[0]] = lanSeen{testMACHome, time.Now().Add(-age)}
		r.sys.table = func(lanLink) string {
			r.mu.Lock()
			defer r.mu.Unlock()
			r.forgetLocked(time.Now().Add(time.Second))
			return testMACHome
		}
		if got := r.read(context.Background(), false); len(got.Networks) != 0 {
			t.Errorf("confirmed %s before: %+v", age, got)
		}
	}
}

// A caller that gives up does not make a gateway silent.
func TestLANNetworkCallerGivesUp(t *testing.T) {
	f := homeLAN()
	f.macs["eth0"] = ""
	r := testReader(f)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	r.read(ctx, true)
	if len(r.silent) != 0 {
		t.Error("the gateway counts as silent")
	}
}

func TestLANNetworkReadSupport(t *testing.T) {
	f := homeLAN()
	f.supErr = errors.New("no wslinfo")
	r := testReader(f)
	if got := r.read(context.Background(), false); !got.Failed || got.Unsupported {
		t.Errorf("support unknown: %+v", got)
	}
	// Asked again, and then remembered.
	f.set(func() { f.supErr = nil })
	if got := r.read(context.Background(), false); len(got.Networks) != 1 {
		t.Errorf("once known: %+v", got)
	}
	f.set(func() { f.linksErr = errors.New("no routes") })
	if got := r.read(context.Background(), false); !got.Failed {
		t.Errorf("links unreadable: %+v", got)
	}
	f = homeLAN()
	f.supported = false
	if got := testReader(f).read(context.Background(), false); !got.Unsupported {
		t.Errorf("unsupported: %+v", got)
	}
}

// The order the system lists its links in is no change of network.
func TestLANNetworkLinkOrder(t *testing.T) {
	a := testLink(2, "eth0", "192.0.2.10/24", "192.0.2.1")
	list := []lanLink{a, testLink(2, "eth0", "192.0.2.10/24", "192.0.2.2"), testLink(2, "eth0", "192.0.2.11/24", ""),
		testLink(2, "eth0", "198.51.100.10/24", ""), testLink(3, "wlan0", "203.0.113.5/24", "")}
	f := newFakeLAN(list...)
	f.macs["eth0"] = testMACHome
	r := testReader(f)
	r.read(context.Background(), false)
	since := r.since
	slices.Reverse(list)
	f.set(func() { f.list = append(list, a) })
	if got := r.read(context.Background(), false); !r.since.Equal(since) || len(got.Networks) != 2 || len(got.Unidentified) != 2 {
		t.Errorf("read: %+v", got)
	}
}

func TestLANNetworkConfirmByAnswer(t *testing.T) {
	l := testLink(2, "eth0", "192.0.2.10/24", "192.0.2.1")
	table := testMACHome
	read := func(lanLink) string { return table }
	yes := func(context.Context, lanLink) bool { return true }
	if mac, at, ok := confirmByAnswer(context.Background(), l, read, yes); !ok || mac != testMACHome || time.Since(at) > time.Minute {
		t.Errorf("answered: %q %v", mac, ok)
	}
	if _, _, ok := confirmByAnswer(context.Background(), l, read, func(context.Context, lanLink) bool { return false }); ok {
		t.Error("confirmed without an answer")
	}
	if _, _, ok := confirmByAnswer(context.Background(), l, read, func(context.Context, lanLink) bool { table = testMACOther; return true }); ok {
		t.Error("confirmed a MAC that changed meanwhile")
	}
	table = ""
	if _, _, ok := confirmByAnswer(context.Background(), l, read, yes); ok {
		t.Error("confirmed no MAC")
	}
}

// The machine's own networks: whatever they are, the reading is consistent.
// No address is printed.
func TestLANNetworkReal(t *testing.T) {
	r := newLANReader(platformLAN())
	got := r.read(context.Background(), false)
	t.Logf("unsupported %v, failed %v, identified %d, unidentified %d", got.Unsupported, got.Failed, len(got.Networks), len(got.Unidentified))
	if got.Failed {
		t.Error("this machine's networks cannot be read")
	}
	for _, n := range got.Networks {
		if hw, err := net.ParseMAC(n.MAC); err != nil || lanMAC(hw) != n.MAC || !n.Gateway.Is4() || n.Subnet != n.Subnet.Masked() || strings.ToLower(n.MAC) != n.MAC {
			t.Error("a network with a malformed gateway")
		}
	}
	if len(got.Networks) == 0 {
		t.Skip("no gateway answered here")
	}
	if again := r.read(context.Background(), true); len(again.Networks) == 0 {
		t.Error("the same network is not identified a moment later")
	}
}
