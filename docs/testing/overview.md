# Testing Overview

Current verification commands, live smoke findings, and gaps across SentinelProxy.

## Existing Checks

- **Go Proxy & Demo Backend:** `go test -v ./...` under `proxy/` covers both `cmd/backend` (`TestBackendHealthAndEcho`, passing in `0.005s`) and `cmd/sentinel` (rate limiting, method allowlist, 403 rules, failover, Redis fallback, ML monitor/enforce/fail-open, async JSONL event spooling, config validation, policy precedence, reputation/adaptive RPM, persistence resilience, and control-plane auth guard — passing in `1.969s`).
- **Python Services:** `py_compile` checks `control-plane/server.py` and `simulator/simulate.py`.
- **Frontend:** `npm run build` under `dashboard/` verifies TypeScript types, lint rules, and static route generation for `/` and `/dashboard`.

## Live Smoke Notes

- Starting `proxy/cmd/backend` via `go run` concurrently with `proxy/cmd/sentinel` can trigger initial `503 no healthy backend` responses until the backend binds `:8081` and the health check marks it `HEALTHY`; those retries also feed client reputation/adaptive throttling (`429`). Start and wait for `:8081` before starting `:8080` during smoke tests.

## Gaps to Close

- End-to-end multi-service runs with backend ready before proxy startup, Docker Compose container boot verification, and multi-mode performance benchmarks (direct backend vs. proxy vs. rules vs. ML).
