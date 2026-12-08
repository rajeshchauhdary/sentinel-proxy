import argparse
import json
import os
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
import joblib
import numpy as np

DEFAULT_FEATURES = [
    "requests_per_sec",
    "mean_interval_ms",
    "std_interval_ms",
    "unique_paths",
    "repeated_path_ratio",
    "err_4xx_ratio",
    "mean_latency_ms",
]


class ScorerState:
    def __init__(self, model_path: str | None, version: str):
        self.model_path = model_path
        self.version = version
        self.model = None
        self.features = DEFAULT_FEATURES
        self._load_model()

    def _load_model(self):
        if self.model_path and os.path.exists(self.model_path):
            bundle = joblib.load(self.model_path)
            if isinstance(bundle, dict) and "model" in bundle:
                self.model = bundle["model"]
                self.features = bundle.get("features", DEFAULT_FEATURES)
            else:
                self.model = bundle

    def score_payload(self, payload: dict) -> tuple[float, bool]:
        feats = payload.get("features") if isinstance(payload.get("features"), dict) else payload
        vector = np.array([[float(feats.get(col, 0.0) or 0.0) for col in self.features]], dtype=float)

        if self.model is not None:
            pred = int(self.model.predict(vector)[0])
            # decision_function > 0 means more normal; < 0 means more anomalous
            raw_dec = float(self.model.decision_function(vector)[0])
            # Map decision function smoothly into [0.0, 1.0] anomaly score
            score = round(max(0.0, min(1.0, 0.5 - raw_dec)), 4)
            is_anom = pred == -1 or score >= 0.75
            return score, is_anom

        rps = float(feats.get("requests_per_sec", 0.0) or 0.0)
        rep = float(feats.get("repeated_path_ratio", 0.0) or 0.0)
        score = round(max(0.0, min(1.0, (rps / 50.0) * 0.7 + rep * 0.3)), 4)
        return score, score >= 0.75


def make_handler(state: ScorerState):
    class Handler(BaseHTTPRequestHandler):
        def _send_json(self, code: int, data: dict):
            body = json.dumps(data).encode("utf-8")
            self.send_response(code)
            self.send_header("Content-Type", "application/json")
            self.send_header("Content-Length", str(len(body)))
            self.end_headers()
            self.wfile.write(body)

        def do_GET(self):
            if self.path == "/health":
                self._send_json(
                    200,
                    {
                        "status": "ok",
                        "model_loaded": state.model is not None,
                        "model_path": state.model_path,
                        "model_version": state.version,
                    },
                )
                return
            self._send_json(404, {"error": "not found"})

        def do_POST(self):
            if self.path != "/score":
                self._send_json(404, {"error": "not found"})
                return
            length = int(self.headers.get("Content-Length", "0") or "0")
            raw = self.rfile.read(length) if length > 0 else b"{}"
            try:
                payload = json.loads(raw.decode("utf-8"))
            except Exception:
                self._send_json(400, {"error": "invalid json"})
                return
            score, anomaly = state.score_payload(payload if isinstance(payload, dict) else {})
            self._send_json(
                200,
                {
                    "score": score,
                    "anomaly": anomaly,
                    "model_version": state.version,
                },
            )

        def log_message(self, fmt, *args):
            return

    return Handler


def main():
    parser = argparse.ArgumentParser(description="Local ML anomaly scoring HTTP service")
    parser.add_argument("--host", default="127.0.0.1")
    parser.add_argument("--port", type=int, default=8002)
    parser.add_argument("--model", default="/mnt/z/sentinel-proxy/ml/models/isolation_forest.joblib")
    parser.add_argument("--version", default="isoforest-v1")
    args = parser.parse_args()

    state = ScorerState(args.model, args.version)
    server = ThreadingHTTPServer((args.host, args.port), make_handler(state))
    print(f"ML scorer listening on http://{args.host}:{args.port} (model_loaded={state.model is not None}, version={args.version})")
    try:
        server.serve_forever()
    except KeyboardInterrupt:
        pass
    finally:
        server.server_close()


if __name__ == "__main__":
    main()
