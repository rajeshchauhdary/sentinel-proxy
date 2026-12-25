# SentinelProxy Project Status

Snapshot date: 2026-12-25 (repository HEAD `5642d37` on `main`).

## Current State

- **IMPLEMENTED AND VERIFIED:** Go proxy (`proxy/cmd/sentinel`, `1.969s`) and demo backend (`proxy/cmd/backend`, `0.005s`) tests passing via `go test -v ./...`; control-plane API (`control-plane/server.py`), traffic simulator (`simulator/simulate.py`), Isolation Forest artifacts (`ml/models/registry.json`), Next.js `/` homepage and expanded `/dashboard` build (`next build`), live UI captures of `/` and `/dashboard` (connected to `127.0.0.1:8090`), unthrottled `/health` forwarding timing baseline, full `docker-compose.yml` 6-service startup (`proxy_reachable: true`, `/health` -> `healthy`, `postgres`/`redis` healthy), MIT `LICENSE`, and baseline docs under `docs/`.
- **PARTIALLY IMPLEMENTED:** Deeper technical docs (feature engineering, training pipeline, performance measurements), backend/ML audit items (shadow mode clarity, admin feedback), and shadow-mode event recording proof and controlled Redis/PostgreSQL/ML/backend failure-injection tests.
- **NOT STARTED:** Side-by-side `p50`/`p95`/`p99` latency and CPU/memory benchmarks (direct backend vs. proxy vs. rules vs. rules+ML), plus dashboard UI wiring for admin TP/FP/TN/FN feedback (API and JSONL persistence verified).

## Known Notes & Risks

- Build binaries exist under `bin/` and `proxy/bin/`; confirm ignore rules before committing future builds.
- Both `database/schema.sql` and `database/migrations/001_full_schema.sql` are present; keep schema references aligned.
- ML anomaly scoring uses an unsupervised Isolation Forest baseline (`isoforest-v1`), not a supervised attack classifier.

- **SYNC (2026-12-25 / `780e3f0`):** Screenshots (`homepage.png`, `dashboard-overview.png`) committed and linked in `README.md`; CI checks green.

- **FAILURE INJECTION (2026-12-25):** ML scorer fail-open verified (`200`, `ml_errors: 1`); live Redis fallback still needs a `REDIS_ENABLED=true` run.
