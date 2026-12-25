# Changelog

All notable changes to SentinelProxy are recorded here in reverse chronological order.

## [Unreleased]

### Added
- Verified full 6-service Docker Compose readiness (`proxy_reachable: true`, `:8080/health` returning `healthy`, `postgres` and `redis` healthy) after bumping Go to `1.27-alpine` and pinning `scikit-learn==1.9.0` for `ml-scorer`.
- Verified browser UI captures of `/` and `/dashboard` against live `control-plane/server.py` and updated `PROJECT_STATUS.md` and `DEVELOPMENT_LOG.md`.
- Recorded unthrottled `200`-only `/health` forwarding baseline (`+0.35ms` median proxy hop) in `docs/testing/overview.md` and `DEVELOPMENT_LOG.md` (`6dc9c42`).
- Recorded readiness-ordered `/health` timing baseline (direct `:8081` vs. proxy `:8080` with `429` throttling caveat) in `docs/testing/overview.md` and `DEVELOPMENT_LOG.md` (`b104d6e`).
- Recorded Docker Compose startup check and `proxy_reachable: false` readiness findings in `docs/deployment/docker.md`, `PROJECT_STATUS.md`, and `DEVELOPMENT_LOG.md` (`e19cfe6`).
- Expanded `/dashboard` tabs (`Live Traffic`, `Endpoints`, `Policies` create/delete confirmation, `ML Models`, `Backends`, `Audit Logs`, `System Health`), decision filtering, and connected/disconnected status banners (`0701795`).
- Unit tests for demo backend health and routing in `proxy/cmd/backend/main_test.go` (`05bae66`).
- Deployment and testing documentation (`docs/deployment/docker.md`, `docs/testing/overview.md`) (`865b1ca`).
- Dedicated public product homepage at `/` and preserved the operational dashboard at `/dashboard` (`b5f4229`).
- `PROJECT_STATUS.md` and `IMPLEMENTATION_PLAN.md` establishing the repository audit snapshot and prioritized backlog (`ef3f6fa`).
- `CHANGELOG.md` and `DEVELOPMENT_LOG.md` tracking release and session history (`51a7974`).
- `docs/security/SECURITY.md` and `docs/security/THREAT_MODEL.md` (moved into `docs/security/` in `74de56f`).
- Control-plane token authentication (`CONTROL_PLANE_TOKEN` / `--token`), policy CRUD (`POST`, `PUT`, `DELETE /api/policies`), `/api/endpoints`, and dashboard Endpoint Analytics and Backend Health panels (`bae97ae`).
- Open-source `README.md`, MIT `LICENSE`, initial `docs/` guides, and dashboard tabs (`383af5f`).
- `config/proxy.yaml`, `database/migrations/001_full_schema.sql`, and `database/seeds/001_defaults.sql` (`ee5129f`).

### Changed
- Fixed `backend` volume mount, `proxy` command, and Compose health dependencies (`5642d37`).
- Rewrote `README.md` in plain open-source format with architecture diagram, ML scope notes, and doc links (`b97413b`).
- Removed empty placeholder scaffold directories across the repository (`ee5129f`).
- Spooling `403`/`429` security events to JSONL with async queue consumer and PostgreSQL fallback (`5c91243`, `320e65b`, `b2cf827`, `c1cea45`).

## [2026-12-25] - Doc Sync & Screenshot Commit (`780e3f0`)
- Committed `docs/screenshots/homepage.png` and `docs/screenshots/dashboard-overview.png` and wired them into `README.md`.
- Reconciled `PROJECT_STATUS.md` and `IMPLEMENTATION_PLAN.md` status labels against `780e3f0`.

- 2026-12-25: Verified `control-plane/server.py` feedback API (`GET /api/feedback`, `POST /api/events/<id>/feedback` with 400/201 validation) and JSONL audit persistence across handler restarts.

- 2026-12-25 failure injection (Compose, `ml_mode=monitor`, `redis=disabled`): baseline `200`, `ml-down` `200` (`ml_errors: 1`, `allowed: 3`, `dropped_events: 0`), `redis-down` `200` (not a live Redis fallback test because `redis=disabled` in proxy config; `redis_fallbacks: 0`).

- 2026-12-25 benchmarks (`n=100`): direct `:8081/health` `200: 100` (`p50=0.66ms`, `p95=1.22ms`, `p99=12.38ms`); proxy `:8080/health` (`delay=0.02s`) `200: 36, 429: 64` (`p50=21.65ms`, `p95=40.79ms`, `p99=50.40ms`) due to `rpm=120/burst=60`.

- 2026-12-25 unthrottled benchmark (`n=100`, varied `X-Forwarded-For`): direct `:8081/health` `200: 100` (`p50=1.99ms`, `p95=4.94ms`, `p99=34.79ms`); proxy `:8080/health` `200: 100` (`p50=30.58ms`, `p95=54.06ms`, `p99=93.90ms`, `proxy` `0.29%` CPU / `142.2MiB`, `ml-scorer` `0.02%` / `95.57MiB`, `redis` `0.77%` / `8.758MiB`).
- 2026-12-25 final verification (`07a9372`): readiness-gated benchmark (`n=100`): direct `:8081/health` `200: 100` (`896.0 rps`, `p50=0.72ms`, `p95=1.66ms`, `p99=24.43ms`); proxy `:8080/health` (ML enabled, varied `X-Forwarded-For`) `200: 100` (`49.6 rps`, `p50=19.97ms`, `p95=27.60ms`, `p99=31.57ms`). Added `tests/test_control_plane_and_ml.py` (`3 passed`), Postgres-down control-plane health check (`200`), and `deploy/k8s/sentinel-proxy.yaml`.
- 2026-12-25 (`1636157`): Replaced `README.md` with polished 26-section version and verified `deploy/k8s/sentinel-proxy.yaml` indentation.
