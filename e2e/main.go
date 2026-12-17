// Command caddy is a custom Caddy build that includes the geo_ops modules (HTTP
// and, with caddy-l4, Layer 4), used
// for manual end-to-end runs and as the registration host for the e2e tests in
// this module. It is a separate module so the plugin's go.mod stays free of the
// Caddy server build tree.
//
//	go build -o caddy.exe .      # build a runnable Caddy with geo_ops
//	./caddy.exe run --config Caddyfile
//	go test ./...                # run the end-to-end tests (see e2e_test.go)
package main

import (
	caddycmd "github.com/caddyserver/caddy/v2/cmd"
	_ "github.com/caddyserver/caddy/v2/modules/standard"
	_ "github.com/mholt/caddy-l4"
	_ "github.com/ubiuser/caddy-geo-ops"
	_ "github.com/ubiuser/caddy-geo-ops/l4"
)

func main() {
	caddycmd.Main()
}
