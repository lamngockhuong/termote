package main

import (
	"bufio"
	"context"
	"encoding/binary"
	"errors"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/unix"
)

// platformLAN reads Linux's networks: /proc/net/route for the default routes,
// netlink for the neighbours. /proc/net/arp is not used: it does not tell an
// entry kept from another network from one just confirmed.
func platformLAN() lanSystem {
	return lanSystem{
		supported: func() (bool, error) { return wslShowsNetworks(wslNetworking()) },
		links:     linuxLinks,
		table:     func(l lanLink) string { n, _ := linuxNeighbour(l); return n.mac },
		confirm: func(ctx context.Context, l lanLink, since time.Time) (string, time.Time, bool) {
			return linuxConfirm(ctx, l, since, linuxNeighbour, linuxAsk)
		},
	}
}

// wslShowsNetworks reports whether a Linux with wslNetworking's answer shows
// the networks the machine is on. Only a mode known to hide them says no.
func wslShowsNetworks(mode string, err error) (bool, error) {
	if err != nil {
		return false, err
	}
	switch mode {
	case "nat", "virtioproxy", "none":
		return false, nil
	}
	return true, nil
}

func linuxLinks() ([]lanLink, error) {
	routes, err := os.ReadFile("/proc/net/route")
	if err != nil {
		return nil, err
	}
	gateways, defaults := parseProcRoutes(string(routes))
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
		cards = append(cards, lanCard{Index: i.Index, Name: i.Name, Real: linuxRealCard("/sys/class/net", i.Name),
			Prefixes: ipv4Prefixes(addrs), Gateways: gateways[i.Name], Default: defaults[i.Name]})
	}
	return linksOf(cards), nil
}

// linuxRealCard: a card with a device behind it. A bridge, a veth and a
// tunnel have none; without a readable sysfs every card counts as real.
func linuxRealCard(sysfs, name string) bool {
	if _, err := os.Stat(filepath.Join(sysfs, name)); err != nil {
		return true
	}
	_, err := os.Stat(filepath.Join(sysfs, name, "device"))
	return !errors.Is(err, os.ErrNotExist)
}

// parseProcRoutes reads /proc/net/route: the next hops of each card's default
// routes, and the cards with a default route at all.
func parseProcRoutes(s string) (gateways map[string][]netip.Addr, defaults map[string]bool) {
	gateways, defaults = map[string][]netip.Addr{}, map[string]bool{}
	sc := bufio.NewScanner(strings.NewReader(s))
	for sc.Scan() {
		// Iface Destination Gateway Flags RefCnt Use Metric Mask ...
		f := strings.Fields(sc.Text())
		if len(f) < 8 || f[1] != "00000000" || f[7] != "00000000" {
			continue
		}
		flags, err := strconv.ParseUint(f[3], 16, 32)
		if err != nil || flags&unix.RTF_UP == 0 || flags&unix.RTF_REJECT != 0 {
			continue
		}
		defaults[f[0]] = true
		gw, err := strconv.ParseUint(f[2], 16, 32)
		if err != nil || flags&unix.RTF_GATEWAY == 0 || gw == 0 {
			continue
		}
		// The address's bytes in memory order, printed as one number.
		var b [4]byte
		binary.NativeEndian.PutUint32(b[:], uint32(gw))
		if a := netip.AddrFrom4(b); !slices.Contains(gateways[f[0]], a) {
			gateways[f[0]] = append(gateways[f[0]], a)
		}
	}
	return gateways, defaults
}

// lanNeighbour is a gateway's entry in the kernel's neighbour table.
type lanNeighbour struct {
	mac string
	// reachable: confirmed is an ARP answer's time (or later traffic's, which
	// the kernel counts too), not the time an entry was made.
	reachable bool
	confirmed time.Time
}

// linuxNeighbour is the entry of l's gateway on l's card.
func linuxNeighbour(l lanLink) (lanNeighbour, bool) {
	b, err := syscall.NetlinkRIB(unix.RTM_GETNEIGH, unix.AF_INET)
	if err != nil {
		return lanNeighbour{}, false
	}
	return parseNeighbours(b, l, time.Now())
}

// parseNeighbours finds l's gateway in an answer to RTM_GETNEIGH read at now.
func parseNeighbours(b []byte, l lanLink, now time.Time) (lanNeighbour, bool) {
	msgs, err := syscall.ParseNetlinkMessage(b)
	if err != nil {
		return lanNeighbour{}, false
	}
	for _, m := range msgs {
		if m.Header.Type != unix.RTM_NEWNEIGH || len(m.Data) < unix.SizeofNdMsg {
			continue
		}
		// ndmsg: family, pad, ifindex (4), state (8), flags, type
		if int(int32(binary.NativeEndian.Uint32(m.Data[4:]))) != l.Index {
			continue
		}
		state := binary.NativeEndian.Uint16(m.Data[8:])
		var dst netip.Addr
		n := lanNeighbour{reachable: state&unix.NUD_REACHABLE != 0}
		for rest := m.Data[unix.SizeofNdMsg:]; len(rest) >= unix.SizeofRtAttr; {
			size := int(binary.NativeEndian.Uint16(rest))
			if size < unix.SizeofRtAttr || size > len(rest) {
				break
			}
			v := rest[unix.SizeofRtAttr:size]
			switch binary.NativeEndian.Uint16(rest[2:]) {
			case unix.NDA_DST:
				dst, _ = netip.AddrFromSlice(v)
			case unix.NDA_LLADDR:
				n.mac = lanMAC(v)
			case unix.NDA_CACHEINFO:
				if len(v) >= 4 {
					// Hundredths of a second since it was confirmed, rounded
					// down.
					ticks := time.Duration(binary.NativeEndian.Uint32(v)) + 1
					n.confirmed = now.Add(-ticks * 10 * time.Millisecond)
				}
			}
			rest = rest[min(len(rest), (size+3)&^3):]
		}
		if dst == l.Gateway {
			return n, true
		}
	}
	return lanNeighbour{}, false
}

