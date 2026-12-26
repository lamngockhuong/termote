package main

import (
	"context"
	"errors"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"
)

// Wi-Fi that signs in again under WSL 2's mirrored networking: for a moment
// the card has its address back and no default route yet.
func (f *fakeLAN) noRoute() {
	f.set(func() { f.list = []lanLink{testLink(2, "eth0", "192.0.2.10/24", "")} })
}

// lanClock is a clock a test moves, for m and its reader.
func lanClock(m *lanMonitor) *time.Time {
	now := time.Now()
	m.now = func() time.Time { return now }
	m.reader.now = m.now
	return &now
}

const unidentifiedLine = "LAN network: on a network that cannot be identified"

// One read that slips at home, by run or for a connection, warns nobody and
// lets nobody in; the next one says what it was.
func TestLANNetworkRecheckSlip(t *testing.T) {
	for name, forConn := range map[string]bool{"regular read": false, "connection's read": true} {
		t.Run(name, func(t *testing.T) {
			buf := captureLockedLog(t)
			f := homeLAN()
			m := testMonitor(t, f, false)
			trustHere(t, m)
			if err := m.setBlock(true); err != nil {
				t.Fatal(err)
			}
			now := lanClock(m)
			*now = now.Add(5 * time.Second)
			f.noRoute()
			if err := m.refresh(context.Background(), forConn); err != nil {
				t.Fatal(err)
			}
			if s := m.last(); s.state != lanUnidentified {
				t.Fatalf("state %s", s.state)
			}
			if ref := m.ref(notHere); ref != nil {
				t.Errorf("warned after one read: %+v", ref)
			}
			if v := m.view(notHere); v.State != "checking" || v.LANNetworkRef != nil || len(v.Unidentified) != 0 {
				t.Errorf("view: %+v", v)
			}
			c, _ := gateConn(t, m, lanPhone)
			if err := c.verify(); err == nil {
				t.Error("let in on a network not identified")
			}
			f.home()
			*now = now.Add(lanTickEvery)
			// Whatever the reader confirms is dated by the real clock.
			m.reader.now = time.Now
			if last, due := m.tick(context.Background(), now.Add(-lanTickEvery)); due || last.Before(now.Add(-lanTickEvery)) {
				t.Errorf("a regular read due %v, last %v", due, last)
			}
			if s := m.last(); s.state != lanTrusted || !s.unsureAt.IsZero() {
				t.Errorf("not read again at the next tick: %+v", s)
			}
			if strings.Contains(buf.String(), unidentifiedLine) || strings.Count(buf.String(), "LAN network: on a trusted network") != 1 {
				t.Errorf("log:\n%s", buf.String())
			}
		})
	}
}

// A network that really cannot be identified is told at the next tick, once.
func TestLANNetworkRecheckStays(t *testing.T) {
	buf := captureLockedLog(t)
	f := homeLAN()
	m := testMonitor(t, f, false)
	trustHere(t, m)
	now := lanClock(m)
	ctx := context.Background()
	f.noRoute()
	m.mustRefresh(t)
	reads, _ := f.counts("eth0")
	// Reads too close to the first one, and those for connections, settle
	// nothing.
	m.mustRefresh(t)
	*now = now.Add(lanTickEvery)
	if err := m.refresh(ctx, true); err != nil {
		t.Fatal(err)
	}
	if m.ref(notHere) != nil {
		t.Error("warned by a connection's read or one made at once")
	}
	m.tick(ctx, *now)
	if after, _ := f.counts("eth0"); after != reads+3 {
		t.Errorf("%d reads", after-reads)
	}
	ref := m.ref(notHere)
	if v := m.view(notHere); ref == nil || ref.Trust != "unidentified" || v.State != string(lanUnidentified) || len(v.Unidentified) != 1 {
		t.Errorf("after two misses: %+v, %+v", ref, v)
	}
	// Told: no more reads than usual.
	*now = now.Add(lanTickEvery)
	m.tick(ctx, *now)
	if after, _ := f.counts("eth0"); after != reads+3 {
		t.Errorf("read again after the warning: %d", after-reads)
	}
	if n := strings.Count(buf.String(), unidentifiedLine); n != 1 {
		t.Errorf("%d lines:\n%s", n, buf.String())
	}
}

// Which changes wait for a second read: a card that joins a network has its
// address before its route too; a warning that shows stays.
func TestLANNetworkRecheckFrom(t *testing.T) {
	f := homeLAN()
	m := testMonitor(t, f, false)
	f.noRoute()
	m.mustRefresh(t)
	if ref := m.ref(notHere); ref == nil || ref.Trust != "unidentified" {
		t.Errorf("from a network not trusted: %+v", ref)
	}
	f.set(func() { f.list = nil })
	m.mustRefresh(t)
	f.noRoute()
	m.mustRefresh(t)
	if m.last().unsureAt.IsZero() || m.ref(notHere) != nil {
		t.Errorf("from no network: %+v", m.last())
	}
	f.strange()
	m.mustRefresh(t)
	if ref := m.ref(notHere); ref == nil || ref.Trust != "ok" {
		t.Errorf("a strange network: %+v", ref)
	}
	// The first read of all.
	f.noRoute()
	first := newLANMonitor(lanTestFile(t), f.system(), newMachineAddrs(), false)
	first.mustRefresh(t)
	if first.ref(notHere) == nil {
		t.Error("no warning at the start")
	}
}

