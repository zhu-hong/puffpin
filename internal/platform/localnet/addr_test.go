package localnet

import (
	"net"
	"testing"
)

func TestIPv4ReturnsAValidAddressOrNothing(t *testing.T) {
	ip, ok := IPv4()
	if !ok {
		return
	}
	parsed := net.ParseIP(ip)
	if parsed == nil || parsed.To4() == nil {
		t.Fatalf("IPv4() = %q, want an IPv4 address", ip)
	}
	if parsed.IsLoopback() {
		t.Fatalf("IPv4() = %q, must not be loopback", ip)
	}
}

func TestSelectIPv4SkipsPointToPointPreferredAddress(t *testing.T) {
	ifaces := []net.Interface{
		{Name: "utun93", Flags: net.FlagUp | net.FlagPointToPoint},
		{Name: "en0", Flags: net.FlagUp | net.FlagBroadcast},
	}
	addresses := map[string][]net.Addr{
		"utun93": {&net.IPNet{IP: net.ParseIP("172.18.0.1"), Mask: net.CIDRMask(30, 32)}},
		"en0":    {&net.IPNet{IP: net.ParseIP("192.168.2.100"), Mask: net.CIDRMask(24, 32)}},
	}
	listAddresses := func(iface net.Interface) ([]net.Addr, error) {
		return addresses[iface.Name], nil
	}

	got := selectIPv4(ifaces, net.ParseIP("172.18.0.1"), listAddresses)
	if got != "192.168.2.100" {
		t.Fatalf("selectIPv4() = %q, want ordinary LAN interface address", got)
	}
}

func TestSelectIPv4PrefersDefaultRouteAddress(t *testing.T) {
	ifaces := []net.Interface{
		{Name: "en0", Flags: net.FlagUp | net.FlagBroadcast},
		{Name: "en1", Flags: net.FlagUp | net.FlagBroadcast},
	}
	addresses := map[string][]net.Addr{
		"en0": {&net.IPNet{IP: net.ParseIP("192.168.2.100"), Mask: net.CIDRMask(24, 32)}},
		"en1": {&net.IPNet{IP: net.ParseIP("192.168.1.20"), Mask: net.CIDRMask(24, 32)}},
	}
	listAddresses := func(iface net.Interface) ([]net.Addr, error) {
		return addresses[iface.Name], nil
	}

	got := selectIPv4(ifaces, net.ParseIP("192.168.1.20"), listAddresses)
	if got != "192.168.1.20" {
		t.Fatalf("selectIPv4() = %q, want default-route address", got)
	}
}

func TestTLSHostsIncludesLoopbackAndHasNoGarbage(t *testing.T) {
	hosts := TLSHosts()
	seen := map[string]bool{}
	want := map[string]bool{"localhost": true, "127.0.0.1": true, "::1": true}
	for i, host := range hosts {
		if seen[host] {
			t.Fatalf("TLSHosts() contains duplicate %q: %v", host, hosts)
		}
		seen[host] = true
		if i > 0 && hosts[i-1] > host {
			t.Fatalf("TLSHosts() is not sorted: %v", hosts)
		}
		if host == "localhost" {
			continue
		}
		ip := net.ParseIP(host)
		if ip == nil {
			t.Fatalf("TLSHosts() contains non-IP host %q besides localhost", host)
		}
		if ip.IsLinkLocalUnicast() {
			t.Fatalf("TLSHosts() contains link-local %q", host)
		}
	}
	for host := range want {
		if !seen[host] {
			t.Fatalf("TLSHosts() = %v, missing %q", hosts, host)
		}
	}
}
