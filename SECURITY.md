# Security Policy & Design Notes

SentinelProxy is an educational and open-source Layer-7 HTTP gateway built to inspect application traffic, enforce rate limits and security rules, score risk, and record security events.

---

## How Security Works in Plain English

- **Data Path vs. Control Path:** Incoming traffic is checked by the Go proxy (`:8080`), while management/monitoring actions go through the control plane (`:8090`) and dashboard (`:3000`).
- **Fail-Open on Optional Dependencies:** If Redis or the ML anomaly scorer is unavailable or slow, the proxy keeps serving with active rules and rate limiting instead of dropping all traffic.
- **Control-Plane Token Auth:** Set `CONTROL_PLANE_TOKEN` (or `--token`) when starting `control-plane/server.py` so `POST`, `PUT`, and `DELETE` requests require `Authorization: Bearer <token>` or `X-Sentinel-Token: <token>`.
- **Data Minimization:** Security events focus on request metadata, risk scores, decisions, and reasons rather than storing sensitive credentials or full payloads unnecessarily.

---

## Important Scope Notes

- SentinelProxy targets **Layer-7 (HTTP)** abuse such as rapid bursts, repetitive paths, and suspicious patterns. It is **not** a replacement for upstream network/volumetric DDoS protection.
- Test and simulate traffic only against your own local or explicitly authorized environments.
