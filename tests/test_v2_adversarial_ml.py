from ml.evaluation.evaluate_baselines_v2 import (
    compute_binary_metrics,
    evaluate_rule_baseline,
    split_group_aware,
)
from ml.training.prepare_features_v2 import extract_request_features, normalize_label

def test_group_aware_split_prevents_group_leakage():
    rows = [
        {"method": "GET", "path": "/login", "query": "", "group_id": "campaign-a", "canonical_label": "NORMAL"},
        {"method": "GET", "path": "/login", "query": "a=1", "group_id": "campaign-a", "canonical_label": "NORMAL"},
        {"method": "GET", "path": "/.env", "query": "", "group_id": "campaign-b", "canonical_label": "OTHER_SUPPORTED_ATTACK"},
        {"method": "GET", "path": "/etc/passwd", "query": "", "group_id": "campaign-c", "canonical_label": "PATH_TRAVERSAL"},
        {"method": "GET", "path": "/api", "query": "", "group_id": "campaign-d", "canonical_label": "NORMAL"},
        {"method": "GET", "path": "/search", "query": "q=<script>x</script>", "group_id": "campaign-e", "canonical_label": "XSS"},
    ]
    tr, va, te = split_group_aware(rows)
    tr_groups = {r["group_id"] for r in tr}
    va_groups = {r["group_id"] for r in va}
    te_groups = {r["group_id"] for r in te}
    assert not (tr_groups & va_groups)
    assert not (tr_groups & te_groups)
    assert not (va_groups & te_groups)

def test_adversarial_feature_edge_cases():
    feats = extract_request_features("", "", "", headers=None, body_len=-500)
    assert feats["content_length"] == 0.0
    assert feats["header_count"] == 0.0
    assert feats["url_length"] >= 1.0
    assert normalize_label("   ") == "UNKNOWN"

def test_binary_metrics_handles_zero_division():
    m = compute_binary_metrics([0, 0], [0, 0])
    assert m["precision"] == 0.0
    assert m["recall"] == 0.0
    assert m["f1"] == 0.0
    assert evaluate_rule_baseline([])["accuracy"] == 0.0
