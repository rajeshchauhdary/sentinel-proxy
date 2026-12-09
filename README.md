# SentinelProxy

**An open-source Layer-7 HTTP reverse proxy with rule checks, rate limiting, client risk scoring, ML anomaly detection, and a live control dashboard.**

SentinelProxy sits in front of your web or API backend. Instead of blindly forwarding every request, it checks each request for risky patterns or burst abuse, calculates a risk score, logs security events, and lets you watch everything live in a web dashboard.

---

## How It Works in Plain English

1. **A client sends an HTTP request** (for example, `GET /health` or `POST /login`) to SentinelProxy (`:8080`).
2. **The Go proxy inspects the request** using deterministic rules (such as blocking sensitive paths like `/.env`), token-bucket rate limiting (`429` when too many requests arrive too fast), client reputation/risk tracking, and optional local ML anomaly scoring (`isoforest-v1`).
3. **A decision is made**:
   - **Allow (`200` / backend status):** Safe enough to forward to the upstream backend (`:8081`).
   - **Rate Limit / Throttle (`429`):** Too many requests in a short window.
   - **Block (`403`):** Matched a security rule or blocked path/pattern.
4. **Events & stats are recorded** to JSONL (and PostgreSQL when configured).
5. **The Control Plane (`:8090`) and Dashboard (`:3000`)** read those stats, events, policies, and model info so you can see live traffic, inspect why a request was flagged, view client risk, check incidents, and toggle policies.

---

## Main Parts of the Project

* `proxy/` — The Go reverse proxy (`cmd/sentinel`) and demo backend (`cmd/backend`).
* `control-plane/` — Python HTTP API (`server.py`) serving summary stats, live events, clients, incidents, policies, model registry info, audit logs, and Prometheus-style metrics.
* `dashboard/` — Next.js + TypeScript web UI (`http://localhost:3000`) for monitoring and policy toggles.
* `ml/` — Isolation Forest training/scoring scripts and model artifacts (`ml/models/registry.json`).
* `simulator/` — Controlled local traffic generator (`simulator/simulate.py`) for testing `normal`, `bot`, `login-abuse`, `flood`, and `mixed` traffic.
* `database/` — SQL schema, migrations (`database/migrations/001_full_schema.sql`), and seed defaults (`database/seeds/001_defaults.sql`).
* `docs/` — Plain-English guides for architecture, API endpoints, ML scoring, and research notes.

---

## What the Dashboard Shows (Simple Guide)

* **Top Cards:** Total requests seen, blocked (`403`) requests, rate-limited (`429`) requests, and average risk score (`0.000` to `1.000`, where higher means riskier).
* **Policies:** Rules/controls you can toggle **Enabled / Disabled** (such as rate limiting, ML anomaly detection, and scanner/path guard).
* **ML Model Registry:** Shows the active model version (`isoforest-v1`), training row count, and evaluation metrics.
* **Recent Security Events:** Live table of flagged/blocked/throttled events. Click any row to see full event details.
* **Tabs (`OVERVIEW`, `CLIENTS`, `INCIDENTS`, `AUDIT`):** Switch between main monitoring, per-client risk/event summaries, grouped incidents, and admin change history.

---

## Real Problems We Hit & How We Fixed Them

* **Running `go run` from the wrong folder:** `go.mod` is inside `proxy/`, not the repository root—running `go run` from `proxy/` (or building into `bin/sentinel`) avoids module lookup errors.
* **Graceful fallback when optional services aren't running:** If Redis or the ML scorer isn't running or times out, the proxy fails open safely instead of taking down normal traffic.
* **Keeping live telemetry flowing cleanly:** Pointing the proxy's `SECURITY_EVENT_LOG_PATH` to a shared `.jsonl` file and `PROXY_STATS_URL` to `http://127.0.0.1:8080/_sentinel/stats` lets the control plane and dashboard update automatically without page reloads.

---

## Honest Scope & Limitations

SentinelProxy focuses on **Layer-7 (HTTP application-layer)** traffic inspection, rate limiting, and anomaly scoring in a controlled environment. It does **not** replace upstream network/volumetric DDoS protection or guarantee 100% detection without false positives or false negatives.

---

## More Documentation

* [Architecture & Troubleshooting Guide](docs/architecture/overview.md)
* [Control-Plane API Reference](docs/api/endpoints.md)
* [ML Anomaly Scoring](docs/ml/scoring.md)
