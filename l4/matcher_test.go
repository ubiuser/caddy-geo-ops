package l4_test

import (
	"net"
	"net/netip"
	"sync/atomic"
	"testing"
	"time"

	"github.com/caddyserver/caddy/v2/caddyconfig/caddyfile"
	"github.com/mholt/caddy-l4/layer4"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/ubiuser/caddy-geo-ops/app"
	"github.com/ubiuser/caddy-geo-ops/l4"
	"go.uber.org/zap/zaptest"
)

// Condition parsing and evaluation are covered in internal/conditions; these
// tests cover what is specific to Layer 4: the caddy-l4 Caddyfile plumbing and
// taking the IP from the connection.

type (
	// fakeApp is a stand-in for *app.App that returns canned lookup data and
	// records the address it was asked about.
	fakeApp struct {
		looked *atomic.Pointer[netip.Addr]
		data   map[string]string
	}

	// stubConn is a minimal net.Conn whose RemoteAddr is controlled by tests.
	stubConn struct {
		remoteAddr net.Addr
	}
)

func (f fakeApp) LookupAll(addr netip.Addr) map[string]string {
	f.looked.Store(&addr)

	return f.data
}

func (stubConn) Read([]byte) (int, error)    { return 0, net.ErrClosed }
func (stubConn) Write(b []byte) (int, error) { return len(b), nil }
func (stubConn) Close() error                { return nil }

//nolint:ireturn // net.Conn's signature
func (stubConn) LocalAddr() net.Addr { return &net.TCPAddr{} }

//nolint:ireturn // net.Conn's signature
func (c stubConn) RemoteAddr() net.Addr { return c.remoteAddr }

func (stubConn) SetDeadline(time.Time) error      { return nil }
func (stubConn) SetReadDeadline(time.Time) error  { return nil }
func (stubConn) SetWriteDeadline(time.Time) error { return nil }

func TestCaddyfileNestedMatcherSet(t *testing.T) {
	t.Parallel()

	// The form operators actually write: a named matcher set, parsed by
	// caddy-l4, which dispatches the geo_ops token to our UnmarshalCaddyfile.
	d := caddyfile.NewTestDispenser(`@us {
		geo_ops {
			geoip2-country.country.iso_code US CA
		}
	}`)
	require.True(t, d.Next())

	set, err := layer4.ParseCaddyfileNestedMatcherSet(d)
	require.NoError(t, err)
	assert.Contains(t, set, "geo_ops")
	assert.JSONEq(t, `{"conditions":{"geoip2-country.country.iso_code":["US","CA"]}}`, string(set["geo_ops"]))
}

func TestValidate(t *testing.T) {
	t.Parallel()

	var empty l4.Matcher
	require.Error(t, empty.Validate())

	configured := l4.Matcher{Conditions: map[string][]string{"x": {"y"}}}
	require.NoError(t, configured.Validate())
}

func TestMatch(t *testing.T) {
	t.Parallel()

	data := map[string]string{"geo.geoip2-country.country.iso_code": "GB"}
	gbOnly := map[string][]string{"geoip2-country.country.iso_code": {"GB"}}

	cases := []struct {
		remoteAddr net.Addr
		conditions map[string][]string
		name       string
		wantLookup string // "" = no lookup expected
		want       bool
	}{
		{
			name:       "ipv4 matches",
			remoteAddr: net.TCPAddrFromAddrPort(netip.MustParseAddrPort("81.2.69.142:54321")),
			conditions: gbOnly,
			wantLookup: "81.2.69.142",
			want:       true,
		},
		{
			name:       "ipv4 in 16-byte form is looked up unmapped",
			remoteAddr: &net.TCPAddr{IP: net.ParseIP("81.2.69.142"), Port: 54321},
			conditions: gbOnly,
			wantLookup: "81.2.69.142",
			want:       true,
		},
		{
			name:       "ipv6 over udp",
			remoteAddr: net.UDPAddrFromAddrPort(netip.MustParseAddrPort("[2001:db8::1]:53")),
			conditions: gbOnly,
			wantLookup: "2001:db8::1",
			want:       true,
		},
		{
			name:       "value not allowed",
			remoteAddr: net.TCPAddrFromAddrPort(netip.MustParseAddrPort("81.2.69.142:54321")),
			conditions: map[string][]string{"geoip2-country.country.iso_code": {"US"}},
			wantLookup: "81.2.69.142",
			want:       false,
		},
		{
			name:       "unix socket: no lookup",
			remoteAddr: &net.UnixAddr{Name: "/run/caddy.sock", Net: "unix"},
			conditions: gbOnly,
		},
		{
			name:       "nil remote address: no lookup",
			remoteAddr: nil,
			conditions: gbOnly,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			lookup := fakeApp{data: data, looked: new(atomic.Pointer[netip.Addr])}
			m := l4.NewTestMatcher(zaptest.NewLogger(t), tc.conditions, lookup)
			cx := layer4.WrapConnection(stubConn{remoteAddr: tc.remoteAddr}, nil, zaptest.NewLogger(t))

			got, err := m.Match(cx)
			require.NoError(t, err)
			assert.Equal(t, tc.want, got)

			looked := lookup.looked.Load()
			if tc.wantLookup == "" {
				assert.Nil(t, looked)
			} else {
				require.NotNil(t, looked)
				assert.Equal(t, tc.wantLookup, looked.String())
			}
		})
	}
}

func TestCaddyModuleID(t *testing.T) {
	t.Parallel()

	// matcher.go hard-codes this ID as a literal (moduledoc scanner requirement);
	// assert it still tracks app.AppID so a namespace rename can't silently drift.
	assert.Equal(t, "layer4.matchers."+app.AppID, string(new(l4.Matcher).CaddyModule().ID))
}
