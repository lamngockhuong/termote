package main

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/netip"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// gatePipe is a connection as if from remote to local; the other end is far.
type gatePipe struct {
	net.Conn
	remote, local string
}

func (c gatePipe) RemoteAddr() net.Addr { a, _ := net.ResolveTCPAddr("tcp", c.remote); return a }
func (c gatePipe) LocalAddr() net.Addr  { a, _ := net.ResolveTCPAddr("tcp", c.local); return a }

// gateConn is a connection the gate just accepted, and its far end.
func gateConn(t *testing.T, m *lanMonitor, from string) (*lanGatedConn, net.Conn) {
	t.Helper()
	near, far := net.Pipe()
	t.Cleanup(func() { near.Close(); far.Close() })
	return &lanGatedConn{Conn: gatePipe{near, from + ":40000", "192.0.2.10:7680"}, m: m, accepted: time.Now()}, far
}

func isOpen(c *lanGatedConn) bool {
	c.m.mu.Lock()
	defer c.m.mu.Unlock()
	return !c.closed
}

func openConns(m *lanMonitor) int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.conns)
}

const (
	lanPhone = "192.0.2.50"
	vpnPeer  = "198.51.100.9"
)

func TestLANNetworkGateRules(t *testing.T) {
	type step func(t *testing.T, f *fakeLAN, m *lanMonitor)
	home := func(t *testing.T, _ *fakeLAN, m *lanMonitor) { trustHere(t, m) }
	for name, c := range map[string]struct {
		prepare step
		block   bool
		phone   bool // served from the subnet of the network
		vpn     bool // served from elsewhere
	}{
		"off, strange network": {nil, false, true, true},
		"on, trusted":          {home, true, true, false},
		"on, strange network":  {nil, true, false, false},
		"on, cannot be identified": {func(t *testing.T, f *fakeLAN, m *lanMonitor) {
			home(t, f, m)
			f.set(func() { f.linksErr = errors.New("x") })
			m.mustRefresh(t)
		}, true, false, false},
		"on, offline": {func(t *testing.T, f *fakeLAN, m *lanMonitor) {
			home(t, f, m)
			f.set(func() { f.list = nil })
			m.mustRefresh(t)
		}, true, false, false},
		"on, trusted and strange": {func(t *testing.T, f *fakeLAN, m *lanMonitor) {
			home(t, f, m)
			f.set(func() {
				f.list = append(f.list, testLink(3, "wlan0", "203.0.113.5/24", "203.0.113.1"))
				f.macs["wlan0"] = testMACOther
			})
			m.mustRefresh(t)
		}, true, false, false},
		"on, trusted and a silent router with the same subnet": {func(t *testing.T, f *fakeLAN, m *lanMonitor) {
			home(t, f, m)
			f.set(func() { f.list = append(f.list, testLink(3, "wlan0", "192.0.2.77/24", "192.0.2.1")) })
			m.mustRefresh(t)
		}, true, false, false},
		"on, trusted with a second address and router on the card": {func(t *testing.T, f *fakeLAN, m *lanMonitor) {
			home(t, f, m)
			f.set(func() { f.list = append(f.list, testLink(2, "eth0", "192.0.2.77/24", "")) })
			m.mustRefresh(t)
		}, true, true, false},
		"unsupported": {func(t *testing.T, f *fakeLAN, m *lanMonitor) {
			f.set(func() { f.supported = false })
			m.reader.support = 0
			m.mustRefresh(t)
		}, true, true, true},
	} {
		f := homeLAN()
		m := testMonitor(t, f, false)
		if c.prepare != nil {
			c.prepare(t, f, m)
		}
		if err := changeLANFile(m.store.path, func(l *lanFile) error { l.Block = c.block; return nil }); err != nil {
			t.Fatal(err)
		}
		for from, want := range map[string]bool{
			lanPhone: c.phone, vpnPeer: c.vpn,
			"127.0.0.1": true, "192.0.2.10": true, "172.17.0.1": true,
		} {
			conn, _ := gateConn(t, m, from)
			err := conn.verify()
			if (err == nil) != want {
				t.Errorf("%s: from %s: %v, want served = %v", name, from, err, want)
			}
			if isOpen(conn) != want {
				t.Errorf("%s: from %s: open = %v", name, from, isOpen(conn))
			}
			conn.Close()
		}
		if n := openConns(m); n != 0 {
			t.Errorf("%s: %d closed connections kept", name, n)
		}
	}
}

