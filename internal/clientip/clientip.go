// Package clientip resolves the client IP a geo lookup is made for, and is the
// single place that decides what "the client IP" means for every consumer:
//
//   - HTTP (handler, matcher): FromRequest takes Caddy's pre-computed value,
//     which already honours the operator's global trusted_proxies and
//     client_ip_headers configuration (X-Forwarded-For, X-Real-IP, etc.).
//     See CLAUDE.md "Client IP / forwarding headers".
//   - Layer 4 (caddy-l4 matcher): FromNetAddr takes the connection's remote
//     address, which reflects a proxy_protocol wrapper when one is configured.
//
// Both paths normalise the address the same way (normalise), so an IP yields the same
// lookup whichever layer resolved it.
package clientip

import (
	"net"
	"net/http"
	"net/netip"

	"github.com/caddyserver/caddy/v2/modules/caddyhttp"
)

// FromRequest returns the client IP Caddy resolved for the request. The second
// result is false if no valid client IP is available.
func FromRequest(r *http.Request) (netip.Addr, bool) {
	ipStr, ok := caddyhttp.GetVar(r.Context(), caddyhttp.ClientIPVarKey).(string)
	if !ok || ipStr == "" {
		return netip.Addr{}, false
	}

	addr, err := netip.ParseAddr(ipStr)
	if err != nil {
		return netip.Addr{}, false
	}

	return normalise(addr), true
}

// FromNetAddr returns the IP of a connection's remote address. The second
// result is false if the address carries no IP (nil, a Unix socket, or an
// unparseable value).
func FromNetAddr(remote net.Addr) (netip.Addr, bool) {
	var addr netip.Addr // the zero Addr is invalid: "no IP"

	switch typed := remote.(type) {
	case nil:
	case *net.TCPAddr:
		if typed != nil {
			addr = typed.AddrPort().Addr()
		}

	case *net.UDPAddr:
		if typed != nil {
			addr = typed.AddrPort().Addr()
		}

	default:
		// Any other implementation (e.g. a wrapper type): fall back to its
		// "host:port" or bare-host string form. A Unix socket path fails here.
		addr = parseHost(remote.String())
	}

	if !addr.IsValid() {
		return netip.Addr{}, false
	}

	return normalise(addr), true
}

// parseHost parses "host:port" or a bare host as an IP; the zero Addr if it
// is neither.
func parseHost(raw string) netip.Addr {
	host, _, err := net.SplitHostPort(raw)
	if err != nil {
		host = raw
	}

	addr, err := netip.ParseAddr(host)
	if err != nil {
		return netip.Addr{}
	}

	return addr
}

// normalise unmaps an IPv4-mapped IPv6 address (::ffff:a.b.c.d) to plain IPv4
// and strips any IPv6 zone. net.TCPAddr.AddrPort returns the mapped form for a
// 16-byte IPv4 address, and not every mmdb vendor aliases the IPv4 subtree
// under ::ffff:0:0/96, so an unmapped lookup is the only portable one. A zone
// is a link-local interface name that has no meaning to a geo database.
func normalise(addr netip.Addr) netip.Addr {
	return addr.Unmap().WithZone("")
}
