# SentinelProxy

SentinelProxy checks incoming web requests before they reach your application.

It is an open-source Layer-7 HTTP reverse proxy with security rules, rate limiting, a local anomaly-scoring model (`isoforest-v1`), and a control-plane dashboard.

## What Is SentinelProxy?

SentinelProxy sits between visitors and your backend web service. It looks at each HTTP request, checks basic safety rules and request rates, scores unusual patterns locally, and decides whether to allow, slow down (429), or block (403) the request.

## Why Was It Created?

Small teams and students often run apps behind a reverse proxy with almost no visibility into who is hitting which endpoint, why requests were blocked, or how rate limits behave during traffic spikes.

## What Problem Does It Solve?

- Stops obvious bad paths, scanner user agents, oversized bodies, and rapid request bursts before they hit your app.
- Logs security decisions with reasons and risk scores so you can inspect them later.
- Gives you one place to check traffic totals, client behavior, incidents, policies, and backend health.

## How It Works

1. A client sends an HTTP request to the Go proxy (`:8080`).
2. The proxy checks rules, request size, rate limits, and optional Redis state.
3. Optional local ML scoring (`isoforest-v1`) adds an anomaly signal in `monitor`, `shadow`, or `enforce` mode.
4. Safe requests go to the backend (`:8081`); blocked or throttled requests return `403` or `429` and record an event.
5. The Python control plane (`:8090`) reads telemetry and logs for the Next.js dashboard (`:3000`).

```text
Client --> Proxy (:8080) --> Backend (:8081)
               |  ^
               |  +-- Redis / ML scorer (optional, fail-open)
               v
         JSONL / DB --> Control Plane (:8090) --> Dashboard (:3000)
```

## Main Features

- Layer-7 HTTP forwarding with `X-Forwarded-For`, `X-Real-IP`, timeouts, graceful shutdown, and `/health` checks.
- Method allowlists (`405`), path/UA/query/traversal blocking (`403`), body size limits (`413`), and token-bucket rate limiting (`429`).
- Fail-open behavior if Redis or ML scoring is offline.
- Control-plane API with policy CRUD, model registry activation, audit logs, Prometheus `/api/metrics`, and optional token auth.
- Live Next.js dashboard with Overview, Clients, Incidents, and Audit views.

## Technology Stack

- **Proxy & Backend:** Go
- **Control Plane, Simulator & ML:** Python (`isoforest-v1` Isolation Forest baseline)
- **Dashboard:** Next.js, TypeScript
- **Storage & Ops:** JSONL event logs, PostgreSQL schema/migrations, Redis (optional), Docker Compose, GitHub Actions

## Repository Structure

- `proxy/` — Go reverse proxy (`cmd/sentinel`) and demo backend (`cmd/backend`)
- `control-plane/` — Python API (`server.py`)
- `dashboard/` — Next.js web UI (`app/page.tsx`)
- `ml/` — Feature scripts, training script, scorer, and model registry
- `simulator/` — Traffic generator (`simulate.py`)
- `config/` & `database/` — Proxy config, SQL schema, migrations, and seeds
- `docs/` — Architecture, API, ML, security, threat model, and research notes

## Installation & Running

Requirements: Go, Python 3, and Node.js (for local runs), or Docker with Compose for containerized runs.

1. Copy `.env.example` and review ports/paths in `config/proxy.yaml`.
2. Start the backend and Go proxy (`:8081` and `:8080`).
3. Start `control-plane/server.py` (`:8090`), optionally with `CONTROL_PLANE_TOKEN`.
4. Start the Next.js app in `dashboard/` (`:3000`).

## Traffic Simulator

Run `simulator/simulate.py` only against your own local or authorized test environment to generate `normal`, `bot`, `login-abuse`, `flood`, or `mixed` traffic.

## Machine Learning Notes

`isoforest-v1` is an unsupervised Isolation Forest baseline trained on normal traffic patterns to flag unusual request behavior. It is not a supervised malware or attack classifier.

## Dashboard Screenshots

- **Homepage (`/`):** ![SentinelProxy Homepage](docs/screenshots/homepage.png)
- **Dashboard (`/dashboard`):** ![SentinelProxy Dashboard Overview](docs/screenshots/dashboard-overview.png)

## API & Documentation

- [Architecture Overview](docs/architecture/overview.md)
- [API Endpoints](docs/api/endpoints.md)
- [ML Scoring](docs/ml/scoring.md)
- [Security Policy](docs/security/SECURITY.md)
- [Threat Model](docs/security/THREAT_MODEL.md)
- [Project Status](PROJECT_STATUS.md)
- [Implementation Plan](IMPLEMENTATION_PLAN.md)
- [Changelog](CHANGELOG.md)
- [Development Log](DEVELOPMENT_LOG.md)

## Testing & Docker

- Run Go proxy tests from `proxy/` with `go test ./...`.
- Run `npm run build` inside `dashboard/` to verify types and bundle output.
- `docker-compose.yml` is in the repo, though full end-to-end container startup still needs live verification in your environment.

## Limitations & Scope

SentinelProxy protects Layer-7 HTTP traffic; it does not replace upstream DDoS mitigation, a full commercial WAF, or network firewalls.

## Current Status & Roadmap

Core proxy, control plane, dashboard polling, CI checks, and baseline docs are in place. Next up are expanding the public homepage vs. dashboard experience, adding backend tests and real benchmarks, and capturing real screenshots.

## Contributing & License

Contributions are welcome via pull requests and issues; keep changes focused and documented. Licensed under the [MIT License](LICENSE).
