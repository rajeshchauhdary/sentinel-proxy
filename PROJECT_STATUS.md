# SentinelProxy Project Status

Snapshot date: 2026-12-25 (repository HEAD `74de56f` on `main`).

## Current State

- **IMPLEMENTED AND VERIFIED:** Go proxy (`proxy/cmd/sentinel` tests passing), demo backend (`proxy/cmd/backend`), control-plane API (`control-plane/server.py`), traffic simulator (`simulator/simulate.py`), Isolation Forest artifacts (`ml/models/registry.json`), Next.js dashboard build, MIT `LICENSE`, and baseline docs under `docs/`.
- **IMPLEMENTED, NOT VERIFIED:** End-to-end `docker-compose.yml` boot and database initialization; live multi-service run after commit `74de56f`.
- **PARTIALLY IMPLEMENTED:** Beginner-friendly `README.md`, public homepage (`/`) vs. operational dashboard (`/dashboard`), technical docs coverage (testing, performance, deployment, feature/training guides), and advanced decision/reputation/feedback controls.
- **NOT STARTED:** Unit tests for `proxy/cmd/backend`, measured RPS/latency/CPU/memory benchmarks across all proxy modes, and captured UI screenshots.

## Known Notes & Risks

- Build binaries exist under `bin/` and `proxy/bin/`; confirm ignore rules before committing future builds.
- Both `database/schema.sql` and `database/migrations/001_full_schema.sql` are present; keep schema references aligned.
- ML anomaly scoring uses an unsupervised Isolation Forest baseline (`isoforest-v1`), not a supervised attack classifier.
