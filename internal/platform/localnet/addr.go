// Package localnet finds the IPv4 address other devices on the LAN can use to
// reach this machine.
package localnet

import (
	"log/slog"
	"net"
	"sort"
	"time"
)

// IPv4 returns the address to put in file URLs shared with other devices. It
// prefers the default-route source address when it belongs to an ordinary
// interface, then falls back to the first private interface address. VPN and
// other point-to-point interfaces are not reachable by other LAN devices.
func IPv4() (string, bool) {
	preferred := net.ParseIP(defaultRouteIPv4())
	if ip := interfaceIPv4(preferred); ip != "" {
		return ip, true
	}
	return "", false
}

func defaultRouteIPv4() string {
	conn, err := net.DialTimeout("udp", "8.8.8.8:80", 500*time.Millisecond)
	if err != nil {
		return ""
	}
	addr, ok := conn.LocalAddr().(*net.UDPAddr)
	closeErr := conn.Close()
	if closeErr != nil {
		slog.Debug("localnet: close route probe socket", "err", closeErr)
	}
	if !ok || addr.IP == nil {
		return ""
	}
	ip := addr.IP.To4()
	if ip == nil || ip.IsLoopback() || ip.IsLinkLocalUnicast() {
		return ""
	}
	return ip.String()
}

func interfaceIPv4(preferred net.IP) string {
	ifaces, err := net.Interfaces()
	if err != nil {
		slog.Debug("localnet: list interfaces", "err", err)
		return ""
	}
	return selectIPv4(ifaces, preferred, func(iface net.Interface) ([]net.Addr, error) {
		return iface.Addrs()
	})
}

func selectIPv4(
	ifaces []net.Interface,
	preferred net.IP,
	listAddresses func(net.Interface) ([]net.Addr, error),
) string {
	fallback := ""
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 ||
			iface.Flags&net.FlagLoopback != 0 ||
			iface.Flags&net.FlagPointToPoint != 0 {
			continue
		}
		addrs, err := listAddresses(iface)
		if err != nil {
			slog.Debug("localnet: list interface addresses", "interface", iface.Name, "err", err)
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
			ip4 := ip.To4()
			if ip4 == nil || ip4.IsLoopback() || ip4.IsLinkLocalUnicast() {
				continue
			}
			if ip4.Equal(preferred) {
				return ip4.String()
			}
			if fallback == "" && ip4.IsPrivate() {
				fallback = ip4.String()
			}
		}
	}
	return fallback
}

// TLSHosts 返回本地 HTTPS 证书需要覆盖的主机：localhost、回环地址，以及
// 所有处于 Up 状态接口上的非回环、非链路本地地址。
func TLSHosts() []string {
	set := map[string]struct{}{
		"localhost": {},
		"127.0.0.1": {},
		"::1":       {},
	}
	ifaces, err := net.Interfaces()
	if err != nil {
		slog.Debug("localnet: list interfaces for TLS hosts", "err", err)
	} else {
		for _, iface := range ifaces {
			if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
				continue
			}
			addrs, err := iface.Addrs()
			if err != nil {
				slog.Debug("localnet: list interface addresses for TLS hosts", "interface", iface.Name, "err", err)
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
				if ip == nil || ip.IsLoopback() || ip.IsLinkLocalUnicast() {
					continue
				}
				set[ip.String()] = struct{}{}
			}
		}
	}
	hosts := make([]string, 0, len(set))
	for host := range set {
		hosts = append(hosts, host)
	}
	sort.Strings(hosts)
	return hosts
}
