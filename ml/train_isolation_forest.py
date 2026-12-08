import argparse
import csv
import json
import os
from datetime import datetime, timezone
import joblib
import numpy as np
from sklearn.ensemble import IsolationForest
from sklearn.metrics import f1_score, precision_score, recall_score
from sklearn.model_selection import train_test_split

FEATURE_COLS = [
    "requests_per_sec",
    "mean_interval_ms",
    "std_interval_ms",
    "unique_paths",
    "repeated_path_ratio",
    "err_4xx_ratio",
    "mean_latency_ms",
]


def load_feature_rows(csv_paths: list[str]) -> list[dict]:
    rows = []
    for path in csv_paths:
        with open(path, "r", encoding="utf-8") as f:
            rows.extend(csv.DictReader(f))
    return rows


def compute_metrics(y_true: np.ndarray, y_pred: np.ndarray) -> dict[str, float]:
    precision = float(precision_score(y_true, y_pred, zero_division=0))
    recall = float(recall_score(y_true, y_pred, zero_division=0))
    f1 = float(f1_score(y_true, y_pred, zero_division=0))

    negatives = (y_true == 0)
    if np.any(negatives):
        fpr = float(np.sum((y_pred == 1) & negatives) / np.sum(negatives))
    else:
        fpr = 0.0

    return {
        "precision": round(precision, 4),
        "recall": round(recall, 4),
        "f1_score": round(f1, 4),
        "false_positive_rate": round(fpr, 4),
    }


def update_registry(registry_path: str, entry: dict) -> None:
    os.makedirs(os.path.dirname(registry_path), exist_ok=True)
    data = {"active_version": entry["version"], "models": []}
    if os.path.exists(registry_path):
        try:
            with open(registry_path, "r", encoding="utf-8") as f:
                existing = json.load(f)
                if isinstance(existing, dict):
                    data["models"] = existing.get("models", []) if isinstance(existing.get("models"), list) else []
        except Exception:
            pass

    data["models"] = [m for m in data["models"] if m.get("version") != entry["version"]]
    data["models"].append(entry)
    data["active_version"] = entry["version"]

    with open(registry_path, "w", encoding="utf-8") as f:
        json.dump(data, f, indent=2)


def main():
    parser = argparse.ArgumentParser(description="Train and version Isolation Forest anomaly detector")
    parser.add_argument("--in", dest="in_csvs", nargs="+", required=True, help="One or more feature CSV files")
    parser.add_argument("--out-model", default="/mnt/z/sentinel-proxy/ml/models/isolation_forest.joblib", help="Output joblib path")
    parser.add_argument("--version", default="isoforest-v1", help="Model version identifier")
    parser.add_argument("--contamination", type=float, default=0.2, help="Expected anomaly fraction")
    parser.add_argument("--test-size", type=float, default=0.25, help="Holdout split fraction when >= 8 rows")
    parser.add_argument("--registry", default="/mnt/z/sentinel-proxy/ml/models/registry.json", help="Model registry JSON path")
    args = parser.parse_args()

    rows = load_feature_rows(args.in_csvs)
    if len(rows) < 5:
        raise SystemExit("Need at least 5 feature rows to train Isolation Forest")

    X = np.array([[float(r[col]) for col in FEATURE_COLS] for r in rows], dtype=float)
    has_labels = "profile" in rows[0] and any(r.get("profile") for r in rows)
    y_true = np.array([0 if r.get("profile") == "normal" else 1 for r in rows], dtype=int) if has_labels else None

    unique_classes, counts = np.unique(y_true, return_counts=True) if has_labels else (np.array([]), np.array([]))
    can_stratify = has_labels and len(rows) >= 8 and len(unique_classes) > 1 and np.all(counts >= 2)
    if can_stratify:
        X_train, X_eval, y_train, y_eval = train_test_split(
            X, y_true, test_size=args.test_size, random_state=42, stratify=y_true
        )
        eval_split = "holdout_stratified"
    elif has_labels and len(rows) >= 8:
        X_train, X_eval, y_train, y_eval = train_test_split(
            X, y_true, test_size=args.test_size, random_state=42
        )
        eval_split = "holdout_unstratified"
    else:
        X_train, X_eval, y_eval = X, X, y_true
        eval_split = "full_sample"

    model = IsolationForest(contamination=args.contamination, random_state=42)
    model.fit(X_train)

    metrics = None
    if y_eval is not None:
        eval_preds = (model.predict(X_eval) == -1).astype(int)
        metrics = compute_metrics(y_eval, eval_preds)
        print(
            f"Evaluation ({eval_split}, rows={len(X_eval)}): "
            f"precision={metrics['precision']:.4f} recall={metrics['recall']:.4f} "
            f"f1={metrics['f1_score']:.4f} fpr={metrics['false_positive_rate']:.4f}"
        )

    os.makedirs(os.path.dirname(args.out_model), exist_ok=True)
    bundle = {
        "model": model,
        "features": FEATURE_COLS,
        "version": args.version,
        "contamination": args.contamination,
        "metrics": metrics,
    }
    joblib.dump(bundle, args.out_model)

    versioned_path = os.path.join(os.path.dirname(args.out_model), f"{args.version}.joblib")
    if os.path.abspath(versioned_path) != os.path.abspath(args.out_model):
        joblib.dump(bundle, versioned_path)

    registry_entry = {
        "version": args.version,
        "algorithm": "IsolationForest",
        "features": FEATURE_COLS,
        "contamination": args.contamination,
        "total_rows": len(rows),
        "train_rows": int(len(X_train)),
        "eval_rows": int(len(X_eval)),
        "eval_split": eval_split,
        "metrics": metrics,
        "model_path": args.out_model,
        "versioned_model_path": versioned_path,
        "updated_at": datetime.now(timezone.utc).isoformat(),
    }
    update_registry(args.registry, registry_entry)
    print(f"Saved model bundle to {args.out_model} and updated registry {args.registry} (version={args.version})")


if __name__ == "__main__":
    main()
