package main

import (
	"context"
	"net"
	"net/netip"
	"slices"
	"strings"
	"sync"
	"time"
)

// Which IPv4 networks this machine is on, for --lan: a network is told by
// its gateway's address and MAC and by its subnet, never by an SSID, a card's
// name or the route with the lowest metric. Two places often share a gateway
// address, so the MAC decides, and only one confirmed lately counts: a
// neighbour table keeps the MAC of the network the machine left. The MAC
// never leaves the server (no answer, log or audit line holds it).
//
// A MAC is confirmed by the system's own ARP (Linux: a REACHABLE neighbour;
// Windows: ResolveIpNetEntry2), or by the gateway answering a UDP packet sent
// to that MAC from the card and address in question (lanAsk). Unverified: on
// WSL 2 with mirrored networking, Windows might forward that packet whatever
// MAC it names, and WSL might not show every card Windows has.

// lanNetwork is one IPv4 network the machine is on.
type lanNetwork struct {
	Gateway netip.Addr   // the router's address
	MAC     string       // its MAC: lower case, colons; confirmed
	Subnet  netip.Prefix // masked
}

// lanLink is an address of a card another machine could reach the server on:
// a real card, or any card with a default route. Gateway is invalid when the
// card has none in that subnet. Real is as in lanCard.
type lanLink struct {
	Index   int
	Name    string
	Real    bool
	Addr    netip.Addr
	Subnet  netip.Prefix
	Gateway netip.Addr
}

// lanReading is what one look at the machine's networks found.
type lanReading struct {
	// Unsupported: this system never shows the networks the machine is on.
	Unsupported bool
	// Failed: the links could not be read, so nothing is known.
	Failed bool
	// Networks are those identified; Unidentified the links whose gateway's
	// MAC is not confirmed, or that have no gateway, unless the same card is
	// on an identified network with the same subnet (a second address or
	// router of that network).
	Networks     []lanNetwork
	Unidentified []lanLink
}

// lanState is what the machine's networks come to.
type lanState string

const (
	// lanUnsupported: nothing can be told here (WSL's NAT, another OS).
	lanUnsupported lanState = "unsupported"
	// lanUnknown: on a network the user has not trusted.
	lanUnknown lanState = "unknown"
	// lanTrusted: every network identified is trusted; some links may not be
	// identified.
	lanTrusted lanState = "trusted"
	// lanUnidentified: on some network, but none could be identified.
	lanUnidentified lanState = "unidentified"
	// lanOffline: no link another machine could come from.
	lanOffline lanState = "offline"
)

// concludeLAN judges a reading against the trusted networks. One identified
// network that is not trusted makes the whole machine's state unknown: Linux
// takes packets for another card's address, so the address a connection
// arrived on does not tell the network it came from.
func concludeLAN(r lanReading, trusted func(lanNetwork) bool) lanState {
	switch {
	case r.Unsupported:
		return lanUnsupported
	case slices.ContainsFunc(r.Networks, func(n lanNetwork) bool { return !trusted(n) }):
		return lanUnknown
	case len(r.Networks) > 0:
		return lanTrusted
	case r.Failed || len(r.Unidentified) > 0:
		return lanUnidentified
	}
	return lanOffline
}

const (
	// lanConfirmMaxAge is how long a confirmed MAC counts. Linux keeps a
	// neighbour REACHABLE for up to 45 seconds without asking again, then
	// asks 5 seconds after the next packet, so less would make the state
	// flicker at home. A network that changes with no sign of it (no route or
	// address change, no sleep) is noticed that much later.
	lanConfirmMaxAge = 60 * time.Second
	// lanConfirmFresh: a MAC confirmed this lately is not asked for again.
	lanConfirmFresh = 20 * time.Second
	// lanGatewayWait bounds the wait for a gateway's MAC: a stale neighbour is
	// asked again after 5 seconds on Linux (delay_first_probe_time).
	lanGatewayWait = 6 * time.Second
	// lanOtherWait is what the other gateways get once one is identified, so
	// a card whose gateway never answers (a VPN) holds nothing up.
	lanOtherWait = time.Second
	// lanAskWait bounds the wait for a gateway's answer to one packet.
	lanAskWait = 300 * time.Millisecond
	// lanAskEvery spaces the tries at one gateway.
	lanAskEvery = 200 * time.Millisecond
	// lanClockSlack is how far the wall clock may run apart from the
	// monotonic one between two looks before the machine counts as having
	// slept (the monotonic clock stops meanwhile).
	lanClockSlack = 2 * time.Second
	// lanLookGap: looks further apart than this count as a sleep too, for a
	// system whose monotonic clock runs on through it.
	lanLookGap = 45 * time.Second
)

