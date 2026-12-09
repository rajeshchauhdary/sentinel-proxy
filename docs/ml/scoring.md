# ML Anomaly Scoring

SentinelProxy uses a local **Isolation Forest** model (`isoforest-v1`) tracked in `ml/models/registry.json`.

- **Why local ML?** Keeps latency predictable, avoids external AI API dependencies, and lets you test offline.
- **Modes (`ML_MODE`)**:
  - `monitor` / `shadow`: Scores/observes without blocking on ML alone.
  - `enforce`: Can block requests that cross `ML_ANOMALY_THRESHOLD`.
- **Fail-open behavior**: If the ML service is stopped or times out, the proxy continues running with rules and rate limiting active.
