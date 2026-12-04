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

cd proxy
go build -o ../bin/sentinel ./cmd/sentinel
../bin/sentinel

---

## Redis & ML Anomaly Scoring

`SentinelProxy` supports optional Redis-backed dynamic IP blocking (`sentinel:blocked_ip:<ip>`) and distributed rate limiting (`sentinel:rate:<ip>`), plus optional ML request anomaly scoring in `monitor` (shadow/log) or `enforce` (block with `403`) mode. Both integrations fail open if Redis or the ML service is unreachable or exceeds its timeout.

### Environment Variables

- `REDIS_URL` — Redis connection URL (e.g., `redis://127.0.0.1:6379/0`); empty disables Redis.
- `ML_SERVICE_URL` — Base URL for the `/score` endpoint (e.g., `[http://127.0.0.1:8002](http://127.0.0.1:8002)`); empty disables ML scoring.
- `ML_SERVICE_TIMEOUT_MS` — Request timeout in milliseconds for `/score` (default: `150`).
- `ML_MODE` — `monitor` (log anomalies and allow traffic) or `enforce` (block anomalies with `403`, default: `monitor`).
- `ML_ANOMALY_THRESHOLD` — Score threshold at or above which a request is treated as anomalous (default: `0.8`).

### Running the Mock ML Scorer

python3 ml/mock_scorer.py

### `/_sentinel/stats` Counters

In addition to request, status, and healthy backend metrics, `GET /_sentinel/stats` includes:

- `ml_anomalies_monitored`
- `ml_anomalies_blocked`
- `ml_errors`
- `redis_fallbacks`

---

## Quick Local Verification

1. Start the mock ML scorer:
python3 ml/mock_scorer.py

2. Build and run the proxy with ML scoring enabled:
cd proxy
go build -o ../bin/sentinel ./cmd/sentinel
ML_SERVICE_URL=[http://127.0.0.1:8002](http://127.0.0.1:8002) ML_MODE=enforce ../bin/sentinel

3. Verify `/_sentinel/stats` and blocked/rate-limited responses:
curl -s [http://127.0.0.1:8080/_sentinel/stats](http://127.0.0.1:8080/_sentinel/stats)
curl -i -s "[http://127.0.0.1:8080/search?q=%3Cscript%3Ealert(1)%3C/script%3E](http://127.0.0.1:8080/search?q=%3Cscript%3Ealert(1)%3C/script%3E)" | head -n 5
