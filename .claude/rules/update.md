---
paths:
  - "internal/update/**"
---

# Auto-update — per-vendor details

Per vendor (non-obvious constraints only — see `internal/update` for the rest):

- **MaxMind (GeoIP2 / GeoLite2)** — `geoipupdate/v7` client; needs operator-supplied
  **Account ID** + **License Key**.
- **DB-IP** — public hardcoded monthly URLs, gzip. Falls back to the previous month if the
  current one isn't published yet (start-of-month gap); if neither exists it's a benign skip.
- **IP2Location (LITE + IP2Proxy PX10)** — needs one **download token** shared across all
  editions. The response is a zip (license + README + the `.mmdb`), and `archive/zip` needs
  random access, so it can't be piped like DB-IP's gzip: below `download_memory_threshold`
  (default 100 MiB) it is read into memory; at or above it — or when the size is unknown — it
  streams to a temp file first, so a large edition like PX10 (~549MB uncompressed) can't
  spike memory.

MaxMind credentials gate only MaxMind downloads; DB-IP updates regardless of credentials;
IP2Location updates only when `ip2location_token` is set. Frequency and timeout are
configurable (non-positive values are defaulted).
