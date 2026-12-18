package clientip_test

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"testing"

	"github.com/caddyserver/caddy/v2/modules/caddyhttp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/ubiuser/caddy-geo-ops/internal/clientip"
)

func TestFromRequest(t *testing.T) {
	t.Parallel()

	withVar := func(value any, set bool) (string, bool) {
		r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", http.NoBody)

		vars := make(map[string]any)

		ctx := context.WithValue(r.Context(), caddyhttp.VarsCtxKey, vars)
		if set {
			caddyhttp.SetVar(ctx, caddyhttp.ClientIPVarKey, value)
		}

		addr, ok := clientip.FromRequest(r.WithContext(ctx))
		if !ok {
			return "", false
		}

		return addr.String(), true
	}

	got, ok := withVar("81.2.69.142", true)
	assert.True(t, ok)
	assert.Equal(t, "81.2.69.142", got)

	_, ok = withVar(nil, false)
	assert.Falsef(t, ok, "missing client IP var should yield ok=false")

	_, ok = withVar("not-an-ip", true)
	assert.Falsef(t, ok, "invalid IP should yield ok=false")

	_, ok = withVar("", true)
	assert.Falsef(t, ok, "empty IP should yield ok=false")

	// Caddy stores "@" in ClientIPVarKey for a Unix-socket client that has no
	// forwarding header; it has no geolocatable IP, so we decline the lookup.
	_, ok = withVar("@", true)
	assert.Falsef(t, ok, "unix-socket sentinel (@) should yield ok=false")

	// A forwarding header can carry an IPv4-mapped IPv6 address; it is looked up
	// as plain IPv4, exactly like the Layer 4 path does.
	got, ok = withVar("::ffff:81.2.69.142", true)
	assert.True(t, ok)
	assert.Equal(t, "81.2.69.142", got)

	got, ok = withVar("fe80::1%eth0", true)
	assert.True(t, ok)
	assert.Equal(t, "fe80::1", got)
}

// stringAddr is a net.Addr that isn't a *net.TCPAddr / *net.UDPAddr, forcing
// FromNetAddr onto its string-parsing fallback.
type stringAddr string

func (stringAddr) Network() string  { return "test" }
func (a stringAddr) String() string { return string(a) }

func TestFromNetAddr(t *testing.T) {
	t.Parallel()

	cases := []struct {
		remote net.Addr
		name   string
		want   string
		ok     bool
	}{
		{
			name: "tcp ipv4", remote: net.TCPAddrFromAddrPort(netip.MustParseAddrPort("81.2.69.142:54321")),
			want: "81.2.69.142", ok: true,
		},
		{
			name: "tcp ipv6", remote: net.TCPAddrFromAddrPort(netip.MustParseAddrPort("[2001:db8::1]:54321")),
			want: "2001:db8::1", ok: true,
		},
		// net.ParseIP returns the 16-byte form for IPv4; AddrPort then yields
		// ::ffff:81.2.69.142, which must be unmapped before the lookup.
		{
			name: "tcp ipv4 in 16-byte form", remote: &net.TCPAddr{IP: net.ParseIP("81.2.69.142"), Port: 1},
			want: "81.2.69.142", ok: true,
		},
		{
			name: "tcp ipv6 zone stripped", remote: &net.TCPAddr{IP: net.ParseIP("fe80::1"), Zone: "eth0"},
			want: "fe80::1", ok: true,
		},
		{
			name: "udp ipv4", remote: net.UDPAddrFromAddrPort(netip.MustParseAddrPort("81.2.69.142:53")),
			want: "81.2.69.142", ok: true,
		},
		{name: "fallback host:port", remote: stringAddr("[::ffff:81.2.69.142]:1"), want: "81.2.69.142", ok: true},
		{name: "fallback bare ip", remote: stringAddr("81.2.69.142"), want: "81.2.69.142", ok: true},
		{name: "unix socket", remote: &net.UnixAddr{Name: "/run/caddy.sock", Net: "unix"}},
		{name: "nil interface", remote: nil},
		{name: "typed nil tcp", remote: (*net.TCPAddr)(nil)},
		{name: "typed nil udp", remote: (*net.UDPAddr)(nil)},
		{name: "tcp without ip", remote: &net.TCPAddr{Port: 1}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			addr, ok := clientip.FromNetAddr(tc.remote)
			require.Equal(t, tc.ok, ok)

			if tc.ok {
				assert.Equal(t, tc.want, addr.String())
			}
		})
	}
}
