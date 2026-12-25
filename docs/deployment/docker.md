# Docker & Local Runtime Notes

SentinelProxy includes `docker-compose.yml` for multi-service orchestration (`postgres`, `backend`, `redis`, `proxy`, `control-plane`, `ml-scorer`), while active local development has run directly in WSL.

## Verification Status

- Configuration & images: `docker compose config` parses cleanly; `docker compose up -d --build` pulled images (`redis:7-alpine`, `golang:1.23-alpine`, `postgres:16-alpine`) and created the stack, then `docker compose down` cleaned up all containers and networks.
- Live readiness findings (2026-12-25): within a 3-second post-start window, `postgres` and `redis` were still `(health: starting)`, `ml-scorer` was still installing Python dependencies at startup, and `control-plane` reported `"proxy_reachable": false` (with `proxy` and `backend` not present in the `docker compose ps` snapshot).
- Full healthy multi-container startup, database migration/seed verification, and restart-cycle testing remain open.

## Local WSL Checks

- Go proxy & backend tests: run `go test -v ./...` inside `proxy/`.
- Python syntax checks: run `python3 -m py_compile control-plane/server.py simulator/simulate.py`.
- Next.js build: run `npm run build` inside `dashboard/`.
