package main

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// testMonitor follows f with its file in a temporary dir, and has read once.
func testMonitor(t *testing.T, f *fakeLAN, noAuth bool) *lanMonitor {
	t.Helper()
	m := newLANMonitor(lanTestFile(t), f.system(), &machineAddrs{interfaceAddrs: func() ([]net.Addr, error) {
		return []net.Addr{&net.IPNet{IP: net.ParseIP("192.0.2.10"), Mask: net.CIDRMask(24, 32)},
			&net.IPNet{IP: net.ParseIP("172.17.0.1"), Mask: net.CIDRMask(16, 32)}}, nil
	}}, noAuth)
	m.reader.wait, m.reader.otherWait, m.connWait = 100*time.Millisecond, 20*time.Millisecond, 2*time.Second
	if err := m.refresh(context.Background(), false); err != nil {
		t.Fatal(err)
	}
	return m
}

func (m *lanMonitor) mustRefresh(t *testing.T) {
	t.Helper()
	if err := m.refresh(context.Background(), false); err != nil {
		t.Fatal(err)
	}
}

func notHere() bool { return false }

func trustHere(t *testing.T, m *lanMonitor) {
	t.Helper()
	ref := m.ref(notHere)
	if ref == nil {
		t.Fatal("no network to trust")
	}
	if _, err := m.trust(context.Background(), ref.ID); err != nil {
		t.Fatal(err)
	}
}

// strange moves f to another network with the same gateway address and subnet.
func (f *fakeLAN) strange() {
	f.set(func() {
		f.list = []lanLink{testLink(2, "eth0", "192.0.2.77/24", "192.0.2.1")}
		f.macs["eth0"] = testMACOther
	})
}

func (f *fakeLAN) home() {
	f.set(func() {
		f.list = []lanLink{testLink(2, "eth0", "192.0.2.10/24", "192.0.2.1")}
		f.macs["eth0"] = testMACHome
	})
}

func (f *fakeLAN) silent() { f.set(func() { f.noTable = true; f.macs["eth0"] = "" }) }

func TestLANNetworkMonitorFollows(t *testing.T) {
	buf := captureLockedLog(t)
	f := homeLAN()
	m := testMonitor(t, f, false)
	ref := m.ref(notHere)
	if ref == nil || ref.Trust != "ok" || ref.Blocking || ref.NoAuth {
		t.Fatalf("a new network: %+v", ref)
	}
	trustHere(t, m)
	if m.last().state != lanTrusted || m.ref(notHere) != nil {
		t.Fatalf("trusted: %s", m.last().state)
	}
	f.strange()
	m.mustRefresh(t)
	away := m.ref(notHere)
	if away == nil || away.ID == ref.ID {
		t.Fatalf("away: %+v", away)
	}
	// The network changed between the page and the click.
	if _, err := m.trust(context.Background(), ref.ID); !errors.Is(err, errLANNetworkChanged) {
		t.Errorf("trust with the id before: %v", err)
	}
	f.home()
	m.mustRefresh(t)
	if m.last().state != lanTrusted {
		t.Errorf("back home: %s", m.last().state)
	}
	if _, err := m.trust(context.Background(), ref.ID); !errors.Is(err, errLANNetworkChanged) {
		t.Errorf("trusted already: %v", err)
	}
	f.set(func() { f.linksErr = errors.New("no routes") })
	m.mustRefresh(t)
	m.now = func() time.Time { return time.Now().Add(lanTickEvery) }
	m.mustRefresh(t)
	m.now = time.Now
	un := m.ref(notHere)
	if un == nil || un.Trust != "unidentified" {
		t.Errorf("unreadable: %+v", un)
	}
	f.set(func() { f.linksErr = nil; f.list = []lanLink{testLink(3, "wlan0", "203.0.113.5/24", "")} })
	m.mustRefresh(t)
	if other := m.ref(notHere); other == nil || other.ID == un.ID {
		t.Errorf("two networks that cannot be identified share an id: %+v", other)
	}
	if _, err := m.trust(context.Background(), m.ref(notHere).ID); !errors.Is(err, errLANNetworkUnidentified) {
		t.Errorf("trust one not identified: %v", err)
	}
	f.set(func() { f.list = nil })
	m.mustRefresh(t)
	m.mustRefresh(t)
	if m.last().state != lanOffline || m.ref(notHere) != nil {
		t.Errorf("offline: %+v", m.last())
	}
	logs := buf.String()
	if n := strings.Count(logs, "LAN network: "); n != 6 {
		t.Errorf("%d lines, want one per change of state:\n%s", n, logs)
	}
	for _, secret := range []string{testMACHome, testMACOther, "192.0.2.", "203.0.113."} {
		if strings.Contains(logs, secret) {
			t.Errorf("the log holds %s:\n%s", secret, logs)
		}
	}
}

