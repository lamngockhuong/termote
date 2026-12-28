package main

import (
	"errors"
	"slices"
	"testing"
)

func realLink(index int, name, addr, gw string) lanLink {
	l := testLink(index, name, addr, gw)
	l.Real = true
	return l
}

func linksSystem(links []lanLink, err error) lanSystem {
	return lanSystem{links: func() ([]lanLink, error) { return links, err }}
}

// A bridge listed before the card that leads out is never what a link names;
// all addresses stay.
func TestOrderLANAddresses(t *testing.T) {
	const bridge, home, wifi, vpn, cable = "203.0.113.1", "192.0.2.10", "198.51.100.7", "198.51.100.130", "192.0.2.200"
	homeCard := realLink(16, "eth0", home+"/24", "192.0.2.1")
	wifiCard := realLink(17, "wlan0", wifi+"/25", "198.51.100.1")
	for name, c := range map[string]struct {
		ips     []string
		links   []lanLink
		want    []string
		primary string
	}{
		"a card made again after the bridge": {[]string{bridge, home}, []lanLink{homeCard}, []string{home, bridge}, home},
		"the system's order otherwise":       {[]string{home, bridge, wifi}, []lanLink{homeCard, wifiCard}, []string{home, wifi, bridge}, home},
		"only the bridge left":               {[]string{bridge}, nil, []string{bridge}, ""},
		"no address":                         {nil, []lanLink{homeCard}, nil, ""},
		"a VPN with a gateway": {[]string{vpn, home}, []lanLink{testLink(5, "tun0", vpn+"/25", "198.51.100.129"), homeCard},
			[]string{home, vpn}, home},
		"a VPN without one, a cable without a router": {[]string{vpn, bridge, cable}, []lanLink{testLink(5, "tun0", vpn+"/32", ""), realLink(6, "eth1", cable+"/25", "")},
			[]string{cable, vpn, bridge}, cable},
		"a bridge over the real card": {[]string{bridge, home}, []lanLink{testLink(9, "br0", home+"/24", "192.0.2.1")}, []string{home, bridge}, home},
		"one card, two addresses": {[]string{bridge, cable, home}, []lanLink{homeCard, realLink(16, "eth0", cable+"/24", "")},
			[]string{home, cable, bridge}, home},
		"one address on two links": {[]string{wifi, home}, []lanLink{homeCard, realLink(16, "eth0", home+"/24", ""), realLink(17, "wlan0", wifi+"/25", "")},
			[]string{home, wifi}, home},
	} {
		in := slices.Clone(c.ips)
		got := orderLANAddresses(c.ips, linksSystem(c.links, nil))
		if !slices.Equal(got.ips, c.want) || got.primary != c.primary {
			t.Errorf("%s: %q, primary %q, want %q, %q", name, got.ips, got.primary, c.want, c.primary)
		}
		if !slices.Equal(c.ips, in) {
			t.Errorf("%s: the list given changed: %q", name, c.ips)
		}
	}
	// Without the routes, as before.
	for name, sys := range map[string]lanSystem{"no reader": {}, "an error": linksSystem([]lanLink{homeCard}, errors.New("no netlink"))} {
		if got := orderLANAddresses([]string{bridge, home}, sys); !slices.Equal(got.ips, []string{bridge, home}) || got.primary != bridge {
			t.Errorf("%s: %+v", name, got)
		}
	}
}

// What the system itself says fits together: no address is lost or added.
func TestOrderLANAddressesReal(t *testing.T) {
	ips := localIPv4s()
	got := orderLANAddresses(ips, platformLAN())
	a, b := slices.Sorted(slices.Values(ips)), slices.Sorted(slices.Values(got.ips))
	if !slices.Equal(a, b) || got.primary != "" && got.primary != got.ips[0] {
		t.Errorf("%d addresses of %d, primary first: %v", len(b), len(a), got.primary != "" && got.primary == got.ips[0])
	}
}
