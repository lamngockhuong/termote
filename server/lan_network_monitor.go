package main

import (
	"cmp"
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"log"
	"net/netip"
	"slices"
	"strings"
	"sync"
	"time"
)

// lanMonitor follows the networks a native server with --lan is on, and holds
// the connections of other machines (lan_network_gate.go). There is one per
// server, made before the listener is wrapped; it reads nothing by itself
// until run.

const (
	// lanReadEvery is how often the networks are read.
	lanReadEvery = 15 * time.Second
	// lanTickEvery is how often the clocks are compared, to read at once
	// after a sleep.
	lanTickEvery = 3 * time.Second
	// lanConnMaxAge is how old a reading may be to let another machine in,
	// by the wall clock.
	lanConnMaxAge = 2 * time.Second
	// lanConnWait bounds a connection's wait for a new reading: longer than
	// a gateway is waited for.
	lanConnWait = lanGatewayWait + 2*time.Second
	// lanGraceReads is how many regular reads in a row must fail to identify
	// the network before open connections are closed: a few that slip at home
	// do not cut a phone off. Linux may need over 50 seconds to confirm again a
	// gateway that ignores closed UDP ports; these take about 66.
	lanGraceReads = 5
)

type lanMonitor struct {
	reader *lanReader
	store  *lanStore
	addrs  *machineAddrs
	noAuth bool
	// key makes the network ids of the API, new in every process.
	key [32]byte
	now func() time.Time
	// connWait is lanConnWait; tests shorten it.
	connWait time.Duration
	// decided runs between a connection's verdict and its confirmation, in
	// tests.
	decided func()

	// slot is held while the networks are read.
	slot chan struct{}
	// pubMu orders the changes of cur.
	pubMu sync.Mutex

	mu  sync.Mutex
	cur lanStatus
	// userGen is the generation of the user's last change (the saved file).
	userGen uint64
	conns   map[*lanGatedConn]struct{}

	refusals rateLimitedLog
}

// lanStatus is the last reading judged against the saved networks.
type lanStatus struct {
	// gen changes with anything a verdict depends on.
	gen uint64
	// at is when the reading began; zero before the first one.
	at      time.Time
	reading lanReading
	saved   lanSaved
	state   lanState
}

// blocking reports whether other machines are held to the trusted networks.
func (s lanStatus) blocking() bool { return s.saved.Block && s.state != lanUnsupported }

// untrusted are the networks identified that are not trusted.
func (s lanStatus) untrusted() []lanNetwork {
	return slices.DeleteFunc(slices.Clone(s.reading.Networks), s.saved.trusts)
}

// inTrusted reports whether ip is in a trusted network the machine is on, and
// in no other one: a card on a network not identified whose subnet holds ip
// too may be where the connection comes from.
func (s lanStatus) inTrusted(ip netip.Addr) bool {
	return s.state == lanTrusted && slices.ContainsFunc(s.reading.Networks, func(n lanNetwork) bool { return n.Subnet.Contains(ip) }) &&
		!s.unidentified(ip)
}

// unidentified reports whether ip is in the subnet of a card on a network not
// identified.
func (s lanStatus) unidentified(ip netip.Addr) bool {
	return slices.ContainsFunc(s.reading.Unidentified, func(l lanLink) bool { return l.Subnet.Contains(ip) })
}

func newLANMonitor(path string, sys lanSystem, addrs *machineAddrs, noAuth bool) *lanMonitor {
	m := &lanMonitor{reader: newLANReader(sys), store: &lanStore{path: path}, addrs: addrs, noAuth: noAuth,
		now: time.Now, connWait: lanConnWait, slot: make(chan struct{}, 1), conns: map[*lanGatedConn]struct{}{},
		refusals: rateLimitedLog{every: rejectLogEvery}}
	rand.Read(m.key[:])
	m.cur = lanStatus{reading: lanReading{Failed: true}, saved: m.store.load(), state: lanUnidentified}
	return m
}

// run reads the networks until ctx ends: every lanReadEvery, and at once when
// the machine slept.
func (m *lanMonitor) run(ctx context.Context) {
	t := time.NewTicker(lanTickEvery)
	defer t.Stop()
	for {
		m.refresh(ctx, false)
		for last := m.now(); ctx.Err() == nil; {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
			}
			if m.reader.slept() || lanOlder(last, m.now(), lanReadEvery-lanTickEvery/2) {
				break
			}
			// The file may have changed under the server (termote start
			// --lan in a terminal, an editor).
			m.status()
		}
		if ctx.Err() != nil {
			return
		}
	}
}

