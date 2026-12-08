import json
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer


def score_request(payload: dict) -> tuple[float, bool]:
    path = str(payload.get("path", "")).lower()
    query_len = int(payload.get("query_len", 0) or 0)
    user_agent = str(payload.get("user_agent", "")).lower()
    method = str(payload.get("method", "GET")).upper()

    score = 0.08
    if query_len > 60:
        score += 0.45
    elif query_len > 25:
        score += 0.20

    if any(token in path for token in ("/login", "/auth", "/api/v1/export", "/graphql")):
        score += 0.25

    if method in ("DELETE", "PUT", "PATCH"):
        score += 0.15

    if any(bot in user_agent for bot in ("python-requests", "curl", "go-http-client")) and query_len > 30:
        score += 0.35

    score = round(min(score, 0.99), 3)
    return score, score >= 0.80


class ScorerHandler(BaseHTTPRequestHandler):
    def _send_json(self, status: int, data: dict) -> None:
        body = json.dumps(data).encode("utf-8")
        self.send_response(status)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        self.wfile.write(body)

    def do_GET(self) -> None:
        if self.path == "/health":
            self._send_json(200, {"status": "ok"})
            return
        self._send_json(404, {"error": "not_found"})

    def do_POST(self) -> None:
        if self.path != "/score":
            self._send_json(404, {"error": "not_found"})
            return

        length = int(self.headers.get("Content-Length", "0") or "0")
        raw = self.rfile.read(length) if length > 0 else b"{}"
        try:
            payload = json.loads(raw.decode("utf-8"))
        except Exception:
            self._send_json(400, {"error": "invalid_json"})
            return

        score, is_anomaly = score_request(payload)
        self._send_json(200, {"anomaly_score": score, "is_anomaly": is_anomaly})

    def log_message(self, format: str, *args) -> None:
        return


if __name__ == "__main__":
    server = ThreadingHTTPServer(("127.0.0.1", 8002), ScorerHandler)
    print("Mock ML scorer listening on http://127.0.0.1:8002/score")
    try:
        server.serve_forever()
    except KeyboardInterrupt:
        pass
    finally:
        server.server_close()