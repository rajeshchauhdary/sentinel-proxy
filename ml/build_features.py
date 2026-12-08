import argparse
import csv
import math
from collections import Counter
from datetime import datetime


def parse_iso_seconds(ts_str: str) -> float:
    return datetime.fromisoformat(ts_str).timestamp()


def extract_features(rows: list[dict], window_size: int = 10) -> list[dict]:
    features = []
    if not rows:
        return features

    for start_idx in range(0, len(rows), window_size):
        chunk = rows[start_idx : start_idx + window_size]
        if len(chunk) < 2:
            continue

        times = [parse_iso_seconds(r["timestamp"]) for r in chunk]
        elapsed = max(times[-1] - times[0], 1e-3)
        rps = len(chunk) / elapsed

        intervals_ms = [(times[i] - times[i - 1]) * 1000.0 for i in range(1, len(times))]
        mean_interval = sum(intervals_ms) / len(intervals_ms)
        variance = sum((x - mean_interval) ** 2 for x in intervals_ms) / len(intervals_ms)
        std_interval = math.sqrt(variance)

        paths = [r["path"] for r in chunk]
        counts = Counter(paths)
        unique_paths = len(counts)
        most_common_count = counts.most_common(1)[0][1]
        repeated_path_ratio = most_common_count / len(chunk)

        statuses = [int(r["status"]) for r in chunk]
        err_4xx = sum(1 for s in statuses if 400 <= s < 500)
        err_4xx_ratio = err_4xx / len(chunk)

        latencies = [float(r["latency_ms"]) for r in chunk]
        mean_latency_ms = sum(latencies) / len(latencies)

        profiles = Counter(r["active_profile"] for r in chunk)
        dominant_profile = profiles.most_common(1)[0][0]

        features.append(
            {
                "window_start": chunk[0]["timestamp"],
                "window_requests": len(chunk),
                "requests_per_sec": round(rps, 3),
                "mean_interval_ms": round(mean_interval, 2),
                "std_interval_ms": round(std_interval, 2),
                "unique_paths": unique_paths,
                "repeated_path_ratio": round(repeated_path_ratio, 3),
                "err_4xx_ratio": round(err_4xx_ratio, 3),
                "mean_latency_ms": round(mean_latency_ms, 2),
                "profile": dominant_profile,
            }
        )

    return features


def main():
    parser = argparse.ArgumentParser(description="Build behavioral ML feature rows from simulator CSV")
    parser.add_argument("--in", dest="in_csv", required=True, help="Input simulator CSV path")
    parser.add_argument("--out", dest="out_csv", required=True, help="Output feature CSV path")
    parser.add_argument("--window", type=int, default=10, help="Number of requests per feature window")
    args = parser.parse_args()

    with open(args.in_csv, "r", encoding="utf-8") as f:
        rows = list(csv.DictReader(f))

    feat_rows = extract_features(rows, window_size=args.window)
    fieldnames = [
        "window_start",
        "window_requests",
        "requests_per_sec",
        "mean_interval_ms",
        "std_interval_ms",
        "unique_paths",
        "repeated_path_ratio",
        "err_4xx_ratio",
        "mean_latency_ms",
        "profile",
    ]
    with open(args.out_csv, "w", newline="", encoding="utf-8") as f:
        writer = csv.DictWriter(f, fieldnames=fieldnames)
        writer.writeheader()
        writer.writerows(feat_rows)

    print(f"Wrote {len(feat_rows)} feature windows to {args.out_csv}")


if __name__ == "__main__":
    main()
