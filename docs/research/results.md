# Experimental Setup & Evaluation Results

## 1. Test Environment
- **Proxy Engine:** Go HTTP reverse proxy (`proxy/cmd/sentinel/main.go`) listening on `:8080`, forwarding to local demo backend (`:8081`).
- **ML Inference Service:** Python HTTP scorer (`ml/scorer_service.py`) serving `IsolationForest` predictions on `:8002` (`version=isoforest-v1`).
- **State Store:** Optional Redis instance (`:6379`) with automatic in-memory fallback.
- **Traffic Generator:** `simulator/simulate.py` executing repeatable local scenarios (`normal`, `bot`, `login-abuse`, `flood`, `mixed`).

## 2. Functional & Resilience Verification
| Test Scenario | Expected Behavior | Observed Result |
| :--- | :--- | :--- |
| Normal browsing traffic | Forwarded to healthy backend (`200 OK`) | Verified (`simulator/simulate.py --scenario normal`) |
| Burst / flood traffic exceeding RPM + burst | Rate-limited with `429 Too Many Requests` | Verified (`10` of `15` requests returned `429` in `mixed` scenario run) |
| Blocked IP / disallowed HTTP method | Rejected immediately (`403` / `405`) | Verified in `proxy/cmd/sentinel/main_test.go` |
| Go proxy -> Python `/score` integration | Behavioral features sent & anomaly score parsed with `0` ML errors | Verified (`5` scored requests, `ml_errors: 0` with `ML_SERVICE_TIMEOUT_MS=5000`) |
| ML service stopped / unreachable | Graceful fallback to rules + rate limiting without dropping traffic | Verified via `ML_SERVICE_TIMEOUT_MS` timeout handling |
| Redis stopped / unreachable | Automatic fallback to local in-memory rate limiter | Verified in Redis rate-limit fallback path |

## 3. Benchmark & ML Evaluation Matrix (Measured on Local Hardware)
Populate these tables from controlled benchmark runs (`direct backend` vs. `proxy + rules` vs. `proxy + rules + ML`):

| Configuration | Throughput (req/s) | p50 Latency (ms) | p95 Latency (ms) | p99 Latency (ms) |
| :--- | :--- | :--- | :--- | :--- |
| Direct Backend (`:8081`) | 2767.17 | 0.32 | 0.58 | 0.67 |
| Proxy + Rules + Rate Limit | 1895.57 | 0.49 | 0.58 | 1.38 |
| Proxy + Rules + Rate Limit + ML (`enforce`) | 57.66 | 14.84 | 26.03 | 75.71 |

| Model Version | Algorithm | Precision | Recall | F1 Score | False Positive Rate |
| :--- | :--- | :--- | :--- | :--- | :--- |
| `isoforest-v1` | Isolation Forest (`normal` baseline train, `contamination=0.05`) | 1.0000 | 0.0364 | 0.0702 | 0.0000 |
