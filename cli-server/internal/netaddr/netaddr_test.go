package netaddr

import (
	"net"
	"strconv"
	"testing"
)

func mustIP(s string) net.IP {
	ip := net.ParseIP(s)
	if ip == nil {
		panic("bad test IP " + s)
	}
	return ip
}

func TestPickIPv4PrefersDefaultRouteOnBroadcastInterface(t *testing.T) {
	candidates := []Candidate{
		{IfaceIndex: 1, IP: mustIP("192.168.1.10"), Broadcast: true},
		{IfaceIndex: 2, IP: mustIP("10.0.0.5"), Broadcast: true},
	}
	if got := pickIPv4(candidates, mustIP("10.0.0.5")); got != "10.0.0.5" {
		t.Errorf("pickIPv4 = %q, want default-route 10.0.0.5", got)
	}
}

func TestPickIPv4SkipsPointToPointVPNWhenLANExists(t *testing.T) {
	candidates := []Candidate{
		{IfaceIndex: 1, IP: mustIP("10.8.0.2"), Broadcast: false}, // e.g. a VPN adapter
		{IfaceIndex: 5, IP: mustIP("192.168.50.10"), Broadcast: true},
	}
	if got := pickIPv4(candidates, mustIP("10.8.0.2")); got != "192.168.50.10" {
		t.Errorf("pickIPv4 = %q, want LAN 192.168.50.10", got)
	}
}

func TestPickIPv4MultipleBroadcastInterfaces(t *testing.T) {
	candidates := []Candidate{
		{IfaceIndex: 9, IP: mustIP("192.168.2.20"), Broadcast: true},
		{IfaceIndex: 3, IP: mustIP("192.168.1.10"), Broadcast: true},
	}
	if got := pickIPv4(candidates, mustIP("192.168.2.20")); got != "192.168.2.20" {
		t.Errorf("pickIPv4 with route = %q, want route candidate", got)
	}
	if got := pickIPv4(candidates, nil); got != "192.168.1.10" {
		t.Errorf("pickIPv4 without route = %q, want lowest interface index", got)
	}
}

func TestPickIPv4Fallbacks(t *testing.T) {
	if got := pickIPv4(nil, nil); got != "127.0.0.1" {
		t.Errorf("pickIPv4(nil) = %q, want 127.0.0.1", got)
	}
	publicOnly := []Candidate{{IfaceIndex: 4, IP: mustIP("203.0.113.7"), Broadcast: true}}
	if got := pickIPv4(publicOnly, mustIP("198.51.100.9")); got != "198.51.100.9" {
		t.Errorf("public default route = %q, want 198.51.100.9", got)
	}
	if got := pickIPv4(publicOnly, nil); got != "203.0.113.7" {
		t.Errorf("public fallback = %q, want 203.0.113.7", got)
	}
	linkLocal := []Candidate{
		{IfaceIndex: 1, IP: mustIP("169.254.10.20"), Broadcast: true},
		{IfaceIndex: 2, IP: mustIP("192.168.1.5"), Broadcast: true},
	}
	if got := pickIPv4(linkLocal, nil); got != "192.168.1.5" {
		t.Errorf("link-local candidate = %q, want 192.168.1.5", got)
	}
	if got := pickIPv4([]Candidate{{IfaceIndex: 1, IP: mustIP("169.254.10.20")}}, nil); got != "127.0.0.1" {
		t.Errorf("only link-local = %q, want loopback fallback", got)
	}
}

func TestDeviceURL(t *testing.T) {
	for _, port := range []int{8787, 9000} {
		url := DeviceURL(port)
		if want := "http://" + SelectLANIPv4() + ":" + strconv.Itoa(port); url != want {
			t.Errorf("DeviceURL(%d) = %q, want %q", port, url, want)
		}
	}
	if got := DeviceURL(0); got != "http://"+SelectLANIPv4()+":8787" {
		t.Errorf("DeviceURL(0) = %q, want default port 8787", got)
	}
}
