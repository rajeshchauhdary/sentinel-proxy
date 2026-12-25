import argparse
import json
import os
from pathlib import Path
import urllib.request
from collections import defaultdict
from datetime import datetime, timezone
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

DEFAULT_POLICIES = [
    {"id": 1, "name": "default-rate-limit", "type": "rate_limit", "mode": "enforce", "enabled": True},
    {"id": 2, "name": "ml-anomaly-detector", "type": "ml_anomaly", "mode": "monitor", "enabled": True},
    {"id": 3, "name": "scanner-ua-and-path-guard", "type": "security_rule", "mode": "enforce", "enabled": True},
]


def now_iso() -> str:
    return datetime.now(timezone.utc).isoformat()


def fetch_json(url: str, timeout: float = 1.5) -> dict | None:
    try:
        with urllib.request.urlopen(url, timeout=timeout) as resp:
            if 200 <= resp.status < 300:
                return json.loads(resp.read().decode("utf-8"))
    except Exception:
        return None
    return None


def read_all_events(log_path: str) -> list[dict]:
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
                    ev = json.loads(line)
                    if isinstance(ev, dict):
                        events.append(ev)
                except Exception:
                    continue
    except Exception:
        return []
    return events


def derive_clients(events: list[dict]) -> list[dict]:
    grouped: dict[str, dict] = {}
    for ev in events:
        ip = str(ev.get("client_ip") or "unknown")
        risk = float(ev.get("risk_score") or 0.0)
        decision = str(ev.get("decision") or "")
        ts = str(ev.get("timestamp") or "")
        entry = grouped.setdefault(
            ip,
            {
                "client_ip": ip,
                "events_count": 0,
                "blocked_count": 0,
                "throttled_count": 0,
                "max_risk_score": 0.0,
                "avg_risk_score": 0.0,
                "_risk_sum": 0.0,
                "last_seen": ts,
                "status": "NORMAL",
            },
        )
        entry["events_count"] += 1
        entry["_risk_sum"] += risk
        if risk > entry["max_risk_score"]:
            entry["max_risk_score"] = round(risk, 4)
        if "403" in decision or "BLOCK" in decision:
            entry["blocked_count"] += 1
        if "429" in decision or "THROTTLE" in decision:
            entry["throttled_count"] += 1
        if ts >= entry["last_seen"]:
            entry["last_seen"] = ts

    result = []
    for item in grouped.values():
        cnt = max(item["events_count"], 1)
        item["avg_risk_score"] = round(item.pop("_risk_sum") / cnt, 4)
        if item["blocked_count"] > 0 or item["max_risk_score"] >= 0.8:
            item["status"] = "HIGH_RISK"
        elif item["throttled_count"] > 0 or item["max_risk_score"] >= 0.45:
            item["status"] = "THROTTLED_OR_SUSPICIOUS"
        else:
            item["status"] = "NORMAL"
        result.append(item)

    result.sort(key=lambda x: (x["max_risk_score"], x["events_count"]), reverse=True)
    return result


def derive_endpoints(events: list[dict]) -> list[dict]:
    grouped: dict[str, dict] = {}
    for ev in events:
        ep = str(ev.get("path") or "/")
        risk = float(ev.get("risk_score") or 0.0)
        latency = float(ev.get("latency_ms") or 0.0)
        decision = str(ev.get("decision") or "")
        entry = grouped.setdefault(
            ep,
            {
                "endpoint": ep,
                "requests": 0,
                "blocked_count": 0,
                "throttled_count": 0,
                "_risk_sum": 0.0,
                "_lat_sum": 0.0,
            },
        )
        entry["requests"] += 1
        entry["_risk_sum"] += risk
        entry["_lat_sum"] += latency
        if "403" in decision or "BLOCK" in decision:
            entry["blocked_count"] += 1
        if "429" in decision or "THROTTLE" in decision:
            entry["throttled_count"] += 1

    result = []
    for item in grouped.values():
        cnt = max(item["requests"], 1)
        avg_risk = round(item.pop("_risk_sum") / cnt, 4)
        avg_lat = round(item.pop("_lat_sum") / cnt, 2)
        level = "HIGH" if (item["blocked_count"] > 0 or avg_risk >= 0.7) else ("MEDIUM" if (item["throttled_count"] > 0 or avg_risk >= 0.35) else "LOW")
        item["avg_risk_score"] = avg_risk
        item["avg_latency_ms"] = avg_lat
        item["risk_level"] = level
        result.append(item)

    result.sort(key=lambda x: (x["requests"], x["avg_risk_score"]), reverse=True)
    return result


