// Package l4 implements the layer4.matchers.geo_ops connection matcher for
// caddy-l4 (github.com/mholt/caddy-l4). It matches when the connection's
// remote IP geo fields satisfy a set of field/allowed-values conditions,
// backed by the same shared geo_ops app — and the same condition semantics —
// as the http.matchers.geo_ops request matcher.
//
// It is a separate Go module so the root plugin's go.mod (which every
// geo_ops user inherits) stays free of caddy-l4 and its dependency tree.
// Importing this package also registers the geo_ops app; add the root module
// as well for the HTTP handler and matcher.
package l4

import (
	"errors"
	"fmt"
	"net/netip"

	"github.com/caddyserver/caddy/v2"
	"github.com/caddyserver/caddy/v2/caddyconfig/caddyfile"
	"github.com/mholt/caddy-l4/layer4"
	"github.com/ubiuser/caddy-geo-ops/app"
	"github.com/ubiuser/caddy-geo-ops/internal/clientip"
	"github.com/ubiuser/caddy-geo-ops/internal/conditions"
	"go.uber.org/zap"
)

type (
	// geoLookuper is the slice of the geo_ops app the matcher depends on. It is
	// an interface (satisfied by *app.App) so Match can be unit-tested with a
	// fake lookup source.
	geoLookuper interface {
		LookupAll(addr netip.Addr) map[string]string
	}

	// Matcher matches Layer 4 connections by geo field values.
	Matcher struct {
		// Conditions maps a field path — the placeholder key without the leading
		// "geo." root, e.g. "geoip2-country.country.iso_code" — to the allowed
		// values. The connection matches when, for every condition, the remote
		// IP's looked-up value equals one of the listed values (AND across fields,
		// OR within each field's values).
		Conditions map[string][]string `json:"conditions,omitempty"`

		app    geoLookuper
		logger *zap.Logger
	}
)

var (
	_ caddy.Module          = (*Matcher)(nil)
	_ caddy.Provisioner     = (*Matcher)(nil)
	_ caddy.Validator       = (*Matcher)(nil)
	_ caddyfile.Unmarshaler = (*Matcher)(nil)
	_ layer4.ConnMatcher    = (*Matcher)(nil)

	errWrongAppType = errors.New("wrong app type")
)

func init() {
	caddy.RegisterModule(new(Matcher))
}

// CaddyModule returns the Caddy module information.
func (*Matcher) CaddyModule() caddy.ModuleInfo {
	return caddy.ModuleInfo{
		// Must be a static string literal ("layer4.matchers." + app.AppID), not a
		// concatenation: caddyserver.com's moduledoc scanner reads this field via
		// AST and only accepts a literal.
		ID:  "layer4.matchers.geo_ops",
		New: func() caddy.Module { return new(Matcher) },
	}
}

// Provision fetches the shared geo_ops app.
func (m *Matcher) Provision(ctx caddy.Context) error {
	m.logger = ctx.Logger()

	a, err := ctx.App(app.AppID)
	if err != nil {
		return fmt.Errorf("load %s app: %w", app.AppID, err)
	}

	geoApp, ok := a.(*app.App)
	if !ok {
		return fmt.Errorf("%w for %s (expected: %T)", errWrongAppType, app.AppID, (*app.App)(nil))
	}

	m.app = geoApp

	return nil
}

// Validate ensures at least one condition is configured.
func (m *Matcher) Validate() error {
	return conditions.Validate(m.Conditions) //nolint:wrapcheck // sentinel from our own package, already descriptive
}

// Match reports whether the connection's remote IP geo data satisfies every
// condition. The remote IP reflects a preceding proxy_protocol handler, so
// behind a load balancer it is the original client. A connection without an
// IP remote address (e.g. a Unix socket) does not match.
//
// Match never reads from the connection, so caddy-l4 never has to wait for
// more data to decide it.
func (m *Matcher) Match(cx *layer4.Connection) (bool, error) {
	addr, ok := clientip.FromNetAddr(cx.RemoteAddr())
	if !ok {
		if ce := m.logger.Check(zap.DebugLevel, "no remote IP available; not matching"); ce != nil {
			ce.Write()
		}

		return false, nil
	}

	return conditions.Match(m.logger, m.Conditions, m.app.LookupAll(addr)), nil
}

// UnmarshalCaddyfile parses the matcher, in the same syntax as the HTTP
// matcher:
//
//	@geo	geo_ops {
//	    geoip2-country.country.iso_code US CA
//	    geoip2-city.city.names.en       London
//	}
//
//	@us		geo_ops geoip2-country.country.iso_code US
func (m *Matcher) UnmarshalCaddyfile(d *caddyfile.Dispenser) error {
	if m.Conditions == nil {
		m.Conditions = make(map[string][]string)
	}

	return conditions.Parse(d, m.Conditions) //nolint:wrapcheck // Caddyfile errors already carry position info
}
