package main

import (
	"cmp"
	"slices"
)

// lanAddresses are this machine's addresses as other machines are told them.
type lanAddresses struct {
	// ips are all of them, those another machine most likely reaches first.
	ips []string
	// primary is the one a link names: the first of ips, or "" when that is
	// only a container bridge's or another virtual card's, which no other
	// machine reaches.
	primary string
}

// How likely another machine reaches a card's address, the likeliest first.
const (
	lanRankCard    = iota // a real card with a gateway
	lanRankVirtual        // another card with a gateway: a bridge over a real card, a VPN
	lanRankDirect         // a real card without one: a network with no router
	lanRankTunnel         // a default route without a gateway: a VPN
	lanRankNone           // none of these: a container's bridge, a host-only card
)

func (l lanLink) rank() int {
	switch {
	case l.Real && l.Gateway.IsValid():
		return lanRankCard
	case l.Gateway.IsValid():
		return lanRankVirtual
	case l.Real:
		return lanRankDirect
	}
	return lanRankTunnel
}

// orderLANAddresses puts ips (localIPv4s) in the order they are offered in, by
// the cards' routes: the system lists a card made again (a cable plugged in,
// another Wi-Fi) after the bridges that were there before it. Where the routes
// cannot be read, the system's order stays.
func orderLANAddresses(ips []string, sys lanSystem) lanAddresses {
	if len(ips) == 0 {
		return lanAddresses{}
	}
	asListed := lanAddresses{ips: ips, primary: ips[0]}
	if sys.links == nil {
		return asListed
	}
	links, err := sys.links()
	if err != nil {
		return asListed
	}
	ranks := map[string]int{}
	for _, l := range links {
		ip := l.Addr.String()
		if r, ok := ranks[ip]; !ok || l.rank() < r {
			ranks[ip] = l.rank()
		}
	}
	rank := func(ip string) int {
		if r, ok := ranks[ip]; ok {
			return r
		}
		return lanRankNone
	}
	out := lanAddresses{ips: slices.Clone(ips)}
	slices.SortStableFunc(out.ips, func(a, b string) int { return cmp.Compare(rank(a), rank(b)) })
	if rank(out.ips[0]) != lanRankNone {
		out.primary = out.ips[0]
	}
	return out
}

func (a lanAddresses) equal(b lanAddresses) bool {
	return a.primary == b.primary && slices.Equal(a.ips, b.ips)
}
