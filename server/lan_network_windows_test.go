package main

import (
	"context"
	"encoding/binary"
	"net/netip"
	"slices"
	"syscall"
	"testing"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// sockaddrOf is a as a SocketAddress; the array it points at stays alive with
// it.
func sockaddrOf(a string) windows.SocketAddress {
	raw := &windows.RawSockaddrInet4{Family: windows.AF_INET, Addr: netip.MustParseAddr(a).As4()}
	return windows.SocketAddress{Sockaddr: (*syscall.RawSockaddrAny)(unsafe.Pointer(raw)), SockaddrLength: int32(unsafe.Sizeof(*raw))}
}

func TestLANNetworkWindowsCards(t *testing.T) {
	name := func(s string) *uint16 { p, _ := windows.UTF16PtrFromString(s); return p }
	down := &windows.IpAdapterAddresses{IfIndex: 9, OperStatus: windows.IfOperStatusDown, FriendlyName: name("Wi-Fi 2")}
	loop := &windows.IpAdapterAddresses{IfIndex: 1, OperStatus: windows.IfOperStatusUp, IfType: windows.IF_TYPE_SOFTWARE_LOOPBACK, FriendlyName: name("Loopback"), Next: down}
	vpn := &windows.IpAdapterAddresses{IfIndex: 7, Luid: 7, OperStatus: windows.IfOperStatusUp, FriendlyName: name("VPN"), Next: loop,
		FirstUnicastAddress: &windows.IpAdapterUnicastAddress{Address: sockaddrOf("198.51.100.2"), OnLinkPrefixLength: 32},
		FirstGatewayAddress: &windows.IpAdapterGatewayAddress{Address: sockaddrOf("0.0.0.0")}}
	wifi := &windows.IpAdapterAddresses{IfIndex: 5, Luid: 5, OperStatus: windows.IfOperStatusUp, FriendlyName: name("Wi-Fi"), Next: vpn,
		FirstUnicastAddress: &windows.IpAdapterUnicastAddress{Address: sockaddrOf("192.0.2.10"), OnLinkPrefixLength: 24},
		FirstGatewayAddress: &windows.IpAdapterGatewayAddress{Address: sockaddrOf("192.0.2.1")}}
	links := linksOf(windowsCards(wifi, func(luid uint64) bool { return luid == 5 }))
	want := []lanLink{testLink(5, "Wi-Fi", "192.0.2.10/24", "192.0.2.1"), testLink(7, "VPN", "198.51.100.2/32", "")}
	if !slices.Equal(links, want) {
		t.Errorf("links: %v", links)
	}
}

func TestLANNetworkIPNetRow(t *testing.T) {
	row := newIPNetRow(testLink(0x01020304, "Wi-Fi", "192.0.2.10/24", "192.0.2.1"))
	b := unsafe.Slice((*byte)(unsafe.Pointer(&row[0])), ipNetRowSize)
	if binary.NativeEndian.Uint16(b) != windows.AF_INET || !slices.Equal(b[4:8], []byte{192, 0, 2, 1}) || binary.NativeEndian.Uint32(b[28:]) != 0x01020304 {
		t.Errorf("row: %v", b)
	}
	if got := ipNetRowAddr(&row); got != "" {
		t.Errorf("no MAC: %q", got)
	}
	copy(b[ipNetRowMAC:], []byte{2, 0, 0x5e, 0x10, 0, 1})
	binary.NativeEndian.PutUint32(b[ipNetRowMACLength:], 6)
	if got := ipNetRowAddr(&row); got != testMACHome {
		t.Errorf("MAC: %q", got)
	}
	binary.NativeEndian.PutUint32(b[ipNetRowMACLength:], 1000)
	if got := ipNetRowAddr(&row); got != "" {
		t.Errorf("a length out of range: %q", got)
	}
}

func TestLANNetworkWindowsConfirm(t *testing.T) {
	l := testLink(5, "Wi-Fi", "192.0.2.10/24", "192.0.2.1")
	if mac, at, ok := windowsConfirm(context.Background(), l, func(lanLink) string { return testMACHome }); !ok || mac != testMACHome || time.Since(at) > time.Minute {
		t.Errorf("resolved: %q %v", mac, ok)
	}
	if _, _, ok := windowsConfirm(context.Background(), l, func(lanLink) string { return "" }); ok {
		t.Error("confirmed without an answer")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	block := make(chan struct{})
	defer close(block)
	if _, _, ok := windowsConfirm(ctx, l, func(lanLink) string { <-block; return testMACHome }); ok {
		t.Error("waited past the end")
	}
}

// A card Windows says nothing about counts as real; loopback has no hardware.
func TestLANNetworkWindowsRealCard(t *testing.T) {
	if !windowsRealCard(0xffffffffffff) {
		t.Error("an unknown card is not real")
	}
	if resolveNeighbour(testLink(0x7ffffff0, "none", "192.0.2.10/24", "192.0.2.1")) != "" {
		t.Error("resolved a gateway on a card that does not exist")
	}
}
