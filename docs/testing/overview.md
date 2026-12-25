# Testing Overview

Current verification commands and gaps across SentinelProxy.

## Existing Checks

- **Go Proxy & Demo Backend:** `go test -v ./...` under `proxy/` covers both `cmd/backend` (`TestBackendHealthAndEcho`, passing in `0.005s`) and `cmd/sentinel` (rate limiting, method allowlist, 403 rules, failover, Redis fallback, ML monitor/enforce/fail-open, async JSONL event spooling, config validation, policy precedence, reputation/adaptive RPM, persistence resilience, and control-plane auth guard — passing in `1.969s`).
- **Python Services:** `py_compile` checks `control-plane/server.py` and `simulator/simulate.py`.
- **Frontend:** `npm run build` under `dashboard/` verifies TypeScript types, lint rules, and static route generation for `/` and `/dashboard`.

## Gaps to Close

- End-to-end multi-service runs across `:8080`, `:8081`, `:8090`, and `:3000` and Docker Compose startup still need fresh recorded verification.
- Multi-mode performance benchmarks (direct backend vs. proxy vs. rules vs. ML) still need recorded measurements.
