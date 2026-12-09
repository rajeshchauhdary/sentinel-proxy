# Threat Model

This document outlines what SentinelProxy protects, common HTTP abuse scenarios it targets, trust boundaries, and practical limits.

---

## Assets & Trust Boundaries

- **Untrusted Side:** External clients, browsers, scripts, and automated scanners sending HTTP traffic to `:8080`.
- **Trust Boundary:** SentinelProxy inspects and filters requests before forwarding safe traffic to upstream backends (`:8081`).
- **Protected Assets:** Upstream web/API backends, security event logs, policy configurations, ML model metadata, and administrative control endpoints.

---

## Targeted Threats & Controls

- **HTTP Flood / Burst Abuse:** Controlled via token-bucket rate limiting (`429`) and risk score escalation.
- **Automated Bots & Path Probing:** Flagged via rules, request patterns, and anomaly scoring (`403` / monitoring).
- **Login & Endpoint Abuse:** Tracked per client and endpoint so high-risk or repeated hits stand out in events, clients, and incidents.
- **Unauthenticated Admin Changes:** Mitigated by configuring `CONTROL_PLANE_TOKEN` on mutating control-plane routes and reviewing the audit log.

---

## Known Limitations

- ML anomaly detection is probabilistic and can produce false positives or false negatives depending on traffic patterns and training data.
- Administrative APIs and upstream services should still be firewalled or placed behind proper network controls in any non-local deployment.