// Real HTTP over a real listener: nothing of a refused request is read, no
// byte is sent back, and loopback is served.
func TestLANNetworkGateListener(t *testing.T) {
	buf := captureLockedLog(t)
	m := testMonitor(t, homeLAN(), false)
	if err := m.setBlock(true); err != nil {
		t.Fatal(err)
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	var from atomic.Value
	from.Store("127.0.0.1")
	var hits atomic.Int32
	srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { hits.Add(1); io.WriteString(w, "ok") })}
	go srv.Serve(m.listener(renamedListener{ln, &from}))
	t.Cleanup(func() { srv.Close() })
	if got := peerTestGet(t, ln.Addr().String()); !strings.HasSuffix(got, "ok") {
		t.Errorf("loopback: %q", got)
	}
	from.Store(lanPhone)
	for range 3 {
		if got := peerTestGet(t, ln.Addr().String()); got != "" {
			t.Errorf("a strange network got %q", got)
		}
	}
	if hits.Load() != 1 {
		t.Errorf("%d requests handled", hits.Load())
	}
	logs := buf.String()
	if strings.Count(logs, "lan-network-refused") != 1 || !strings.Contains(logs, lanPhone) || !strings.Contains(logs, "termote network trust") {
		t.Errorf("log:\n%s", logs)
	}
	// Trusted: the next connection is served, without a restart.
	trustHere(t, m)
	if got := peerTestGet(t, ln.Addr().String()); !strings.HasSuffix(got, "ok") {
		t.Errorf("once trusted: %q", got)
	}
	from.Store(vpnPeer)
	m.refusals.mu.Lock()
	m.refusals.last = time.Time{}
	m.refusals.mu.Unlock()
	peerTestGet(t, ln.Addr().String())
	if last := buf.String()[len(logs):]; !strings.Contains(last, vpnPeer) || strings.Contains(last, "network trust") {
		t.Errorf("outside the trusted network, log:\n%s", last)
	}
	ln.Close()
	if _, err := m.listener(ln).Accept(); err == nil {
		t.Error("accepted on a closed listener")
	}
}

// renamedListener makes its connections come from the address in from.
type renamedListener struct {
	net.Listener
	from *atomic.Value
}

func (l renamedListener) Accept() (net.Conn, error) {
	c, err := l.Listener.Accept()
	if err != nil {
		return nil, err
	}
	return gatePipe{c, l.from.Load().(string) + ":40000", "192.0.2.10:7680"}, nil
}

// The list of this machine's addresses cannot be read: nobody else is let in,
// whether or not this OS has the local-user check.
func TestLANNetworkGateAddressesUnreadable(t *testing.T) {
	m := testMonitor(t, homeLAN(), false)
	m.addrs.interfaceAddrs = func() ([]net.Addr, error) { return nil, errors.New("no netlink") }
	m.addrs.addrs = map[netip.Addr]bool{netip.MustParseAddr(vpnPeer): true}
	if err := m.setBlock(true); err != nil {
		t.Fatal(err)
	}
	for _, from := range []string{lanPhone, vpnPeer} {
		c, _ := gateConn(t, m, from)
		if err := c.verify(); !errors.Is(err, errLANRefused) {
			t.Errorf("from %s: %v", from, err)
		}
	}
}

// Another machine that took over an address this one had is another machine.
func TestLANNetworkGateFormerAddress(t *testing.T) {
	m := testMonitor(t, homeLAN(), false)
	if err := m.setBlock(true); err != nil {
		t.Fatal(err)
	}
	c, _ := gateConn(t, m, "172.17.0.1")
	if err := c.verify(); err != nil {
		t.Fatalf("own address: %v", err)
	}
	m.addrs.interfaceAddrs = func() ([]net.Addr, error) { return nil, nil }
	c, _ = gateConn(t, m, "172.17.0.1")
	if err := c.verify(); err == nil {
		t.Error("the address this machine had a moment ago counted as its own")
	}
}

