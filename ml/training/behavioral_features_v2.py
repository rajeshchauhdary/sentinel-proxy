import json
from typing import Dict, Iterable, List

def extract_behavioral_features(events: Iterable[Dict]) -> Dict[str, float]:
    rows = list(events)
    if not rows:
        return {
            "event_count": 0.0,
            "unique_endpoints": 0.0,
            "repeated_endpoint_ratio": 0.0,
            "failed_request_ratio": 0.0,
            "login_attempt_count": 0.0,
            "burst_ratio": 0.0,
        }
    endpoints = [str(r.get("path", "/")) for r in rows]
    unique_eps = len(set(endpoints))
    repeated_ratio = (len(endpoints) - unique_eps) / max(1, len(endpoints))
    statuses = [int(r.get("status", 200) or 200) for r in rows]
    failed = sum(1 for s in statuses if s >= 400)
    login_hits = sum(1 for p in endpoints if any(k in p.lower() for k in ("/login", "/auth", "/signin")))
    rate_limited = sum(1 for s in statuses if s == 429)
    return {
        "event_count": float(len(rows)),
        "unique_endpoints": float(unique_eps),
        "repeated_endpoint_ratio": round(repeated_ratio, 6),
        "failed_request_ratio": round(failed / len(rows), 6),
        "login_attempt_count": float(login_hits),
        "burst_ratio": round(rate_limited / len(rows), 6),
    }

def validate_policy_profile(doc: Dict, target_profile: str) -> Dict:
    profiles = doc.get("profiles", {})
    if target_profile not in profiles:
        return {"valid": False, "error": f"Unknown profile: {target_profile}"}
    cfg = profiles[target_profile]
    rpm = int(cfg.get("rate_limit_rpm", 0))
    burst = int(cfg.get("rate_limit_burst", 0))
    if rpm <= 0 or burst <= 0:
        return {"valid": False, "error": "rate_limit_rpm and rate_limit_burst must be positive"}
    if not cfg.get("require_admin_token", False):
        return {"valid": False, "error": "require_admin_token must remain enabled"}
    rollback = doc.get("rollback_profile")
    if not rollback or rollback not in profiles:
        return {"valid": False, "error": "rollback_profile must reference a valid profile"}
    return {
        "valid": True,
        "target_profile": target_profile,
        "previous_profile": doc.get("active_profile"),
        "rollback_profile": rollback,
        "supervised_mode": cfg.get("supervised_mode", "SHADOW"),
    }

def main() -> int:
    feats = extract_behavioral_features([
        {"path": "/login", "status": 401},
        {"path": "/login", "status": 429},
        {"path": "/api/health", "status": 200},
    ])
    print(json.dumps({"behavioral": feats}, indent=2))
    return 0

if __name__ == "__main__":
    raise SystemExit(main())
