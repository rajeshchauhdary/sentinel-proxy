import argparse
import csv
import joblib
import numpy as np
from sklearn.ensemble import IsolationForest
from sklearn.metrics import f1_score, precision_score, recall_score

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


def main():
    parser = argparse.ArgumentParser(description="Train Isolation Forest anomaly detector on traffic features")
    parser.add_argument("--in", dest="in_csvs", nargs="+", required=True, help="One or more feature CSV files")
    parser.add_argument("--out-model", default="/mnt/z/sentinel-proxy/ml/models/isolation_forest.joblib", help="Output joblib path")
    parser.add_argument("--contamination", type=float, default=0.2, help="Expected anomaly fraction")
    args = parser.parse_args()

    rows = load_feature_rows(args.in_csvs)
    if len(rows) < 5:
        raise SystemExit("Need at least 5 feature rows to train Isolation Forest")

    X = np.array([[float(r[col]) for col in FEATURE_COLS] for r in rows], dtype=float)
    model = IsolationForest(contamination=args.contamination, random_state=42)
    model.fit(X)

    # IsolationForest returns -1 for anomalies and 1 for normal/inliers
    preds = model.predict(X)
    y_pred_anom = (preds == -1).astype(int)

    if "profile" in rows[0] and any(r.get("profile") for r in rows):
        y_true_anom = np.array([0 if r.get("profile") == "normal" else 1 for r in rows], dtype=int)
        if y_true_anom.sum() > 0 and y_pred_anom.sum() > 0:
            p = precision_score(y_true_anom, y_pred_anom, zero_division=0)
            r = recall_score(y_true_anom, y_pred_anom, zero_division=0)
            f1 = f1_score(y_true_anom, y_pred_anom, zero_division=0)
            print(f"Training sanity metrics (non-normal as anomaly): precision={p:.3f} recall={r:.3f} f1={f1:.3f}")

    joblib.dump({"model": model, "features": FEATURE_COLS}, args.out_model)
    print(f"Saved model bundle to {args.out_model} (rows={len(rows)})")


if __name__ == "__main__":
    main()
