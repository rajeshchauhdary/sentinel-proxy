# Development Log

Chronological notes on engineering sessions, checks, and remaining gaps.

## 2026-12-25
- Audited repository state at `74de56f` in WSL: Go proxy tests (`sentinel-proxy/cmd/sentinel`) passed; Python syntax checks for `control-plane/server.py` and `simulator/simulate.py` passed.
- Added `PROJECT_STATUS.md` and `IMPLEMENTATION_PLAN.md` (`ef3f6fa`), `CHANGELOG.md` and `DEVELOPMENT_LOG.md` (`51a7974`), rewrote `README.md` (`b97413b`), recorded the rewrite (`09ac78b`), added `/` plus `/dashboard` routes (`b5f4229`), and added deployment/testing docs (`865b1ca`).
- Added `proxy/cmd/backend/main_test.go` (`05bae66`), verified `go test -v ./...` passes for both packages, and logged test results (`69a730d`).
- Ran a local smoke test with `simulator/simulate.py` (`mixed`, 5s) and documented the startup health-check recovery behavior (`2914b49`).
- Expanded `/dashboard` tabs, policy creation/delete confirmation, and connection/stale banners (`0701795`), verified with `next build`, and updated logs (`ec936f5`).
- Stopped lingering local `backend` (7002) and `sentinel` (7009) processes, validated `docker compose config`, and ran a bounded `docker compose up -d --build` / `down` check: `control-plane` responded with `"proxy_reachable": false`, `postgres`/`redis` were still starting, and `ml-scorer` was running `pip install` on startup.
- Remaining: document the compose check, inspect `proxy`/`backend`/`ml-scorer` compose logs if needed, run performance benchmarks, and capture UI screenshots.

## 2026-12-09
- Added control-plane token auth, endpoint analytics, backend health, MIT `LICENSE`, `docs/` guides, and security/threat model docs (`383af5f`, `bae97ae`, `74de56f`).
- Cleaned empty scaffold directories and added `config/proxy.yaml`, SQL migrations, and seed data (`ee5129f`).
