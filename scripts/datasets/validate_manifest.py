import argparse
import hashlib
import json
from pathlib import Path

def sha256_file(path: Path) -> str:
    h = hashlib.sha256()
    with path.open("rb") as f:
        for chunk in iter(lambda: f.read(1024 * 1024), b""):
            h.update(chunk)
    return h.hexdigest()

def main() -> int:
    parser = argparse.ArgumentParser(description="Validate SentinelProxy V2 dataset manifest")
    parser.add_argument("--manifest", default="data/manifests/sources.manifest.json")
    args = parser.parse_args()

    manifest_path = Path(args.manifest)
    data = json.loads(manifest_path.read_text(encoding="utf-8-sig"))
    datasets = data.get("datasets", [])
    assert isinstance(datasets, list) and datasets, "Manifest must contain non-empty datasets list"

    required_keys = {"name", "source_url", "task", "status", "notes"}
    for entry in datasets:
        missing = required_keys - set(entry.keys())
        assert not missing, f"Dataset {entry.get('name')} missing keys: {sorted(missing)}"
        local_file = entry.get("local_path")
        if local_file:
            p = Path(local_file)
            assert p.exists(), f"Referenced file missing: {p}"
            digest = sha256_file(p)
            print(f"[MANIFEST] {entry['name']} sha256={digest[:16]}... task={entry['task']}")
        else:
            print(f"[MANIFEST] {entry['name']} status={entry['status']} task={entry['task']}")
    return 0

if __name__ == "__main__":
    raise SystemExit(main())
