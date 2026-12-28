package lib

import (
	"fmt"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
)

// network is an IPv4 network of server.conf, from a "server" or a "route" line.
type network struct {
	netip.Prefix
	server bool
}

// parseNetwork reads "10.0.70.0 255.255.255.0". Networks without room for a client and a gateway are no networks here.
func parseNetwork(address, mask string) (netip.Prefix, bool) {
	ip, err := netip.ParseAddr(address)
	maskIP := net.ParseIP(mask).To4()
	if err != nil || !ip.Is4() || maskIP == nil {
		return netip.Prefix{}, false
	}
	bits, size := net.IPMask(maskIP).Size()
	return netip.PrefixFrom(ip, bits).Masked(), size == 32 && bits > 0 && bits <= 30
}

func parseNetworks(conf string) []network {
	var networks []network
	for _, unit := range parseConf(conf) {
		fields := strings.Fields(unit.key)
		if len(fields) < 3 || unit.name != "server" && unit.name != "route" {
			continue
		}
		if prefix, ok := parseNetwork(fields[1], fields[2]); ok {
			networks = append(networks, network{prefix, unit.name == "server"})
		}
	}
	return networks
}

// networkOf returns the smallest network that holds the address.
func networkOf(networks []network, ip netip.Addr) (found network, ok bool) {
	for _, n := range networks {
		if n.Contains(ip) && (!ok || n.Bits() > found.Bits()) {
			found, ok = n, true
		}
	}
	return found, ok
}

// gatewayLine is needed outside the network of the server: the client cannot reach the gateway of the
// server there, sets no route, and its traffic does not use the VPN. Any other address of its own network works.
func (n network) gatewayLine(ip netip.Addr) string {
	gateway := n.Addr().Next()
	if gateway == ip {
		gateway = gateway.Next()
	}
	return fmt.Sprintf(`push "route-gateway %s"`, gateway)
}

// AddressConfig returns the lines in staticclients that give a client a fixed address.
func AddressConfig(conf, address string) string {
	ip, _ := netip.ParseAddr(address)
	n, ok := networkOf(parseNetworks(conf), ip)
	if !ok {
		return fmt.Sprintf("ifconfig-push %s 255.255.255.0\n", address)
	}
	lines := fmt.Sprintf("ifconfig-push %s %s\n", ip, net.IP(net.CIDRMask(n.Bits(), 32)))
	if !n.server {
		lines += n.gatewayLine(ip) + "\n"
	}
	return lines
}

// GatewayFix names a file in staticclients and the line it needs.
type GatewayFix struct{ Name, Line string }

// ClientsWithoutGateway finds the files with an address that cannot reach a gateway, see gatewayLine.
func ClientsWithoutGateway(conf, dir string) []GatewayFix {
	networks := parseNetworks(conf)
	files, _ := os.ReadDir(dir)
	var fixes []GatewayFix
	for _, file := range files {
		content, err := os.ReadFile(filepath.Join(dir, file.Name()))
		if err != nil || strings.Contains(string(content), "route-gateway") {
			continue
		}
		for _, unit := range parseConf(string(content)) {
			fields := strings.Fields(unit.key)
			if len(fields) < 3 || unit.name != "ifconfig-push" {
				continue
			}
			ip, _ := netip.ParseAddr(fields[1])
			own, ok := parseNetwork(fields[1], fields[2])
			if n, known := networkOf(networks, ip); ok && known && !n.server && !reachesServer(networks, own) {
				fixes = append(fixes, GatewayFix{file.Name(), n.gatewayLine(ip)})
			}
		}
	}
	return fixes
}

// reachesServer is also true without a "server" line, because the gateway is unknown then.
func reachesServer(networks []network, own netip.Prefix) bool {
	unknown := true
	for _, n := range networks {
		if n.server {
			unknown = false
			if own.Contains(n.Addr().Next()) {
				return true
			}
		}
	}
	return unknown
}