// The second read finds a strange network: open connections close at once.
func TestLANNetworkRecheckStrange(t *testing.T) {
	f := homeLAN()
	m := testMonitor(t, f, false)
	trustHere(t, m)
	if err := m.setBlock(true); err != nil {
		t.Fatal(err)
	}
	conns := servedConns(t, m, lanPhone, "127.0.0.1")
	f.noRoute()
	m.mustRefresh(t)
	wantOpen(t, "after one miss", conns, true, true)
	f.strange()
	m.now = func() time.Time { return time.Now().Add(lanTickEvery) }
	m.tick(context.Background(), m.now())
	if ref := m.ref(notHere); ref == nil || ref.Trust != "ok" {
		t.Errorf("no warning: %+v", ref)
	}
	wantOpen(t, "strange", conns, false, true)
}

// The read in between counts against no open connection, nor brings the
// regular ones closer: they close as late as without it.
func TestLANNetworkRecheckClosesNoSooner(t *testing.T) {
	// How long a connection stays open once nothing can be identified;
	// recheckTakes: the read in between waits for a gateway.
	open := func(recheck bool, recheckTakes time.Duration) time.Duration {
		f := homeLAN()
		m := testMonitor(t, f, false)
		trustHere(t, m)
		if err := m.setBlock(true); err != nil {
			t.Fatal(err)
		}
		conns := servedConns(t, m, lanPhone)
		now := lanClock(m)
		f.set(func() { f.linksErr = errors.New("away") })
		began := *now
		m.mustRefresh(t)
		for last := *now; now.Sub(began) < 5*time.Minute; {
			if !recheck {
				m.cur.unsureAt = time.Time{}
			} else if !m.last().unsureAt.IsZero() {
				f.set(func() { f.onLinks = func() { *now = now.Add(recheckTakes) } })
			}
			*now = now.Add(lanTickEvery)
			var due bool
			last, due = m.tick(context.Background(), last)
			f.set(func() { f.onLinks = nil })
			if due {
				m.mustRefresh(t)
				last = *now
			}
			if !isOpen(conns[0]) {
				return now.Sub(began)
			}
		}
		t.Fatal("never closed")
		return 0
	}
	without := open(false, 0)
	if without != 4*lanReadEvery {
		t.Errorf("closed after %s", without)
	}
	for _, takes := range []time.Duration{0, lanGatewayWait} {
		if got := open(true, takes); got < without+takes || got > without+takes+lanTickEvery {
			t.Errorf("a read in between of %s: closed after %s, %s without it", takes, got, without)
		}
	}
}

// What the browser and the machines list are told goes with it.
func TestLANNetworkRecheckRoutes(t *testing.T) {
	f := homeLAN()
	h, m := lanServer(t, f, false)
	trustHere(t, m)
	f.noRoute()
	m.mustRefresh(t)
	if ref := snapshotLAN(t, h); ref != nil {
		t.Errorf("snapshot: %+v", ref)
	}
	if b := lanReq(h, http.MethodGet, lanNetworkRoute, nil).Body.String(); !strings.Contains(b, `"state":"checking"`) {
		t.Errorf("get: %s", b)
	}
	if rec := lanReq(h, http.MethodPost, lanNetworkRoute+"/trust", map[string]string{"id": "0"}); lanCode(rec) != "network_unidentified" {
		t.Errorf("trust: %d %s", rec.Code, rec.Body)
	}
}

// run itself looks again, long before its next regular read.
func TestLANNetworkRecheckRun(t *testing.T) {
	f := homeLAN()
	m := newLANMonitor(lanTestFile(t), f.system(), &machineAddrs{interfaceAddrs: func() ([]net.Addr, error) { return nil, nil }}, false)
	if _, err := trustLANNetworks(m.store.path, []lanNetwork{testHome}); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { m.run(ctx); close(done) }()
	defer func() { cancel(); <-done }()
	lanWaitFor(t, func() bool { return m.last().state == lanTrusted })
	f.noRoute()
	if err := m.refresh(ctx, false); err != nil {
		t.Fatal(err)
	}
	f.home()
	began := time.Now()
	lanWaitFor(t, func() bool { return m.last().state == lanTrusted })
	if d := time.Since(began); d > 2*lanTickEvery+time.Second {
		t.Errorf("trusted again after %s", d)
	}
}
