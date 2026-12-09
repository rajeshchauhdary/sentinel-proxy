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

interface ClientProfile {
  client_ip: string;
  events_count: number;
  blocked_count: number;
  throttled_count: number;
  max_risk_score: number;
  avg_risk_score: number;
  last_seen: string;
  status: string;
}

interface EndpointStat {
  endpoint: string;
  requests: number;
  blocked_count: number;
  throttled_count: number;
  avg_risk_score: number;
  avg_latency_ms: number;
  risk_level: string;
}

interface BackendHealthItem {
  url: string;
  healthy: boolean;
}

interface IncidentRecord {
  id: string;
  endpoint: string;
  reason: string;
  severity: string;
  event_count: number;
  peak_risk_score: number;
  clients_count: number;
  start_time: string;
  end_time: string;
  mitigation: string;
  status: string;
}

interface AuditEntry {
  timestamp: string;
  actor: string;
  action: string;
  target: string;
}

const API_BASE = process.env.NEXT_PUBLIC_CONTROL_PLANE_URL || "http://127.0.0.1:8090";

export default function DashboardPage() {
  const [tab, setTab] = useState<"overview" | "clients" | "incidents" | "audit">("overview");
  const [summary, setSummary] = useState<TrafficSummary>({});
  const [events, setEvents] = useState<SecurityEvent[]>([]);
  const [selectedEvent, setSelectedEvent] = useState<SecurityEvent | null>(null);
  const [policies, setPolicies] = useState<PolicyItem[]>([]);
  const [models, setModels] = useState<ModelRegistry>({ active_version: "none", models: [] });
  const [clients, setClients] = useState<ClientProfile[]>([]);
  const [endpoints, setEndpoints] = useState<EndpointStat[]>([]);
  const [backends, setBackends] = useState<BackendHealthItem[]>([]);
  const [incidents, setIncidents] = useState<IncidentRecord[]>([]);
  const [auditLogs, setAuditLogs] = useState<AuditEntry[]>([]);

  async function refreshAll() {
    try {
      const [sRes, eRes, pRes, mRes, cRes, epRes, bRes, iRes, aRes] = await Promise.all([
        fetch(`${API_BASE}/api/traffic/summary`),
        fetch(`${API_BASE}/api/security/events`),
        fetch(`${API_BASE}/api/policies`),
        fetch(`${API_BASE}/api/models`),
        fetch(`${API_BASE}/api/clients`),
        fetch(`${API_BASE}/api/endpoints`),
        fetch(`${API_BASE}/api/backends`),
        fetch(`${API_BASE}/api/security/incidents`),
        fetch(`${API_BASE}/api/audit`),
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
      if (cRes.ok) {
        const cData = await cRes.json();
        setClients(cData.clients || []);
      }
      if (epRes.ok) {
        const epData = await epRes.json();
        setEndpoints(epData.endpoints || []);
      }
      if (bRes.ok) {
        const bData = await bRes.json();
        setBackends(bData.backends || []);
      }
      if (iRes.ok) {
        const iData = await iRes.json();
        setIncidents(iData.incidents || []);
      }
      if (aRes.ok) {
        const aData = await aRes.json();
        setAuditLogs(aData.audit_logs || []);
      }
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

  async function activateModel(version: string) {
    await fetch(`${API_BASE}/api/models/${encodeURIComponent(version)}/activate`, {
      method: "POST",
    });
    refreshAll();
  }

  return (
    <main style={{ maxWidth: 1160, margin: "0 auto", padding: 24 }}>
      <div style={{ display: "flex", justifyContent: "space-between", alignItems: "center", marginBottom: 18, flexWrap: "wrap", gap: 12 }}>
        <h1 style={{ margin: 0 }}>SentinelProxy Security Control Center</h1>
        <div style={{ display: "flex", gap: 8 }}>
          {(["overview", "clients", "incidents", "audit"] as const).map((t) => (
            <button
              key={t}
              onClick={() => setTab(t)}
              style={{
                padding: "6px 12px",
                borderRadius: 6,
                cursor: "pointer",
                background: tab === t ? "#2b4c8c" : "#141c33",
                color: "#fff",
                border: "1px solid #2b3a67",
              }}
            >
              {t.toUpperCase()}
            </button>
          ))}
        </div>
      </div>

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

      {tab === "overview" && (
        <>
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
                <div key={m.version} style={{ display: "flex", justifyContent: "space-between", alignItems: "center", padding: "8px 0", borderBottom: "1px solid #243052" }}>
                  <div>
                    <strong>{m.version}</strong> — {m.algorithm} (rows: {m.total_rows ?? 0})
                    {m.metrics && (
                      <div style={{ fontSize: 13, opacity: 0.85 }}>
                        P: {m.metrics.precision ?? 0} | R: {m.metrics.recall ?? 0} | F1: {m.metrics.f1_score ?? 0} | FPR: {m.metrics.false_positive_rate ?? 0}
                      </div>
                    )}
                  </div>
                  <button
                    onClick={() => activateModel(m.version)}
                    disabled={models.active_version === m.version}
                    style={{ padding: "4px 10px", cursor: models.active_version === m.version ? "default" : "pointer" }}
                  >
                    {models.active_version === m.version ? "Active" : "Activate"}
                  </button>
                </div>
              ))}
            </div>
          </section>

          <section style={{ display: "grid", gridTemplateColumns: "2fr 1fr", gap: 16, marginBottom: 24 }}>
            <div style={{ background: "#141c33", padding: 16, borderRadius: 8 }}>
              <h2 style={{ marginTop: 0, fontSize: 18 }}>Endpoint Analytics</h2>
              {endpoints.length === 0 ? (
                <div style={{ opacity: 0.8 }}>No endpoint telemetry recorded yet.</div>
              ) : (
                <table style={{ width: "100%", borderCollapse: "collapse", fontSize: 13 }}>
                  <thead>
                    <tr style={{ textAlign: "left", borderBottom: "1px solid #243052" }}>
                      <th>Endpoint</th>
                      <th>Risk</th>
                      <th>Events</th>
                      <th>403s</th>
                      <th>429s</th>
                      <th>Avg Risk</th>
                      <th>Avg ms</th>
                    </tr>
                  </thead>
                  <tbody>
                    {endpoints.map((ep) => (
                      <tr key={ep.endpoint} style={{ borderBottom: "1px solid #1d2744" }}>
                        <td>{ep.endpoint}</td>
                        <td>{ep.risk_level}</td>
                        <td>{ep.requests}</td>
                        <td>{ep.blocked_count}</td>
                        <td>{ep.throttled_count}</td>
                        <td>{ep.avg_risk_score}</td>
                        <td>{ep.avg_latency_ms}</td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              )}
            </div>

            <div style={{ background: "#141c33", padding: 16, borderRadius: 8 }}>
              <h2 style={{ marginTop: 0, fontSize: 18 }}>Backend Health</h2>
              {backends.length === 0 ? (
                <div style={{ opacity: 0.8 }}>No backends reported yet.</div>
              ) : (
                backends.map((b) => (
                  <div key={b.url} style={{ display: "flex", justifyContent: "space-between", alignItems: "center", padding: "8px 0", borderBottom: "1px solid #243052", fontSize: 13 }}>
                    <code>{b.url}</code>
                    <strong>{b.healthy ? "HEALTHY" : "UNHEALTHY"}</strong>
                  </div>
                ))
              )}
            </div>
          </section>

          <section style={{ background: "#141c33", padding: 16, borderRadius: 8, marginBottom: 16 }}>
            <h2 style={{ marginTop: 0, fontSize: 18 }}>Recent Security Events (click row for explainability)</h2>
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
                  <tr
                    key={idx}
                    onClick={() => setSelectedEvent(ev)}
                    style={{ borderBottom: "1px solid #1d2744", cursor: "pointer" }}
                  >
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

          {selectedEvent && (
            <section style={{ background: "#141c33", padding: 16, borderRadius: 8 }}>
              <h3 style={{ marginTop: 0, fontSize: 16 }}>Decision Explainability</h3>
              <pre style={{ margin: 0, fontSize: 12, overflowX: "auto" }}>
                {JSON.stringify(selectedEvent, null, 2)}
              </pre>
            </section>
          )}
        </>
      )}

      {tab === "clients" && (
        <section style={{ background: "#141c33", padding: 16, borderRadius: 8 }}>
          <h2 style={{ marginTop: 0, fontSize: 18 }}>Client Intelligence</h2>
          <table style={{ width: "100%", borderCollapse: "collapse", fontSize: 13 }}>
            <thead>
              <tr style={{ textAlign: "left", borderBottom: "1px solid #243052" }}>
                <th>Client IP</th>
                <th>Status</th>
                <th>Events</th>
                <th>403s</th>
                <th>429s</th>
                <th>Avg Risk</th>
                <th>Max Risk</th>
                <th>Last Seen</th>
              </tr>
            </thead>
            <tbody>
              {clients.map((c) => (
                <tr key={c.client_ip} style={{ borderBottom: "1px solid #1d2744" }}>
                  <td>{c.client_ip}</td>
                  <td>{c.status}</td>
                  <td>{c.events_count}</td>
                  <td>{c.blocked_count}</td>
                  <td>{c.throttled_count}</td>
                  <td>{c.avg_risk_score}</td>
                  <td>{c.max_risk_score}</td>
                  <td>{c.last_seen}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </section>
      )}

      {tab === "incidents" && (
        <section style={{ background: "#141c33", padding: 16, borderRadius: 8 }}>
          <h2 style={{ marginTop: 0, fontSize: 18 }}>Security Incidents</h2>
          {incidents.length === 0 ? (
            <div style={{ opacity: 0.8 }}>No active block/throttle incidents derived yet.</div>
          ) : (
            incidents.map((inc) => (
              <div key={inc.id} style={{ padding: "10px 0", borderBottom: "1px solid #243052" }}>
                <strong>{inc.id}</strong> · {inc.severity} · {inc.endpoint} ({inc.reason})
                <div style={{ fontSize: 13, opacity: 0.85 }}>
                  Events: {inc.event_count} | Peak Risk: {inc.peak_risk_score} | Clients: {inc.clients_count} | Window: {inc.start_time} → {inc.end_time}
                </div>
              </div>
            ))
          )}
        </section>
      )}

      {tab === "audit" && (
        <section style={{ background: "#141c33", padding: 16, borderRadius: 8 }}>
          <h2 style={{ marginTop: 0, fontSize: 18 }}>Administrative Audit Trail</h2>
          {auditLogs.length === 0 ? (
            <div style={{ opacity: 0.8 }}>No policy or model changes recorded yet.</div>
          ) : (
            auditLogs.map((a, i) => (
              <div key={i} style={{ padding: "8px 0", borderBottom: "1px solid #243052", fontSize: 13 }}>
                <strong>{a.action}</strong> on <code>{a.target}</code> by {a.actor} at {a.timestamp}
              </div>
            ))
          )}
        </section>
      )}
    </main>
  );
}
