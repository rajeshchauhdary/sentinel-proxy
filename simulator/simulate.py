import argparse
import csv
import random
import time
import urllib.error
import urllib.request
from datetime import datetime, timezone


def send_request(base_url: str, method: str, path: str, user_agent: str, timeout: float = 2.0):
    url = base_url.rstrip("/") + path
    req = urllib.request.Request(url=url, method=method, headers={"User-Agent": user_agent})
    start = time.perf_counter()
    status = 0
    try:
        with urllib.request.urlopen(req, timeout=timeout) as resp:
            status = resp.status
    except urllib.error.HTTPError as exc:
        status = exc.code
    except Exception:
        status = 0
    latency_ms = (time.perf_counter() - start) * 1000.0
    return status, latency_ms


def run_scenario(base_url: str, scenario: str, duration: int, out_csv: str | None):
    deadline = time.monotonic() + duration
    rows = []
    req_idx = 0

    while time.monotonic() < deadline:
        req_idx += 1
        active = scenario
        if scenario == "mixed":
            active = random.choices(
                ["normal", "bot", "login-abuse", "flood"],
                weights=[0.5, 0.2, 0.15, 0.15],
                k=1,
            )[0]

        if active == "normal":
            method = "GET"
            path = random.choice(["/health", "/api/products", "/api/search?q=laptop"])
            ua = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) SentinelSim/1.0"
            sleep_sec = random.uniform(0.25, 0.75)
        elif active == "bot":
            method = "GET"
            path = "/api/products"
            ua = "python-bot-scraper/1.0"
            sleep_sec = 0.08
        elif active == "login-abuse":
            method = "POST"
            path = "/login"
            ua = "Mozilla/5.0 CredentialTester/1.0"
            sleep_sec = 0.05
        else:  # flood
            method = "GET"
            path = random.choice(["/api/search?q=test", "/api/products", "/health"])
            ua = "SentinelFloodSim/1.0"
            sleep_sec = 0.01

        status, latency_ms = send_request(base_url, method, path, ua)
        ts = datetime.now(timezone.utc).isoformat()
        rows.append([ts, scenario, active, method, path, status, round(latency_ms, 2)])

        if req_idx % 20 == 0:
            print(f"[{active}] sent={req_idx} last_status={status} last_latency={latency_ms:.1f}ms")

        time.sleep(sleep_sec)

    if out_csv:
        with open(out_csv, "w", newline="", encoding="utf-8") as f:
            writer = csv.writer(f)
            writer.writerow(["timestamp", "requested_scenario", "active_profile", "method", "path", "status", "latency_ms"])
            writer.writerows(rows)
        print(f"Saved {len(rows)} rows to {out_csv}")
    else:
        print(f"Completed {len(rows)} requests for scenario={scenario}")


def main():
    parser = argparse.ArgumentParser(description="Controlled local SentinelProxy traffic simulator")
    parser.add_argument("--url", default="http://127.0.0.1:8080", help="Proxy base URL")
    parser.add_argument(
        "--scenario",
        default="normal",
        choices=["normal", "bot", "login-abuse", "flood", "mixed"],
        help="Traffic scenario to simulate",
    )
    parser.add_argument("--duration", type=int, default=5, help="Duration in seconds")
    parser.add_argument("--out", default=None, help="Optional CSV output path")
    args = parser.parse_args()
    run_scenario(args.url, args.scenario, args.duration, args.out)


if __name__ == "__main__":
    main()