func TestLANNetworkGateNoAddress(t *testing.T) {
	m := testMonitor(t, homeLAN(), false)
	near, _ := net.Pipe()
	c := &lanGatedConn{Conn: near, m: m, accepted: time.Now()}
	if _, err := c.Read(make([]byte, 1)); !errors.Is(err, errLANRefused) {
		t.Errorf("read: %v", err)
	}
	if _, err := c.Write([]byte("x")); !errors.Is(err, errLANRefused) {
		t.Errorf("write: %v", err)
	}
	// Closed before its first read: never listed.
	c, _ = gateConn(t, m, lanPhone)
	c.Close()
	if err := c.verify(); !errors.Is(err, net.ErrClosed) || openConns(m) != 0 {
		t.Errorf("closed: %v, %d listed", err, openConns(m))
	}
}

// The network turns strange after the verdict and before it is confirmed: the
// connection is judged again and refused.
func TestLANNetworkGateChangeBeforeConfirm(t *testing.T) {
	f := homeLAN()
	m := testMonitor(t, f, false)
	trustHere(t, m)
	if err := m.setBlock(true); err != nil {
		t.Fatal(err)
	}
	verdicts := 0
	m.decided = func() {
		if verdicts++; verdicts == 1 {
			f.strange()
			m.mustRefresh(t)
		}
	}
	c, _ := gateConn(t, m, lanPhone)
	if err := c.verify(); !errors.Is(err, errLANRefused) || verdicts != 2 {
		t.Errorf("%v after %d verdicts", err, verdicts)
	}
}

func servedConns(t *testing.T, m *lanMonitor, from ...string) []*lanGatedConn {
	t.Helper()
	var out []*lanGatedConn
	for _, a := range from {
		c, _ := gateConn(t, m, a)
		if err := c.verify(); err != nil {
			t.Fatalf("from %s: %v", a, err)
		}
		out = append(out, c)
	}
	return out
}

func wantOpen(t *testing.T, when string, conns []*lanGatedConn, want ...bool) {
	t.Helper()
	for i, c := range conns {
		if isOpen(c) != want[i] {
			t.Errorf("%s: %s open = %v", when, c.RemoteAddr(), !want[i])
		}
	}
}

func TestLANNetworkGateClosesOpen(t *testing.T) {
	f := homeLAN()
	m := testMonitor(t, f, false)
	trustHere(t, m)
	conns := servedConns(t, m, lanPhone, vpnPeer, "127.0.0.1", "172.17.0.1")
	if err := m.setBlock(true); err != nil {
		t.Fatal(err)
	}
	wantOpen(t, "turned on", conns, true, false, true, true)
	conns = servedConns(t, m, lanPhone, "127.0.0.1", "172.17.0.1")

	// A few reads that slip at home: the phone stays.
	f.set(func() { f.linksErr = errors.New("slip") })
	for range 4 {
		m.mustRefresh(t)
	}
	// Neither a read for a new connection counts, though that one is refused.
	m.now = func() time.Time { return time.Now().Add(time.Minute) }
	c, _ := gateConn(t, m, lanPhone)
	if err := c.verify(); err == nil {
		t.Error("served on a network that cannot be identified")
	}
	m.now = time.Now
	wantOpen(t, "after four misses", conns, true, true, true)
	f.set(func() { f.linksErr = nil })
	m.mustRefresh(t)
	f.set(func() { f.linksErr = errors.New("away") })
	for range 4 {
		m.mustRefresh(t)
	}
	wantOpen(t, "four misses after a good read", conns, true, true, true)
	m.mustRefresh(t)
	wantOpen(t, "five misses", conns, false, true, true)

	// A strange network closes at once.
	f.set(func() { f.linksErr = nil })
	m.mustRefresh(t)
	conns = servedConns(t, m, lanPhone, "127.0.0.1")
	f.strange()
	m.mustRefresh(t)
	wantOpen(t, "strange network", conns, false, true)

	// So does a network no longer trusted.
	f.home()
	m.mustRefresh(t)
	conns = servedConns(t, m, lanPhone, "127.0.0.1")
	if err := m.forget(m.last().saved.Networks[0].ID); err != nil {
		t.Fatal(err)
	}
	wantOpen(t, "forgotten", conns, false, true)
}

