package l4

import "go.uber.org/zap"

// NewTestMatcher builds a Matcher with a stub lookup source, letting the
// external l4_test package exercise Match without a real *app.App.
func NewTestMatcher(logger *zap.Logger, conditions map[string][]string, lookup geoLookuper) *Matcher {
	return &Matcher{Conditions: conditions, app: lookup, logger: logger}
}
