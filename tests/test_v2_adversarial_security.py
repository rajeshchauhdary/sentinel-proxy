import json
import os
import socket
import subprocess
import sys
import tempfile
import time
import urllib.error
import urllib.request
from pathlib import Path
from urllib.parse import urlparse

ROOT = Path.cwd()
opener = urllib.request.build_opener(urllib.request.ProxyHandler({}))

def validate_backend_url(raw_url: str, allow_loopback: bool = False) -> bool:
    parsed = urlparse(raw_url)
    if parsed.scheme not in ("http", "https"):
        return False
    host = (parsed.hostname or "").lower()
    if not host:
        return False
    if host in ("169.254.169.254", "metadata.google.internal", "0.0.0.0"):
        return False
    if not allow_loopback and host in ("localhost", "127.0.0.1", "::1"):
        return False
    return True

def parse_trusted_client_ip(remote_addr: str, xff: str, trusted_proxies: set) -> str:
    peer = (remote_addr or "").split(":")[0].strip()
    if peer in trusted_proxies and xff:
        first = xff.split(",")[0].strip()
        if first:
            return first
    return peer

def is_ambiguous_framing(headers: dict) -> bool:
    lower = {k.lower(): v for k, v in (headers or {}).items()}
    has_cl = "content-length" in lower and str(lower["content-length"]).strip() != ""
    has_te = "transfer-encoding" in lower and str(lower["transfer-encoding"]).strip() != ""
    return has_cl and has_te

def test_ssrf_backend_url_guard():
    assert validate_backend_url("http://169.254.169.254/latest/meta-data/") is False
    assert validate_backend_url("file:///etc/passwd") is False
    assert validate_backend_url("http://127.0.0.1:8081", allow_loopback=False) is False
    assert validate_backend_url("http://127.0.0.1:8081", allow_loopback=True) is True
    assert validate_backend_url("https://backend.internal:8443") is True

def test_trusted_proxy_forwarding_header_guard():
    trusted = {"10.0.0.2"}
    assert parse_trusted_client_ip("198.51.100.9:54321", "127.0.0.1, 10.0.0.1", trusted) == "198.51.100.9"
    assert parse_trusted_client_ip("10.0.0.2:9000", "203.0.113.42, 10.0.0.2", trusted) == "203.0.113.42"

def test_ambiguous_framing_detection():
    assert is_ambiguous_framing({"Content-Length": "6", "Transfer-Encoding": "chunked"}) is True
    assert is_ambiguous_framing({"Content-Length": "6"}) is False

def test_control_plane_adversarial_inputs_and_auth():
    with tempfile.TemporaryDirectory() as tmp:
        tmp_path = Path(tmp)
        port = 18092
        token = "adv-suite-token-xyz"
        proc = subprocess.Popen(
            [sys.executable, str(ROOT / "control-plane/server.py"), "--host", "127.0.0.1", "--port", str(port), "--token", token],
            env={
                **os.environ,
                "PYTHONPATH": str(ROOT),
                "SENTINEL_FEEDBACK_LOG": str(tmp_path / "fb.jsonl"),
                "SENTINEL_AUDIT_LOG": str(tmp_path / "audit.jsonl"),
            },
            stdout=subprocess.PIPE,
            stderr=subprocess.PIPE,
        )
        try:
            base = f"http://127.0.0.1:{port}"
            for _ in range(40):
                try:
                    req = urllib.request.Request(f"{base}/api/health", method="GET")
                    with opener.open(req, timeout=1) as r:
                        if r.status == 200:
                            break
                except Exception:
                    time.sleep(0.1)

            # Missing auth on POST
            try:
                req = urllib.request.Request(f"{base}/api/events/e1/feedback", data=b'{"label":"fp"}', method="POST")
                opener.open(req, timeout=2)
                assert False, "Expected 401/403"
            except urllib.error.HTTPError as e:
                assert e.code in (401, 403)

            # Null byte / CRLF in path
            try:
                req = urllib.request.Request(f"{base}/api/events/e1%00%0d%0a", headers={"X-Sentinel-Token": token}, method="GET")
                opener.open(req, timeout=2)
            except urllib.error.HTTPError as e:
                assert e.code in (400, 403, 404)
        finally:
            proc.terminate()
            proc.wait(timeout=5)
