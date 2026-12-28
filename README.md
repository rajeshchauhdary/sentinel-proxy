# SentinelProxy

[![CI](https://img.shields.io/badge/CI-passing-brightgreen)](#19-testing-instructions)
[![Go](https://img.shields.io/badge/Go-1.27-00ADD8?logo=go&logoColor=white)](#9-technology-stack)
[![Python](https://img.shields.io/badge/Python-3.12-3776AB?logo=python&logoColor=white)](#9-technology-stack)
[![Next.js](https://img.shields.io/badge/Next.js-15-000000?logo=next.js&logoColor=white)](#9-technology-stack)
[![Docker](https://img.shields.io/badge/Docker-Compose-2496ED?logo=docker&logoColor=white)](#20-docker-instructions)
[![License: MIT](https://img.shields.io/badge/License-MIT-yellow.svg)](#26-mit-license)

**SentinelProxy** checks incoming web requests before they reach your application.

It sits between visitors and your backend server, watches for suspicious traffic using security rules, rate limits, and a local machine learning model, and gives you a live dashboard to monitor what is happening.

---

## 1. Project Title and Introduction

**SentinelProxy** — *Intelligent Layer-7 Reverse Proxy with Machine Learning-Based Threat Detection and Adaptive Traffic Filtering.*

This project brings together networking, reverse proxies, application security, anomaly detection, backend APIs, a modern web dashboard, Docker, and automated testing in one working system.

## 2. What Is SentinelProxy?

SentinelProxy is a smart front door for web applications. Every HTTP request goes through SentinelProxy first. It decides whether to **allow**, **throttle**, or **block** each request, then sends safe traffic to your backend app.

## 3. Why Was It Created?

Small teams, students, and developers building web apps often have no easy way to see who is hitting their server, spot bot bursts, or block simple path scans without paying for a large commercial service.

SentinelProxy was built to show how a clean, understandable Layer-7 protection layer works end-to-end.

## 4. What Problem Does It Solve?

Without a proxy in front of an app, bad traffic hits your server directly:

- Aggressive bots can slow down your app.
- Scanners probe for sensitive paths and weak endpoints.
- Admins have no central view of traffic, blocked requests, or past actions.

SentinelProxy solves this by filtering requests early, tracking client behavior, keeping audit logs, and showing everything in a simple dashboard.

## 5. How Does It Work?

Every request follows a simple flow:

1. **Observe** — A client sends an HTTP request to the proxy (`:8080`).
2. **Analyze** — SentinelProxy checks the method, path, headers, query parameters, and body size.
3. **Detect** — It checks client reputation, rate limits, and an optional local ML anomaly score.
4. **Decide** — The request is allowed, throttled (`429`), or blocked.
5. **Protect** — Safe requests are forwarded to the backend (`:8081`).
6. **Record** — Events and stats are saved for the control plane (`:8090`) and dashboard (`/dashboard`).
7. **Improve** — Admins can mark events as true/false positives or negatives to review model quality over time.

## 6. Main Features

| Area | What It Does |
| --- | --- |
| **Reverse Proxy** | Forwards HTTP requests with `X-Forwarded-For`, `X-Real-IP`, timeouts, and backend health checks. |
| **Security Rules** | Checks allowed HTTP methods, suspicious paths, traversal patterns, scanner user agents, and body size limits. |
| **Rate Limiting** | Uses per-IP token-bucket limits (`120` rpm / `60` burst default) with adaptive limits based on client reputation. |
| **Fail-Open Design** | Keeps forwarding traffic safely if Redis or the ML scorer goes down (`redis_fallbacks` / `ml_errors` counters). |
| **ML Anomaly Scoring** | Runs a local `IsolationForest` model (`isoforest-v1`) in `off`, `monitor`, `shadow`, or `enforce` mode. |
| **Control Plane API** | Exposes stats, events, clients, incidents, policies, model activation, feedback, and JSONL audit logs. |
| **Dashboard & Homepage** | Public product homepage (`/`) and live security monitoring dashboard (`/dashboard`). |

## 7. Architecture Diagram

```text
                           +---------------------------+
                           |   Dashboard (Next.js)     |
                           |   http://127.0.0.1:3000   |
                           +-------------+-------------+
                                         |
                                   REST Polling
                                         v
                           +---------------------------+
                           |   Control Plane (Python)  |
                           |   http://127.0.0.1:8090   |
                           +------+-------------+------+
                                  |             |
                         JSONL / DB             | stats & config
                                  v             v
+--------+    HTTP     +---------------------------+    HTTP     +------------------+
| Client +------------>+   SentinelProxy (Go)      +------------>+ Demo Backend     |
+--------+             |   http://127.0.0.1:8080   |             | :8081            |
                       +---+-------------------+---+             +------------------+
                           |                   |
              fail-open    |                   |    fail-open
                           v                   v
                  +---------------+   +------------------+
                  | Redis (:6379) |   | ML Scorer (:8002)|
                  +---------------+   +------------------+
```

## 8. Dashboard Screenshots

### Public Product Homepage (`/`)
![SentinelProxy Homepage](docs/screenshots/homepage.png)

### Security Monitoring Dashboard (`/dashboard`)
![SentinelProxy Dashboard Overview](docs/screenshots/dashboard-overview.png)

## 9. Technology Stack

- **Reverse Proxy & Demo Backend:** Go (`proxy/cmd/sentinel`, `proxy/cmd/backend`)
- **Control Plane:** Python (`control-plane/server.py`)
- **Machine Learning:** Python, `scikit-learn` (`IsolationForest`), `joblib`
- **Frontend:** Next.js 15, TypeScript, Tailwind CSS
- **Storage & Cache:** PostgreSQL, Redis, JSONL logs
- **DevOps & CI:** Docker Compose, GitHub Actions, starter Kubernetes manifests

## 10. Repository Structure

| Folder / File | Purpose |
| --- | --- |
| `proxy/` | Go Layer-7 reverse proxy, security checks, reputation tracker, and demo backend |
| `control-plane/` | Python admin API for traffic summaries, policies, models, feedback, and audit logs |
| `ml/` | Feature builder, training script, scorer service, and `models/registry.json` |
| `dashboard/` | Public homepage (`/`) and operational security dashboard (`/dashboard`) |
| `tests/` | Automated `pytest` suite for control-plane auth, feedback persistence, and ML portability |
| `deploy/k8s/` | Starter Kubernetes manifest (`ConfigMap`, `Deployment`, `Service`) |
| `docs/` | Architecture, API, security, ML, deployment, testing, and research docs |

## 11. Installation Requirements

- **Docker & Docker Compose** (recommended for running the full stack)
- **Go 1.27+** (for running proxy unit tests)
- **Python 3.12+** with `pytest` (for control-plane and ML checks)
- **Node.js & npm** (for dashboard type-checking and builds)

## 12. Installation Instructions

```bash
git clone https://github.com/rajeshchauhdary/sentinel-proxy.git
cd sentinel-proxy
```

## 13. Environment Configuration

| Variable | Default | Purpose |
| --- | --- | --- |
| `LISTEN_ADDR` | `:8080` | Address the Go proxy listens on |
| `BACKEND_URLS` | `http://backend:8081` | Upstream backend target URLs |
| `RATE_LIMIT_RPM` | `120` | Requests per minute per client IP |
| `RATE_LIMIT_BURST` | `60` | Burst allowance per client IP |
| `REDIS_URL` | *(optional)* | Enables Redis-backed rate limits/blocking with local fail-open |
| `ML_SERVICE_URL` | `http://ml-scorer:8002` | Local ML anomaly scorer endpoint |
| `ML_MODE` | `monitor` | One of `off`, `monitor`, `shadow`, or `enforce` |
| `CONTROL_PLANE_TOKEN` | *(optional)* | Protects admin write endpoints via `X-Sentinel-Token` |

## 14. How to Run Each Service

### Full Stack (Docker Compose)
```bash
docker compose up -d --build --remove-orphans
```

Check that the services are healthy:
```bash
curl http://127.0.0.1:8080/health
curl http://127.0.0.1:8090/api/health
```

### Dashboard (Local Dev Server)
```bash
cd dashboard
npm ci
npm run dev -- --hostname 127.0.0.1 --port 3000
```

Then open:
- Homepage: `http://127.0.0.1:3000`
- Dashboard: `http://127.0.0.1:3000/dashboard`

## 15. How to Use the Dashboard

1. Open `http://127.0.0.1:3000/dashboard` and confirm the status shows **Connected**.
2. Use **Overview** to check total requests, blocked requests, rate-limited requests, and backend health.
3. Open **Live Traffic** or **Security Events** to inspect individual requests and see why a decision was made.
4. Click an event to open the detail drawer and record feedback (`true_positive`, `false_positive`, `true_negative`, `false_negative`).
5. Visit **Audit Logs** to confirm every admin action is recorded.

## 16. How to Run the Traffic Simulator

Only run traffic tests against your own local stack or systems you are authorized to test.

To measure unthrottled proxy latency without hitting the default per-IP rate limit, vary the `X-Forwarded-For` header across requests (see the recorded benchmark scripts in `docs/testing/overview.md`).

## 17. Machine Learning Explanation

SentinelProxy uses an unsupervised **Isolation Forest** model (`isoforest-v1`) trained on normal baseline traffic to flag unusual request patterns.

- **It is NOT** a supervised attack classifier trained on large labeled attack datasets.
- **Shadow/Monitor mode** records ML scores without blocking real users.
- **Recorded evaluation (`ml/models/registry.json`):** `6` train rows / `59` eval rows (`precision=1.0`, `recall=0.0364`, `f1_score=0.0702`, `false_positive_rate=0.0`). Because the sample size is small, treat these numbers strictly as a baseline proof of integration.

## 18. API Documentation

Full endpoint details live in [docs/api/endpoints.md](docs/api/endpoints.md). Key control-plane routes on `:8090`:

- **Health & Stats:** `GET /api/health`, `GET /api/traffic/summary`, `GET /api/metrics`
- **Traffic & Security:** `GET /api/traffic/live`, `GET /api/security/events`, `GET /api/security/incidents`
- **Clients & Backends:** `GET /api/clients`, `GET /api/clients/:id`, `GET /api/endpoints`, `GET /api/backends`
- **Policies & Models:** `GET/POST /api/policies`, `PUT/DELETE /api/policies/:id`, `GET /api/models`, `POST /api/models/:version/activate`
- **Feedback & Audit:** `GET /api/feedback`, `POST /api/events/:id/feedback`, `GET /api/audit`

## 19. Testing Instructions

Run the Go, Python, and dashboard checks:

```bash
# Go proxy & backend tests
(cd proxy && go test ./...)

# Python control-plane & ML tests
pytest -q

# Dashboard typecheck & production build
(cd dashboard && npx tsc --noEmit && npm run build)
```

### Recorded Readiness-Gated Benchmark (`n=100`)

| Target | Status | Throughput | `p50` | `p95` | `p99` |
| --- | --- | --- | --- | --- | --- |
| Direct `:8081/health` | `200: 100` | `896.0 rps` | `0.72ms` | `1.66ms` | `24.43ms` |
| Proxy `:8080/health` (ML enabled, varied `X-Forwarded-For`) | `200: 100` | `49.6 rps` | `19.97ms` | `27.60ms` | `31.57ms` |

See [docs/testing/overview.md](docs/testing/overview.md) for paced, unthrottled, and fail-open check logs.

## 20. Docker Instructions

```bash
# Start all services
docker compose up -d --remove-orphans

# Stop and remove containers
docker compose down
```

A starter Kubernetes manifest (`ConfigMap`, `Deployment`, `Service`) is included at `deploy/k8s/sentinel-proxy.yaml`. Always validate with `kubectl apply --dry-run=client -f deploy/k8s/sentinel-proxy.yaml` before deploying to a cluster.

## 21. Security and Privacy

- Keep `CONTROL_PLANE_TOKEN` out of browser source code and client bundles.
- Use `X-Sentinel-Token` for administrative write operations.
- Do not commit secrets, `.env` files, or private logs.
- Run load tests and failure-injection checks only in controlled environments you own.

## 22. Project Limitations

- SentinelProxy focuses on application-layer HTTP protection. It is **not** a complete replacement for Cloudflare, an enterprise WAF, or upstream DDoS mitigation.
- The `isoforest-v1` baseline model uses a small evaluation dataset and should not be treated as a production-grade attack classifier.
- Automated browser/Playwright E2E tests are not included yet; UI verification relies on `tsc`/`next build` and manual checks.

## 23. Current Implementation Status

Core proxy, control plane, ML fail-open, Redis fail-open, persistent JSONL feedback/audit logging, `pytest` checks, dashboard build, benchmarks, and starter Kubernetes manifests are complete and synced on `main`. See:

- [PROJECT_STATUS.md](PROJECT_STATUS.md)
- [IMPLEMENTATION_PLAN.md](IMPLEMENTATION_PLAN.md)
- [CHANGELOG.md](CHANGELOG.md)
- [DEVELOPMENT_LOG.md](DEVELOPMENT_LOG.md)

## 25. Contributing

1. Fork the repo and create a focused branch.
2. Keep explanations simple and clear.
3. Run Go, Python, and dashboard checks before opening a pull request.
4. Update `PROJECT_STATUS.md`, `CHANGELOG.md`, and `DEVELOPMENT_LOG.md` for meaningful changes.

## 26. MIT License

This project is released under the **MIT License**.

## Dashboard & UI Refinements
- Kept `#topology` hero headline on a single line, balanced `#config` / `#run` section headers, and preserved SVG flow animations with charcoal, sand, and electric-blue accents.
- Scoped `/dashboard` (`OperatorConsole`) styling for `.event-row-rich`, `.audit-row`, `.policy-grid`, `.policy-preview`, and `.event-inspector` without altering core proxy/telemetry logic.

### Public Product Homepage (/)
![SentinelProxy Homepage](docs/screenshots/homepage.png)

### Security Monitoring Dashboard (/dashboard)
![SentinelProxy Dashboard Overview](docs/screenshots/dashboard-overview.png)

### Environment & Configuration
![SentinelProxy Environment](docs/screenshots/environment.png)

### System & Service Status
![SentinelProxy Status](docs/screenshots/status.png)

## V2 Scope & ML Honesty
- isoforest-v1 remains the unsupervised anomaly baseline; supervised models start in SHADOW mode and never block on their own.
- SentinelProxy does not replace Cloudflare, an enterprise WAF, or upstream DDoS scrubbing.
- Redact secrets, tokens, and unnecessary bodies in logs; verify trusted-proxy forwarding headers.
