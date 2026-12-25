# Development Log

Chronological notes on engineering sessions, checks, and remaining gaps.

## 2026-12-25
- Audited repository state at `74de56f` in WSL: Go proxy tests (`sentinel-proxy/cmd/sentinel`) passed; Python syntax checks for `control-plane/server.py` and `simulator/simulate.py` passed.
- Added `PROJECT_STATUS.md` and `IMPLEMENTATION_PLAN.md` (`ef3f6fa`), `CHANGELOG.md` and `DEVELOPMENT_LOG.md` (`51a7974`), rewrote `README.md` (`b97413b`), recorded the rewrite (`09ac78b`), added `/` plus `/dashboard` routes (`b5f4229`), and added deployment/testing docs (`865b1ca`).
- Added `proxy/cmd/backend/main_test.go` (`05bae66`), verified `go test -v ./...` passes for both packages, and logged test results (`69a730d`).
- Ran a local smoke test with `simulator/simulate.py` (`mixed`, 5s) and documented the startup health-check recovery behavior (`2914b49`).
- Expanded `/dashboard` tabs, policy creation/delete confirmation, and connection/stale banners (`0701795`), verified with `next build`, and updated logs (`ec936f5`).
- Checked Docker Compose startup (`e19cfe6`, `dfa2151`), fixed the `backend` mount / `proxy` command (`5642d37`), then resolved Go 1.27 toolchain and `scikit-learn==1.9.0` compatibility so all six containers stayed `Up` with `proxy_reachable: true` and `:8080/health` returning `healthy`.
- Ran readiness-ordered `/health` timing checks (`b104d6e`, `3a2f913`) and an unthrottled `200`-only pass (`6dc9c42`, `c7aa66c`): direct `:8081` mean `0.95ms` (median `0.35ms`), proxy `:8080` mean `0.92ms` (median `0.70ms`).
- Captured and verified browser screenshots of `/` and `/dashboard` against a live `control-plane/server.py` (`Connected` status, all 10 tabs, empty-state counters).
- Remaining: optionally pre-bake `ml-scorer` dependencies and run multi-client RPS load tests.

## 2026-12-09
- Added control-plane token auth, endpoint analytics, backend health, MIT `LICENSE`, `docs/` guides, and security/threat model docs (`383af5f`, `bae97ae`, `74de56f`).
- Cleaned empty scaffold directories and added `config/proxy.yaml`, SQL migrations, and seed data (`ee5129f`).

### 2026-12-25 — Doc Sync (`780e3f0`)
- Synced status labels across `PROJECT_STATUS.md`, `IMPLEMENTATION_PLAN.md`, and `CHANGELOG.md`.
- Verified `git status --short` before moving to the control-plane audit.

- 2026-12-25: Verified `control-plane/server.py` feedback API (`GET /api/feedback`, `POST /api/events/<id>/feedback` with 400/201 validation) and JSONL audit persistence across handler restarts.

- 2026-12-25 failure injection (Compose, `ml_mode=monitor`, `redis=disabled`): baseline `200`, `ml-down` `200` (`ml_errors: 1`, `allowed: 3`, `dropped_events: 0`), `redis-down` `200` (not a live Redis fallback test because `redis=disabled` in proxy config; `redis_fallbacks: 0`).

- 2026-12-25 benchmarks (`n=100`): direct `:8081/health` `200: 100` (`p50=0.66ms`, `p95=1.22ms`, `p99=12.38ms`); proxy `:8080/health` (`delay=0.02s`) `200: 36, 429: 64` (`p50=21.65ms`, `p95=40.79ms`, `p99=50.40ms`) due to `rpm=120/burst=60`.

- 2026-12-25 unthrottled benchmark (`n=100`, varied `X-Forwarded-For`): direct `:8081/health` `200: 100` (`p50=1.99ms`, `p95=4.94ms`, `p99=34.79ms`); proxy `:8080/health` `200: 100` (`p50=30.58ms`, `p95=54.06ms`, `p99=93.90ms`, `proxy` `0.29%` CPU / `142.2MiB`, `ml-scorer` `0.02%` / `95.57MiB`, `redis` `0.77%` / `8.758MiB`).
- 2026-12-25 final verification (`07a9372`): readiness-gated benchmark (`n=100`): direct `:8081/health` `200: 100` (`896.0 rps`, `p50=0.72ms`, `p95=1.66ms`, `p99=24.43ms`); proxy `:8080/health` (ML enabled, varied `X-Forwarded-For`) `200: 100` (`49.6 rps`, `p50=19.97ms`, `p95=27.60ms`, `p99=31.57ms`). Added `tests/test_control_plane_and_ml.py` (`3 passed`), Postgres-down control-plane health check (`200`), and `deploy/k8s/sentinel-proxy.yaml`.
- 2026-12-25 (`1636157`): Replaced `README.md` with polished 26-section version and verified `deploy/k8s/sentinel-proxy.yaml` indentation.