def derive_incidents(events: list[dict]) -> list[dict]:
    buckets: dict[tuple[str, str], list[dict]] = defaultdict(list)
    for ev in events:
        decision = str(ev.get("decision") or "")
        if "403" in decision or "BLOCK" in decision or "429" in decision or "THROTTLE" in decision:
            key = (str(ev.get("path") or "/"), str(ev.get("reason") or "policy_trigger"))
            buckets[key].append(ev)

    incidents = []
    idx = 1001
    for (endpoint, reason), items in buckets.items():
        items_sorted = sorted(items, key=lambda e: str(e.get("timestamp") or ""))
        risks = [float(e.get("risk_score") or 0.0) for e in items_sorted]
        peak_risk = max(risks) if risks else 0.0
        clients = sorted({str(e.get("client_ip") or "unknown") for e in items_sorted})
        incidents.append(
            {
                "id": f"INC-{idx}",
                "endpoint": endpoint,
                "reason": reason,
                "severity": "HIGH" if peak_risk >= 0.75 else "MEDIUM",
                "event_count": len(items_sorted),
                "peak_risk_score": round(peak_risk, 4),
                "clients_count": len(clients),
                "clients": clients[:10],
                "start_time": items_sorted[0].get("timestamp", ""),
                "end_time": items_sorted[-1].get("timestamp", ""),
                "mitigation": "Adaptive throttle / rule block active",
                "status": "ACTIVE",
            }
        )
        idx += 1

    incidents.sort(key=lambda x: (x["peak_risk_score"], x["event_count"]), reverse=True)
    return incidents


def read_models(registry_path: str) -> dict:
    if registry_path and os.path.exists(registry_path):
        try:
            with open(registry_path, "r", encoding="utf-8") as f:
                return json.load(f)
        except Exception:
            pass
    return {"active_version": "none", "models": []}



def append_jsonl(path: str, record: dict):
    target = Path(path)
    target.parent.mkdir(parents=True, exist_ok=True)
    with target.open('a', encoding='utf-8') as f:
        f.write(json.dumps(record) + '\n')

def read_jsonl(path: str, limit: int = 200) -> list[dict]:
    target = Path(path)
    if not target.exists():
        return []
    rows = []
    for line in target.read_text(encoding='utf-8').splitlines():
        line = line.strip()
        if not line:
            continue
        try:
            rows.append(json.loads(line))
        except json.JSONDecodeError:
            continue
    return rows[-limit:]

