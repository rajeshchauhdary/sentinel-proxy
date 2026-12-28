# Changelog

- CHANGE-001: Organized and embedded four UI screenshots (homepage.png, dashboard-overview.png, environment.png, status.png) in README.md on main.
- CHANGE-002: Aligned documentation plan with SentinelProxy V2 master specification, enforcing sequential IDs and removing calendar dates from docs.

- CHANGE-003: Added starter dataset source manifest, security review checklist, and supervised ML plan for SentinelProxy V2.

- CHANGE-004: Fixed Windows PATH handling in control-plane pytest subprocess test, synced V2 root docs, and removed calendar dates from docker and testing docs.

- CHANGE-005: Inherited full process environment in control-plane pytest subprocess so Windows socket/runtime variables resolve cleanly.

- CHANGE-006: Inherited full os.environ and bypassed system HTTP proxy for loopback calls in control-plane pytest test.

- CHANGE-008: Verified Go tests (without cgo -race), ran live adversarial HTTP proxy checks (traversal, CL+TE smuggling, header spoofing, burst), and validated SQL TIMESTAMPTZ and TypeScript types.

- CHANGE-009: Built bin\sentinel.exe from proxy\cmd\sentinel and verified live adversarial HTTP socket checks (traversal, CL+TE framing, spoofed forwarding headers, rate-limit burst).

- CHANGE-010: Added dataset manifest validator (with utf-8-sig BOM handling), V2 policy profile definitions (SHADOW supervised default), and Go adversarial framing test scaffold.

- CHANGE-011: Added V2 request-time feature extraction and label normalization module (ml/training/prepare_features_v2.py) plus pytest coverage for V2 ML labels and SHADOW policy profiles.

- CHANGE-012: Added leakage-safe group-aware splitter and baseline metric evaluator (ml/evaluation/evaluate_baselines_v2.py) plus adversarial ML edge-case pytest tests.

- CHANGE-013: Added supervised candidate evaluator (ml/training/train_supervised_v2.py) and stripped date/phase/step labels from docs.

- CHANGE-014: Added explainability and feature-drift helpers (ml/evaluation/monitor_explain_v2.py) and pytest coverage for monitoring and supervised evaluation.

- CHANGE-015: Added supply-chain audit runner (scripts/security/supply_chain_audit.py) and increased LinearSVC max_iter to avoid convergence warnings on small test sets.

- CHANGE-016: Added behavioral feature extraction, policy guard validation, SECURITY.md, CONTRIBUTING.md, and pytest coverage.

- CHANGE-017: Added A/B/C/D experiment matrix evaluator and policy rollback validation tests.

- CHANGE-018: Added adversarial security tests covering SSRF backend URL validation, trusted-proxy XFF parsing, CL+TE framing detection, and control-plane auth/CRLF rejection.

- CHANGE-019: Added raw-socket TE+TE and CRLF adversarial proxy test and V2 security/ML GitHub Actions workflow.

- CHANGE-020: Installed pytest and scikit-learn in v2-security-ml.yml CI workflow and invoked python -m pytest.

- CHANGE-021: Removed pip cache dependency auto-detection from v2-security-ml.yml where no root requirements.txt or pyproject.toml exists.

- CHANGE-022: Added dashboard-typecheck job to v2-security-ml.yml so TypeScript type safety is enforced in CI alongside Python hygiene and pytest.

- CHANGE-023: Added Go unit tests for ambiguous CL+TE framing detection and untrusted peer IP resolution in proxy/cmd/sentinel/security_guards_test.go.

- CHANGE-024: Verified staged dataset manifests and completed group-aware baseline/supervised matrix evaluation prior to shadow promotion review.

- CHANGE-025: Added JSONL/CSV loader and --input / --group-key CLI arguments to ml/evaluation/evaluate_baselines_v2.py.

- CHANGE-026: Added pytest coverage for BOM-prefixed JSONL, CSV group-key mapping, and invalid format rejection in tests/test_v2_baseline_loader.py.

- CHANGE-027: Ignored local Parquet/JSONL dataset dumps under data/ while keeping data/manifests/sources.manifest.json tracked.
