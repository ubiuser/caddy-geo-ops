// Package matcher implements the http.matchers.geo_ops request matcher. It
// matches when the client IP's looked-up geo fields satisfy a set of
// field/allowed-values conditions.
package matcher

import (
	"errors"
	"fmt"
	"net/http"
	"net/netip"

	"github.com/caddyserver/caddy/v2"
	"github.com/caddyserver/caddy/v2/caddyconfig/caddyfile"
	"github.com/caddyserver/caddy/v2/modules/caddyhttp"
	"github.com/ubiuser/caddy-geo-ops/app"
	"github.com/ubiuser/caddy-geo-ops/internal/clientip"
	"github.com/ubiuser/caddy-geo-ops/internal/conditions"
	"go.uber.org/zap"
)

type (
	// geoLookuper is the slice of the geo_ops app the matcher depends on. It is
	// an interface (satisfied by *app.App) so MatchWithError can be unit-tested
	// with a fake lookup source.
	geoLookuper interface {
		LookupAll(addr netip.Addr) map[string]string
	}

	// Matcher matches requests by geo field values.
	Matcher struct {
		// Conditions maps a field path — the placeholder key without the leading
		// "geo." root, e.g. "geoip2-country.country.iso_code" — to the allowed
		// values. The request matches when, for every condition, the client's
		// looked-up value equals one of the listed values (AND across fields, OR
		// within each field's values).
		Conditions map[string][]string `json:"conditions,omitempty"`

		app    geoLookuper
		logger *zap.Logger
	}
)

var (
	_ caddy.Module                      = (*Matcher)(nil)
	_ caddy.Provisioner                 = (*Matcher)(nil)
	_ caddy.Validator                   = (*Matcher)(nil)
	_ caddyfile.Unmarshaler             = (*Matcher)(nil)
	_ caddyhttp.RequestMatcherWithError = (*Matcher)(nil)

	errWrongAppType = errors.New("wrong app type")
)

func init() {
	caddy.RegisterModule(new(Matcher))
}

// CaddyModule returns the Caddy module information.
func (*Matcher) CaddyModule() caddy.ModuleInfo {
	return caddy.ModuleInfo{
		// Must be a static string literal ("http.matchers." + app.AppID), not a
		// concatenation: caddyserver.com's moduledoc scanner reads this field via
		// AST and only accepts a literal, so a computed ID here makes the plugin
		// unregisterable on the download page.
		ID:  "http.matchers.geo_ops",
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

// MatchWithError reports whether the client IP's geo data satisfies every
// condition. A request with no resolvable client IP does not match.
func (m *Matcher) MatchWithError(r *http.Request) (bool, error) {
	addr, ok := clientip.FromRequest(r)
	if !ok {
		if ce := m.logger.Check(zap.DebugLevel, "no client IP available; not matching"); ce != nil {
			ce.Write()
		}

		return false, nil
	}

	return conditions.Match(m.logger, m.Conditions, m.app.LookupAll(addr)), nil
}

// UnmarshalCaddyfile parses the matcher block:
//
//	@geo	geo_ops {
//	    geoip2-country.country.iso_code US CA
//	    geoip2-city.city.names.en       London
//	}
func (m *Matcher) UnmarshalCaddyfile(d *caddyfile.Dispenser) error {
	if m.Conditions == nil {
		m.Conditions = make(map[string][]string)
	}

	return conditions.Parse(d, m.Conditions) //nolint:wrapcheck // Caddyfile errors already carry position info
}
