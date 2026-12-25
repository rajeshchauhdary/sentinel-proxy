# Testing Overview

Current verification commands, live smoke findings, baseline timing notes, and gaps across SentinelProxy.

## Existing Checks

- **Go Proxy & Demo Backend:** `go test -v ./...` under `proxy/` covers both `cmd/backend` (`TestBackendHealthAndEcho`, passing in `0.005s`) and `cmd/sentinel` (rate limiting, method allowlist, 403 rules, failover, Redis fallback, ML monitor/enforce/fail-open, async JSONL event spooling, config validation, policy precedence, reputation/adaptive RPM, persistence resilience, and control-plane auth guard — passing in `1.969s`).
- **Python Services:** `py_compile` checks `control-plane/server.py` and `simulator/simulate.py`.
- **Frontend:** `npm run build` under `dashboard/` verifies TypeScript types, lint rules, and static route generation for `/` and `/dashboard`.

## Live Smoke & Timing Notes

- Starting `proxy/cmd/backend` via `go run` concurrently with `proxy/cmd/sentinel` can trigger initial `503 no healthy backend` responses until the backend binds `:8081` and the health check marks it `HEALTHY`; those retries also feed client reputation/adaptive throttling (`429`). Start and wait for `:8081` before starting `:8080` during smoke tests.
- Sequential readiness-ordered `/health` timing check (2026-12-25, 30 requests each on `127.0.0.1`, default rate limits): direct `:8081` averaged `0.73ms` (median `0.31ms`, `{200: 30}`); proxy `:8080` averaged `0.36ms` (median `0.32ms`, `{200: 5, 429: 25}`). Because 25 of 30 proxy calls were short-circuited at `429`, that pass reflects throttling overhead rather than forwarding latency.
- Unthrottled `200`-only `/health` forwarding check (2026-12-25, 30 requests each on `127.0.0.1`, `RATE_LIMIT_RPM=10000`, `RATE_LIMIT_BURST=1000`): direct `:8081` averaged `0.95ms` (median `0.35ms`, `{200: 30}`); proxy `:8080` averaged `0.92ms` (median `0.70ms`, `{200: 30}`), showing a `+0.35ms` median proxy hop.

## Gaps to Close

- Docker Compose full-stack readiness (`proxy_reachable: true`, `ml-scorer` without startup `pip install`, DB init) and real UI screenshot capture.

## Concurrent `ML_MODE` Smoke (2026-12-25)

- Docker Compose (`4` workers, `30` requests/mode against `http://127.0.0.1:8080/health`, pre-baked `ml-scorer`): `monitor` `33.0 RPS` (`114.72ms` avg, `{200: 30}`), `shadow` `31.5 RPS` (`122.11ms` avg, `{200: 30}`), `enforce` `36.1 RPS` (`105.59ms` avg, `{200: 30}`).

- 2026-12-25 failure injection (Compose, `ml_mode=monitor`, `redis=disabled`): baseline `200`, `ml-down` `200` (`ml_errors: 1`, `allowed: 3`, `dropped_events: 0`), `redis-down` `200` (not a live Redis fallback test because `redis=disabled` in proxy config; `redis_fallbacks: 0`).

- 2026-12-25 benchmarks (`n=100`): direct `:8081/health` `200: 100` (`p50=0.66ms`, `p95=1.22ms`, `p99=12.38ms`); proxy `:8080/health` (`delay=0.02s`) `200: 36, 429: 64` (`p50=21.65ms`, `p95=40.79ms`, `p99=50.40ms`) due to `rpm=120/burst=60`.

- 2026-12-25 unthrottled benchmark (`n=100`, varied `X-Forwarded-For`): direct `:8081/health` `200: 100` (`p50=1.99ms`, `p95=4.94ms`, `p99=34.79ms`); proxy `:8080/health` `200: 100` (`p50=30.58ms`, `p95=54.06ms`, `p99=93.90ms`, `proxy` `0.29%` CPU / `142.2MiB`, `ml-scorer` `0.02%` / `95.57MiB`, `redis` `0.77%` / `8.758MiB`).
- 2026-12-25 final verification (`07a9372`): readiness-gated benchmark (`n=100`): direct `:8081/health` `200: 100` (`896.0 rps`, `p50=0.72ms`, `p95=1.66ms`, `p99=24.43ms`); proxy `:8080/health` (ML enabled, varied `X-Forwarded-For`) `200: 100` (`49.6 rps`, `p50=19.97ms`, `p95=27.60ms`, `p99=31.57ms`). Added `tests/test_control_plane_and_ml.py` (`3 passed`), Postgres-down control-plane health check (`200`), and `deploy/k8s/sentinel-proxy.yaml`.
- 2026-12-25 (`1636157`): Replaced `README.md` with polished 26-section version and verified `deploy/k8s/sentinel-proxy.yaml` indentation.
