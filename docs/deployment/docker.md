# Docker & Local Runtime Notes

SentinelProxy includes `docker-compose.yml` for multi-service orchestration, while active local development has run directly in WSL (`proxy`, `control-plane`, and `dashboard`).

## Verification Status

- Configuration file: present at `docker-compose.yml`.
- End-to-end Docker Compose startup, health checks, database initialization, and restart cycle: not yet verified in this environment.

## Local WSL Checks

- Go proxy tests: run `go test ./...` inside `proxy/`.
- Python syntax checks: run `python3 -m py_compile control-plane/server.py simulator/simulate.py`.
- Next.js build: run `npm run build` inside `dashboard/`.
