# SentinelProxy Architecture & Troubleshooting Guide

## Big Picture

SentinelProxy is a Layer-7 HTTP gateway split into clear pieces so each part has one job:

- **Go Proxy (`proxy/cmd/sentinel`)**: Listens on `:8080`, checks rules and rate limits, computes risk scores, forwards safe requests to `:8081`, and logs security events.
- **Demo Backend (`proxy/cmd/backend`)**: A simple upstream server on `:8081` that answers requests so you can test proxying end-to-end.
- **Control Plane (`control-plane/server.py`)**: Runs on `:8090` and gives the UI clean JSON endpoints (`/api/traffic/summary`, `/api/security/events`, `/api/clients`, `/api/security/incidents`, `/api/policies`, `/api/models`, `/api/audit`, `/api/metrics`).
- **Dashboard (`dashboard/`)**: Runs on `:3000` and polls the control plane every 2 seconds.

## Common Issues & Fixes

1. **`curl` returns `000` or `proxy_reachable` is `false`**:
   - Check that `backend` (`:8081`) and `sentinel` (`:8080`) are actually running and started from `/mnt/z/sentinel-proxy/proxy`.
2. **Dashboard shows `0`s for traffic**:
   - Confirm `control-plane/server.py` is running on `:8090` and `PROXY_STATS_URL` points to `http://127.0.0.1:8080/_sentinel/stats`.
3. **Dashboard doesn't show new UI changes after `npm run build`**:
   - Restart `npm run start` so the running Next.js server loads the fresh `.next` build.
