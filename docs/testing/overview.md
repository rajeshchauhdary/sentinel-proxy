# Testing Overview

Current verification commands and gaps across SentinelProxy.

## Existing Checks

- **Go Proxy:** `go test ./...` under `proxy/` covers `cmd/sentinel` (including async JSONL event spooling tests).
- **Python Services:** `py_compile` checks `control-plane/server.py` and `simulator/simulate.py`.
- **Frontend:** `npm run build` under `dashboard/` verifies TypeScript types, lint rules, and static route generation for `/` and `/dashboard`.

## Gaps to Close

- `proxy/cmd/backend` currently has no unit test files.
- End-to-end failure/fallback runs (Redis outage, ML outage, backend outage) and multi-mode performance benchmarks still need fresh recorded runs.
