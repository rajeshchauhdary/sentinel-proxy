# SentinelProxy Implementation Plan

Prioritized backlog for taking SentinelProxy from `74de56f` to a complete open-source release.

## Priorities

1. **Documentation Foundation:** Add `PROJECT_STATUS.md`, `IMPLEMENTATION_PLAN.md`, `CHANGELOG.md`, and `DEVELOPMENT_LOG.md`, then align `README.md` and `docs/`.
2. **Public Homepage & Dashboard:** Add a dedicated `/` product overview and expand `/dashboard` views using live control-plane data only.
3. **Backend & ML Reliability:** Harden decision engine output, adaptive rate limiting, client reputation states, shadow mode, and admin feedback; add `proxy/cmd/backend` tests.
4. **Verification & Benchmarks:** Run end-to-end failure/fallback tests, verify Docker Compose startup (or record blockers), and publish real RPS/latency/resource measurements.
5. **Optional Future Work:** Model comparison/canary routing, control-plane LLM incident summaries (never in the live request path), richer observability, and Kubernetes/multi-proxy scaling.

## Doc Sync (2026-12-25 — `780e3f0`)
- IMPLEMENTED AND VERIFIED: 6-service Compose stack, pre-baked `ml-scorer`, `ML_MODE` 4-worker smoke runs, homepage/dashboard screenshots in `README.md`.
- PARTIALLY IMPLEMENTED: Shadow-mode recording verification, failure-injection evidence, multi-page dashboard parity.
- NOT STARTED: `p50`/`p95`/`p99` + CPU/mem benchmarks, admin TP/FP/TN/FN feedback workflow.
