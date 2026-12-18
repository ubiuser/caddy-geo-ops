---
paths:
  - "**/*_test.go"
  - "e2e/**"
---

# Test layout — three modules, deliberately

- **Plugin module (root)** holds the code and all **unit tests**, with a lean `go.mod`
  (only what the plugin imports). Logic packages (`internal/*`) and the Caddyfile parsers
  (`app`, `matcher`) plus the handler (via a small `geoLookuper` interface seam) are tested
  directly. DB-backed tests copy fixtures from the **MaxMind-DB git submodule** at the repo
  root (`MaxMind-DB/test-data`); run `git submodule update --init` after cloning (or clone
  with `--recursive`), else those tests `t.Skip`. The test IP `81.2.69.142` resolves to
  London, GB. MaxMind-DB carries its own `go.mod`, so it stays out of this module's `./...`.
- **Test loggers** use `zaptest.NewLogger(t)` (from `go.uber.org/zap/zaptest`), not
  `zap.NewNop()` — log output is routed to the test's `t.Log` and shown only on failure (or
  with `-v`), so a failing test surfaces the component's own logs instead of swallowing them.
  Pass the `*testing.T` in scope; for parallel subtests the parent `t` stays valid until all
  children finish.
- **Test requests** are built with `httptest.NewRequestWithContext(t.Context(), …)`, not the
  context-less `httptest.NewRequest`, so each request is tied to the test's lifecycle context
  (auto-cancelled when the test ends) instead of `context.Background()`. Helpers that build
  requests take the `*testing.T` to reach `t.Context()`.
- **`l4/` module** holds the caddy-l4 matcher and its own unit tests (same `geoLookuper`
  seam, plus a stub `net.Conn` wrapped with `layer4.WrapConnection`). Condition parsing and
  evaluation are tested once, in `internal/conditions`; client-IP normalisation in
  `internal/clientip` — `l4` tests only its adapter (caddy-l4 Caddyfile plumbing, taking the
  IP from the connection). Root `./...` does not descend into it: `make test` runs both.
- **`e2e/` module** is a separate local module (own `go.mod` with replaces) that keeps the
  heavy Caddy-server / `caddytest` dep tree out of the plugin's `go.mod` (library consumers
  don't inherit it). It both builds a runnable Caddy (`cd e2e && go build .`, then
  `./caddy run --config Caddyfile`) and hosts the `caddytest` end-to-end tests
  (`cd e2e && go test ./...`). Gotchas:
  - Fixtures in `e2e/testdata/`; config sets `db_path testdata` (cwd is the package dir).
  - Pin `admin localhost:2999` in the test Caddyfile — the port `caddytest` polls; omitting
    it makes Caddy move admin to `:2019` on load and the harness fails with "POSTed
    configuration isn't active".
  - `caddytest` ships its TLS certs inside the caddy module, so they're found automatically;
    it binds real ports (`:9080`, `:9081` for Layer 4, admin `:2999`), so these tests don't
    run in parallel.
  - `l4_test.go` drives caddy-l4 for real: the client is always `127.0.0.1` (no geo record),
    so it sends a PROXY protocol v1 header carrying the IP to look up, and the matcher runs
    in a `subroute` after `proxy_protocol` rewrites the remote address.