// lanSystem is how one OS shows its networks; tests replace it. Everything
// about reading the network is behind it.
type lanSystem struct {
	// supported is false only when the OS says that it never shows the
	// machine's networks; an error leaves it unknown, and is asked again.
	supported func() (bool, error)
	// links lists the cards' addresses.
	links func() ([]lanLink, error)
	// table is the MAC the system uses for l's gateway now, confirmed or not
	// ("" for none); nil when the OS needs none (confirm always asks anew).
	table func(l lanLink) string
	// confirm tries once to confirm the MAC of l's gateway, and says when it
	// was. One confirmed before since does not count.
	confirm func(ctx context.Context, l lanLink, since time.Time) (mac string, at time.Time, ok bool)
}

// lanSeen is a gateway's MAC as last confirmed.
type lanSeen struct {
	mac string
	at  time.Time
}

// lanReader reads the machine's networks, remembering the confirmed MACs
// between two reads.
type lanReader struct {
	sys lanSystem
	now func() time.Time
	// wait and otherWait are lanGatewayWait and lanOtherWait; tests shorten
	// them.
	wait, otherWait time.Duration

	mu sync.Mutex
	// lastLook is when the clocks were last compared.
	lastLook time.Time
	// since: only a MAC confirmed after it counts. Moved on at the start, when
	// the links change and after a sleep.
	since   time.Time
	links   []lanLink
	seen    map[lanLink]lanSeen
	silent  map[lanLink]bool
	support int // 0 not known, 1 yes, -1 no
}

func newLANReader(sys lanSystem) *lanReader {
	r := &lanReader{sys: sys, now: time.Now, wait: lanGatewayWait, otherWait: lanOtherWait}
	r.lastLook = r.now()
	r.forgetLocked(r.lastLook)
	return r
}

// forgetLocked drops every MAC confirmed until now.
func (r *lanReader) forgetLocked(now time.Time) {
	r.since, r.seen, r.silent = now, map[lanLink]lanSeen{}, map[lanLink]bool{}
}

// lanSlept reports whether the machine slept, or its clock was set, between
// two looks.
func lanSlept(last, now time.Time) bool {
	return lanClocksApart(now.Sub(last), now.Round(0).Sub(last.Round(0)))
}

// lanClocksApart: mono and wall are the time between two looks by each clock.
func lanClocksApart(mono, wall time.Duration) bool {
	return (wall-mono).Abs() > lanClockSlack || wall > lanLookGap
}

// slept compares the clocks and forgets every MAC when the machine slept
// since the last look.
func (r *lanReader) slept() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	now := r.now()
	slept := lanSlept(r.lastLook, now)
	r.lastLook = now
	if slept {
		r.forgetLocked(now)
	}
	return slept
}

// read looks at the networks now. It waits for a gateway that has not been
// identified yet, but not for one already found silent: forConn (a connection
// waits for the result) does not even ask that one, any other read asks it
// once.
func (r *lanReader) read(ctx context.Context, forConn bool) lanReading {
	r.slept()
	if !r.supported(forConn) {
		return lanReading{Unsupported: true}
	}
	r.mu.Lock()
	known := r.support == 1
	r.mu.Unlock()
	links, err := r.sys.links()
	if err != nil || !known {
		// Whatever the links show, they may not be the machine's.
		return lanReading{Failed: true}
	}
	slices.SortFunc(links, func(a, b lanLink) int {
		if a.Index != b.Index {
			return a.Index - b.Index
		}
		if c := a.Subnet.Addr().Compare(b.Subnet.Addr()); c != 0 {
			return c
		}
		if c := a.Addr.Compare(b.Addr); c != 0 {
			return c
		}
		return a.Gateway.Compare(b.Gateway)
	})
	links = slices.Compact(links)
	r.mu.Lock()
	if !slices.Equal(links, r.links) {
		r.links = links
		r.forgetLocked(r.now())
	}
	r.mu.Unlock()

	macs := r.identify(ctx, links, forConn)
	var out lanReading
	for i, l := range links {
		if macs[i] == "" {
			known := false
			for j, o := range links {
				known = known || macs[j] != "" && o.Index == l.Index && o.Subnet == l.Subnet
			}
			if !known {
				out.Unidentified = append(out.Unidentified, l)
			}
			continue
		}
		n := lanNetwork{Gateway: l.Gateway, MAC: macs[i], Subnet: l.Subnet}
		if !slices.Contains(out.Networks, n) {
			out.Networks = append(out.Networks, n)
		}
	}
	return out
}

