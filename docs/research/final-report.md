# SentinelProxy: Technical Project Report

## 1. Executive Summary
SentinelProxy is an intelligent Layer-7 reverse proxy and application-security gateway designed to protect backend web services from HTTP floods, automated scraping, credential abuse, and malformed traffic. By combining a low-latency Go proxy core with configurable security rules, token-bucket rate limiting, and a local Python Isolation Forest anomaly detector, SentinelProxy detects and mitigates abusive application traffic while preserving legitimate requests.

## 2. System Architecture
Clients ---> SentinelProxy (Go :8080)
|-- 1. Protocol & Payload Validation
|-- 2. IP Blocklist & Security Rules
|-- 3. Token-Bucket Rate Limiter (Redis / In-Memory Fallback)
|-- 4. Behavioral Feature Extraction ---> ML Scorer (Python :8002)
|-- 5. Decision Engine (Monitor / Shadow / Enforce)
+--> Healthy Backend Pool (:8081)
## 3. Key Engineering & Security Features
- **Separation of Data Path and Control/ML Path:** The Go proxy enforces strict timeouts (`ML_SERVICE_TIMEOUT_MS`, `150ms` Redis timeout) so external service slowdowns never stall request forwarding.
- **Explainable Decisions:** Security actions combine deterministic rule matches, rate-limit violations, and ML anomaly scores rather than relying on opaque black-box blocking.
- **Shadow & Enforce Modes:** Administrators can evaluate ML anomaly predictions safely in `monitor`/`shadow` mode before enabling active `enforce` blocking.
- **Observability:** Structured startup/runtime logging and the `/_sentinel/stats` telemetry endpoint expose total requests, blocked counts, rate-limited counts, ML anomalies, and backend health.

## 4. Honest Limitations
- **Layer-7 Focus:** SentinelProxy mitigates application-layer HTTP abuse and is not a substitute for upstream network-layer (L3/L4) volumetric DDoS protection.
- **Probabilistic ML Predictions:** Isolation Forest anomaly scores depend on representative baseline traffic and may produce false positives during unusual legitimate traffic spikes, making `shadow` mode and threshold tuning essential.
- **Single-Node Fallback State:** When Redis is unavailable, rate limiting falls back to local process memory rather than distributed cross-node state.

## 5. Future Work
- Expand rolling multi-window behavioral features (10s / 60s / 5m) and client reputation decay in Redis.
- Persist security events, incidents, and analyst false-positive feedback in PostgreSQL for continuous model retraining.
- Add a Control-Plane REST API and real-time Next.js security dashboard with live traffic and explainability panels.
