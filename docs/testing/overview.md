# Testing Overview

Current verification commands, live smoke findings, baseline timing notes, and gaps across SentinelProxy.

## Existing Checks

- **Go Proxy & Demo Backend:** `go test -v ./...` under `proxy/` covers both `cmd/backend` (`TestBackendHealthAndEcho`, passing in `0.005s`) and `cmd/sentinel` (rate limiting, method allowlist, 403 rules, failover, Redis fallback, ML monitor/enforce/fail-open, async JSONL event spooling, config validation, policy precedence, reputation/adaptive RPM, persistence resilience, and control-plane auth guard — passing in `1.969s`).
- **Python Services:** `py_compile` checks `control-plane/server.py` and `simulator/simulate.py`.
- **Frontend:** `npm run build` under `dashboard/` verifies TypeScript types, lint rules, and static route generation for `/` and `/dashboard`.

## Live Smoke & Timing Notes

- Starting `proxy/cmd/backend` via `go run` concurrently with `proxy/cmd/sentinel` can trigger initial `503 no healthy backend` responses until the backend binds `:8081` and the health check marks it `HEALTHY`; those retries also feed client reputation/adaptive throttling (`429`). Start and wait for `:8081` before starting `:8080` during smoke tests.
- Sequential readiness-ordered `/health` timing check (2026-12-25, 30 requests each on `127.0.0.1` with pre-built binaries): direct `:8081` averaged `0.73ms` (median `0.31ms`, `{200: 30}`); proxy `:8080` averaged `0.36ms` (median `0.32ms`, `{200: 5, 429: 25}`). Because 25 of 30 proxy calls were short-circuited at `429`, this is a baseline throttling/timing check rather than an unthrottled forwarding benchmark.

## Gaps to Close

- Unthrottled `200`-only forwarding latency/RPS comparison, Docker Compose full-stack readiness (`proxy_reachable: true`, `ml-scorer` without startup `pip install`, DB init), and real UI screenshot capture.