func TestLANNetworkMonitorRefs(t *testing.T) {
	var none *lanMonitor
	if none.ref(notHere) != nil {
		t.Error("no monitor")
	}
	f := homeLAN()
	m := newLANMonitor(lanTestFile(t), f.system(), newMachineAddrs(), true)
	if m.ref(notHere) != nil || m.view(notHere).State != "checking" {
		t.Error("warned before the first reading")
	}
	m.mustRefresh(t)
	if r := m.ref(notHere); r == nil || r.Trust != "local_only" || !r.NoAuth {
		t.Errorf("without sign-in, from elsewhere: %+v", r)
	}
	if r := m.ref(func() bool { return true }); r == nil || r.Trust != "ok" {
		t.Errorf("without sign-in, from here: %+v", r)
	}
}

// What an answer says of the network goes with the status it began with, not
// with one that came since.
func TestLANNetworkMonitorRefOfStatus(t *testing.T) {
	m := testMonitor(t, homeLAN(), false)
	before, want := m.status(), m.ref(notHere)
	trustHere(t, m)
	if got := m.refOf(before, notHere); got == nil || *got != *want {
		t.Errorf("got %+v, want %+v", got, want)
	}
	if v := m.view(notHere); v.State != string(lanTrusted) || v.LANNetworkRef != nil {
		t.Errorf("now: %+v", v)
	}
}

// Another process (start --lan in a terminal) writes the file.
func TestLANNetworkMonitorFileChanged(t *testing.T) {
	m := testMonitor(t, homeLAN(), false)
	if _, err := trustLANNetworks(m.store.path, []lanNetwork{testHome}); err != nil {
		t.Fatal(err)
	}
	if m.status().state != lanTrusted {
		t.Errorf("state %s", m.last().state)
	}
}

func TestLANNetworkMonitorBlockForget(t *testing.T) {
	buf := captureLockedLog(t)
	f := homeLAN()
	m := testMonitor(t, f, false)
	trustHere(t, m)
	if err := m.setBlock(true); err != nil || !m.last().blocking() {
		t.Fatalf("block: %v", err)
	}
	if err := m.forget("0123456789abcdef"); !errors.Is(err, errUnknownLANNetwork) {
		t.Errorf("unknown id: %v", err)
	}
	if err := m.forget(m.last().saved.Networks[0].ID); err != nil || m.last().state != lanUnknown {
		t.Errorf("forget: %v, %s", err, m.last().state)
	}
	// A damaged file: nothing to forget in it, and it stays.
	writeFile(t, m.store.path, "broken")
	if err := m.forget("0123456789abcdef"); !errors.Is(err, errUnknownLANNetwork) || len(corruptCopies(t, m.store.path)) != 0 {
		t.Errorf("forget in a damaged file: %v", err)
	}
	if err := m.setBlock(false); err != nil || m.last().saved.Block || m.last().saved.Corrupt {
		t.Errorf("repair: %v %+v", err, m.last().saved)
	}
	// Networks that cannot be told: on is refused, off is not, and one saved
	// as on is said to have no effect.
	f.set(func() { f.supported = false })
	un := newLANMonitor(m.store.path, f.system(), newMachineAddrs(), false)
	un.mustRefresh(t)
	if err := un.setBlock(true); !errors.Is(err, errLANUnsupported) {
		t.Errorf("block where nothing can be told: %v", err)
	}
	if _, err := un.trust(context.Background(), "x"); !errors.Is(err, errLANUnsupported) {
		t.Errorf("trust where nothing can be told: %v", err)
	}
	if err := changeLANFile(m.store.path, func(l *lanFile) error { l.Block = true; return nil }); err != nil {
		t.Fatal(err)
	}
	un = newLANMonitor(m.store.path, f.system(), newMachineAddrs(), false)
	un.mustRefresh(t)
	if un.last().blocking() || !strings.Contains(buf.String(), "has no effect here") {
		t.Errorf("blocking %v, log:\n%s", un.last().blocking(), buf.String())
	}
	if err := un.setBlock(false); err != nil || un.last().saved.Block {
		t.Errorf("off: %v", err)
	}
	// A file that cannot be written.
	un.store.path = m.store.path + "/no/lan-networks.json"
	if err := un.setBlock(false); err == nil {
		t.Error("saved under a file")
	}
}

