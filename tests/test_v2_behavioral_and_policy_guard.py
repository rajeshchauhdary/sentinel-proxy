import json
from pathlib import Path
from ml.training.behavioral_features_v2 import extract_behavioral_features, validate_policy_profile

def test_behavioral_features_empty_and_login_burst():
    assert extract_behavioral_features([])["event_count"] == 0.0
    feats = extract_behavioral_features([
        {"path": "/login", "status": 401},
        {"path": "/login", "status": 429},
    ])
    assert feats["login_attempt_count"] == 2.0
    assert feats["failed_request_ratio"] == 1.0

def test_policy_validation_rejects_disabled_admin_token():
    doc = json.loads(Path("security/policies/profiles.v2.json").read_text(encoding="utf-8-sig"))
    ok = validate_policy_profile(doc, "STRICT")
    assert ok["valid"] is True
    doc["profiles"]["CUSTOM"]["require_admin_token"] = False
    bad = validate_policy_profile(doc, "CUSTOM")
    assert bad["valid"] is False
