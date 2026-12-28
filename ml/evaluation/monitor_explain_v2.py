import json
from typing import Dict, List

def build_explanation(
    model_name: str,
    model_version: str,
    predicted_class: str,
    risk_score: float,
    features: Dict[str, float],
    decision: str,
) -> Dict:
    reasons: List[str] = []
    if features.get("encoded_traversal_hits", 0.0) > 0:
        reasons.append("encoded path or traversal tokens observed in request")
    if features.get("special_char_ratio", 0.0) > 0.15:
        reasons.append("elevated special-character density in request URI/query")
    if features.get("content_length", 0.0) > 1048576:
        reasons.append("large request payload size")
    if not reasons:
        reasons.append("no high-weight lexical or structural anomaly triggers")
    return {
        "model_name": model_name,
        "model_version": model_version,
        "predicted_class": predicted_class,
        "risk_score": round(float(risk_score), 4),
        "decision": decision,
        "reasons": reasons,
        "caveat": "Feature explanations assist review and do not prove malicious intent.",
    }

def check_feature_drift(
    baseline_means: Dict[str, float],
    current_means: Dict[str, float],
    rel_threshold: float = 0.5,
) -> Dict[str, Dict]:
    report: Dict[str, Dict] = {}
    for k, base in baseline_means.items():
        cur = current_means.get(k, base)
        denom = max(abs(base), 1e-6)
        delta_ratio = abs(cur - base) / denom
        report[k] = {
            "baseline": base,
            "current": cur,
            "delta_ratio": round(delta_ratio, 4),
            "drifted": delta_ratio >= rel_threshold,
        }
    return report

def main() -> int:
    exp = build_explanation(
        "isoforest-v1",
        "v1",
        "ANOMALY_CANDIDATE",
        0.72,
        {"encoded_traversal_hits": 1.0, "special_char_ratio": 0.2},
        "SHADOW_LOG",
    )
    drift = check_feature_drift({"url_length": 24.0}, {"url_length": 80.0})
    print(json.dumps({"explanation": exp, "drift": drift}, indent=2))
    return 0

if __name__ == "__main__":
    raise SystemExit(main())
