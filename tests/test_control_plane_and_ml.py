import os
import json
import subprocess
import sys
import tempfile
import time
import urllib.error
import urllib.request
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]


def test_registry_paths_are_portable():
    reg = json.loads((ROOT / "ml/models/registry.json").read_text(encoding="utf-8"))
    assert reg.get("active_version") == "isoforest-v1"
    for model in reg.get("models", []):
        for key in ("model_path", "versioned_model_path"):
            if key in model:
                assert not model[key].startswith("/mnt/"), f"non-portable path in {key}: {model[key]}"


def test_ml_scripts_compile():
    for rel in ("ml/build_features.py", "ml/scorer_service.py", "ml/train_isolation_forest.py", "control-plane/server.py"):
        res = subprocess.run([sys.executable, "-m", "py_compile", str(ROOT / rel)], capture_output=True, text=True)
        assert res.returncode == 0, res.stderr


def test_control_plane_feedback_audit_and_auth():
    with tempfile.TemporaryDirectory() as tmp:
        tmp_path = Path(tmp)
        fb_log = tmp_path / "feedback.jsonl"
        audit_log = tmp_path / "audit.jsonl"
        port = 18090
        token = "test-secret-token"
        proc = subprocess.Popen(
            [
                sys.executable,
                str(ROOT / "control-plane/server.py"),
                "--host", "127.0.0.1",
                "--port", str(port),
                "--token", token,
            ],
            env={
                    **os.environ,
                    "PYTHONPATH": str(ROOT),
                    "SENTINEL_FEEDBACK_LOG": str(fb_log),
                    "SENTINEL_AUDIT_LOG": str(audit_log),
                },
            stdout=subprocess.PIPE,
            stderr=subprocess.PIPE,
        )
        try:
            base = f"http://127.0.0.1:{port}"
            for _ in range(30):
                try:
                    with urllib.request.build_opener(urllib.request.ProxyHandler({})).open(f"{base}/api/health", timeout=1) as r:
                        if r.status == 200:
                            break
                except Exception:
                    time.sleep(0.1)

            # Unauthorized POST should fail
            req_unauth = urllib.request.Request(
                f"{base}/api/events/evt-1/feedback",
                data=json.dumps({"label": "false_positive"}).encode(),
                headers={"Content-Type": "application/json"},
                method="POST",
            )
            try:
                urllib.request.build_opener(urllib.request.ProxyHandler({})).open(req_unauth, timeout=2)
                raise AssertionError("expected 401/403 without token")
            except urllib.error.HTTPError as e:
                assert e.code in (401, 403)

            # Authorized POST + GET persistence
            req_ok = urllib.request.Request(
                f"{base}/api/events/evt-1/feedback",
                data=json.dumps({"label": "true_positive", "notes": "pytest check"}).encode(),
                headers={"Content-Type": "application/json", "X-Sentinel-Token": token},
                method="POST",
            )
            with urllib.request.build_opener(urllib.request.ProxyHandler({})).open(req_ok, timeout=2) as r:
                assert r.status in (200, 201)

            with urllib.request.build_opener(urllib.request.ProxyHandler({})).open(f"{base}/api/feedback", timeout=2) as r:
                payload = json.loads(r.read().decode())
                items = payload.get("feedback", payload if isinstance(payload, list) else [])
                assert any(x.get("event_id") == "evt-1" for x in items)

            with urllib.request.build_opener(urllib.request.ProxyHandler({})).open(f"{base}/api/audit", timeout=2) as r:
                audit_payload = json.loads(r.read().decode())
                logs = audit_payload.get("audit_logs", audit_payload.get("audit", []))
                assert any(x.get("action") == "event_feedback_recorded" or "feedback" in json.dumps(x) for x in logs)
        finally:
            proc.terminate()
            proc.wait(timeout=5)
