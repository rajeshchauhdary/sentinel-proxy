# Project Status — SentinelProxy

Last updated: 2026-12-25 (`main` after `4782877`)

## Overall Status

Core proxy, control plane, ML scorer, Docker Compose stack, persistent feedback/audit logging, failure-injection checks, and baseline/unthrottled benchmarks are implemented and verified. SentinelProxy is focused on application-layer HTTP traffic protection and is not a replacement for Cloudflare, an enterprise WAF, or upstream DDoS protection.

## Verified Features (`IMPLEMENTED AND VERIFIED`)

- **Go Reverse Proxy (`:8080`) & Demo Backend (`:8081`):** Request forwarding, `X-Forwarded-For` / `X-Real-IP`, health checks, security rules, rate limiting (`120` rpm / `60` burst), reputation states (`TRUSTED` to `BLOCKED`), adaptive RPM, and `/_sentinel/stats`. `go test ./...` passes for `cmd/backend` and `cmd/sentinel`.
- **Resilience & Fail-Open:** ML scorer outage returns `200` (`ml_errors: 1`); live Redis outage with `REDIS_URL` in `docker-compose.yml` returns `200` (`redis_fallbacks: 1`).
- **Python Control Plane (`:8090`):** `GET /api/health`, `/api/traffic/summary`, `/api/traffic/live`, `/api/security/events`, `/api/security/incidents`, `/api/clients`, `/api/clients/:id`, `/api/endpoints`, `/api/backends`, `/api/policies`, `/api/models`, `/api/audit`, `/api/feedback`, `/api/metrics`; `POST /api/policies`, `/api/events/:id/feedback`, `/api/models/:version/activate`; `PUT`/`DELETE /api/policies/:id`; optional `CONTROL_PLANE_TOKEN` auth; JSONL persistence for feedback and audit logs.
- **Dashboard & Homepage (Next.js / TypeScript):** `/` homepage and `/dashboard` with `X-Sentinel-Token` mutation headers, `audit_logs` parsing, `/api/feedback` hydration, and TP/FP/TN/FN drawer controls. `tsc --noEmit` and `next build` pass.
- **Docker Compose & CI:** 6-service Compose stack verified healthy and cleanly torn down. Both GitHub Actions pipelines pass on `main`.
- **Benchmarks (`n=100`):**
  - Direct `:8081/health`: `200: 100`, `p50=1.99ms`, `p95=4.94ms`, `p99=34.79ms`
  - Proxy `:8080/health` (unthrottled, varied `X-Forwarded-For`): `200: 100`, `p50=30.58ms`, `p95=54.06ms`, `p99=93.90ms`
  - Proxy `:8080/health` (paced `delay=0.02s`, default limits): `200: 36, 429: 64`, `p50=21.65ms`, `p95=40.79ms`, `p99=50.40ms`

## Known Limitations & Remaining Work

- **ML Evaluation Sample Size (`isoforest-v1`):** Trained on a small normal baseline (`6` train rows / `59` eval rows; `precision=1.0`, `recall=0.0364`, `f1_score=0.0702`, `false_positive_rate=0.0`). It is an anomaly baseline scorer, not a supervised attack classifier.
- **Automated Test Suites (`NOT STARTED`):** No dedicated Python `pytest` suite under `tests/` or automated frontend/Playwright E2E tests yet; Python and UI checks were verified via `py_compile`, `tsc`/`next build`, and live `curl`/browser checks.
- **Benchmark Depth (`PARTIALLY IMPLEMENTED`):** Direct vs. proxy (`monitor` mode) latency and `docker stats` are recorded; separate proxy-only vs. rules-only vs. rules+ML runs remain optional follow-up work.
- 2026-12-25 final verification (`07a9372`): readiness-gated benchmark (`n=100`): direct `:8081/health` `200: 100` (`896.0 rps`, `p50=0.72ms`, `p95=1.66ms`, `p99=24.43ms`); proxy `:8080/health` (ML enabled, varied `X-Forwarded-For`) `200: 100` (`49.6 rps`, `p50=19.97ms`, `p95=27.60ms`, `p99=31.57ms`). Added `tests/test_control_plane_and_ml.py` (`3 passed`), Postgres-down control-plane health check (`200`), and `deploy/k8s/sentinel-proxy.yaml`.
- 2026-12-25 (`1636157`): Replaced `README.md` with polished 26-section version and verified `deploy/k8s/sentinel-proxy.yaml` indentation.
