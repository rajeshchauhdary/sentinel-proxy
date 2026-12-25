# SentinelProxy Project Status

Snapshot date: 2026-12-25 (repository HEAD `0701795` on `main`).

## Current State

- **IMPLEMENTED AND VERIFIED:** Go proxy (`proxy/cmd/sentinel`, `1.969s`) and demo backend (`proxy/cmd/backend`, `0.005s`) tests passing via `go test -v ./...`; control-plane API (`control-plane/server.py`), traffic simulator (`simulator/simulate.py`), Isolation Forest artifacts (`ml/models/registry.json`), Next.js `/` homepage and expanded `/dashboard` build (`next build`), MIT `LICENSE`, and baseline docs under `docs/`.
- **IMPLEMENTED, NOT VERIFIED:** End-to-end `docker-compose.yml` boot and database initialization; live multi-service run after the latest commits.
- **PARTIALLY IMPLEMENTED:** Deeper technical docs (feature engineering, training pipeline, performance measurements) and backend/ML audit items (shadow mode clarity, admin feedback).
- **NOT STARTED:** Measured RPS/latency/CPU/memory benchmarks across all proxy modes and captured UI screenshots.

## Known Notes & Risks

- Build binaries exist under `bin/` and `proxy/bin/`; confirm ignore rules before committing future builds.
- Both `database/schema.sql` and `database/migrations/001_full_schema.sql` are present; keep schema references aligned.
- ML anomaly scoring uses an unsupervised Isolation Forest baseline (`isoforest-v1`), not a supervised attack classifier.