// What the network or the file refuses while trusting.
func TestLANNetworkMonitorTrustFails(t *testing.T) {
	m := testMonitor(t, homeLAN(), false)
	id := m.ref(notHere).ID
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	m.slot <- struct{}{}
	if _, err := m.trust(ctx, id); !errors.Is(err, errLANNetworkUnidentified) {
		t.Errorf("the network not read in time: %v", err)
	}
	<-m.slot
	var nets []lanNetwork
	for i := range maxLANNetworks {
		nets = append(nets, testNet("192.0.2.1", fmt.Sprintf("02:00:5e:00:00:%02x", i), "192.0.2.0/24"))
	}
	if _, err := trustLANNetworks(m.store.path, nets); err != nil {
		t.Fatal(err)
	}
	if _, err := m.trust(context.Background(), id); !errors.Is(err, errLANNetworksFull) || m.last().state != lanUnknown {
		t.Errorf("one more than the most: %v", err)
	}
}

func TestLANNetworkMonitorRun(t *testing.T) {
	f := homeLAN()
	m := newLANMonitor(lanTestFile(t), f.system(), newMachineAddrs(), false)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { m.run(ctx); close(done) }()
	lanWaitFor(t, func() bool { return !m.last().at.IsZero() })
	// As if the last look was long ago: read again at the next tick.
	m.reader.mu.Lock()
	m.reader.lastLook = m.reader.lastLook.Add(-time.Hour)
	m.reader.mu.Unlock()
	f.strange()
	lanWaitFor(t, func() bool { reads, _ := f.counts("eth0"); return reads >= 2 })
	cancel()
	<-done
}

func lanWaitFor(t *testing.T, ok func() bool) {
	t.Helper()
	for end := time.Now().Add(10 * time.Second); !ok(); time.Sleep(10 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatal("timed out")
		}
	}
}

func TestLANNetworkOlder(t *testing.T) {
	now := time.Now()
	for name, c := range map[string]struct {
		at   time.Time
		want bool
	}{"never": {time.Time{}, true}, "now": {now, false}, "old": {now.Add(-3 * time.Second), true}, "to come": {now.Add(time.Minute), true}} {
		if got := lanOlder(c.at, now, lanConnMaxAge); got != c.want {
			t.Errorf("%s: %v", name, got)
		}
	}
}

func TestLANNetworkSentences(t *testing.T) {
	seen := map[string]bool{}
	for _, s := range []lanState{lanUnsupported, lanUnknown, lanTrusted, lanUnidentified, lanOffline} {
		seen[s.sentence()] = true
	}
	if len(seen) != 5 {
		t.Errorf("sentences: %v", seen)
	}
}

// The subnets named to the user are those a connection is let in from.
func TestLANNetworkServed(t *testing.T) {
	home := lanNetwork{Gateway: netip.MustParseAddr("192.0.2.1"), MAC: testMACHome, Subnet: netip.MustParsePrefix("192.0.2.0/24")}
	second := home
	second.Gateway = netip.MustParseAddr("192.0.2.2")
	office := lanNetwork{Gateway: netip.MustParseAddr("198.51.100.1"), MAC: testMACOther, Subnet: netip.MustParsePrefix("198.51.100.0/24")}
	card := func(subnets ...string) (out []lanLink) {
		for _, p := range subnets {
			out = append(out, lanLink{Subnet: netip.MustParsePrefix(p)})
		}
		return out
	}
	for name, c := range map[string]struct {
		off   bool
		state lanState
		on    []lanNetwork
		cards []lanLink
		want  []string
	}{
		"one":                         {false, lanTrusted, []lanNetwork{home}, nil, []string{"192.0.2.0/24"}},
		"each once":                   {false, lanTrusted, []lanNetwork{home, second, office}, nil, []string{"192.0.2.0/24", "198.51.100.0/24"}},
		"blocking off":                {true, lanTrusted, []lanNetwork{home}, nil, nil},
		"one of two not trusted":      {false, lanUnknown, []lanNetwork{home, office}, nil, nil},
		"not identified":              {false, lanUnidentified, nil, card("192.0.2.0/24"), nil},
		"unsupported":                 {false, lanUnsupported, nil, nil, nil},
		"a card that covers one":      {false, lanTrusted, []lanNetwork{home, office}, card("192.0.0.0/16"), []string{"198.51.100.0/24"}},
		"a card that covers a part":   {false, lanTrusted, []lanNetwork{home, office}, card("192.0.2.128/25"), nil},
		"two that cover it together":  {false, lanTrusted, []lanNetwork{home}, card("192.0.2.0/25", "192.0.2.128/25"), nil},
		"one covers it, one a part":   {false, lanTrusted, []lanNetwork{home, office}, card("192.0.2.128/25", "192.0.2.0/24"), []string{"198.51.100.0/24"}},
		"a card on some other subnet": {false, lanTrusted, []lanNetwork{home}, card("203.0.113.0/24"), []string{"192.0.2.0/24"}},
	} {
		s := lanStatus{state: c.state, saved: lanSaved{lanFile: lanFile{Block: !c.off}}, reading: lanReading{Networks: c.on, Unidentified: c.cards}}
		got := s.served()
		if got == nil || !slices.Equal(got, c.want) {
			t.Errorf("%s: %q, want %q", name, got, c.want)
		}
		for _, subnet := range got {
			p := netip.MustParsePrefix(subnet)
			for ip := p.Addr(); p.Contains(ip); ip = ip.Next() {
				if !s.inTrusted(ip) {
					t.Errorf("%s: %s is named but %s refused", name, subnet, ip)
					break
				}
			}
		}
	}
}

