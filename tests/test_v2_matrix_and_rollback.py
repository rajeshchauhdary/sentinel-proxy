import json
from pathlib import Path
from ml.evaluation.experiment_matrix_v2 import run_experiment_matrix
from ml.training.behavioral_features_v2 import validate_policy_profile

def test_experiment_matrix_variants():
    rows = [
        {"path": "/health", "query": "", "canonical_label": "NORMAL", "iso_score": 0.1, "sup_risk": 0.1},
        {"path": "/.env", "query": "", "canonical_label": "OTHER_SUPPORTED_ATTACK", "iso_score": 0.9, "sup_risk": 0.9},
        {"path": "/api/items", "query": "", "canonical_label": "NORMAL", "iso_score": 0.88, "sup_risk": 0.2},
        {"path": "/search", "query": "q=<script>1</script>", "canonical_label": "XSS", "iso_score": 0.7, "sup_risk": 0.95},
    ]
    res = run_experiment_matrix(rows)
    assert set(res.keys()) == {"A_rules_only", "B_rules_plus_isoforest", "C_rules_plus_supervised", "D_rules_plus_both"}
    assert res["D_rules_plus_both"]["fpr"] <= res["B_rules_plus_isoforest"]["fpr"]

def test_policy_rollback_validation():
    doc = json.loads(Path("security/policies/profiles.v2.json").read_text(encoding="utf-8-sig"))
    doc["rollback_profile"] = "MISSING"
    bad = validate_policy_profile(doc, "BALANCED")
    assert bad["valid"] is False
