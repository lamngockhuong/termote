package main

import (
	"context"
	"encoding/binary"
	"errors"
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

func TestLANNetworkWSLModes(t *testing.T) {
	for mode, want := range map[string]bool{"": true, "mirrored": true, "bridged": true, "nat": false, "virtioproxy": false, "none": false} {
		if got, err := wslShowsNetworks(mode, nil); got != want || err != nil {
			t.Errorf("%q: %v %v", mode, got, err)
		}
	}
	if _, err := wslShowsNetworks("", errors.New("no wslinfo")); err == nil {
		t.Error("an unreadable mode counted as known")
	}
}

// rtAttr appends a route attribute as the kernel lays it out.
func rtAttr(b []byte, kind uint16, v []byte) []byte {
	b = binary.NativeEndian.AppendUint16(b, uint16(4+len(v)))
	b = binary.NativeEndian.AppendUint16(b, kind)
	b = append(b, v...)
	for len(b)%4 != 0 {
		b = append(b, 0)
	}
	return b
}

func nlMsg(kind uint16, body []byte) []byte {
	msg := binary.NativeEndian.AppendUint32(nil, uint32(16+len(body)))
	msg = binary.NativeEndian.AppendUint16(msg, kind)
	return append(append(msg, make([]byte, 10)...), body...)
}

func TestLANNetworkDefaultRoutes(t *testing.T) {
	ip := func(a string) []byte { return netip.MustParseAddr(a).AsSlice() }
	num := func(n int) []byte { return binary.NativeEndian.AppendUint32(nil, uint32(n)) }
	type attr struct {
		kind uint16
		v    []byte
	}
	route := func(dstLen, table, kind byte, flags int, attrs ...attr) []byte {
		body := append([]byte{unix.AF_INET, dstLen, 0, 0, table, 0, 0, kind}, num(flags)...)
		for _, a := range attrs {
			body = rtAttr(body, a.kind, a.v)
		}
		return nlMsg(unix.RTM_NEWROUTE, body)
	}
	gw := func(a string) attr { return attr{unix.RTA_GATEWAY, ip(a)} }
	oif := func(i int) attr { return attr{unix.RTA_OIF, num(i)} }
	hop := func(i int, flags byte, a string) []byte {
		b := rtAttr(append([]byte{0, 0, flags, 0}, num(i)...), unix.RTA_GATEWAY, ip(a))
		binary.NativeEndian.PutUint16(b, uint16(len(b)))
		return b
	}
	const main, uni = unix.RT_TABLE_MAIN, unix.RTN_UNICAST
	hops := slices.Concat(hop(7, 0, "192.0.2.1"), hop(8, unix.RTNH_F_DEAD, "198.51.100.1"), hop(9, 0, "203.0.113.1"), []byte{99, 0, 0, 0, 0, 0, 0, 0})
	got, err := parseRoutes(slices.Concat(
		route(0, main, uni, 0, gw("192.0.2.1"), oif(2)),
		route(0, main, uni, 0, gw("192.0.2.1"), oif(2)),
		route(24, main, uni, 0, gw("198.51.100.1"), oif(3)),
		// A card's own table, and a tunnel's without a next hop.
		route(0, 100, uni, 0, gw("198.51.100.1"), oif(4)),
		route(0, 101, uni, 0, oif(5)),
		route(0, main, unix.RTN_UNREACHABLE, 0, oif(6)),
		route(0, main, uni, unix.RTNH_F_DEAD, gw("192.0.2.1"), oif(6)),
		route(0, main, uni, 0, attr{unix.RTA_MULTIPATH, hops}),
		nlMsg(unix.RTM_NEWNEIGH, make([]byte, unix.SizeofRtMsg)),
	))
	if err != nil {
		t.Fatal(err)
	}
	want := map[int]string{2: "192.0.2.1", 4: "198.51.100.1", 7: "192.0.2.1", 9: "203.0.113.1"}
	for i, a := range want {
		if !slices.Equal(got.gateways[i], []netip.Addr{netip.MustParseAddr(a)}) {
			t.Errorf("card %d: %v", i, got.gateways[i])
		}
	}
	if len(got.gateways) != len(want) || len(got.defaults) != len(want)+1 || !got.defaults[5] {
		t.Errorf("%+v", got)
	}
	if _, err := parseRoutes(route(0, main, uni, 0, oif(2))[:20]); err == nil {
		t.Error("read a cut message")
	}
}

func TestLANNetworkRealCard(t *testing.T) {
	sysfs := t.TempDir()
	os.MkdirAll(filepath.Join(sysfs, "eth0", "device"), 0o755)
	os.MkdirAll(filepath.Join(sysfs, "docker0"), 0o755)
	for name, want := range map[string]bool{"eth0": true, "docker0": false, "nosysfs": true} {
		if got := linuxRealCard(sysfs, name); got != want {
			t.Errorf("%s: real = %v", name, got)
		}
	}
}

// neighMsg is an RTM_NEWNEIGH message as the kernel sends it.
func neighMsg(index int, state uint16, ip string, mac []byte, ageTicks uint32) []byte {
	body := []byte{unix.AF_INET, 0, 0, 0}
	body = binary.NativeEndian.AppendUint32(body, uint32(index))
	body = binary.NativeEndian.AppendUint16(body, state)
	body = append(body, 0, 1)
	a := netip.MustParseAddr(ip).As4()
	body = rtAttr(body, unix.NDA_DST, a[:])
	if mac != nil {
		body = rtAttr(body, unix.NDA_LLADDR, mac)
	}
	info := binary.NativeEndian.AppendUint32(nil, ageTicks)
	body = rtAttr(body, unix.NDA_CACHEINFO, append(info, make([]byte, 12)...))
	return nlMsg(unix.RTM_NEWNEIGH, body)
}

func TestLANNetworkNeighbours(t *testing.T) {
	mac := []byte{2, 0, 0x5e, 0x10, 0, 1}
	other := []byte{2, 0, 0x5e, 0x20, 0, 2}
	table := slices.Concat(
		neighMsg(3, unix.NUD_REACHABLE, "192.0.2.1", other, 1),
		neighMsg(2, unix.NUD_REACHABLE, "192.0.2.7", other, 1),
		neighMsg(2, unix.NUD_STALE, "192.0.2.1", mac, 500),
	)
	now := time.Now()
	l := testLink(2, "eth0", "192.0.2.10/24", "192.0.2.1")
	n, ok := parseNeighbours(table, l, now)
	if !ok || n.mac != testMACHome || n.reachable || now.Sub(n.confirmed) != 5010*time.Millisecond {
		t.Errorf("neighbour: %+v %v", n, ok)
	}
	if n, ok := parseNeighbours(neighMsg(2, unix.NUD_REACHABLE, "192.0.2.1", mac, 0), l, now); !ok || !n.reachable {
		t.Errorf("reachable: %+v %v", n, ok)
	}
	if n, _ := parseNeighbours(neighMsg(2, unix.NUD_INCOMPLETE, "192.0.2.1", nil, 0), l, now); n.mac != "" {
		t.Errorf("incomplete: %+v", n)
	}
	if _, ok := parseNeighbours(table[:20], l, now); ok {
		t.Error("read a cut message")
	}
	// Another kind of message is passed over; a broken attribute ends its own.
	route := slices.Clone(table)
	binary.NativeEndian.PutUint16(route[4:], unix.RTM_NEWROUTE)
	if n, ok := parseNeighbours(route, l, now); !ok || n.mac != testMACHome {
		t.Errorf("after another message: %+v %v", n, ok)
	}
	broken := neighMsg(2, unix.NUD_REACHABLE, "192.0.2.1", mac, 0)
	binary.NativeEndian.PutUint16(broken[unix.SizeofNlMsghdr+unix.SizeofNdMsg:], 1)
	if _, ok := parseNeighbours(broken, l, now); ok {
		t.Error("read a broken attribute")
	}
	l.Gateway = netip.MustParseAddr("192.0.2.200")
	if _, ok := parseNeighbours(table, l, now); ok {
		t.Error("found a gateway that is not there")
	}
}

func TestLANNetworkLinuxConfirm(t *testing.T) {
	l := testLink(2, "eth0", "192.0.2.10/24", "192.0.2.1")
	since := time.Now().Add(-10 * time.Second)
	asked := 0
	answer := false
	var after *lanNeighbour
	n := lanNeighbour{mac: testMACHome, reachable: true, confirmed: time.Now().Add(-time.Second)}
	confirm := func() (string, bool) {
		cur := n
		mac, _, ok := linuxConfirm(context.Background(), l, since, func(lanLink) (lanNeighbour, bool) { return cur, true },
			func(context.Context, lanLink) bool {
				asked++
				if after != nil {
					cur = *after
				}
				return answer
			})
		return mac, ok
	}
	if mac, ok := confirm(); !ok || mac != testMACHome || asked != 0 {
		t.Errorf("reachable: %q %v, asked %d", mac, ok, asked)
	}
	// Confirmed before the network may have changed: only an answer counts.
	n.confirmed = since.Add(-time.Second)
	if _, ok := confirm(); ok || asked != 1 {
		t.Errorf("an old confirmation counted (asked %d)", asked)
	}
	answer = true
	if mac, ok := confirm(); !ok || mac != testMACHome {
		t.Errorf("answered: %q %v", mac, ok)
	}
	// A stale entry the kernel asked about because of the packet.
	answer = false
	after = &lanNeighbour{mac: testMACOther, reachable: true, confirmed: time.Now()}
	if mac, ok := confirm(); !ok || mac != testMACOther {
		t.Errorf("asked by the kernel: %q %v", mac, ok)
	}
	// Not reachable: the time is not a confirmation's.
	after = &lanNeighbour{mac: testMACOther, confirmed: time.Now()}
	if _, ok := confirm(); ok {
		t.Error("an entry that is not reachable counted")
	}
}

// icmpControl is an IP_RECVERR control message.
func icmpControl(origin byte, from string) []byte {
	data := make([]byte, 16+16)
	data[4] = origin
	binary.NativeEndian.PutUint16(data[16:], unix.AF_INET)
	a := netip.MustParseAddr(from).As4()
	copy(data[20:], a[:])
	oob := make([]byte, unix.CmsgSpace(len(data)))
	binary.NativeEndian.PutUint64(oob, uint64(unix.CmsgLen(len(data))))
	binary.NativeEndian.PutUint32(oob[8:], unix.IPPROTO_IP)
	binary.NativeEndian.PutUint32(oob[12:], unix.IP_RECVERR)
	copy(oob[unix.CmsgLen(0):], data)
	return oob
}

func TestLANNetworkAnsweredBy(t *testing.T) {
	gw := netip.MustParseAddr("192.0.2.1")
	for name, c := range map[string]struct {
		oob  []byte
		want bool
	}{
		"the gateway":        {icmpControl(unix.SO_EE_ORIGIN_ICMP, "192.0.2.1"), true},
		"this machine's own": {icmpControl(unix.SO_EE_ORIGIN_ICMP, "192.0.2.10"), false},
		"no MAC found":       {icmpControl(unix.SO_EE_ORIGIN_LOCAL, "192.0.2.1"), false},
		"cut":                {icmpControl(unix.SO_EE_ORIGIN_ICMP, "192.0.2.1")[:18], false},
		"nothing":            {nil, false},
	} {
		if got := answeredBy(c.oob, gw); got != c.want {
			t.Errorf("%s: %v", name, got)
		}
	}
}

// Over loopback, where nothing holds the port: the closed port is an answer
// of the address asked, and one from another card or address is none.
func TestLANNetworkLinuxAsk(t *testing.T) {
	l := testLink(1, "lo", "127.0.0.1/8", "127.0.0.1")
	if !linuxAsk(context.Background(), l) {
		t.Error("a closed port did not count as an answer")
	}
	l.Name = "nocard0"
	if linuxAsk(context.Background(), l) {
		t.Error("an answer on an unbound socket counted")
	}
	l = testLink(1, "lo", "192.0.2.10/24", "127.0.0.1")
	if linuxAsk(context.Background(), l) {
		t.Error("asked from an address this machine does not have")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if linuxAsk(ctx, testLink(1, "lo", "127.0.0.1/8", "127.0.0.1")) {
		t.Error("asked after the wait was over")
	}
}
