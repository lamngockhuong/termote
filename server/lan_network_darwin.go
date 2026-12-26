package main

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"slices"
	"syscall"
	"time"

	"golang.org/x/net/route"
	"golang.org/x/sys/unix"
)

// platformLAN reads macOS' networks from its routing tables. Its ARP table
// tells when an entry expires (20 minutes after it was made), not when it was
// last confirmed, so only the gateway's own answer confirms a MAC here.
func platformLAN() lanSystem {
	return lanSystem{
		supported: func() (bool, error) { return true, nil },
		links:     darwinLinks,
		table:     darwinNeighbour,
		confirm: func(ctx context.Context, l lanLink, _ time.Time) (string, time.Time, bool) {
			return confirmByAnswer(ctx, l, darwinNeighbour, darwinAsk)
		},
	}
}

func darwinLinks() ([]lanLink, error) {
	b, err := route.FetchRIB(syscall.AF_INET, route.RIBTypeRoute, 0)
	if err != nil {
		return nil, err
	}
	routes, err := route.ParseRIB(route.RIBTypeRoute, b)
	if err != nil {
		return nil, err
	}
	gateways, defaults := darwinDefaultRoutes(routes)
	// Without the cards' types every card counts as real.
	var cardTypes map[int]int
	if b, err := route.FetchRIB(syscall.AF_UNSPEC, route.RIBTypeInterface, 0); err == nil {
		if msgs, err := route.ParseRIB(route.RIBTypeInterface, b); err == nil {
			cardTypes = darwinCardTypes(msgs)
		}
	}
	ifaces, err := net.Interfaces()
	if err != nil {
		return nil, err
	}
	var cards []lanCard
	for _, i := range ifaces {
		if i.Flags&net.FlagUp == 0 || i.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, err := i.Addrs()
		if err != nil {
			return nil, err
		}
		kind, known := cardTypes[i.Index]
		cards = append(cards, lanCard{Index: i.Index, Name: i.Name, Real: !known || kind == unix.IFT_ETHER,
			Prefixes: ipv4Prefixes(addrs), Gateways: gateways[i.Index], Default: defaults[i.Index]})
	}
	return linksOf(cards), nil
}

// darwinCardTypes are the cards' IFT_* types by index: Wi-Fi and wired cards
// are IFT_ETHER, a bridge and a tunnel are not.
func darwinCardTypes(msgs []route.Message) map[int]int {
	types := map[int]int{}
	for _, m := range msgs {
		im, ok := m.(*route.InterfaceMessage)
		if !ok {
			continue
		}
		for _, s := range im.Sys() {
			if metrics, ok := s.(*route.InterfaceMetrics); ok {
				types[im.Index] = metrics.Type
			}
		}
	}
	return types
}

// routeAddr is the IPv4 address m holds at i (an RTAX_* index).
func routeAddr(m *route.RouteMessage, i int) (netip.Addr, bool) {
	if i >= len(m.Addrs) {
		return netip.Addr{}, false
	}
	a, ok := m.Addrs[i].(*route.Inet4Addr)
	if !ok {
		return netip.Addr{}, false
	}
	return netip.AddrFrom4(a.IP), true
}

// darwinDefaultRoutes are the next hops of each card's default routes, a
// scoped one of a second card included, and the cards with a default route.
func darwinDefaultRoutes(msgs []route.Message) (gateways map[int][]netip.Addr, defaults map[int]bool) {
	gateways, defaults = map[int][]netip.Addr{}, map[int]bool{}
	for _, msg := range msgs {
		m, ok := msg.(*route.RouteMessage)
		if !ok || m.Flags&syscall.RTF_UP == 0 || m.Flags&(syscall.RTF_HOST|syscall.RTF_REJECT|syscall.RTF_BLACKHOLE) != 0 {
			continue
		}
		dst, ok := routeAddr(m, syscall.RTAX_DST)
		if !ok || !dst.IsUnspecified() {
			continue
		}
		// No mask at all is a default route's too.
		if mask, ok := routeAddr(m, syscall.RTAX_NETMASK); ok && !mask.IsUnspecified() {
			continue
		}
		defaults[m.Index] = true
		if gw, ok := routeAddr(m, syscall.RTAX_GATEWAY); ok && m.Flags&syscall.RTF_GATEWAY != 0 &&
			!gw.IsUnspecified() && !slices.Contains(gateways[m.Index], gw) {
			gateways[m.Index] = append(gateways[m.Index], gw)
		}
	}
	return gateways, defaults
}

// darwinNeighbour is the MAC the ARP table holds for l's gateway on l's card.
func darwinNeighbour(l lanLink) string {
	b, err := route.FetchRIB(syscall.AF_INET, route.RIBType(syscall.NET_RT_FLAGS), syscall.RTF_LLINFO)
	if err != nil {
		return ""
	}
	msgs, err := route.ParseRIB(route.RIBType(syscall.NET_RT_FLAGS), b)
	if err != nil {
		return ""
	}
	return darwinARP(msgs, l)
}

// darwinARP finds l's gateway among the ARP table's entries.
func darwinARP(msgs []route.Message, l lanLink) string {
	for _, msg := range msgs {
		m, ok := msg.(*route.RouteMessage)
		if !ok || m.Index != l.Index || len(m.Addrs) <= syscall.RTAX_GATEWAY {
			continue
		}
		if dst, ok := routeAddr(m, syscall.RTAX_DST); !ok || dst != l.Gateway {
			continue
		}
		if ll, ok := m.Addrs[syscall.RTAX_GATEWAY].(*route.LinkAddr); ok {
			if mac := lanMAC(ll.Addr); mac != "" {
				return mac
			}
		}
	}
	return ""
}

// darwinAsk sends the gateway an empty UDP packet from l's card and address,
// and reports whether it answered (that the port is closed, mostly).
func darwinAsk(ctx context.Context, l lanLink) bool {
	bound := false
	d := net.Dialer{
		Timeout:   lanAskWait,
		LocalAddr: net.UDPAddrFromAddrPort(netip.AddrPortFrom(l.Addr, 0)),
		Control: func(_, _ string, c syscall.RawConn) error {
			return c.Control(func(fd uintptr) {
				bound = unix.SetsockoptInt(int(fd), unix.IPPROTO_IP, unix.IP_BOUND_IF, l.Index) == nil
			})
		},
	}
	conn, err := d.DialContext(ctx, "udp4", netip.AddrPortFrom(l.Gateway, lanAskPort).String())
	if err != nil {
		return false
	}
	defer conn.Close()
	if _, err := conn.Write(nil); err != nil || !bound {
		return false
	}
	conn.SetReadDeadline(time.Now().Add(lanAskWait))
	stop := context.AfterFunc(ctx, func() { conn.Close() })
	defer stop()
	_, err = conn.Read(make([]byte, 1))
	return answeredUDP(err)
}

// answeredUDP reports whether reading a connected UDP socket ended with an
// answer: a datagram, or an ICMP message that the port is closed.
func answeredUDP(err error) bool {
	return err == nil || errors.Is(err, syscall.ECONNREFUSED)
}
