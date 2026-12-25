# SentinelProxy

[![CI](https://img.shields.io/badge/CI-passing-brightgreen)](#23-current-implementation-status)
[![Go](https://img.shields.io/badge/Go-1.27-00ADD8)](#9-technology-stack)
[![Python](https://img.shields.io/badge/Python-3.12-3776AB)](#9-technology-stack)
[![Next.js](https://img.shields.io/badge/Next.js-15-000000)](#9-technology-stack)
[![License: MIT](https://img.shields.io/badge/License-MIT-yellow.svg)](#26-mit-license)

SentinelProxy checks incoming web requests before they reach your application.

## 1. Project Title and Introduction
**SentinelProxy** — Intelligent Layer-7 Reverse Proxy with Machine Learning-Based Threat Detection and Adaptive Traffic Filtering.

## 2. What Is SentinelProxy?
It sits between visitors and your backend app, inspects HTTP requests, applies rate limits and rules, logs ML anomaly scores, and shows activity in a dashboard.

## 3. Why Was It Created?
Small teams and student projects often lack clear visibility into bot bursts, path scans, and abusive clients without paying for a commercial edge platform.

## 4. What Problem Does It Solve?
It catches basic web abuse early, rate-limits aggressive clients, keeps audit trails of admin actions, and monitors service health in one place.

## 5. How Does It Works?
1. Client sends an HTTP request to `:8080`.
2. SentinelProxy evaluates rules, reputation, rate limits, and optional ML scoring.
3. Safe traffic goes to `:8081`; abusive traffic is throttled or blocked.
4. Events and stats feed the control plane (`:8090`) and dashboard (`/dashboard`).

## 6. Main Features
- Layer-7 HTTP forwarding (`X-Forwarded-For`, `X-Real-IP`)
- Per-IP token-bucket rate limiting and adaptive RPM
- Fail-open handling for Redis and ML scorer outages
- Persistent JSONL feedback and audit logs
- Homepage (`/`) and dashboard (`/dashboard`)

## 7. Architecture Diagram
Client --> Proxy (:8080) --> Backend (:8081)
              |  \--> Redis (fail-open)
              |  \--> ML Scorer (:8002, fail-open)
              +--> Control Plane (:8090) <--> Dashboard (:3000)

## 8. Dashboard Screenshots
- `docs/screenshots/homepage.png`
- `docs/screenshots/dashboard-overview.png`

## 9. Technology Stack
Go (`proxy/cmd/sentinel`), Python (`scikit-learn` IsolationForest), Next.js/TypeScript/Tailwind, PostgreSQL, Redis, JSONL, Docker Compose, GitHub Actions.

## 10. Repository Structure
`proxy/`, `control-plane/`, `ml/`, `dashboard/`, `tests/`, `deploy/k8s/`, `docs/`.

## 11. Installation Requirements
Docker & Docker Compose, Go 1.27+, Python 3.12+ with `pytest`, Node.js & npm.

## 12. Installation Instructions
git clone https://github.com/rajeshchauhdary/sentinel-proxy.git && cd sentinel-proxy

## 13. Environment Configuration
`LISTEN_ADDR`, `BACKEND_URLS`, `RATE_LIMIT_RPM`, `RATE_LIMIT_BURST`, `REDIS_URL`, `ML_SERVICE_URL`, `ML_MODE`, `ML_TIMEOUT_MS`, `CONTROL_PLANE_TOKEN` (`X-Sentinel-Token`).

## 14. How to Run Each Service
- Stack: `docker compose up -d --build --remove-orphans`
- Go tests: `(cd proxy && go test ./...)`
- Python tests: `pytest -q`
- Dashboard: `cd dashboard && npm ci && npm run build`

## 15. How to Use the Dashboard
Open `/dashboard`, check connection status, inspect traffic/events, submit feedback in the drawer, and check Audit Logs.

## 16. How to Run the Traffic Simulator
Run only on authorized test targets; vary `X-Forwarded-For` when measuring unthrottled proxy latency.

## 17. Machine Learning Explanation
`isoforest-v1` is an unsupervised Isolation Forest anomaly baseline (6 train / 59 eval rows; precision 1.0, recall 0.0364, F1 0.0702, FPR 0.0), not a supervised attack classifier.

## 18. API Documentation
See `docs/api/endpoints.md`.

## 19. Testing Instructions
`(cd proxy && go test ./...) && pytest -q && (cd dashboard && npx tsc --noEmit && npm run build)`

## 20. Docker Instructions
`docker compose up -d --remove-orphans` to start; `docker compose down` to stop. Kubernetes starter: `deploy/k8s/sentinel-proxy.yaml`.

## 21. Security and Privacy
Keep `CONTROL_PLANE_TOKEN` out of browser code and avoid logging secrets.

## 22. Project Limitations
Not a Cloudflare/enterprise WAF replacement; small ML baseline sample; minimal automated browser E2E tests.

## 23. Current Implementation Status
Core proxy, control plane, fail-open checks, JSONL persistence, `pytest`, and benchmarks are tracked in `PROJECT_STATUS.md`.

## 24. Future Roadmap
4-mode benchmark scripts, feedback-driven retraining workflows, expanded K8s manifests, canary rollouts, and offline summaries.

## 25. Contributing
Send a PR with passing Go/Python/dashboard checks and matching Markdown updates.

## 26. MIT License
MIT License.