// lanOlder reports whether what began at is older than max by the wall clock,
// which goes on while the machine sleeps; a time still to come counts as old.
func lanOlder(at, now time.Time, max time.Duration) bool {
	age := now.Round(0).Sub(at.Round(0))
	return at.IsZero() || age < 0 || age > max
}

// refresh reads the networks. For a connection it shares a reading made while
// it waited; the error is ctx's, the last reading then stays.
func (m *lanMonitor) refresh(ctx context.Context, forConn bool) error {
	select {
	case m.slot <- struct{}{}:
		defer func() { <-m.slot }()
	case <-ctx.Done():
		return ctx.Err()
	}
	if forConn && !m.stale(m.last()) {
		return nil
	}
	at := m.now()
	reading := m.reader.read(ctx, forConn)
	if err := ctx.Err(); err != nil {
		return err
	}
	m.publish(&reading, at, !forConn)
	return nil
}

func (m *lanMonitor) stale(s lanStatus) bool { return lanOlder(s.at, m.now(), lanConnMaxAge) }

func (m *lanMonitor) last() lanStatus {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.cur
}

// status is the last reading judged against the file as it is now.
func (m *lanMonitor) status() lanStatus {
	if s := m.last(); m.store.load().equal(s.saved) {
		return s
	}
	m.publish(nil, time.Time{}, false)
	return m.last()
}

// publish judges a reading (nil: the last one) against the saved networks,
// then closes the connections it no longer lets in. regular: a read of run,
// the only ones counted against connections let in on a network that cannot be
// identified now.
func (m *lanMonitor) publish(reading *lanReading, at time.Time, regular bool) {
	m.pubMu.Lock()
	prev := m.last()
	next := prev
	next.saved = m.store.load()
	if reading != nil {
		next.reading, next.at = *reading, at
	}
	next.state = concludeLAN(next.reading, next.saved.trusts)
	byUser := !next.saved.equal(prev.saved)
	changed := next.state != prev.state || byUser || !slices.Equal(next.reading.Networks, prev.reading.Networks) ||
		!slices.Equal(next.reading.Unidentified, prev.reading.Unidentified)
	if changed {
		next.gen++
	}
	m.mu.Lock()
	m.cur = next
	if byUser {
		m.userGen = next.gen
	}
	m.mu.Unlock()
	m.pubMu.Unlock()
	if next.state != prev.state || prev.at.IsZero() && !next.at.IsZero() {
		log.Printf("LAN network: %s", next.state.sentence())
		if next.state == lanUnsupported && next.saved.Block {
			log.Printf("LAN network: blocking is saved as on but has no effect here: %s", lanUnsupportedWhy)
		}
	}
	if changed || regular {
		m.sweep(next, regular)
	}
}

const lanUnsupportedWhy = "this system does not show Termote the networks the machine is on (WSL 2 without mirrored networking)"

// sentence says a state in the log and the CLI, never with an address.
func (s lanState) sentence() string {
	switch s {
	case lanUnknown:
		return "on a network that is not trusted"
	case lanTrusted:
		return "on a trusted network"
	case lanUnidentified:
		return "on a network that cannot be identified"
	case lanOffline:
		return "on no network"
	}
	return "the networks cannot be told"
}

// networkID names what trusting now would trust, or the links that cannot be
// identified: keyed, so nobody gets a MAC back from it.
func (m *lanMonitor) networkID(s lanStatus) string {
	var parts []string
	if s.state == lanUnidentified {
		for _, l := range s.reading.Unidentified {
			parts = append(parts, fmt.Sprintf("link %s %s", l.Gateway, l.Subnet))
		}
	} else {
		for _, n := range s.untrusted() {
			parts = append(parts, fmt.Sprintf("network %s %s %s", n.Gateway, n.MAC, n.Subnet))
		}
	}
	slices.Sort(parts)
	h := hmac.New(sha256.New, m.key[:])
	h.Write([]byte(strings.Join(slices.Compact(parts), "\n")))
	return hex.EncodeToString(h.Sum(nil)[:16])
}

// LANNetworkRef is what the snapshot and the machines list say of a network
// that is not trusted.
type LANNetworkRef struct {
	ID string `json:"id"`
	// Trust says whether this client may trust it: ok, unidentified (nobody
	// can) or local_only (only this machine, without sign-in).
	Trust  string `json:"trust"`
	NoAuth bool   `json:"noAuth"`
	// Blocking: other machines are refused now.
	Blocking bool `json:"blocking"`
}

// ref is the network to warn about, nil for none; here: the client is on this
// machine.
func (m *lanMonitor) ref(here func() bool) *LANNetworkRef {
	if m == nil {
		return nil
	}
	return m.refOf(m.status(), here)
}

