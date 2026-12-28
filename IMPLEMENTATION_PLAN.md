# SentinelProxy V2 Implementation Plan

1. Audit: Inspect repository state, preserve changes, verify baseline status.
2. Security Review: Audit framing, forwarding headers, SSRF, auth, logging redaction, and container defaults.
3. Dataset Research & Ingestion: Verify licenses, build manifests, keep raw files out of Git.
4. Data Preparation: Normalize labels, deduplicate, prevent leakage, engineer request-time features.
5. Supervised Training: Compare baselines (Logistic Regression, Random Forest, Extra Trees, Linear SVM) with per-class and cross-dataset metrics.
6. Registry & Integration: Keep isoforest-v1, integrate supervised model in SHADOW mode with fail-open fallback.
7. Security Hardening: Apply verified fixes and regression tests.
8. V2 Improvements: Add monitoring/explanations, policy profiles with rollback, and SBOM/scan workflows.
9. Database & Timestamps: Enforce UTC TIMESTAMPTZ indexes and chronological queries; keep docs date-free.
10. Testing & Benchmarks: Run unit, integration, ML, security, failure, and A/B/C/D benchmarks.
11. Release Docs: Sync README.md, SECURITY.md, CONTRIBUTING.md, docs/*, and status logs.
