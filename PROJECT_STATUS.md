# SentinelProxy Project Status

Snapshot date: 2026-12-25 (repository HEAD `c7aa66c` on `main`).

## Current State

- **IMPLEMENTED AND VERIFIED:** Go proxy (`proxy/cmd/sentinel`, `1.969s`) and demo backend (`proxy/cmd/backend`, `0.005s`) tests passing via `go test -v ./...`; control-plane API (`control-plane/server.py`), traffic simulator (`simulator/simulate.py`), Isolation Forest artifacts (`ml/models/registry.json`), Next.js `/` homepage and expanded `/dashboard` build (`next build`), live UI captures of `/` and `/dashboard` (connected to `127.0.0.1:8090`), unthrottled `/health` forwarding timing baseline, MIT `LICENSE`, and baseline docs under `docs/`.
- **PARTIALLY VERIFIED:** `docker-compose.yml` build and teardown ran on 2026-12-25, but full healthy multi-container readiness (`proxy_reachable: true`, `ml-scorer` startup without runtime `pip install`, `postgres`/`redis` health checks, and DB init) is not yet verified.
- **PARTIALLY IMPLEMENTED:** Deeper technical docs (feature engineering, training pipeline, performance measurements) and backend/ML audit items (shadow mode clarity, admin feedback).
- **NOT STARTED:** Multi-client/concurrent RPS load testing across proxy modes.

## Known Notes & Risks

- Build binaries exist under `bin/` and `proxy/bin/`; confirm ignore rules before committing future builds.
- Both `database/schema.sql` and `database/migrations/001_full_schema.sql` are present; keep schema references aligned.
- ML anomaly scoring uses an unsupervised Isolation Forest baseline (`isoforest-v1`), not a supervised attack classifier.