// On two trusted networks: a machine of the one this machine left is cut off
// at once, one of the network that only could not be identified is not.
func TestLANNetworkGateLeavesOneNetwork(t *testing.T) {
	f := homeLAN()
	home := f.list[0]
	f.list = append(f.list, testLink(3, "eth1", "198.51.100.10/24", "198.51.100.1"))
	f.macs["eth1"] = testMACOther
	m := testMonitor(t, f, false)
	trustHere(t, m)
	if err := m.setBlock(true); err != nil {
		t.Fatal(err)
	}
	conns := servedConns(t, m, lanPhone, "198.51.100.20")
	// Other links: what was confirmed before does not count.
	f.set(func() {
		f.noTable, f.macs["eth0"] = true, ""
		f.list = []lanLink{home, testLink(3, "eth1", "198.51.100.11/24", "198.51.100.1")}
	})
	m.mustRefresh(t)
	if s := m.last(); s.state != lanTrusted || len(s.reading.Unidentified) != 1 {
		t.Fatalf("one not identified: %+v", s)
	}
	wantOpen(t, "one not identified", conns, true, true)
	f.set(func() { f.list = f.list[1:] })
	m.mustRefresh(t)
	wantOpen(t, "one left", conns, false, true)
}

// A sweep a newer status overtook leaves the connections to the next one,
// which still closes them at once for the user's change.
func TestLANNetworkGateUserChangeOvertaken(t *testing.T) {
	f := homeLAN()
	m := testMonitor(t, f, false)
	trustHere(t, m)
	conns := servedConns(t, m, vpnPeer, lanPhone)
	m.mu.Lock()
	m.cur.gen++
	m.cur.saved.Block = true
	m.userGen = m.cur.gen
	old := m.cur
	m.cur.gen++
	newer := m.cur
	m.mu.Unlock()
	m.sweep(old, false)
	wantOpen(t, "overtaken", conns, true, true)
	m.sweep(newer, false)
	wantOpen(t, "the newer sweep", conns, false, true)
}

// A read blocked on a connection the network change closes ends, as the
// terminal's WebSocket does.
func TestLANNetworkGateEndsRead(t *testing.T) {
	f := homeLAN()
	m := testMonitor(t, f, false)
	trustHere(t, m)
	if err := m.setBlock(true); err != nil {
		t.Fatal(err)
	}
	c, far := gateConn(t, m, lanPhone)
	go far.Write([]byte("x"))
	if _, err := c.Read(make([]byte, 1)); err != nil {
		t.Fatal(err)
	}
	ended := make(chan error, 1)
	go func() { _, err := c.Read(make([]byte, 1)); ended <- err }()
	f.strange()
	m.mustRefresh(t)
	select {
	case err := <-ended:
		if err == nil {
			t.Error("the read got a byte")
		}
	case <-time.After(5 * time.Second):
		t.Error("the connection stayed open")
	}
}

// 200 connections on a reading too old share one new reading.
func TestLANNetworkGateSharesReading(t *testing.T) {
	f := homeLAN()
	m := testMonitor(t, f, false)
	trustHere(t, m)
	if err := m.setBlock(true); err != nil {
		t.Fatal(err)
	}
	m.mu.Lock()
	m.cur.at = m.cur.at.Add(-time.Minute)
	m.mu.Unlock()
	before, _ := f.counts("eth0")
	f.set(func() { f.onLinks = func() { time.Sleep(50 * time.Millisecond) } })
	var wg sync.WaitGroup
	for range 200 {
		c, _ := gateConn(t, m, lanPhone)
		wg.Go(func() {
			if err := c.verify(); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	if after, _ := f.counts("eth0"); after != before+1 {
		t.Errorf("%d readings", after-before)
	}
}

// The network cannot be read in time: refused, whatever the last reading said.
func TestLANNetworkGateReadingTooSlow(t *testing.T) {
	f := homeLAN()
	m := testMonitor(t, f, false)
	trustHere(t, m)
	if err := m.setBlock(true); err != nil {
		t.Fatal(err)
	}
	m.connWait = 50 * time.Millisecond
	m.mu.Lock()
	m.cur.at = m.cur.at.Add(-time.Minute)
	m.mu.Unlock()
	m.slot <- struct{}{}
	c, _ := gateConn(t, m, lanPhone)
	if err := c.verify(); !errors.Is(err, errLANRefused) {
		t.Errorf("served on an old reading: %v", err)
	}
	c, _ = gateConn(t, m, "127.0.0.1")
	if err := c.verify(); err != nil {
		t.Errorf("loopback waited for the network: %v", err)
	}
	<-m.slot
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := m.refresh(ctx, true); err == nil {
		t.Error("published a reading cut short")
	}
}
