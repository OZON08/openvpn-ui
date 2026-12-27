package lib

import (
	"net/http"
	"net/netip"
	"strings"

	"github.com/beego/beego/v2/core/logs"
)

// TrustedProxies are the reverse proxies whose X-Forwarded-For header is used.
type TrustedProxies []netip.Prefix

// ParseTrustedProxies reads a list of addresses and networks, separated by commas.
func ParseTrustedProxies(list string) (proxies TrustedProxies) {
	for _, entry := range strings.Split(list, ",") {
		if entry = strings.TrimSpace(entry); entry == "" {
			continue
		}
		prefix, err := netip.ParsePrefix(entry)
		if addr, addrErr := netip.ParseAddr(entry); addrErr == nil {
			prefix, err = netip.PrefixFrom(addr, addr.BitLen()), nil
		}
		if err != nil {
			logs.Error("Trusted proxy ignored: %v", err)
			continue
		}
		proxies = append(proxies, prefix)
	}
	return proxies
}

// ClientAddress returns the address of the client. Anyone can send X-Forwarded-For, so only the entries
// added by trusted proxies count.
func (p TrustedProxies) ClientAddress(r *http.Request) string {
	addr, ok := parseAddress(r.RemoteAddr)
	if !ok {
		return r.RemoteAddr
	}
	forwarded := strings.Split(strings.Join(r.Header.Values("X-Forwarded-For"), ","), ",")
	for i := len(forwarded) - 1; i >= 0 && p.contains(addr); i-- {
		next, ok := parseAddress(strings.TrimSpace(forwarded[i]))
		if !ok {
			break
		}
		addr = next
	}
	return addr.String()
}

func (p TrustedProxies) contains(addr netip.Addr) bool {
	for _, prefix := range p {
		if prefix.Contains(addr) {
			return true
		}
	}
	return false
}

func parseAddress(text string) (netip.Addr, bool) {
	addr, err := netip.ParseAddr(text)
	if err != nil {
		var withPort netip.AddrPort
		withPort, err = netip.ParseAddrPort(text)
		addr = withPort.Addr()
	}
	return addr.Unmap().WithZone(""), err == nil
}
