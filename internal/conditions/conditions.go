// Package conditions holds the geo_ops matcher semantics shared by every
// matcher module (http.matchers.geo_ops and the caddy-l4
// layer4.matchers.geo_ops): the Caddyfile syntax, validation, and the
// evaluation of a set of field/allowed-values conditions against lookup data.
// Keeping one copy means the HTTP and Layer 4 matchers cannot drift apart.
//
// A condition set maps a field path — the placeholder key without the leading
// "geo." root, e.g. "geoip2-country.country.iso_code" — to its allowed values.
// It is satisfied when, for every field, the looked-up value equals one of the
// listed values: AND across fields, OR within each field's values.
package conditions

import (
	"errors"
	"fmt"
	"slices"

	"github.com/caddyserver/caddy/v2/caddyconfig/caddyfile"
	"github.com/ubiuser/caddy-geo-ops/internal/logfields"
	"go.uber.org/zap"
)

const (
	// placeholderPrefix is the root of every lookup-data key (geo.<db>.<field>).
	placeholderPrefix = "geo."

	// minInlineArgs is the inline form's minimum: a field and at least one value.
	minInlineArgs = 2
)

// ErrNoConditions is returned by Validate for an empty condition set.
var ErrNoConditions = errors.New("geo_ops matcher requires at least one condition")

// Parse reads a geo_ops matcher's Caddyfile tokens and adds them to conds,
// which must be non-nil. Values for a field repeated across lines accumulate.
//
// Block form:
//
//	geo_ops {
//	    geoip2-country.country.iso_code US CA
//	    geoip2-city.city.names.en       London
//	}
//
// Inline form:
//
//	geo_ops geoip2-country.country.iso_code US CA
func Parse(d *caddyfile.Dispenser, conds map[string][]string) error {
	for d.Next() {
		if args := d.RemainingArgs(); len(args) > 0 {
			if len(args) < minInlineArgs {
				return fmt.Errorf("geo_ops matcher requires at least two arguments: %w", d.ArgErr())
			}

			conds[args[0]] = append(conds[args[0]], args[1:]...)
		}

		for nesting := d.Nesting(); d.NextBlock(nesting); {
			field := d.Val()

			values := d.RemainingArgs()
			if len(values) == 0 {
				return fmt.Errorf("geo_ops matcher field %s requires at least one value: %w", field, d.ArgErr())
			}

			conds[field] = append(conds[field], values...)
		}
	}

	return nil
}

// Validate reports ErrNoConditions for an empty condition set.
func Validate(conds map[string][]string) error {
	if len(conds) == 0 {
		return ErrNoConditions
	}

	return nil
}

// Match reports whether data (as returned by app.App.LookupAll) satisfies
// every condition. The first unsatisfied condition is logged at debug level.
func Match(logger *zap.Logger, conds map[string][]string, data map[string]string) bool {
	for field, allowed := range conds {
		got, found := data[placeholderPrefix+field]
		if !found || !slices.Contains(allowed, got) {
			// found=false means the field wasn't in the lookup data at all (typo'd
			// field, or that database edition isn't loaded), as opposed to a value
			// that simply didn't match — distinct debugging stories.
			if ce := logger.Check(zap.DebugLevel, "geo condition not satisfied"); ce != nil {
				ce.Write(
					logfields.GeoField(field),
					logfields.Allowed(allowed),
					logfields.Got(got),
					logfields.Found(found),
				)
			}

			return false
		}
	}

	return true
}
