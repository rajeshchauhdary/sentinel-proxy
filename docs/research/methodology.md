# System & ML Methodology

## 1. Layered Request Pipeline
Every incoming HTTP request traverses a sequential, low-overhead data path inside `proxy/cmd/sentinel/main.go`:
1. **Protocol & Request Validation:** Enforces allowed HTTP methods, payload size bounds (`MAX_BODY_BYTES`), and basic request hygiene.
2. **Client Identification & Blocklist Check:** Extracts client IP and checks explicit blocklists before forwarding.
3. **Rule-Based Filtering:** Evaluates suspicious path, query, and user-agent patterns.
4. **Rate-Limit Evaluation:** Applies per-client token-bucket limits (backed by Redis when `REDIS_URL` is configured, with automatic fallback to local in-memory limiting).
5. **Behavioral Feature Extraction & ML Scoring:** Computes rolling client traffic features and queries the local Python ML scoring service (`ml/scorer_service.py`) within a strict timeout (`ML_SERVICE_TIMEOUT_MS`).
6. **Decision & Action Execution:**
   - `monitor` / `shadow`: Logs anomaly predictions without blocking legitimate traffic.
   - `enforce`: Blocks high-risk traffic (`403 Forbidden`) or throttles abusive bursts (`429 Too Many Requests`), while forwarding safe traffic to healthy backends.

## 2. Traffic Simulation & Dataset Generation
Controlled scenarios are generated locally using `simulator/simulate.py` against the local proxy test environment:
- `normal`: Randomized intervals (`250ms–750ms`) across `/health`, `/api/products`, and `/api/search`.
- `bot`: Fixed `80ms` intervals repeatedly targeting `/api/products` with automated user agents.
- `login-abuse`: High-frequency `POST /login` bursts (`50ms` intervals).
- `flood`: Rapid `10ms` request bursts across application endpoints.
- `mixed`: Weighted combination of normal and abusive traffic profiles.

## 3. Behavioral Feature Engineering
`ml/build_features.py` aggregates raw request logs into fixed request windows and computes:
- `requests_per_sec`: Request throughput within the window.
- `mean_interval_ms` & `std_interval_ms`: Mean and standard deviation of inter-request arrival times (capturing robotic regularity vs. organic variance).
- `unique_paths` & `repeated_path_ratio`: Endpoint diversity vs. single-endpoint fixation.
- `err_4xx_ratio`: Proportion of client error responses (`401`, `403`, `404`, `429`).
- `mean_latency_ms`: Mean proxy response latency across the window.

## 4. Anomaly Detection Model
`ml/train_isolation_forest.py` trains a `scikit-learn` `IsolationForest` model on the extracted feature matrix and exports a versioned `.joblib` artifact (`ml/models/isolation_forest.joblib`). At inference time, `ml/scorer_service.py` maps `decision_function` outputs onto a normalized `[0.0, 1.0]` anomaly score.
