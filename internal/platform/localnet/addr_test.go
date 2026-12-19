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
