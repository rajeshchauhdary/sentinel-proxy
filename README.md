# SentinelProxy

> **Intelligent Layer-7 Reverse Proxy with Behavioral Analytics and Adaptive Traffic Filtering**

SentinelProxy is an educational and production-inspired Layer-7 application security gateway. It inspects incoming HTTP traffic using deterministic rules, token-bucket rate limiting, client reputation tracking, and local machine learning anomaly detection before routing requests to upstream backends.

---

## Current Status: Core Proxy & Security Controls Active
- [x] Repository architecture & scaffolding initialized
- [x] Upstream demo backend service
- [x] Core Go reverse proxy implementation
- [x] Reverse proxying, forwarded headers (`X-Forwarded-For`, `X-Real-IP`), and security response headers
- [x] Per-IP token-bucket rate limiting (`429`) and env-var configuration (`LISTEN_ADDR`, `BACKEND_URL`, `BACKEND_URLS`, `RATE_LIMIT_RPM`, `RATE_LIMIT_BURST`, `MAX_BODY_BYTES`, `HEALTH_CHECK_INTERVAL_SEC`, `BLOCKED_IPS`)
- [x] HTTP method allowlist (`405`), sensitive path/IP/scanner User-Agent/query & traversal threat blocking (`403`), and request body size cap (`413`)
- [x] Active `/health` backend checks with automatic failover (`503`), structured JSON error responses, `/_sentinel/stats` metrics, timeouts, graceful shutdown, and unit tests

---

## Build, Run & Test

From `proxy/`:

```bash
cd proxy
go build -o ../bin/sentinel ./cmd/sentinel
../bin/sentinel