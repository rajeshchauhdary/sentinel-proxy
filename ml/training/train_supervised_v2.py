import json
from pathlib import Path
from typing import Dict, List, Sequence
from ml.evaluation.evaluate_baselines_v2 import compute_binary_metrics, split_group_aware
from ml.training.prepare_features_v2 import extract_request_features, normalize_label

def records_to_xy(records: Sequence[Dict], allow_family: bool = False):
    X, y = [], []
    for r in records:
        feats = extract_request_features(
            r.get("method", "GET"),
            r.get("path", "/"),
            r.get("query", ""),
            headers=r.get("headers") or {},
            body_len=int(r.get("body_len", 0) or 0),
        )
        X.append([
            feats["method_code"],
            feats["url_length"],
            feats["path_depth"],
            feats["query_param_count"],
            feats["header_count"],
            feats["content_length"],
            feats["encoded_traversal_hits"],
            feats["special_char_ratio"],
        ])
        canon = normalize_label(str(r.get("canonical_label", "NORMAL")), allow_family_mapping=allow_family)
        y.append(0 if canon == "NORMAL" else 1)
    return X, y

def evaluate_supervised_candidates(records: Sequence[Dict]) -> Dict[str, Dict[str, float]]:
    train, _, test = split_group_aware(list(records))
    if not train or not test:
        return {}
    X_tr, y_tr = records_to_xy(train)
    X_te, y_te = records_to_xy(test)
    if len(set(y_tr)) < 2:
        return {}

    results: Dict[str, Dict[str, float]] = {}
    try:
        from sklearn.ensemble import ExtraTreesClassifier, RandomForestClassifier
        from sklearn.linear_model import LogisticRegression
        from sklearn.svm import LinearSVC

        candidates = {
            "logistic_regression": LogisticRegression(max_iter=500),
            "random_forest": RandomForestClassifier(n_estimators=50, random_state=42),
            "extra_trees": ExtraTreesClassifier(n_estimators=50, random_state=42),
            "linear_svm": LinearSVC(max_iter=5000, random_state=42),
        }
        for name, clf in candidates.items():
            clf.fit(X_tr, y_tr)
            preds = clf.predict(X_te).tolist()
            results[name] = compute_binary_metrics(y_te, preds)
    except ImportError:
        preds = [1 if (row[6] > 0 or row[7] > 0.15) else 0 for row in X_te]
        results["heuristic_fallback"] = compute_binary_metrics(y_te, preds)
    return results

def main() -> int:
    sample = [
        {"method": "GET", "path": "/health", "query": "", "group_id": "g1", "canonical_label": "NORMAL"},
        {"method": "GET", "path": "/api/items", "query": "", "group_id": "g2", "canonical_label": "NORMAL"},
        {"method": "GET", "path": "/.env", "query": "", "group_id": "g3", "canonical_label": "OTHER_SUPPORTED_ATTACK"},
        {"method": "GET", "path": "/%2e%2e/etc/passwd", "query": "", "group_id": "g4", "canonical_label": "PATH_TRAVERSAL"},
        {"method": "POST", "path": "/login", "query": "", "group_id": "g5", "canonical_label": "NORMAL"},
        {"method": "GET", "path": "/search", "query": "q=<script>1</script>", "group_id": "g6", "canonical_label": "XSS"},
    ]
    print(json.dumps(evaluate_supervised_candidates(sample), indent=2))
    return 0

if __name__ == "__main__":
    raise SystemExit(main())
