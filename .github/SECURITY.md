# Security Policy

## Supported versions

This project follows [semantic versioning](https://semver.org/). Security fixes are
released against the **latest** published `vX.Y.Z` tag. Pin a specific version when you
build with `xcaddy` and upgrade to pick up fixes.

## Reporting a vulnerability

**Please do not open a public issue for security problems.**

The preferred channel is GitHub's [private vulnerability reporting](https://docs.github.com/code-security/security-advisories/guidance-on-reporting-and-writing-information-about-vulnerabilities/privately-reporting-a-security-vulnerability):
use the **Security → Report a vulnerability** button on this repository. It opens a
private draft advisory we can triage, fix, and publish (with a CVE) directly on GitHub.

If you can't use that channel, email **ubiuser@gmail.com** as a fallback.

Please include:

- a description of the issue and its impact,
- steps to reproduce (or a proof of concept),
- affected version(s) and configuration.

You can expect an acknowledgement within a few days. Once a fix is ready we'll publish a
new release and a GitHub Security Advisory crediting the reporter (unless you prefer to
remain anonymous).

## Scope

This module exposes IP-geolocation data, reads MaxMind / DB-IP / IP2Location databases, and
(with `auto_update`) downloads them over the network. Of particular interest:

- client-IP derivation and trust of forwarding headers (spoofing),
- handling of untrusted database files and downloaded archives (gzip/zip extraction, size and
  memory behaviour),
- handling of vendor credentials (MaxMind license key, IP2Location token),
- leakage of personal data (IPs, geolocation) — see the **Privacy / personal data**
  section in the README.
