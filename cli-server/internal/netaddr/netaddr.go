// Package netaddr picks the address shown to the device. The server listens
// on 0.0.0.0, so any local IPv4 works; this package only chooses the address
// to display and copy to the clipboard.
package netaddr

import (
	"bytes"
	"net"
	"sort"
	"strconv"
	"time"
)

// DeviceURL returns http://<preferred LAN IPv4>:<port>.
func DeviceURL(port int) string {
	if port < 1 || port > 65535 {
		port = 8787
	}
	return "http://" + SelectLANIPv4() + ":" + strconv.Itoa(port)
}

// Candidate is one IPv4 address discovered on an interface.
type Candidate struct {
	IfaceIndex int
	IP         net.IP
	Broadcast  bool
}

// SelectLANIPv4 picks a preferred private IPv4 address. It prefers a private
// address on a broadcast-capable interface (normal Ethernet/Wi-Fi) over
// point-to-point/VPN adapters, and the OS default-route address when it is
// one of those candidates. If no private address exists, it falls back to the
// default-route address, then any global IPv4, then 127.0.0.1.
func SelectLANIPv4() string {
	return pickIPv4(interfaceCandidates(), defaultRouteIPv4())
}

func pickIPv4(candidates []Candidate, routeIP net.IP) string {
	usable := make([]Candidate, 0, len(candidates))
	for _, candidate := range candidates {
		if isUsableIPv4(candidate.IP) {
			usable = append(usable, candidate)
		}
	}
	sort.SliceStable(usable, func(i, j int) bool {
		if usable[i].IfaceIndex != usable[j].IfaceIndex {
			return usable[i].IfaceIndex < usable[j].IfaceIndex
		}
		return bytes.Compare(usable[i].IP.To4(), usable[j].IP.To4()) < 0
	})

	private := make([]Candidate, 0, len(usable))
	for _, candidate := range usable {
		if candidate.IP.IsPrivate() {
			private = append(private, candidate)
		}
	}

	if route := routeIP.To4(); route != nil && isUsableIPv4(route) && route.IsPrivate() {
		for _, candidate := range private {
			if candidate.Broadcast && candidate.IP.Equal(route) {
				return route.String()
			}
		}
		if len(private) == 0 {
			return route.String()
		}
	}

	if len(private) > 0 {
		broadcastPrivate := make([]Candidate, 0, len(private))
		for _, candidate := range private {
			if candidate.Broadcast {
				broadcastPrivate = append(broadcastPrivate, candidate)
			}
		}
		if len(broadcastPrivate) > 0 {
			if route := routeIP.To4(); route != nil {
				for _, candidate := range broadcastPrivate {
					if candidate.IP.Equal(route) {
						return route.String()
					}
				}
			}
			return broadcastPrivate[0].IP.String()
		}
		if route := routeIP.To4(); route != nil && route.IsPrivate() {
			return route.String()
		}
		return private[0].IP.String()
	}

	if route := routeIP.To4(); route != nil && isUsableIPv4(route) {
		return route.String()
	}
	if len(usable) > 0 {
		return usable[0].IP.String()
	}
	return "127.0.0.1"
}

func isUsableIPv4(ip net.IP) bool {
	ip4 := ip.To4()
	if ip4 == nil {
		return false
	}
	if ip4.IsLoopback() || ip4.IsUnspecified() || ip4.IsLinkLocalUnicast() || ip4.IsLinkLocalMulticast() || ip4.IsMulticast() {
		return false
	}
	return true
}

func interfaceCandidates() []Candidate {
	interfaces, err := net.Interfaces()
	if err != nil {
		return nil
	}
	var candidates []Candidate
	for _, iface := range interfaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}
		for _, addr := range addrs {
			var ip net.IP
			switch value := addr.(type) {
			case *net.IPNet:
				ip = value.IP
			case *net.IPAddr:
				ip = value.IP
			}
			if ip4 := ip.To4(); ip4 != nil {
				candidates = append(candidates, Candidate{
					IfaceIndex: iface.Index,
					IP:         ip4,
					Broadcast:  iface.Flags&net.FlagBroadcast != 0,
				})
			}
		}
	}
	return candidates
}

// defaultRouteIPv4 asks the OS which local IPv4 it would use to reach an
// arbitrary remote address. UDP connect does not send any packet; it only
// consults the routing table. 192.0.2.1 is TEST-NET-1 and is never a real
// destination here.
func defaultRouteIPv4() net.IP {
	conn, err := net.DialTimeout("udp4", "192.0.2.1:9", 200*time.Millisecond)
	if err != nil {
		return nil
	}
	defer func() { _ = conn.Close() }()
	addr, ok := conn.LocalAddr().(*net.UDPAddr)
	if !ok {
		return nil
	}
	return addr.IP.To4()
}