def make_handler(proxy_stats_url: str, event_log_path: str, registry_path: str, api_token: str = "", feedback_log_path: str = "/tmp/sentinel_feedback.jsonl", audit_log_path: str = "/tmp/sentinel_audit.jsonl"):
    policies = [dict(p) for p in DEFAULT_POLICIES]
    registry_state = read_models(registry_path)
    audit_logs: list[dict] = read_jsonl(audit_log_path, 100)[::-1]
    feedback_records: list[dict] = read_jsonl(feedback_log_path, 500)

    def record_audit(action: str, target: str, details: dict):
        entry = {
            "action": action,
            "target": target,
            "details": details,
            "timestamp": datetime.now(timezone.utc).isoformat(),
        }
        audit_logs.insert(0, entry)
        del audit_logs[100:]
        append_jsonl(audit_log_path, entry)

    class Handler(BaseHTTPRequestHandler):
        def _is_authorized(self) -> bool:
            if not api_token:
                return True
            auth = self.headers.get("Authorization", "")
            custom = self.headers.get("X-Sentinel-Token", "")
            return auth == f"Bearer {api_token}" or custom == api_token

        def _send_json(self, status: int, payload: object):
            raw = json.dumps(payload).encode("utf-8")
            self.send_response(status)
            self.send_header("Content-Type", "application/json")
            self.send_header("X-Content-Type-Options", "nosniff")
            self.send_header("X-Frame-Options", "DENY")
            self.send_header("Access-Control-Allow-Origin", "*")
            self.send_header("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
            self.send_header("Access-Control-Allow-Headers", "Content-Type, Authorization, X-Sentinel-Token")
            self.send_header("Content-Length", str(len(raw)))
            self.end_headers()
            self.wfile.write(raw)

        def _send_text(self, status: int, text: str, content_type: str = "text/plain; version=0.0.4"):
            raw = text.encode("utf-8")
            self.send_response(status)
            self.send_header("Content-Type", content_type)
            self.send_header("X-Content-Type-Options", "nosniff")
            self.send_header("Access-Control-Allow-Origin", "*")
            self.send_header("Content-Length", str(len(raw)))
            self.end_headers()
            self.wfile.write(raw)

        def do_OPTIONS(self):
            self.send_response(204)
            self.send_header("Access-Control-Allow-Origin", "*")
            self.send_header("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
            self.send_header("Access-Control-Allow-Headers", "Content-Type, Authorization, X-Sentinel-Token")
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
                        "auth_enabled": bool(api_token),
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
            elif path == "/api/traffic/live" or path == "/api/security/events":
                all_events = read_all_events(event_log_path)
                self._send_json(200, {"events": all_events[-50:][::-1]})
            elif path == "/api/security/incidents":
                all_events = read_all_events(event_log_path)
                self._send_json(200, {"incidents": derive_incidents(all_events)})
            elif path == "/api/clients":
                all_events = read_all_events(event_log_path)
                self._send_json(200, {"clients": derive_clients(all_events)})
            elif path.startswith("/api/clients/"):
                client_ip = path.split("/api/clients/", 1)[1]
                clients = derive_clients(read_all_events(event_log_path))
                for c in clients:
                    if c["client_ip"] == client_ip:
                        self._send_json(200, c)
                        return
                self._send_json(404, {"error": "client not found"})
            elif path == "/api/endpoints":
                all_events = read_all_events(event_log_path)
                self._send_json(200, {"endpoints": derive_endpoints(all_events)})
            elif path == "/api/backends":
                stats = fetch_json(proxy_stats_url) or {}
                healthy = stats.get("healthy_backends") or []
                backends = [{"url": u, "healthy": True} for u in healthy]
                self._send_json(200, {"backends": backends, "healthy_count": len(backends)})
            elif path == "/api/policies":
                self._send_json(200, {"policies": policies})
            elif path == "/api/models":
                self._send_json(200, registry_state)
            elif path == "/api/audit":
                self._send_json(200, {"audit_logs": audit_logs})
            elif path == "/api/feedback":
                self._send_json(200, {"feedback": feedback_records[-100:][::-1]})
            elif path == "/api/metrics":
                stats = fetch_json(proxy_stats_url) or {}
                events = read_all_events(event_log_path)
                lines = [
                    "# HELP sentinel_proxy_requests_total Total requests observed by SentinelProxy",
                    "# TYPE sentinel_proxy_requests_total counter",
                    f"sentinel_proxy_requests_total {int(stats.get('total_requests') or 0)}",
                    "# HELP sentinel_proxy_blocked_403_total Requests blocked with HTTP 403",
                    "# TYPE sentinel_proxy_blocked_403_total counter",
                    f"sentinel_proxy_blocked_403_total {int(stats.get('blocked_403') or 0)}",
                    "# HELP sentinel_proxy_rate_limited_429_total Requests rate-limited with HTTP 429",
                    "# TYPE sentinel_proxy_rate_limited_429_total counter",
                    f"sentinel_proxy_rate_limited_429_total {int(stats.get('rate_limited_429') or 0)}",
                    "# HELP sentinel_proxy_avg_risk_score Average ensemble risk score",
                    "# TYPE sentinel_proxy_avg_risk_score gauge",
                    f"sentinel_proxy_avg_risk_score {float(stats.get('avg_risk_score') or 0.0)}",
                    "# HELP sentinel_security_events_logged_total Security events recorded in JSONL log",
                    "# TYPE sentinel_security_events_logged_total counter",
                    f"sentinel_security_events_logged_total {len(events)}",
                ]
                self._send_text(200, "\n".join(lines) + "\n")
            else:
                self._send_json(404, {"error": "not found"})

        def do_POST(self):
            if not self._is_authorized():
                self._send_json(401, {"error": "unauthorized"})
                return
            path = self.path.split("?", 1)[0]
            if path == "/api/policies":
                length = int(self.headers.get("Content-Length", "0") or "0")
                body = json.loads(self.rfile.read(length).decode("utf-8") or "{}")
                name = str(body.get("name") or "").strip()
                ptype = str(body.get("type") or "security_rule").strip()
                mode = str(body.get("mode") or "enforce").strip()
                if not name or mode not in ("monitor", "shadow", "enforce"):
                    self._send_json(400, {"error": "invalid policy payload"})
                    return
                next_id = max([p["id"] for p in policies], default=0) + 1
                new_pol = {
                    "id": next_id,
                    "name": name,
                    "type": ptype,
                    "mode": mode,
                    "enabled": bool(body.get("enabled", True)),
                }
                policies.append(new_pol)
                record_audit("policy_created", name, new_pol)
                self._send_json(201, new_pol)
                return

            if path.startswith("/api/events/") and path.endswith("/feedback"):
                parts = path.strip("/").split("/")
                if len(parts) == 4 and parts[0] == "api" and parts[1] == "events" and parts[3] == "feedback":
                    event_id = parts[2]
                    try:
                        length = int(self.headers.get("Content-Length", "0") or "0")
                        body = json.loads(self.rfile.read(length).decode("utf-8") or "{}")
                    except (ValueError, json.JSONDecodeError):
                        self._send_json(400, {"error": "invalid json payload"})
                        return
                    label = str(body.get("label") or "").strip().lower()
                    valid_labels = ("true_positive", "false_positive", "true_negative", "false_negative")
                    if label not in valid_labels:
                        self._send_json(400, {"error": "invalid feedback label"})
                        return
                    rec = {
                        "event_id": event_id,
                        "label": label,
                        "notes": str(body.get("notes") or "").strip(),
                        "timestamp": datetime.now(timezone.utc).isoformat(),
                    }
                    feedback_records.append(rec)
                    append_jsonl(feedback_log_path, rec)
                    record_audit("event_feedback_recorded", event_id, rec)
                    self._send_json(201, rec)
                    return
            if path.startswith("/api/models/") and path.endswith("/activate"):
                parts = path.strip("/").split("/")
                if len(parts) == 4 and parts[0] == "api" and parts[1] == "models" and parts[3] == "activate":
                    version = parts[2]
                    known_versions = [m.get("version") for m in registry_state.get("models") or []]
                    if known_versions and version not in known_versions:
                        self._send_json(404, {"error": "model version not found"})
                        return
                    prev = registry_state.get("active_version")
                    registry_state["active_version"] = version
                    record_audit("model_activated", version, {"previous_version": prev, "active_version": version})
                    self._send_json(200, registry_state)
                    return
            self._send_json(404, {"error": "not found"})

        def do_PUT(self):
            if not self._is_authorized():
                self._send_json(401, {"error": "unauthorized"})
                return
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
                        before = dict(pol)
                        if "mode" in body and body["mode"] in ("monitor", "shadow", "enforce"):
                            pol["mode"] = body["mode"]
                        if "enabled" in body and isinstance(body["enabled"], bool):
                            pol["enabled"] = body["enabled"]
                        record_audit("policy_updated", pol["name"], {"before": before, "after": dict(pol)})
                        self._send_json(200, pol)
                        return
                self._send_json(404, {"error": "policy not found"})
                return
            self._send_json(404, {"error": "not found"})

        def do_DELETE(self):
            if not self._is_authorized():
                self._send_json(401, {"error": "unauthorized"})
                return
            path = self.path.split("?", 1)[0]
            if path.startswith("/api/policies/"):
                try:
                    pid = int(path.rsplit("/", 1)[1])
                except ValueError:
                    self._send_json(400, {"error": "invalid policy id"})
                    return
                for i, pol in enumerate(policies):
                    if pol["id"] == pid:
                        removed = policies.pop(i)
                        record_audit("policy_deleted", removed["name"], removed)
                        self._send_json(200, {"deleted": removed})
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
    parser.add_argument("--token", default=os.environ.get("CONTROL_PLANE_TOKEN", ""))
    args = parser.parse_args()

    srv = ThreadingHTTPServer(
        (args.host, args.port),
        make_handler(args.proxy_stats_url, args.event_log, args.registry, args.token),
    )
    print(f"SentinelProxy Control-Plane API listening on http://{args.host}:{args.port}")
    try:
        srv.serve_forever()
    except KeyboardInterrupt:
        pass
    finally:
        srv.server_close()


if __name__ == "__main__":
    main()
