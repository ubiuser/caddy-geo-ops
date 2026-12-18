package main

import (
	"io"
	"net"
	"testing"
	"time"

	"github.com/caddyserver/caddy/v2/caddytest"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// l4Config drives the caddy-l4 matcher end to end. The test client is always
// 127.0.0.1, which no fixture geolocates, so it prefixes each connection with a
// PROXY protocol v1 header carrying the source IP to look up. proxy_protocol
// rewrites the connection's remote address, and the matcher sits in a subroute
// so it runs after that rewrite — the same shape as a real deployment behind a
// load balancer. A matching connection is echoed; a non-matching one falls off
// the end of the route and is closed.
const (
	l4Addr   = "127.0.0.1:9081"
	l4Config = `
		{
			admin localhost:2999
			geo_ops {
				db_path testdata
			}
			layer4 {
				` + l4Addr + ` {
					route {
						proxy_protocol {
							allow 127.0.0.1/32
						}
						subroute {
							@gb geo_ops {
								geoip2-city.country.iso_code GB
							}
							route @gb {
								echo
							}
						}
					}
				}
			}
		}
	`
)

// l4Exchange sends a PROXY v1 header claiming srcIP, then payload, half-closes,
// and returns everything the server sent back before closing.
func l4Exchange(t *testing.T, header, payload string) string {
	t.Helper()

	var dialer net.Dialer

	conn, err := dialer.DialContext(t.Context(), "tcp", l4Addr)
	require.NoError(t, err)

	defer func() { _ = conn.Close() }()

	require.NoError(t, conn.SetDeadline(time.Now().Add(10*time.Second)))

	_, err = io.WriteString(conn, header+payload)
	require.NoError(t, err)

	tcp, ok := conn.(*net.TCPConn)
	require.True(t, ok)
	require.NoError(t, tcp.CloseWrite())

	got, err := io.ReadAll(conn)
	// A rejected connection may be reset rather than cleanly closed; either way
	// nothing was echoed, which is what the caller asserts on.
	if err != nil {
		t.Logf("read ended with %v", err)
	}

	return string(got)
}

// TestLayer4Matcher checks the layer4.matchers.geo_ops matcher inside a real
// caddy-l4 server, taking the client IP from a proxy_protocol-wrapped
// connection.
//
// Not parallel: it binds the admin port :2999 shared with the other e2e tests
// (see TestConcurrentReloadUnderLoad).
//
//nolint:paralleltest // deliberately serial — shares the caddytest admin port.
func TestLayer4Matcher(t *testing.T) {
	tester := caddytest.NewTester(t)
	tester.InitServer(l4Config, "caddyfile")

	const payload = "hello"

	// The canonical MaxMind test IP resolves to GB: the matcher fires, echo runs.
	assert.Equal(t, payload,
		l4Exchange(t, "PROXY TCP4 81.2.69.142 127.0.0.1 54321 9081\r\n", payload))

	// An IP with no record: no match, connection closed without an echo.
	assert.Empty(t,
		l4Exchange(t, "PROXY TCP4 10.0.0.1 127.0.0.1 54321 9081\r\n", payload))

	// No PROXY header: the remote address stays 127.0.0.1, which has no record.
	// (proxy_protocol passes an allowed peer without a header through as-is.)
	assert.Empty(t, l4Exchange(t, "", payload))
}
