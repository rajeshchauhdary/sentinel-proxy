import json
from dataclasses import dataclass
from pathlib import Path
from typing import Dict, List, Optional

CANONICAL_REQUEST_LABELS = {
    "normal": "NORMAL",
    "benign": "NORMAL",
    "sqli": "SQL_INJECTION",
    "sql_injection": "SQL_INJECTION",
    "xss": "XSS",
    "fileinclusion-ldf": "FILE_INCLUSION",
    "file_inclusion": "FILE_INCLUSION",
    "rce": "REMOTE_CODE_EXECUTION",
    "bruteforce": "OTHER_SUPPORTED_ATTACK",
    "anomalous": "OTHER_SUPPORTED_ATTACK",
}

@dataclass(frozen=True)
class FeatureSchemaSpec:
    schema_version: str = "v2-features-0.1"
    request_time_only: bool = True
    includes_response_fields: bool = False
    feature_names: tuple = (
        "method_code",
        "url_length",
        "path_depth",
        "query_param_count",
        "header_count",
        "content_length",
        "encoded_traversal_hits",
        "special_char_ratio",
    )

def normalize_label(source_label: str, allow_family_mapping: bool = False) -> str:
    key = (source_label or "").strip().lower()
    if key in ("normal", "benign"):
        return "NORMAL"
    if key in ("unknown", "unlabeled", ""):
        return "UNKNOWN"
    if not allow_family_mapping and key in ("sqli", "sql_injection", "xss", "fileinclusion-ldf", "file_inclusion", "rce"):
        return "OTHER_SUPPORTED_ATTACK"
    return CANONICAL_REQUEST_LABELS.get(key, "OTHER_SUPPORTED_ATTACK")

def extract_request_features(method: str, path: str, query: str = "", headers: Optional[Dict[str, str]] = None, body_len: int = 0) -> Dict[str, float]:
    hdrs = headers or {}
    clean_path = path or "/"
    depth = len([p for p in clean_path.split("/") if p])
    q_count = len([p for p in (query or "").split("&") if p]) if query else 0
    combined = f"{clean_path}?{query}".lower()
    enc_hits = sum(token in combined for token in ("%2e%2e", "..%2f", "%2f", "\\", "0x"))
    specials = sum(ch in combined for ch in ("'", "\"", "<", ">", ";", "|", "$", "`"))
    ratio = specials / max(1, len(combined))
    method_map = {"GET": 1.0, "POST": 2.0, "PUT": 3.0, "DELETE": 4.0, "HEAD": 5.0, "OPTIONS": 6.0, "PATCH": 7.0}
    return {
        "method_code": method_map.get((method or "GET").upper(), 0.0),
        "url_length": float(len(combined)),
        "path_depth": float(depth),
        "query_param_count": float(q_count),
        "header_count": float(len(hdrs)),
        "content_length": float(max(0, body_len)),
        "encoded_traversal_hits": float(enc_hits),
        "special_char_ratio": float(round(ratio, 6)),
    }

def main() -> int:
    spec = FeatureSchemaSpec()
    sample = extract_request_features("GET", "/%2e%2e/%2e%2e/etc/passwd", headers={"Host": "127.0.0.1"})
    assert sample["encoded_traversal_hits"] >= 1.0
    assert normalize_label("normal") == "NORMAL"
    assert normalize_label("sqli", allow_family_mapping=False) == "OTHER_SUPPORTED_ATTACK"
    assert normalize_label("sqli", allow_family_mapping=True) == "SQL_INJECTION"
    print(json.dumps({"schema": spec.schema_version, "sample_features": sample}, indent=2))
    return 0

if __name__ == "__main__":
    raise SystemExit(main())