// supported asks the system until it knows; an error counts as supported
// (read then answers Failed), never as unsupported.
func (r *lanReader) supported(forConn bool) bool {
	r.mu.Lock()
	support := r.support
	r.mu.Unlock()
	if support == 0 && !forConn {
		if ok, err := r.sys.supported(); err == nil {
			support = -1
			if ok {
				support = 1
			}
			r.mu.Lock()
			r.support = support
			r.mu.Unlock()
		}
	}
	return support >= 0
}

// identify returns the confirmed MAC of each link's gateway, "" for none. The
// gateways are asked at the same time.
func (r *lanReader) identify(ctx context.Context, links []lanLink, forConn bool) []string {
	caller := ctx
	full, stop := context.WithTimeout(ctx, r.wait)
	defer stop()
	// Cut short once a gateway is identified.
	short, cancel := context.WithCancel(full)
	defer cancel()
	macs := make([]string, len(links))
	var wg sync.WaitGroup
	var once sync.Once
	for i, l := range links {
		if !l.Gateway.IsValid() {
			continue
		}
		// One identified before gets the whole wait: it is being confirmed
		// again, not a gateway that never answers.
		ctx := short
		r.mu.Lock()
		if r.seen[l].mac != "" {
			ctx = full
		}
		r.mu.Unlock()
		wg.Go(func() {
			if macs[i] = r.gatewayMAC(caller, ctx, l, forConn); macs[i] != "" {
				once.Do(func() { time.AfterFunc(r.otherWait, cancel) })
			}
		})
	}
	wg.Wait()
	return macs
}

// gatewayMAC is the confirmed MAC of l's gateway, or "" once ctx is done (or
// at once, for a gateway found silent before). A gateway is silent only once
// its own wait is over, not when caller gave up.
func (r *lanReader) gatewayMAC(caller, ctx context.Context, l lanLink, forConn bool) string {
	r.mu.Lock()
	since, seen, silent := r.since, r.seen[l], r.silent[l]
	r.mu.Unlock()
	// Not what was confirmed before the machine slept, or the links changed,
	// meanwhile.
	stillSeen := func() string {
		r.mu.Lock()
		defer r.mu.Unlock()
		if !r.since.Equal(since) {
			return ""
		}
		return seen.mac
	}
	// The system uses another MAC now: what was confirmed is about the
	// gateway of another network.
	if seen.mac != "" && r.sys.table != nil {
		if mac := r.sys.table(l); mac != "" && mac != seen.mac {
			seen = lanSeen{}
		}
	}
	age := r.now().Sub(seen.at)
	if seen.mac != "" && (age < lanConfirmFresh || forConn && age < lanConfirmMaxAge) {
		return stillSeen()
	}
	if silent && forConn {
		return ""
	}
	for {
		if mac, at, ok := r.sys.confirm(ctx, l, since); ok && at.After(since) && r.now().Sub(at) < lanConfirmMaxAge {
			r.mu.Lock()
			// Not when the machine slept, or the links changed, meanwhile.
			if r.since.Equal(since) {
				r.seen[l] = lanSeen{mac, at}
				delete(r.silent, l)
			} else {
				mac = ""
			}
			r.mu.Unlock()
			return mac
		}
		if seen.mac != "" && r.now().Sub(seen.at) < lanConfirmMaxAge {
			return stillSeen()
		}
		if silent {
			return ""
		}
		select {
		case <-ctx.Done():
			r.mu.Lock()
			if r.since.Equal(since) && caller.Err() == nil {
				r.silent[l] = true
			}
			r.mu.Unlock()
			return ""
		case <-time.After(lanAskEvery):
		}
	}
}

