---
paths:
  - "**/*.go"
---

# Logging

`zap` via `ctx.Logger()` (stored in `Provision`); never `fmt.Print`. The existing log
statements follow these principles — preserve them when adding code:

- **No blind spots.** Control flow that silently does nothing must leave a debug trail. Any
  early `return`/`continue` that skips work an operator might expect — no client IP, a matcher
  condition not met, a database skipped (still fresh, or no MaxMind credentials — one `Warn`
  at updater start, then a `Debug` per skipped database), an unrecognised file ignored —
  gets a `Debug` line saying *why*. Errors are never swallowed
  without a log.
- **Correct level.** `Error` = an operation failed with no recovery / the operator must act.
  `Warn` = degraded but still serving, or auto-retried — a failed background update or
  hot-reload keeps the previous database live, so it is `Warn`, not `Error`. `Info` = normal
  state changes (database loaded/updated/removed, updater started). `Debug` = per-request and
  per-decision detail. Expected lifecycle events (graceful watcher shutdown) are `Debug`, not
  `Warn` — gate on intent (see `dirmonitor.logWatcherClosed`, which checks `quit`).
- **Standard keys.** All structured fields go through `internal/logfields` constructors
  (`logfields.Database`, `.File`, `.IP`, ...), which fix both the key and the zap field type
  so a datum is always logged identically — giving operators a stable, documented key set to
  filter on. Don't inline `zap.String("database", ...)`; add or extend a constructor instead.
  (`zap.Error` is the one exception — it is zap's built-in `error` key.)
- **Hot paths stay near-zero-cost.** On the per-request path (handler/matcher), guard
  field-carrying debug logs with `if ce := logger.Check(zap.DebugLevel, msg); ce != nil {
  ce.Write(fields...) }` so the fields aren't constructed when debug is off. Field-less debug
  calls and cold paths (per-cycle, per-file-change, startup) do **not** need the guard — don't
  add it there. `Error`/`Warn` are rare, so they stay unguarded.
