package main

import (
	"context"
	"encoding/binary"
	"errors"
	"net/netip"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// platformLAN reads Windows' networks from its adapters: the route table
// alone still lists the default route of a Wi-Fi that is disconnected.
func platformLAN() lanSystem {
	return lanSystem{
		supported: func() (bool, error) { return true, nil },
		links:     windowsLinks,
		confirm: func(ctx context.Context, l lanLink, _ time.Time) (string, time.Time, bool) {
			return windowsConfirm(ctx, l, resolveNeighbour)
		},
	}
}

func windowsLinks() ([]lanLink, error) {
	const flags = windows.GAA_FLAG_INCLUDE_GATEWAYS | windows.GAA_FLAG_SKIP_ANYCAST |
		windows.GAA_FLAG_SKIP_MULTICAST | windows.GAA_FLAG_SKIP_DNS_SERVER
	size := uint32(16 << 10)
	var b []uint64 // aligned for the structures in it
	for try := 0; ; try++ {
		b = make([]uint64, size/8+1)
		size = uint32(len(b) * 8)
		err := windows.GetAdaptersAddresses(windows.AF_INET, flags, 0, (*windows.IpAdapterAddresses)(unsafe.Pointer(&b[0])), &size)
		if err == nil {
			break
		}
		if errors.Is(err, windows.ERROR_NO_DATA) {
			return nil, nil
		}
		if !errors.Is(err, windows.ERROR_BUFFER_OVERFLOW) || try == 3 {
			return nil, err
		}
	}
	return linksOf(windowsCards((*windows.IpAdapterAddresses)(unsafe.Pointer(&b[0])), windowsRealCard)), nil
}

// windowsCards are the adapters of the list a that are up.
func windowsCards(a *windows.IpAdapterAddresses, real func(luid uint64) bool) []lanCard {
	var cards []lanCard
	for ; a != nil; a = a.Next {
		if a.OperStatus != windows.IfOperStatusUp || a.IfType == windows.IF_TYPE_SOFTWARE_LOOPBACK {
			continue
		}
		c := lanCard{Index: int(a.IfIndex), Name: windows.UTF16PtrToString(a.FriendlyName), Real: real(a.Luid)}
		for u := a.FirstUnicastAddress; u != nil; u = u.Next {
			if ip, ok := netip.AddrFromSlice(u.Address.IP()); ok && ip.Unmap().Is4() {
				if p := netip.PrefixFrom(ip.Unmap(), int(u.OnLinkPrefixLength)); p.IsValid() {
					c.Prefixes = append(c.Prefixes, p)
				}
			}
		}
		for g := a.FirstGatewayAddress; g != nil; g = g.Next {
			if ip, ok := netip.AddrFromSlice(g.Address.IP()); ok && ip.Unmap().Is4() {
				c.Default = true
				if !ip.IsUnspecified() {
					c.Gateways = append(c.Gateways, ip.Unmap())
				}
			}
		}
		cards = append(cards, c)
	}
	return cards
}

// ifHardwareInterface is the HardwareInterface bit of MIB_IF_ROW2's
// InterfaceAndOperStatusFlags.
const ifHardwareInterface = 1

// windowsRealCard: a card with hardware behind it, or one Windows says
// nothing about.
func windowsRealCard(luid uint64) bool {
	// Missing before Windows 10 1703, where the wrapper would panic.
	if procGetIfEntry2Ex.Find() != nil {
		return true
	}
	row := windows.MibIfRow2{InterfaceLuid: luid}
	if err := windows.GetIfEntry2Ex(windows.MibIfEntryNormalWithoutStatistics, &row); err != nil {
		return true
	}
	return row.InterfaceAndOperStatusFlags&ifHardwareInterface != 0
}

var (
	iphlpapi               = windows.NewLazySystemDLL("iphlpapi.dll")
	procResolveIpNetEntry2 = iphlpapi.NewProc("ResolveIpNetEntry2")
	procGetIfEntry2Ex      = iphlpapi.NewProc("GetIfEntry2Ex")
)

// The parts of MIB_IPNET_ROW2 (netioapi.h) used here: SOCKADDR_INET Address,
// NET_IFINDEX InterfaceIndex, NET_LUID InterfaceLuid, UCHAR
// PhysicalAddress[32], ULONG PhysicalAddressLength.
const (
	ipNetRowSize      = 88
	ipNetRowIndex     = 28
	ipNetRowMAC       = 40
	ipNetRowMACLength = 72
)

// newIPNetRow is a MIB_IPNET_ROW2 asking for l's gateway on l's card.
func newIPNetRow(l lanLink) [ipNetRowSize / 8]uint64 {
	var row [ipNetRowSize / 8]uint64
	b := unsafe.Slice((*byte)(unsafe.Pointer(&row[0])), ipNetRowSize)
	putSockaddrInet(b, l.Gateway)
	binary.NativeEndian.PutUint32(b[ipNetRowIndex:], uint32(l.Index))
	return row
}

// putSockaddrInet writes a as a SOCKADDR_INET holding a SOCKADDR_IN.
func putSockaddrInet(b []byte, a netip.Addr) {
	binary.NativeEndian.PutUint16(b, windows.AF_INET)
	v4 := a.As4()
	copy(b[4:], v4[:])
}

// ipNetRowAddr is the MAC a resolved row holds.
func ipNetRowAddr(row *[ipNetRowSize / 8]uint64) string {
	b := unsafe.Slice((*byte)(unsafe.Pointer(&row[0])), ipNetRowSize)
	n := binary.NativeEndian.Uint32(b[ipNetRowMACLength:])
	if n > 32 {
		return ""
	}
	return lanMAC(b[ipNetRowMAC : ipNetRowMAC+n])
}

// resolveNeighbour asks the network for the MAC of l's gateway, from l's card
// and address. ResolveIpNetEntry2 drops the entry kept and asks again; SendARP
// may answer from the entry.
func resolveNeighbour(l lanLink) string {
	if procResolveIpNetEntry2.Find() != nil {
		return ""
	}
	row := newIPNetRow(l)
	var from [4]uint64 // SOCKADDR_INET, 28 bytes
	putSockaddrInet(unsafe.Slice((*byte)(unsafe.Pointer(&from[0])), 32), l.Addr)
	if r, _, _ := procResolveIpNetEntry2.Call(uintptr(unsafe.Pointer(&row[0])), uintptr(unsafe.Pointer(&from[0]))); r != 0 {
		return ""
	}
	return ipNetRowAddr(&row)
}

// windowsConfirm resolves l's gateway, waiting no longer than ctx: a gateway
// that does not answer takes Windows some seconds.
func windowsConfirm(ctx context.Context, l lanLink, resolve func(lanLink) string) (string, time.Time, bool) {
	at := time.Now()
	done := make(chan string, 1)
	go func() { done <- resolve(l) }()
	select {
	case mac := <-done:
		return mac, at, mac != ""
	case <-ctx.Done():
		return "", time.Time{}, false
	}
}