// refOf is ref under s.
func (m *lanMonitor) refOf(s lanStatus, here func() bool) *LANNetworkRef {
	if s.at.IsZero() || s.state != lanUnknown && s.state != lanUnidentified {
		return nil
	}
	return &LANNetworkRef{ID: m.networkID(s), Trust: m.trustOf(s, here), NoAuth: m.noAuth, Blocking: s.blocking()}
}

func (m *lanMonitor) trustOf(s lanStatus, here func() bool) string {
	switch {
	case s.state == lanUnidentified:
		return "unidentified"
	case m.noAuth && !here():
		return "local_only"
	}
	return "ok"
}

// trust trusts the networks id stands for, if the machine is still on them,
// and returns the ids of the new records.
func (m *lanMonitor) trust(ctx context.Context, id string) ([]string, error) {
	if err := m.refresh(ctx, true); err != nil {
		return nil, errLANNetworkUnidentified
	}
	s := m.status()
	switch {
	case s.state == lanUnsupported:
		return nil, errLANUnsupported
	case s.state == lanUnidentified, s.state == lanOffline:
		return nil, errLANNetworkUnidentified
	case s.state != lanUnknown, !hmac.Equal([]byte(id), []byte(m.networkID(s))):
		return nil, errLANNetworkChanged
	}
	added, err := trustLANNetworks(m.store.path, s.untrusted())
	if err != nil {
		return nil, err
	}
	m.status()
	return added, nil
}

// setBlock turns the blocking on or off.
func (m *lanMonitor) setBlock(on bool) error {
	if on && m.status().state == lanUnsupported {
		return errLANUnsupported
	}
	if err := changeLANFile(m.store.path, func(f *lanFile) error { f.Block = on; return nil }); err != nil {
		return err
	}
	m.status()
	return nil
}

// forget stops trusting the network with this id.
func (m *lanMonitor) forget(id string) error {
	// A file that cannot be used holds none: it is not replaced for that.
	if m.status().saved.Corrupt {
		return errUnknownLANNetwork
	}
	err := changeLANFile(m.store.path, func(f *lanFile) error {
		n := len(f.Networks)
		f.Networks = slices.DeleteFunc(f.Networks, func(t trustedLAN) bool { return t.ID == id })
		if len(f.Networks) == n {
			return errUnknownLANNetwork
		}
		return nil
	})
	if err != nil {
		return err
	}
	m.status()
	return nil
}

// lanNetworkView is GET /api/mux/lan-network: no gateway and no MAC.
type lanNetworkView struct {
	// State is a lanState, or checking before the first reading.
	State string `json:"state"`
	*LANNetworkRef
	Block bool `json:"block"`
	// FileUnusable: lan-networks.json cannot be used; Block is true then.
	FileUnusable bool             `json:"fileUnusable"`
	Networks     []trustedLANView `json:"networks"`
	// Current are the networks identified now, Unidentified the cards on
	// others.
	Current      []lanCurrentView `json:"current"`
	Unidentified []lanCardView    `json:"unidentified"`
}

type trustedLANView struct {
	ID      string    `json:"id"`
	Subnet  string    `json:"subnet"`
	AddedAt time.Time `json:"addedAt"`
	InUse   bool      `json:"inUse"`
}

type lanCurrentView struct {
	Subnet  string `json:"subnet"`
	Trusted bool   `json:"trusted"`
}

type lanCardView struct {
	Card   string `json:"card"`
	Subnet string `json:"subnet"`
}

func (m *lanMonitor) view(here func() bool) lanNetworkView {
	s := m.status()
	v := lanNetworkView{State: string(s.state), LANNetworkRef: m.refOf(s, here), Block: s.saved.Block, FileUnusable: s.saved.Corrupt,
		Networks: []trustedLANView{}, Current: []lanCurrentView{}, Unidentified: []lanCardView{}}
	if s.at.IsZero() {
		v.State = "checking"
	}
	for _, t := range s.saved.Networks {
		v.Networks = append(v.Networks, trustedLANView{ID: t.ID, Subnet: t.Subnet.String(), AddedAt: t.AddedAt,
			InUse: slices.ContainsFunc(s.reading.Networks, t.matches)})
	}
	for _, n := range s.reading.Networks {
		v.Current = append(v.Current, lanCurrentView{Subnet: n.Subnet.String(), Trusted: s.saved.trusts(n)})
	}
	for _, l := range s.reading.Unidentified {
		v.Unidentified = append(v.Unidentified, lanCardView{Card: cmp.Or(shownLinkName(l.Name), "?"), Subnet: l.Subnet.String()})
	}
	return v
}
