package conditions_test

import (
	"testing"

	"github.com/caddyserver/caddy/v2/caddyconfig/caddyfile"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/ubiuser/caddy-geo-ops/internal/conditions"
	"go.uber.org/zap/zaptest"
)

func TestParse(t *testing.T) {
	t.Parallel()

	cases := []struct {
		want  map[string][]string
		name  string
		input string
	}{
		{
			name: "block",
			input: `geo_ops {
				geoip2-country.country.iso_code US CA
				geoip2-city.city.names.en       London
			}`,
			want: map[string][]string{
				"geoip2-country.country.iso_code": {"US", "CA"},
				"geoip2-city.city.names.en":       {"London"},
			},
		},
		{
			name:  "inline",
			input: `geo_ops geoip2-country.country.iso_code US CA`,
			want:  map[string][]string{"geoip2-country.country.iso_code": {"US", "CA"}},
		},
		{
			name: "inline plus block, repeated field accumulates",
			input: `geo_ops geoip2-country.country.iso_code US {
				geoip2-country.country.iso_code CA
			}`,
			want: map[string][]string{"geoip2-country.country.iso_code": {"US", "CA"}},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got := make(map[string][]string)
			require.NoError(t, conditions.Parse(caddyfile.NewTestDispenser(tc.input), got))
			assert.Equal(t, tc.want, got)
		})
	}
}

func TestParseErrors(t *testing.T) {
	t.Parallel()

	cases := map[string]string{
		"block field with no values": `geo_ops {
			geoip2-country.country.iso_code
		}`,
		"inline with only a field": `geo_ops geoip2-country.country.iso_code`,
	}

	for name, input := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			require.Error(t, conditions.Parse(caddyfile.NewTestDispenser(input), make(map[string][]string)))
		})
	}
}

func TestValidate(t *testing.T) {
	t.Parallel()

	require.ErrorIs(t, conditions.Validate(nil), conditions.ErrNoConditions)
	require.NoError(t, conditions.Validate(map[string][]string{"x": {"y"}}))
}

func TestMatch(t *testing.T) {
	t.Parallel()

	data := map[string]string{
		"geo.geoip2-country.country.iso_code": "US",
		"geo.geoip2-city.city.names.en":       "London",
	}

	cases := []struct {
		conds map[string][]string
		name  string
		want  bool
	}{
		{
			name: "all fields satisfied (AND across, OR within)",
			conds: map[string][]string{
				"geoip2-country.country.iso_code": {"CA", "US"},
				"geoip2-city.city.names.en":       {"London"},
			},
			want: true,
		},
		{
			name:  "value not in allowed list",
			conds: map[string][]string{"geoip2-country.country.iso_code": {"GB", "FR"}},
		},
		{
			name:  "field absent from lookup data",
			conds: map[string][]string{"geoip2-country.country.is_in_european_union": {"true"}},
		},
		{
			name: "one of several fields fails",
			conds: map[string][]string{
				"geoip2-country.country.iso_code": {"US"},
				"geoip2-city.city.names.en":       {"Paris"},
			},
		},
		{
			name:  "empty value never matches an absent field",
			conds: map[string][]string{"geoip2-city.postal.code": {""}},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tc.want, conditions.Match(zaptest.NewLogger(t), tc.conds, data))
		})
	}
}
