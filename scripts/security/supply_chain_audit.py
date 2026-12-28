import json
import shutil
import subprocess
import sys
from pathlib import Path

ROOT = Path.cwd()

def run_cmd(cmd, cwd=None):
    p = subprocess.run(cmd, cwd=cwd or ROOT, capture_output=True, text=True)
    return p.returncode, (p.stdout or "").strip(), (p.stderr or "").strip()

def main() -> int:
    report = {"tools": {}, "checks": {}}

    for tool in ("go", "python", "npm", "git", "docker"):
        report["tools"][tool] = bool(shutil.which(tool))

    # Go module verification
    if report["tools"]["go"] and (ROOT / "proxy/go.mod").exists():
        rc, out, err = run_cmd(["go", "mod", "verify"], cwd=ROOT / "proxy")
        report["checks"]["go_mod_verify"] = {"rc": rc, "ok": rc == 0, "output": out or err}

    # Python dependency & pip audit (best-effort if installed)
    if report["tools"]["python"]:
        rc, out, err = run_cmd([sys.executable, "-m", "pip", "list", "--format=json"])
        pkgs = []
        if rc == 0:
            try:
                pkgs = [x.get("name") for x in json.loads(out)]
            except Exception:
                pkgs = []
        report["checks"]["python_packages_count"] = len(pkgs)

    # Check tracked secret-like patterns in repo (excluding .env.example)
    rc, out, err = run_cmd(["git", "grep", "-nE", "BEGIN (RSA|DSA|EC|OPENSSH) PRIVATE KEY|AKIA[0-9A-Z]{16}", "--", ":!.env.example"])
    report["checks"]["private_key_scan"] = {"clean": rc != 0, "matches": out.splitlines() if rc == 0 else []}

    # Check no calendar dates or phase/step labels in root docs
    rc, out, err = run_cmd([
        "git", "grep", "-nE",
        "\\b(phase|step)\\s+[0-9]+\\b|202[0-9]-[0-9]{2}-[0-9]{2}",
        "--", "README.md", "PROJECT_STATUS.md", "IMPLEMENTATION_PLAN.md", "CHANGELOG.md", "DEVELOPMENT_LOG.md"
    ])
    report["checks"]["root_docs_hygiene"] = {"clean": rc != 0, "matches": out.splitlines() if rc == 0 else []}

    print(json.dumps(report, indent=2))
    all_ok = (
        report["checks"].get("go_mod_verify", {}).get("ok", True)
        and report["checks"]["private_key_scan"]["clean"]
        and report["checks"]["root_docs_hygiene"]["clean"]
    )
    return 0 if all_ok else 1

if __name__ == "__main__":
    raise SystemExit(main())
