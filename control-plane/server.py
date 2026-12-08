import argparse
import json
import os
import urllib.error
import urllib.request
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

DEFAULT_POLICIES = [
    {"id": 1, "name": "default-rate-limit", "type": "rate_limit", "mode": "enforce", "enabled": True},
    {"id": 2, "name": "ml-anomaly-detector", "type": "ml_anomaly", "mode": "monitor", "enabled": True},
    {"id": 3, "name": "scanner-ua-and-path-guard", "type": "security_rule", "mode": "enforce", "enabled": True},
]


def fetch_json(url: str, timeout: float = 1.5) -> dict | None:
    try:
        with urllib.request.urlopen(url, timeout=timeout) as resp:
            if 200 <= resp.status < 300:
                return json.loads(resp.read().decode("utf-8"))
    except Exception:
        return None
    return None


def read_recent_events(log_path: str, limit: int = 50) -> list[dict]:
    if not log_path or not os.path.exists(log_path):
        return []
    events = []
    try:
        with open(log_path, "r", encoding="utf-8") as f:
            for line in f:
                line = line.strip()
                if not line:
                    continue
                try:
                    events.append(json.loads(line))
                except Exception:
                    continue
    except Exception:
        return []
    return events[-limit:][::-1]


def read_models(registry_path: str) -> dict:
    if registry_path and os.path.exists(registry_path):
        try:
            with open(registry_path, "r", encoding="utf-8") as f:
                return json.load(f)
        except Exception:
            pass
    return {"active_version": "none", "models": []}


def make_handler(proxy_stats_url: str, event_log_path: str, registry_path: str):
    policies = [dict(p) for p in DEFAULT_POLICIES]

    class Handler(BaseHTTPRequestHandler):
        def _send_json(self, status: int, payload: object):
            raw = json.dumps(payload).encode("utf-8")
            self.send_response(status)
            self.send_header("Content-Type", "application/json")
            self.send_header("Access-Control-Allow-Origin", "*")
            self.send_header("Access-Control-Allow-Methods", "GET, POST, PUT, OPTIONS")
            self.send_header("Access-Control-Allow-Headers", "Content-Type")
            self.send_header("Content-Length", str(len(raw)))
            self.end_headers()
            self.wfile.write(raw)

        def do_OPTIONS(self):
            self.send_response(204)
            self.send_header("Access-Control-Allow-Origin", "*")
            self.send_header("Access-Control-Allow-Methods", "GET, POST, PUT, OPTIONS")
            self.send_header("Access-Control-Allow-Headers", "Content-Type")
            self.end_headers()

        def do_GET(self):
            path = self.path.split("?", 1)[0]
            if path == "/api/health":
                stats = fetch_json(proxy_stats_url)
                self._send_json(
                    200,
                    {
                        "status": "ok",
                        "proxy_reachable": stats is not None,
                        "proxy_stats_url": proxy_stats_url,
                    },
                )
            elif path == "/api/traffic/summary":
                stats = fetch_json(proxy_stats_url) or {
                    "total_requests": 0,
                    "allowed": 0,
                    "blocked_403": 0,
                    "rate_limited_429": 0,
                    "ml_anomalies_monitored": 0,
                    "ml_anomalies_blocked": 0,
                    "ml_errors": 0,
                    "avg_risk_score": 0.0,
                    "reasons": {},
                    "healthy_backends": [],
                }
                self._send_json(200, stats)
            elif path == "/api/security/events":
                self._send_json(200, {"events": read_recent_events(event_log_path)})
            elif path == "/api/policies":
                self._send_json(200, {"policies": policies})
            elif path == "/api/models":
                self._send_json(200, read_models(registry_path))
            else:
                self._send_json(404, {"error": "not found"})

        def do_PUT(self):
            path = self.path.split("?", 1)[0]
            if path.startswith("/api/policies/"):
                try:
                    pid = int(path.rsplit("/", 1)[1])
                except ValueError:
                    self._send_json(400, {"error": "invalid policy id"})
                    return
                length = int(self.headers.get("Content-Length", "0") or "0")
                body = json.loads(self.rfile.read(length).decode("utf-8") or "{}")
                for pol in policies:
                    if pol["id"] == pid:
                        if "mode" in body and body["mode"] in ("monitor", "shadow", "enforce"):
                            pol["mode"] = body["mode"]
                        if "enabled" in body and isinstance(body["enabled"], bool):
                            pol["enabled"] = body["enabled"]
                        self._send_json(200, pol)
                        return
                self._send_json(404, {"error": "policy not found"})
                return
            self._send_json(404, {"error": "not found"})

        def log_message(self, format, *args):
            return

    return Handler


def main():
    parser = argparse.ArgumentParser(description="SentinelProxy Control-Plane API")
    parser.add_argument("--host", default="0.0.0.0")
    parser.add_argument("--port", type=int, default=8090)
    parser.add_argument("--proxy-stats-url", default=os.environ.get("PROXY_STATS_URL", "http://127.0.0.1:8080/_sentinel/stats"))
    parser.add_argument("--event-log", default=os.environ.get("SECURITY_EVENT_LOG_PATH", "/tmp/sentinel_events.jsonl"))
    parser.add_argument("--registry", default=os.environ.get("ML_REGISTRY_PATH", "/mnt/z/sentinel-proxy/ml/models/registry.json"))
    args = parser.parse_args()

    srv = ThreadingHTTPServer((args.host, args.port), make_handler(args.proxy_stats_url, args.event_log, args.registry))
    print(f"SentinelProxy Control-Plane API listening on http://{args.host}:{args.port}")
    try:
        srv.serve_forever()
    except KeyboardInterrupt:
        pass
    finally:
        srv.server_close()


if __name__ == "__main__":
    main()
