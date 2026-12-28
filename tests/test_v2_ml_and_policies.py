import json
from pathlib import Path
from ml.training.prepare_features_v2 import extract_request_features, normalize_label

def test_v2_label_normalization_respects_family_flag():
    assert normalize_label("normal") == "NORMAL"
    assert normalize_label("unknown") == "UNKNOWN"
    assert normalize_label("sqli", allow_family_mapping=False) == "OTHER_SUPPORTED_ATTACK"
    assert normalize_label("sqli", allow_family_mapping=True) == "SQL_INJECTION"

def test_v2_request_features_detect_encoded_traversal():
    feats = extract_request_features("GET", "/%2e%2e/%2e%2e/etc/passwd", headers={"Host": "127.0.0.1"})
    assert feats["encoded_traversal_hits"] >= 1.0
    assert feats["path_depth"] >= 2.0

def test_v2_policy_profiles_default_to_shadow_supervised():
    profiles_path = Path("security/policies/profiles.v2.json")
    data = json.loads(profiles_path.read_text(encoding="utf-8-sig"))
    for name in ("LEARNING", "BALANCED", "STRICT", "CUSTOM"):
        assert name in data["profiles"]
        assert data["profiles"][name]["supervised_mode"] == "SHADOW"
