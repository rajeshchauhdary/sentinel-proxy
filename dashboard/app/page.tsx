"use client";

import { useEffect, useState } from "react";

interface TrafficSummary {
  total_requests?: number;
  allowed?: number;
  blocked_403?: number;
  rate_limited_429?: number;
  ml_anomalies_monitored?: number;
  ml_anomalies_blocked?: number;
  avg_risk_score?: number;
  reasons?: Record<string, number>;
  healthy_backends?: string[];
}

interface SecurityEvent {
  timestamp: string;
  client_ip: string;
  method: string;
  path: string;
  status_code: number;
  risk_score: number;
  ml_score: number;
  decision: string;
  reason: string;
  latency_ms: number;
}

interface PolicyItem {
  id: number;
  name: string;
  type: string;
  mode: string;
  enabled: boolean;
}

interface ModelRegistry {
  active_version?: string;
  models?: Array<{
    version: string;
    algorithm: string;
    total_rows?: number;
    metrics?: {
      precision?: number;
      recall?: number;
      f1_score?: number;
      false_positive_rate?: number;
    };
  }>;
}

const API_BASE = process.env.NEXT_PUBLIC_CONTROL_PLANE_URL || "http://127.0.0.1:8090";

export default function DashboardPage() {
  const [summary, setSummary] = useState<TrafficSummary>({});
  const [events, setEvents] = useState<SecurityEvent[]>([]);
  const [policies, setPolicies] = useState<PolicyItem[]>([]);
  const [models, setModels] = useState<ModelRegistry>({ active_version: "none", models: [] });

  async function refreshAll() {
    try {
      const [sRes, eRes, pRes, mRes] = await Promise.all([
        fetch(`${API_BASE}/api/traffic/summary`),
        fetch(`${API_BASE}/api/security/events`),
        fetch(`${API_BASE}/api/policies`),
        fetch(`${API_BASE}/api/models`),
      ]);
      if (sRes.ok) setSummary(await sRes.json());
      if (eRes.ok) {
        const eData = await eRes.json();
        setEvents(eData.events || []);
      }
      if (pRes.ok) {
        const pData = await pRes.json();
        setPolicies(pData.policies || []);
      }
      if (mRes.ok) setModels(await mRes.json());
    } catch {
      // Keep last known snapshot on transient poll errors
    }
  }

  useEffect(() => {
    refreshAll();
    const timer = setInterval(refreshAll, 2000);
    return () => clearInterval(timer);
  }, []);

  async function togglePolicy(pol: PolicyItem) {
    await fetch(`${API_BASE}/api/policies/${pol.id}`, {
      method: "PUT",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ enabled: !pol.enabled }),
    });
    refreshAll();
  }

  return (
    <main style={{ maxWidth: 1120, margin: "0 auto", padding: 24 }}>
      <h1 style={{ marginTop: 0 }}>SentinelProxy Security Control Center</h1>

      <section style={{ display: "grid", gridTemplateColumns: "repeat(4, 1fr)", gap: 12, marginBottom: 24 }}>
        <div style={{ background: "#141c33", padding: 16, borderRadius: 8 }}>
          <div>Total Requests</div>
          <strong style={{ fontSize: 24 }}>{summary.total_requests ?? 0}</strong>
        </div>
        <div style={{ background: "#141c33", padding: 16, borderRadius: 8 }}>
          <div>Blocked (403)</div>
          <strong style={{ fontSize: 24 }}>{summary.blocked_403 ?? 0}</strong>
        </div>
        <div style={{ background: "#141c33", padding: 16, borderRadius: 8 }}>
          <div>Rate Limited (429)</div>
          <strong style={{ fontSize: 24 }}>{summary.rate_limited_429 ?? 0}</strong>
        </div>
        <div style={{ background: "#141c33", padding: 16, borderRadius: 8 }}>
          <div>Avg Ensemble Risk</div>
          <strong style={{ fontSize: 24 }}>{(summary.avg_risk_score ?? 0).toFixed(3)}</strong>
        </div>
      </section>

      <section style={{ display: "grid", gridTemplateColumns: "1fr 1fr", gap: 16, marginBottom: 24 }}>
        <div style={{ background: "#141c33", padding: 16, borderRadius: 8 }}>
          <h2 style={{ marginTop: 0, fontSize: 18 }}>Policies</h2>
          {policies.map((p) => (
            <div key={p.id} style={{ display: "flex", justifyContent: "space-between", alignItems: "center", padding: "8px 0", borderBottom: "1px solid #243052" }}>
              <div>
                <strong>{p.name}</strong> ({p.type} · {p.mode})
              </div>
              <button onClick={() => togglePolicy(p)} style={{ padding: "4px 10px", cursor: "pointer" }}>
                {p.enabled ? "Enabled" : "Disabled"}
              </button>
            </div>
          ))}
        </div>

        <div style={{ background: "#141c33", padding: 16, borderRadius: 8 }}>
          <h2 style={{ marginTop: 0, fontSize: 18 }}>ML Model Registry (Active: {models.active_version || "none"})</h2>
          {(models.models || []).map((m) => (
            <div key={m.version} style={{ padding: "8px 0", borderBottom: "1px solid #243052" }}>
              <strong>{m.version}</strong> — {m.algorithm} (rows: {m.total_rows ?? 0})
              {m.metrics && (
                <div style={{ fontSize: 13, opacity: 0.85 }}>
                  P: {m.metrics.precision ?? 0} | R: {m.metrics.recall ?? 0} | F1: {m.metrics.f1_score ?? 0} | FPR: {m.metrics.false_positive_rate ?? 0}
                </div>
              )}
            </div>
          ))}
        </div>
      </section>

      <section style={{ background: "#141c33", padding: 16, borderRadius: 8 }}>
        <h2 style={{ marginTop: 0, fontSize: 18 }}>Recent Security Events</h2>
        <table style={{ width: "100%", borderCollapse: "collapse", fontSize: 13 }}>
          <thead>
            <tr style={{ textAlign: "left", borderBottom: "1px solid #243052" }}>
              <th>Time</th>
              <th>Client IP</th>
              <th>Endpoint</th>
              <th>Decision</th>
              <th>Reason</th>
              <th>Risk</th>
            </tr>
          </thead>
          <tbody>
            {events.map((ev, idx) => (
              <tr key={idx} style={{ borderBottom: "1px solid #1d2744" }}>
                <td>{ev.timestamp}</td>
                <td>{ev.client_ip}</td>
                <td>{ev.method} {ev.path}</td>
                <td>{ev.decision}</td>
                <td>{ev.reason}</td>
                <td>{ev.risk_score}</td>
              </tr>
            ))}
          </tbody>
        </table>
      </section>
    </main>
  );
}