// A move between two networks that are both trusted keeps the state: the
// addresses alone tell it.
func TestLANNetworkMonitorAddresses(t *testing.T) {
	m := testMonitor(t, homeLAN(), false)
	addrs := func(ips ...string) lanAddresses {
		a := lanAddresses{ips: ips}
		if len(ips) > 0 {
			a.primary = ips[0]
		}
		return a
	}
	var now lanAddresses
	m.addresses = func() lanAddresses { return now }
	var told int
	m.onAddresses = func() { told++ }
	last := m.checkAddresses(now)
	for _, c := range []struct {
		now  lanAddresses
		want int
	}{
		{addrs(), 0},
		{addrs("192.0.2.10"), 1},
		{addrs("192.0.2.10"), 1},
		{addrs("198.51.100.7"), 2},
		// The first one is the one offered.
		{addrs("203.0.113.9", "198.51.100.7"), 3},
		{addrs("198.51.100.7", "203.0.113.9"), 4},
		// The same list, but its card leads nowhere now.
		{lanAddresses{ips: []string{"198.51.100.7", "203.0.113.9"}}, 5},
		{addrs(), 6},
	} {
		now = c.now
		if last = m.checkAddresses(last); told != c.want || !last.equal(c.now) {
			t.Errorf("%+v: told %d times, want %d", c.now, told, c.want)
		}
	}
	m.onAddresses = nil
	now = addrs("192.0.2.10")
	m.checkAddresses(last)
}

// The running monitor tells a change at its next regular read, and nothing
// of the addresses the server started with.
func TestLANNetworkMonitorRunTellsAddresses(t *testing.T) {
	f := homeLAN()
	m := newLANMonitor(lanTestFile(t), f.system(), newMachineAddrs(), false)
	var moved atomic.Bool
	// checked closes once the first regular read's check, the second look at
	// the addresses, took its answer. Only run looks.
	checked, looks := make(chan struct{}), 0
	m.addresses = func() lanAddresses {
		now := lanAddresses{ips: []string{"192.0.2.10"}, primary: "192.0.2.10"}
		if moved.Load() {
			now = lanAddresses{ips: []string{"198.51.100.7"}, primary: "198.51.100.7"}
		}
		if looks++; looks == 2 {
			close(checked)
		}
		return now
	}
	var told atomic.Int32
	m.onAddresses = func() { told.Add(1) }
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { m.run(ctx); close(done) }()
	select {
	case <-checked:
	case <-time.After(10 * time.Second):
		t.Fatal("the addresses were not checked")
	}
	moved.Store(true)
	// As if the last look was long ago: read again at the next tick.
	m.reader.mu.Lock()
	m.reader.lastLook = m.reader.lastLook.Add(-time.Hour)
	m.reader.mu.Unlock()
	lanWaitFor(t, func() bool { return told.Load() > 0 })
	cancel()
	<-done
	// One for the move, none for the addresses at the start.
	if n := told.Load(); n != 1 {
		t.Errorf("told %d times, want 1", n)
	}
}