// confirmByAnswer confirms the MAC the system's table holds for l's gateway:
// the gateway answered a packet sent to it, and the table held the same MAC
// before and after.
func confirmByAnswer(ctx context.Context, l lanLink, table func(lanLink) string, ask func(context.Context, lanLink) bool) (string, time.Time, bool) {
	before, at := table(l), time.Now()
	if !ask(ctx, l) || before == "" || table(l) != before {
		return "", time.Time{}, false
	}
	return before, at, true
}

// lanAskPort is the discard port: a gateway with nothing on it says that the
// port is closed, which is an answer too.
const lanAskPort = 9

// lanMAC is hw as a gateway's MAC, "" when it cannot be one's (not Ethernet,
// all zeros, a group address).
func lanMAC(hw []byte) string {
	if len(hw) != 6 || hw[0]&1 != 0 || !slices.ContainsFunc(hw, func(b byte) bool { return b != 0 }) {
		return ""
	}
	return net.HardwareAddr(hw).String()
}

// lanCard is a card before its gateways are matched to its subnets.
type lanCard struct {
	Index int
	Name  string
	// Real: a real card, or one that cannot be told from it.
	Real     bool
	Prefixes []netip.Prefix // its IPv4 addresses, not masked
	Gateways []netip.Addr   // its default routes' next hops
	// Default: it has a default route, with or without a next hop.
	Default bool
}

// linksOf are the links of the cards another machine could come from: a real
// card, or one with a default route (a VPN). Loopback and link-local
// addresses never count.
func linksOf(cards []lanCard) []lanLink {
	var out []lanLink
	for _, c := range cards {
		if !c.Real && !c.Default && len(c.Gateways) == 0 {
			continue
		}
		prefixes := slices.DeleteFunc(slices.Clone(c.Prefixes), func(p netip.Prefix) bool {
			a := p.Addr()
			return !a.Is4() || a.IsLoopback() || a.IsLinkLocalUnicast() || a.IsUnspecified()
		})
		if len(prefixes) == 0 {
			continue
		}
		gateways := make([][]netip.Addr, len(prefixes))
		for _, gw := range c.Gateways {
			// A gateway outside every subnet of the card (a /32 address)
			// goes with its first one.
			i := max(0, slices.IndexFunc(prefixes, func(p netip.Prefix) bool { return p.Contains(gw) }))
			gateways[i] = append(gateways[i], gw)
		}
		for i, p := range prefixes {
			l := lanLink{Index: c.Index, Name: c.Name, Real: c.Real, Addr: p.Addr(), Subnet: p.Masked()}
			if len(gateways[i]) == 0 {
				out = append(out, l)
			}
			for _, gw := range gateways[i] {
				l.Gateway = gw
				out = append(out, l)
			}
		}
	}
	return out
}

// ipv4Prefixes are a card's IPv4 addresses with their prefix length.
func ipv4Prefixes(addrs []net.Addr) []netip.Prefix {
	var out []netip.Prefix
	for _, a := range addrs {
		n, ok := a.(*net.IPNet)
		if !ok {
			continue
		}
		ip, ok := netip.AddrFromSlice(n.IP)
		bits, size := n.Mask.Size()
		if ip = ip.Unmap(); !ok || !ip.Is4() || size == 0 {
			continue
		}
		if size == 128 {
			bits -= 96
		}
		if p := netip.PrefixFrom(ip, bits); p.IsValid() {
			out = append(out, p)
		}
	}
	return out
}

// shownLinkName is a card's name for the user, without the digits a name made
// from a MAC holds (enx and twelve hex digits, a USB card on Linux).
func shownLinkName(name string) string {
	run := 0
	for i := range len(name) {
		if strings.IndexByte("0123456789abcdefABCDEF", name[i]) < 0 {
			run = 0
			continue
		}
		if run++; run == 12 {
			return name[:i-11] + "…"
		}
	}
	return name
}
