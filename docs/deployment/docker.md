# Docker & Local Runtime Notes

SentinelProxy includes `docker-compose.yml` for multi-service orchestration (`postgres`, `backend`, `redis`, `proxy`, `control-plane`, `ml-scorer`), while active local development has also run directly in WSL.

## Verification Status

- Configuration & images: `docker compose config` parses cleanly; `docker compose up -d --remove-orphans` brings up all six services with `golang:1.27-alpine` for `backend` and `proxy` and `scikit-learn==1.9.0` pinned for `ml-scorer`.
- Live readiness findings (2026-12-25): after fixing the `backend` volume mount, `proxy` command, Go 1.27 toolchain requirement, and `scikit-learn` pickle compatibility, all six containers stayed `Up` (`postgres` and `redis` healthy), `http://127.0.0.1:8080/health` returned `healthy`, and `control-plane` reported `"proxy_reachable": true`.
- Remaining optional checks: restart-cycle resilience and `ml-scorer` image pre-baking so startup does not run `pip install`.

## Local WSL Checks

- Go proxy & backend tests: run `go test -v ./...` inside `proxy/`.
- Python syntax checks: run `python3 -m py_compile control-plane/server.py simulator/simulate.py`.
- Next.js build: run `npm run build` inside `dashboard/`.
