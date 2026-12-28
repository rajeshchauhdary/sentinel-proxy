import os
import socket
import subprocess
import tempfile
import time
import urllib.request
from pathlib import Path

ROOT = Path.cwd()
opener = urllib.request.build_opener(urllib.request.ProxyHandler({}))

def send_raw(host: str, port: int, payload: bytes, timeout: float = 2.5) -> str:
    with socket.create_connection((host, port), timeout=timeout) as s:
        s.settimeout(timeout)
        s.sendall(payload)
        out = []
        while True:
            try:
                chunk = s.recv(4096)
                if not chunk:
                    break
                out.append(chunk)
            except socket.timeout:
                break
        return b"".join(out).decode("utf-8", errors="replace")

def test_live_proxy_raw_socket_adversarial_probes():
    bin_path = ROOT / "bin" / "sentinel.exe"
    if not bin_path.exists():
        return

    with tempfile.TemporaryDirectory() as tmp:
        tmp_path = Path(tmp)
        proxy_port = 18084
        backend_port = 18085
        env = {
            **os.environ,
            "LISTEN_ADDR": f"127.0.0.1:{proxy_port}",
            "BACKEND_URL": f"http://127.0.0.1:{backend_port}",
            "EVENT_LOG_PATH": str(tmp_path / "events.jsonl"),
            "RATE_LIMIT_RPM": "120",
            "RATE_LIMIT_BURST": "10",
            "ML_MODE": "off",
            "REDIS_URL": "",
        }
        proc = subprocess.Popen([str(bin_path)], env=env, stdout=subprocess.PIPE, stderr=subprocess.PIPE)
        try:
            ready = False
            for _ in range(50):
                try:
                    req = urllib.request.Request(f"http://127.0.0.1:{proxy_port}/_sentinel/stats", method="GET")
                    with opener.open(req, timeout=1) as r:
                        if r.status in (200, 502, 503):
                            ready = True
                            break
                except Exception:
                    time.sleep(0.1)
            assert ready

            # TE+TE duplicate Transfer-Encoding probe
            te_te = (
                f"POST / HTTP/1.1\r\n"
                f"Host: 127.0.0.1:{proxy_port}\r\n"
                f"Transfer-Encoding: chunked\r\n"
                f"Transfer-Encoding: identity\r\n"
                f"Connection: close\r\n\r\n"
                f"0\r\n\r\n"
            ).encode()
            resp = send_raw("127.0.0.1", proxy_port, te_te)
            assert resp != ""

            # Header CRLF injection attempt
            crlf = (
                f"GET / HTTP/1.1\r\n"
                f"Host: 127.0.0.1:{proxy_port}\r\n"
                f"X-Injected: val\r\nSet-Cookie: evil=1\r\n"
                f"Connection: close\r\n\r\n"
            ).encode()
            resp_crlf = send_raw("127.0.0.1", proxy_port, crlf)
            assert "Set-Cookie: evil=1" not in resp_crlf
        finally:
            proc.terminate()
            proc.wait(timeout=5)