// linuxConfirm takes the kernel's word for a REACHABLE neighbour, else the
// gateway's own answer: an idle kernel asks again only once the entry
// expired, up to 45 seconds after the last time.
func linuxConfirm(ctx context.Context, l lanLink, since time.Time, neighbour func(lanLink) (lanNeighbour, bool), ask func(context.Context, lanLink) bool) (string, time.Time, bool) {
	usable := func(age time.Duration) (lanNeighbour, bool) {
		n, ok := neighbour(l)
		return n, ok && n.mac != "" && n.reachable && n.confirmed.After(since) && time.Since(n.confirmed) < age
	}
	if n, ok := usable(lanConfirmFresh); ok {
		return n.mac, n.confirmed, true
	}
	table := func(l lanLink) string { n, _ := neighbour(l); return n.mac }
	if mac, at, ok := confirmByAnswer(ctx, l, table, ask); ok {
		return mac, at, true
	}
	// The packet made the kernel ask, for a new entry.
	n, ok := usable(lanConfirmMaxAge)
	return n.mac, n.confirmed, ok
}

// linuxAsk sends the gateway an empty UDP packet from l's card and address,
// and reports whether the gateway itself answered. On a socket that could not
// be bound to the card, no answer counts: with two cards whose gateways share
// an address, it could be the other one's.
func linuxAsk(ctx context.Context, l lanLink) bool {
	fd, err := unix.Socket(unix.AF_INET, unix.SOCK_DGRAM|unix.SOCK_CLOEXEC|unix.SOCK_NONBLOCK, 0)
	if err != nil {
		return false
	}
	defer unix.Close(fd)
	bound := unix.SetsockoptString(fd, unix.SOL_SOCKET, unix.SO_BINDTODEVICE, l.Name) == nil &&
		unix.SetsockoptInt(fd, unix.IPPROTO_IP, unix.IP_RECVERR, 1) == nil
	if unix.Bind(fd, &unix.SockaddrInet4{Addr: l.Addr.As4()}) != nil ||
		unix.Connect(fd, &unix.SockaddrInet4{Addr: l.Gateway.As4(), Port: lanAskPort}) != nil {
		return false
	}
	if _, err := unix.Write(fd, nil); err != nil || !bound {
		// The packet alone makes the kernel ask for the MAC.
		return false
	}
	deadline := time.Now().Add(lanAskWait)
	for ctx.Err() == nil {
		left := time.Until(deadline)
		if left <= 0 {
			break
		}
		p := []unix.PollFd{{Fd: int32(fd), Events: unix.POLLIN}}
		if n, err := unix.Poll(p, int(left/time.Millisecond)+1); err != nil && !errors.Is(err, unix.EINTR) {
			return false
		} else if n <= 0 {
			continue
		}
		if p[0].Revents&unix.POLLIN != 0 {
			// Connected: only the gateway's address and port reach it.
			return true
		}
		oob := make([]byte, 256)
		_, oobn, _, _, err := unix.Recvmsg(fd, make([]byte, 1), oob, unix.MSG_ERRQUEUE)
		if err != nil {
			return false
		}
		if answeredBy(oob[:oobn], l.Gateway) {
			return true
		}
	}
	return false
}

// answeredBy reports whether the error queue's control messages carry an ICMP
// message sent by gw: a firewall on this machine that refuses the packet says
// so with this machine's own address, and a packet that found no MAC is the
// kernel's own error.
func answeredBy(oob []byte, gw netip.Addr) bool {
	msgs, err := unix.ParseSocketControlMessage(oob)
	if err != nil {
		return false
	}
	const errLen = int(unsafe.Sizeof(unix.SockExtendedErr{}))
	return slices.ContainsFunc(msgs, func(m unix.SocketControlMessage) bool {
		if m.Header.Level != unix.IPPROTO_IP || m.Header.Type != unix.IP_RECVERR || len(m.Data) < errLen+8 {
			return false
		}
		// sock_extended_err, then the sender as a sockaddr_in
		origin, from := m.Data[4], m.Data[errLen:]
		return origin == unix.SO_EE_ORIGIN_ICMP && binary.NativeEndian.Uint16(from) == unix.AF_INET &&
			netip.AddrFrom4([4]byte(from[4:8])) == gw
	})
}
