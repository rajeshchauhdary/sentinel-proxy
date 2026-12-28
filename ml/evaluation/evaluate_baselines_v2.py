import argparse
import csv
import hashlib
import json
from dataclasses import dataclass
from pathlib import Path
from typing import Dict, Iterable, List, Sequence, Tuple

def group_key_for_request(method: str, path: str, query: str = "", source_group: str = "") -> str:
    if source_group:
        return f"src:{source_group.strip()}"
    normalized_path = "/".join(seg for seg in (path or "/").lower().split("/") if seg)
    digest = hashlib.sha256(f"{(method or 'GET').upper()}|/{normalized_path}".encode("utf-8")).hexdigest()[:16]
    return f"req:{digest}"

def split_group_aware(
    records: Sequence[Dict],
    train_ratio: float = 0.7,
    val_ratio: float = 0.15,
) -> Tuple[List[Dict], List[Dict], List[Dict]]:
    assert 0.0 < train_ratio < 1.0 and 0.0 <= val_ratio < 1.0 and (train_ratio + val_ratio) < 1.0
    buckets: Dict[str, List[Dict]] = {}
    for rec in records:
        gk = group_key_for_request(
            rec.get("method", "GET"),
            rec.get("path", "/"),
            rec.get("query", ""),
            rec.get("group_id", ""),
        )
        buckets.setdefault(gk, []).append(rec)

    ordered_keys = sorted(buckets.keys())
    n = len(ordered_keys)
    train_end = int(n * train_ratio)
    val_end = train_end + int(n * val_ratio)

    train, val, test = [], [], []
    for idx, k in enumerate(ordered_keys):
        if idx < train_end:
            train.extend(buckets[k])
        elif idx < val_end:
            val.extend(buckets[k])
        else:
            test.extend(buckets[k])
    return train, val, test

def compute_binary_metrics(y_true: Sequence[int], y_pred: Sequence[int]) -> Dict[str, float]:
    assert len(y_true) == len(y_pred) and len(y_true) > 0
    tp = sum(1 for t, p in zip(y_true, y_pred) if t == 1 and p == 1)
    tn = sum(1 for t, p in zip(y_true, y_pred) if t == 0 and p == 0)
    fp = sum(1 for t, p in zip(y_true, y_pred) if t == 0 and p == 1)
    fn = sum(1 for t, p in zip(y_true, y_pred) if t == 1 and p == 0)

    total = len(y_true)
    accuracy = (tp + tn) / total
    precision = tp / (tp + fp) if (tp + fp) else 0.0
    recall = tp / (tp + fn) if (tp + fn) else 0.0
    fpr = fp / (fp + tn) if (fp + tn) else 0.0
    fnr = fn / (fn + tp) if (fn + tp) else 0.0
    f1 = (2 * precision * recall / (precision + recall)) if (precision + recall) else 0.0
    return {
        "accuracy": round(accuracy, 6),
        "precision": round(precision, 6),
        "recall": round(recall, 6),
        "f1": round(f1, 6),
        "fpr": round(fpr, 6),
        "fnr": round(fnr, 6),
    }

def evaluate_rule_baseline(records: Iterable[Dict]) -> Dict[str, float]:
    y_true, y_pred = [], []
    for r in records:
        label = str(r.get("canonical_label", "NORMAL")).upper()
        truth = 0 if label == "NORMAL" else 1
        path = (r.get("path", "") + "?" + r.get("query", "")).lower()
        pred = 1 if any(tok in path for tok in ("%2e%2e", "..", "/.env", "/.git", "union+select", "<script")) else 0
        y_true.append(truth)
        y_pred.append(pred)
    if not y_true:
        return {"accuracy": 0.0, "precision": 0.0, "recall": 0.0, "f1": 0.0, "fpr": 0.0, "fnr": 0.0}
    return compute_binary_metrics(y_true, y_pred)

def load_records(path: Path, group_key: str = "group_id") -> List[Dict]:
    suffix = path.suffix.lower()
    rows: List[Dict] = []
    if suffix == ".jsonl":
        for line in path.read_text(encoding="utf-8-sig").splitlines():
            if line.strip():
                rec = json.loads(line)
                if group_key and group_key != "group_id" and group_key in rec:
                    rec["group_id"] = rec[group_key]
                rows.append(rec)
    elif suffix == ".csv":
        with path.open("r", encoding="utf-8-sig", newline="") as f:
            for rec in csv.DictReader(f):
                if group_key and group_key != "group_id" and group_key in rec:
                    rec["group_id"] = rec[group_key]
                rows.append(rec)
    else:
        raise ValueError(f"Unsupported dataset format: {suffix}")
    return rows

def main() -> int:
    parser = argparse.ArgumentParser(description="Evaluate SentinelProxy V2 rule baseline with group-aware splits")
    parser.add_argument("--input", type=Path, default=None, help="Optional JSONL or CSV dataset path")
    parser.add_argument("--group-key", default="group_id", help="Field name used for leakage-safe grouping")
    args = parser.parse_args()

    if args.input:
        records = load_records(args.input, group_key=args.group_key)
    else:
        records = [
            {"method": "GET", "path": "/health", "query": "", "group_id": "g1", "canonical_label": "NORMAL"},
            {"method": "GET", "path": "/health", "query": "x=1", "group_id": "g1", "canonical_label": "NORMAL"},
            {"method": "GET", "path": "/.env", "query": "", "group_id": "g2", "canonical_label": "OTHER_SUPPORTED_ATTACK"},
            {"method": "GET", "path": "/%2e%2e/etc/passwd", "query": "", "group_id": "g3", "canonical_label": "PATH_TRAVERSAL"},
            {"method": "POST", "path": "/api/items", "query": "", "group_id": "g4", "canonical_label": "NORMAL"},
            {"method": "GET", "path": "/search", "query": "q=<script>1</script>", "group_id": "g5", "canonical_label": "XSS"},
        ]
    tr, va, te = split_group_aware(records)
    metrics = evaluate_rule_baseline(tr + va + te)
    print(json.dumps({"records": len(records), "splits": [len(tr), len(va), len(te)], "rule_baseline_metrics": metrics}, indent=2))
    return 0

if __name__ == "__main__":
    raise SystemExit(main())
