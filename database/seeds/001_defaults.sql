INSERT INTO policies (name, policy_type, mode, config_json, enabled)
VALUES
    ('default-rate-limit', 'rate_limit', 'enforce', '{"rpm": 10, "burst": 5}'::jsonb, TRUE),
    ('default-ml-anomaly', 'ml_anomaly', 'monitor', '{"threshold": 0.8}'::jsonb, TRUE)
ON CONFLICT (name) DO NOTHING;

INSERT INTO model_versions (version, algorithm, metrics_json, active)
VALUES ('isoforest-v1', 'isolation_forest', '{"f1": 0.90}'::jsonb, TRUE)
ON CONFLICT (version) DO NOTHING;

INSERT INTO system_settings (key, value_json)
VALUES
    ('proxy.mode', '{"mode": "enforce"}'::jsonb),
    ('reputation.decay_factor', '{"factor": 0.92}'::jsonb)
ON CONFLICT (key) DO NOTHING;
