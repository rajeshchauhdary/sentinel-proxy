# Control-Plane API Endpoints (`:8090`)

- `GET /api/health` — Checks control-plane health and whether `proxy_stats_url` is reachable.
- `GET /api/traffic/summary` — Returns request counts, `403`/`429` counts, average risk score, and healthy backends.
- `GET /api/security/events` and `GET /api/traffic/live` — Returns recent events parsed from the JSONL event log.
- `GET /api/clients` and `GET /api/clients/<ip>` — Aggregates per-IP event counts, `403`/`429` counts, risk scores, and status.
- `GET /api/security/incidents` — Groups block/throttle events by endpoint and reason into incident summaries.
- `GET /api/backends` — Lists healthy upstream backends reported by the proxy.
- `GET /api/policies` and `PUT /api/policies/<id>` — Lists policies and updates `enabled` or `mode` (`monitor`, `shadow`, `enforce`), logging an audit entry.
- `GET /api/models` and `POST /api/models/<version>/activate` — Views registered ML models and activates a version, logging an audit entry.
- `GET /api/audit` — Shows recent policy and model actions.
- `GET /api/metrics` — Exposes Prometheus-style counters and gauges.
