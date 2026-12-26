package main

import (
	"context"
	"errors"
	"net/netip"
	"slices"
	"syscall"
	"testing"

	"golang.org/x/net/route"
)

func inet4(a string) *route.Inet4Addr { return &route.Inet4Addr{IP: netip.MustParseAddr(a).As4()} }

func routeMsg(index, flags int, addrs ...route.Addr) *route.RouteMessage {
	return &route.RouteMessage{Index: index, Flags: flags, Addrs: addrs}
}

func TestLANNetworkDarwinRoutes(t *testing.T) {
	const up = syscall.RTF_UP | syscall.RTF_GATEWAY
	gws, defaults := darwinDefaultRoutes([]route.Message{
		routeMsg(4, up, inet4("0.0.0.0"), inet4("192.0.2.1"), inet4("0.0.0.0")),
		routeMsg(4, up, inet4("0.0.0.0"), inet4("192.0.2.1")),
		routeMsg(5, up, inet4("0.0.0.0"), inet4("198.51.100.1"), nil),
		routeMsg(6, syscall.RTF_UP, inet4("0.0.0.0"), &route.LinkAddr{Index: 6}, inet4("0.0.0.0")),
		routeMsg(7, up, inet4("0.0.0.0"), inet4("198.51.100.9"), inet4("128.0.0.0")),
		routeMsg(7, up, inet4("198.51.100.0"), inet4("198.51.100.9"), inet4("255.255.255.0")),
		routeMsg(7, up|syscall.RTF_HOST, inet4("0.0.0.0"), inet4("198.51.100.9")),
		routeMsg(7, syscall.RTF_GATEWAY, inet4("0.0.0.0"), inet4("198.51.100.9")),
		routeMsg(7, up),
		&route.InterfaceMessage{Index: 7},
	})
	if len(gws) != 2 || !slices.Equal(gws[4], []netip.Addr{netip.MustParseAddr("192.0.2.1")}) || !slices.Equal(gws[5], []netip.Addr{netip.MustParseAddr("198.51.100.1")}) {
		t.Errorf("gateways: %v", gws)
	}
	if len(defaults) != 3 || !defaults[4] || !defaults[5] || !defaults[6] {
		t.Errorf("defaults: %v", defaults)
	}
	if got := darwinCardTypes([]route.Message{routeMsg(1, 0)}); len(got) != 0 {
		t.Errorf("types: %v", got)
	}
}

func TestLANNetworkDarwinARP(t *testing.T) {
	l := testLink(4, "en0", "192.0.2.10/24", "192.0.2.1")
	ll := func(b ...byte) *route.LinkAddr { return &route.LinkAddr{Index: 4, Addr: b} }
	msgs := []route.Message{
		routeMsg(5, 0, inet4("192.0.2.1"), ll(2, 0, 0x5e, 0x20, 0, 2)),
		routeMsg(4, 0, inet4("192.0.2.7"), ll(2, 0, 0x5e, 0x20, 0, 2)),
		routeMsg(4, 0, inet4("192.0.2.1"), ll()),
		routeMsg(4, 0, inet4("192.0.2.1")),
		routeMsg(4, 0, inet4("192.0.2.1"), ll(2, 0, 0x5e, 0x10, 0, 1)),
	}
	if got := darwinARP(msgs, l); got != testMACHome {
		t.Errorf("MAC: %q", got)
	}
	if got := darwinARP(msgs[:4], l); got != "" {
		t.Errorf("no entry: %q", got)
	}
	if got := darwinNeighbour(testLink(4, "en0", "192.0.2.10/24", "203.0.113.254")); got != "" {
		t.Error("the ARP table holds an address nobody has")
	}
}

func TestLANNetworkDarwinAsk(t *testing.T) {
	lo := testLink(1, "lo0", "127.0.0.1/8", "127.0.0.1")
	if !darwinAsk(context.Background(), lo) {
		t.Error("a closed port did not count as an answer")
	}
	lo.Index = 99999
	if darwinAsk(context.Background(), lo) {
		t.Error("an answer on an unbound socket counted")
	}
	lo = testLink(1, "lo0", "192.0.2.10/24", "127.0.0.1")
	if darwinAsk(context.Background(), lo) {
		t.Error("asked from an address this machine does not have")
	}
	if !answeredUDP(nil) || !answeredUDP(syscall.ECONNREFUSED) || answeredUDP(errors.New("i/o timeout")) {
		t.Error("answeredUDP")
	}
}
