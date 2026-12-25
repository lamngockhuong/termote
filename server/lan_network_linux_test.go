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

func TestLANNetworkProcRoutes(t *testing.T) {
	hex := func(a string) string {
		b := netip.MustParseAddr(a).As4()
		return fmtHex(binary.NativeEndian.Uint32(b[:]))
	}
	row := func(dev, dst, gw, flags, mask string) string {
		return dev + "\t" + hex(dst) + "\t" + hex(gw) + "\t" + flags + "\t0\t0\t100\t" + hex(mask) + "\t0\t0\t0\n"
	}
	gws, defaults := parseProcRoutes("Iface\tDestination\tGateway \tFlags\tRefCnt\tUse\tMetric\tMask\t\tMTU\tWindow\tIRTT\n" +
		row("eth0", "0.0.0.0", "192.0.2.1", "0003", "0.0.0.0") +
		row("eth0", "0.0.0.0", "192.0.2.1", "0003", "0.0.0.0") +
		row("eth0", "192.0.2.0", "0.0.0.0", "0001", "255.255.255.0") +
		row("eth1", "198.51.100.0", "198.51.100.1", "0003", "255.255.255.0") +
		row("tun0", "0.0.0.0", "0.0.0.0", "0001", "0.0.0.0") +
		row("tun1", "0.0.0.0", "198.51.100.9", "0003", "128.0.0.0") +
		row("eth2", "0.0.0.0", "198.51.100.1", "0002", "0.0.0.0") +
		row("eth3", "0.0.0.0", "0.0.0.0", "0201", "0.0.0.0") +
		"broken\n" + row("eth4", "0.0.0.0", "192.0.2.1", "zz", "0.0.0.0"))
	if len(gws) != 1 || !slices.Equal(gws["eth0"], []netip.Addr{netip.MustParseAddr("192.0.2.1")}) {
		t.Errorf("gateways: %v", gws)
	}
	if len(defaults) != 2 || !defaults["eth0"] || !defaults["tun0"] {
		t.Errorf("defaults: %v", defaults)
	}
}

func fmtHex(v uint32) string {
	const digits = "0123456789ABCDEF"
	b := make([]byte, 8)
	for i := range b {
		b[i] = digits[v>>(28-4*i)&15]
	}
	return string(b)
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
	attr := func(b []byte, kind uint16, v []byte) []byte {
		b = binary.NativeEndian.AppendUint16(b, uint16(4+len(v)))
		b = binary.NativeEndian.AppendUint16(b, kind)
		b = append(b, v...)
		for len(b)%4 != 0 {
			b = append(b, 0)
		}
		return b
	}
	body := []byte{unix.AF_INET, 0, 0, 0}
	body = binary.NativeEndian.AppendUint32(body, uint32(index))
	body = binary.NativeEndian.AppendUint16(body, state)
	body = append(body, 0, 1)
	a := netip.MustParseAddr(ip).As4()
	body = attr(body, unix.NDA_DST, a[:])
	if mac != nil {
		body = attr(body, unix.NDA_LLADDR, mac)
	}
	info := binary.NativeEndian.AppendUint32(nil, ageTicks)
	body = attr(body, unix.NDA_CACHEINFO, append(info, make([]byte, 12)...))
	msg := binary.NativeEndian.AppendUint32(nil, uint32(16+len(body)))
	msg = binary.NativeEndian.AppendUint16(msg, unix.RTM_NEWNEIGH)
	msg = append(msg, make([]byte, 10)...)
	return append(msg, body...)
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
