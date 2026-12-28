# SentinelProxy Project Status

Status scale: IMPLEMENTED AND VERIFIED | IMPLEMENTED, NOT VERIFIED | PARTIALLY IMPLEMENTED | NOT STARTED | BLOCKED

## Current Phase
Phase 0 (Audit & Documentation Alignment) in progress for SentinelProxy V2.

## Feature Status
- Go reverse proxy and demo backend: IMPLEMENTED, NOT VERIFIED
- Python control plane API and audit/feedback routes: IMPLEMENTED, NOT VERIFIED
- Unsupervised baseline (isoforest-v1): IMPLEMENTED, NOT VERIFIED
- Next.js homepage and dashboard with four screenshots in docs/screenshots: IMPLEMENTED, NOT VERIFIED
- Supervised ML pipelines (request and behavioral classification): NOT STARTED
- Dataset manifests, ingestion, and leakage-safe splits: NOT STARTED
- Policy profiles (LEARNING, BALANCED, STRICT, CUSTOM) with rollback: NOT STARTED
- Model monitoring, drift checks, and explanations: NOT STARTED
- Supply-chain security (SBOM, dependency, container, secret scans): NOT STARTED
- End-to-end Docker Compose and full benchmark matrix (A/B/C/D): NOT STARTED

## Known Gaps and Risks
- Live runtime, test suites, and Docker Compose startup require fresh local verification before claiming readiness.
- isoforest-v1 is an unsupervised anomaly detector, not a supervised attack-family classifier.
- SentinelProxy does not replace Cloudflare, an enterprise WAF, or upstream DDoS scrubbing.
