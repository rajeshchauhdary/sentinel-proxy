import json
from ml.evaluation.monitor_explain_v2 import build_explanation, check_feature_drift
from ml.training.train_supervised_v2 import evaluate_supervised_candidates

def test_explanation_includes_caveat_and_reasons():
    exp = build_explanation(
        "supervised-v2-shadow",
        "v2-rc1",
        "PATH_TRAVERSAL",
        0.88,
        {"encoded_traversal_hits": 2.0, "special_char_ratio": 0.05},
        "SHADOW_LOG",
    )
    assert exp["reasons"]
    assert "caveat" in exp

def test_feature_drift_detection():
    res = check_feature_drift({"path_depth": 2.0}, {"path_depth": 8.0}, rel_threshold=0.5)
    assert res["path_depth"]["drifted"] is True

def test_supervised_candidate_eval_runs_on_sample():
    rows = [
        {"method": "GET", "path": "/health", "query": "", "group_id": "g1", "canonical_label": "NORMAL"},
        {"method": "GET", "path": "/api/items", "query": "", "group_id": "g2", "canonical_label": "NORMAL"},
        {"method": "GET", "path": "/.env", "query": "", "group_id": "g3", "canonical_label": "OTHER_SUPPORTED_ATTACK"},
        {"method": "GET", "path": "/%2e%2e/etc/passwd", "query": "", "group_id": "g4", "canonical_label": "PATH_TRAVERSAL"},
        {"method": "POST", "path": "/login", "query": "", "group_id": "g5", "canonical_label": "NORMAL"},
        {"method": "GET", "path": "/search", "query": "q=<script>1</script>", "group_id": "g6", "canonical_label": "XSS"},
    ]
    out = evaluate_supervised_candidates(rows)
    assert isinstance(out, dict) and len(out) >= 1
