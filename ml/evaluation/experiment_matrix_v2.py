import json
from typing import Dict, List, Sequence
from ml.evaluation.evaluate_baselines_v2 import compute_binary_metrics, evaluate_rule_baseline

def run_experiment_matrix(records: Sequence[Dict]) -> Dict[str, Dict]:
    rows = list(records)
    if not rows:
        return {}
    rule_metrics = evaluate_rule_baseline(rows)

    y_true = [0 if str(r.get("canonical_label", "NORMAL")).upper() == "NORMAL" else 1 for r in rows]

    # Variant A: Rules only
    pred_a = [
        1 if any(tok in (str(r.get("path", "")) + "?" + str(r.get("query", ""))).lower()
                   for tok in ("%2e%2e", "..", "/.env", "/.git", "union+select", "<script"))
        else 0
        for r in rows
    ]

    # Variant B: Rules + Isolation Forest (SHADOW/MONITOR signal combined conservatively)
    pred_b = [
        1 if (a or float(r.get("iso_score", 0.0) or 0.0) >= 0.85) else 0
        for a, r in zip(pred_a, rows)
    ]

    # Variant C: Rules + Supervised classifier (SHADOW signal combined conservatively)
    pred_c = [
        1 if (a or float(r.get("sup_risk", 0.0) or 0.0) >= 0.80) else 0
        for a, r in zip(pred_a, rows)
    ]

    # Variant D: Rules + Isolation Forest + Supervised classifier (policy-gated agreement or high-risk override)
    pred_d = [
        1 if (a or (float(r.get("iso_score", 0.0) or 0.0) >= 0.85 and float(r.get("sup_risk", 0.0) or 0.0) >= 0.70)) else 0
        for a, r in zip(pred_a, rows)
    ]

    return {
        "A_rules_only": {**compute_binary_metrics(y_true, pred_a), "baseline_ref": rule_metrics["f1"]},
        "B_rules_plus_isoforest": compute_binary_metrics(y_true, pred_b),
        "C_rules_plus_supervised": compute_binary_metrics(y_true, pred_c),
        "D_rules_plus_both": compute_binary_metrics(y_true, pred_d),
    }

def main() -> int:
    sample = [
        {"path": "/health", "query": "", "canonical_label": "NORMAL", "iso_score": 0.1, "sup_risk": 0.1},
        {"path": "/.env", "query": "", "canonical_label": "OTHER_SUPPORTED_ATTACK", "iso_score": 0.9, "sup_risk": 0.9},
        {"path": "/api/items", "query": "", "canonical_label": "NORMAL", "iso_score": 0.88, "sup_risk": 0.2},
        {"path": "/search", "query": "q=<script>1</script>", "canonical_label": "XSS", "iso_score": 0.7, "sup_risk": 0.95},
    ]
    print(json.dumps(run_experiment_matrix(sample), indent=2))
    return 0

if __name__ == "__main__":
    raise SystemExit(main())
