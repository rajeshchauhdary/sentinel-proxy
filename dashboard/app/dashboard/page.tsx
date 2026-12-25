"use client";

import Link from "next/link";
import { useCallback, useEffect, useMemo, useState } from "react";

type TabId =
  | "overview"
  | "live"
  | "clients"
  | "incidents"
  | "endpoints"
  | "policies"
  | "models"
  | "backends"
  | "audit"
  | "health";

interface TrafficSummary {
  total_requests?: number;
  allowed?: number;
  blocked_403?: number;
  method_rejected_405?: number;
  rate_limited_429?: number;
  payload_too_large_413?: number;
  backend_unavailable_503?: number;
  ml_anomalies_monitored?: number;
  ml_anomalies_blocked?: number;
  ml_errors?: number;
  redis_fallbacks?: number;
  avg_risk_score?: number;
  healthy_backends?: string[];
}

interface SecurityEvent {
  id?: string;
  timestamp?: string;
  client_ip?: string;
  method?: string;
  path?: string;
  status?: number;
  risk_score?: number;
  decision?: string;
  reason?: string;
  model_version?: string;
}

interface PolicyItem {
  id: string;
  name?: string;
  enabled?: boolean;
  action?: string;
  description?: string;
}

interface ModelItem {
  version: string;
  algorithm?: string;
  active?: boolean;
  trained_at?: string;
  dataset?: string;
  features?: number;
}

interface ModelRegistry {
  active_version?: string;
  mode?: string;
  models?: ModelItem[];
}

interface ClientProfile {
  id?: string;
  ip?: string;
  requests?: number;
  blocked?: number;
  throttled?: number;
  risk_score?: number;
  reputation?: string;
}

interface EndpointStat {
  path?: string;
  requests?: number;
  blocked?: number;
  throttled?: number;
  avg_risk?: number;
  avg_latency_ms?: number;
}

interface BackendHealthItem {
  url?: string;
  healthy?: boolean;
  last_check?: string;
  failures?: number;
}

interface IncidentRecord {
  id?: string;
  type?: string;
  severity?: string;
  endpoint?: string;
  status?: string;
  started_at?: string;
}

interface AuditEntry {
  timestamp?: string;
  action?: string;
  target?: string;
  actor?: string;
}

interface HealthPayload {
  status?: string;
  proxy_reachable?: boolean;
  proxy_stats_url?: string;
  auth_enabled?: boolean;
}

const API_BASE =
  typeof process !== "undefined" && process.env.NEXT_PUBLIC_CONTROL_PLANE_URL
    ? process.env.NEXT_PUBLIC_CONTROL_PLANE_URL
    : "http://127.0.0.1:8090";

const TABS: { id: TabId; label: string }[] = [
  { id: "overview", label: "Overview" },
  { id: "live", label: "Live Traffic" },
  { id: "clients", label: "Clients" },
  { id: "incidents", label: "Incidents" },
  { id: "endpoints", label: "Endpoints" },
  { id: "policies", label: "Policies" },
  { id: "models", label: "ML Models" },
  { id: "backends", label: "Backends" },
  { id: "audit", label: "Audit Logs" },
  { id: "health", label: "System Health" },
];

export default function DashboardPage() {
  const [tab, setTab] = useState<TabId>("overview");
  const [summary, setSummary] = useState<TrafficSummary>({});
  const [health, setHealth] = useState<HealthPayload>({});
  const [events, setEvents] = useState<SecurityEvent[]>([]);
  const [selectedEvent, setSelectedEvent] = useState<SecurityEvent | null>(null);
  const [policies, setPolicies] = useState<PolicyItem[]>([]);
  const [models, setModels] = useState<ModelRegistry>({ active_version: "none", models: [] });
  const [clients, setClients] = useState<ClientProfile[]>([]);
  const [endpoints, setEndpoints] = useState<EndpointStat[]>([]);
  const [backends, setBackends] = useState<BackendHealthItem[]>([]);
  const [incidents, setIncidents] = useState<IncidentRecord[]>([]);
  const [auditLogs, setAuditLogs] = useState<AuditEntry[]>([]);
  const [feedbackMap, setFeedbackMap] = useState<Record<string, { label: string; notes?: string; timestamp?: string }>>({});
  const [adminToken, setAdminToken] = useState<string>("");
  const [feedbackNotes, setFeedbackNotes] = useState<string>("");

  const [connected, setConnected] = useState<boolean>(false);
  const [lastUpdated, setLastUpdated] = useState<string>("");
  const [errorMsg, setErrorMsg] = useState<string>("");
  const [notice, setNotice] = useState<string>("");

  const [newPolicyName, setNewPolicyName] = useState("");
  const [newPolicyAction, setNewPolicyAction] = useState("block");
  const [newPolicyDesc, setNewPolicyDesc] = useState("");
  const [pendingDeleteId, setPendingDeleteId] = useState<string | null>(null);
  const [decisionFilter, setDecisionFilter] = useState<string>("all");

  const loadAll = useCallback(async () => {
    try {
      const [
        healthRes,
        summaryRes,
        eventsRes,
        policiesRes,
        modelsRes,
        clientsRes,
        endpointsRes,
        backendsRes,
        incidentsRes,
        auditRes, feedbackRes,
      ] = await Promise.all([
        fetch(`${API_BASE}/api/health`), fetch(`${API_BASE}/api/traffic/summary`),
        fetch(`${API_BASE}/api/traffic/live`), fetch(`${API_BASE}/api/policies`),
        fetch(`${API_BASE}/api/models`), fetch(`${API_BASE}/api/clients`),
        fetch(`${API_BASE}/api/endpoints`), fetch(`${API_BASE}/api/backends`),
        fetch(`${API_BASE}/api/security/incidents`), fetch(`${API_BASE}/api/audit`), fetch(`${API_BASE}/api/feedback`),
      ]);

      if (!summaryRes.ok) {
        throw new Error(`Control plane returned HTTP ${summaryRes.status}`);
      }

      const [
        healthData,
        summaryData,
        eventsData,
        policiesData,
        modelsData,
        clientsData,
        endpointsData,
        backendsData,
        incidentsData,
        auditData, feedbackData,
      ] = await Promise.all([
        healthRes.ok ? healthRes.json() : {},
        summaryRes.json(),
        eventsRes.ok ? eventsRes.json() : [],
        policiesRes.ok ? policiesRes.json() : [],
        modelsRes.ok ? modelsRes.json() : { active_version: "none", models: [] },
        clientsRes.ok ? clientsRes.json() : [],
        endpointsRes.ok ? endpointsRes.json() : [],
        backendsRes.ok ? backendsRes.json() : [],
        incidentsRes.ok ? incidentsRes.json() : [],
        auditRes.ok ? auditRes.json() : [],
          feedbackRes && feedbackRes.ok ? feedbackRes.json() : [],
      ]);

      setHealth(healthData || {});
      setSummary(summaryData || {});
      setEvents(Array.isArray(eventsData) ? eventsData : eventsData?.events || []);
      setPolicies(Array.isArray(policiesData) ? policiesData : policiesData?.policies || []);
      setModels(modelsData || { active_version: "none", models: [] });
      setClients(Array.isArray(clientsData) ? clientsData : clientsData?.clients || []);
      setEndpoints(Array.isArray(endpointsData) ? endpointsData : endpointsData?.endpoints || []);
      setBackends(Array.isArray(backendsData) ? backendsData : backendsData?.backends || []);
      setIncidents(Array.isArray(incidentsData) ? incidentsData : incidentsData?.incidents || []);
      setAuditLogs(Array.isArray(auditData) ? auditData : auditData?.audit_logs || auditData?.audit || []);
      const fbPayload = feedbackRes && feedbackRes.ok ? await feedbackRes.json().catch(() => []) : [];
      const fbList = Array.isArray(fbPayload) ? fbPayload : fbPayload?.feedback || [];
      const nextFb: Record<string, { label: string; notes?: string; timestamp?: string }> = {};
      for (const item of fbList) {
        if (item && item.event_id) nextFb[String(item.event_id)] = item;
      }
      setFeedbackMap(nextFb);

      setConnected(true);
      setErrorMsg("");
      setLastUpdated(new Date().toLocaleTimeString());
    } catch (err) {
      setConnected(false);
      setErrorMsg(err instanceof Error ? err.message : "Control plane unreachable");
    }
  }, []);

  useEffect(() => {
    loadAll();
    const timer = setInterval(loadAll, 2000);
    return () => clearInterval(timer);
  }, [loadAll]);

  const filteredEvents = useMemo(() => {
    if (decisionFilter === "all") return events;
    return events.filter((ev) => (ev.decision || "").toLowerCase() === decisionFilter);
  }, [events, decisionFilter]);

  const authHeaders = (json = false): Record<string, string> => {
    const h: Record<string, string> = {};
    if (json) h["Content-Type"] = "application/json";
    if (adminToken.trim()) h["X-Sentinel-Token"] = adminToken.trim();
    return h;
  };

  const togglePolicy = async (pol: PolicyItem) => {
    setNotice("");
    const res = await fetch(`${API_BASE}/api/policies/${encodeURIComponent(pol.id)}`, {
      method: "PUT",
      headers: authHeaders(true),
      body: JSON.stringify({ enabled: !pol.enabled }),
    });
    if (res.ok) {
      setNotice(`Updated policy ${pol.id}.`);
      loadAll();
    } else {
      setErrorMsg(`Failed to update policy ${pol.id} (HTTP ${res.status}).`); } };  const createPolicy = async (e: React.FormEvent) => { e.preventDefault(); if (!newPolicyName.trim()) return; setNotice(""); const res = await fetch(`${API_BASE}/api/policies`, {
      method: "POST",
      headers: authHeaders(true),
      body: JSON.stringify({
        name: newPolicyName.trim(),
        action: newPolicyAction,
        description: newPolicyDesc.trim(),
        enabled: true,
      }),
    });
    if (res.ok) {
      setNewPolicyName("");
      setNewPolicyDesc("");
      setNotice("Policy created.");
      loadAll();
    } else {
      setErrorMsg(`Failed to create policy (HTTP ${res.status}).`);
    }
  };

  const deletePolicy = async (id: string) => {
    setNotice("");
    const res = await fetch(`${API_BASE}/api/policies/${encodeURIComponent(id)}`, {
      method: "DELETE",
      headers: authHeaders(false),
    });
    setPendingDeleteId(null);
    if (res.ok) {
      setNotice(`Deleted policy ${id}.`);
      loadAll();
    } else {
      setErrorMsg(`Failed to delete policy ${id} (HTTP${res.status}).`);
    }
  };

  const activateModel = async (version: string) => {
    setNotice("");
    const res = await fetch(`${API_BASE}/api/models/${encodeURIComponent(version)}/activate`, {
      method: "POST",
      headers: authHeaders(false),
    });
    if (res.ok) {
      setNotice(`Activated model ${version}.`);
      loadAll();
    } else {
      setErrorMsg(`Failed to activate model ${version} (HTTP ${res.status}).`); } };  const submitFeedback = async (eventId: string, label: string) => {
    setNotice("");
    const res = await fetch(`${API_BASE}/api/events/${encodeURIComponent(eventId)}/feedback`, {
      method: "POST",
      headers: authHeaders(true),
      body: JSON.stringify({ label, notes: feedbackNotes.trim() }),
    });
    if (res.ok) {
      setFeedbackNotes("");
      setNotice(`Recorded ${label} for ${eventId}.`);
      loadAll();
    } else {
      setErrorMsg(`Failed to record feedback (HTTP ${res.status}).`);
    }
  };

  const cardStyle: React.CSSProperties = { background: "#141c33", border: "1px solid #243052", borderRadius: 10, padding: 16, };  return ( <main style={{ maxWidth: 1240, margin: "0 auto", padding: "28px 20px 64px" }}> <header style={{ display: "flex", justifyContent: "space-between", alignItems: "center", gap: 12, flexWrap: "wrap", marginBottom: 18, }} > <div> <h1 style={{ margin: 0, fontSize: 24 }}>SentinelProxy Dashboard</h1> <p style={{ margin: "4px 0 0", fontSize: 13, color: "#94a3b8" }}> Live control plane: <code>{API_BASE}</code> {lastUpdated ? ` · Updated ${lastUpdated}` : ""}
          </p>
        </div>
        <div style={{ display: "flex", gap: 10, alignItems: "center" }}>
          <span
            style={{
              padding: "5px 10px",
              borderRadius: 999,
              fontSize: 12,
              fontWeight: 600,
              background: connected ? "rgba(16,185,129,0.16)" : "rgba(239,68,68,0.18)",
              color: connected ? "#34d399" : "#f87171",
              border: `1px solid ${connected ? "#059669" : "#dc2626"}`,
            }}
          >
            {connected ? "Connected" : "Disconnected / Stale"}
          </span>
          <button
            type="button"
            onClick={loadAll}
            style={{
              padding: "6px 12px",
              borderRadius: 6,
              border: "1px solid #334155",
              background: "#1e293b",
              color: "#e2e8f0",
              cursor: "pointer",
            }}
          >
            Refresh
          </button>
          <Link href="/" style={{ color: "#93c5fd", textDecoration: "none", fontSize: 14 }}>
            Homepage
          </Link>
        </div>
      </header>

      {errorMsg && (
        <div
          role="alert"
          style={{
            marginBottom: 14,
            padding: "10px 14px",
            borderRadius: 8,
            background: "rgba(239,68,68,0.14)",
            border: "1px solid #dc2626",
            color: "#fca5a5",
            fontSize: 13,
          }}
        >
          Data unavailable or stale: {errorMsg}
        </div>
      )}
      {notice && (
        <div
          style={{
            marginBottom: 14,
            padding: "10px 14px",
            borderRadius: 8,
            background: "rgba(56,189,248,0.12)",
            border: "1px solid #0284c7",
            color: "#7dd3fc",
            fontSize: 13,
          }}
        >
          {notice}
        </div>
      )}

      <nav style={{ display: "flex", gap: 8, flexWrap: "wrap", marginBottom: 20 }}>
        {TABS.map((t) => (
          <button
            key={t.id}
            type="button"
            onClick={() => setTab(t.id)}
            style={{
              padding: "7px 12px",
              borderRadius: 6,
              border: "1px solid #2b3a63",
              background: tab === t.id ? "#2b4c8c" : "#11182c",
              color: "#f1f5f9",
              cursor: "pointer",
              fontSize: 13,
              fontWeight: tab === t.id ? 600 : 400,
            }}
          >
            {t.label}
          </button>
        ))}
      </nav>

      {tab === "overview" && (
        <section style={{ display: "grid", gap: 18 }}>
          <div style={{ display: "grid", gridTemplateColumns: "repeat(auto-fit, minmax(170px, 1fr))", gap: 12 }}>
            {[
              ["Total Requests", summary.total_requests ?? 0],
              ["Allowed", summary.allowed ?? 0],
              ["Blocked (403)", summary.blocked_403 ?? 0],
              ["Rate Limited (429)", summary.rate_limited_429 ?? 0],
              ["Unavailable (503)", summary.backend_unavailable_503 ?? 0],
              ["Avg Risk Score", (summary.avg_risk_score ?? 0).toFixed(3)],
            ].map(([label, val]) => (
              <div key={String(label)} style={cardStyle}>
                <div style={{ fontSize: 12, color: "#94a3b8" }}>{label}</div>
                <div style={{ fontSize: 24, fontWeight: 700, marginTop: 4 }}>{val}</div>
              </div>
            ))}
          </div>

          <div style={{ display: "grid", gridTemplateColumns: "repeat(auto-fit, minmax(320px, 1fr))", gap: 14 }}>
            <div style={cardStyle}>
              <h2 style={{ margin: "0 0 10px", fontSize: 16 }}>Recent Security Events</h2>
              {events.length === 0 ? (
                <p style={{ color: "#94a3b8", fontSize: 13, margin: 0 }}>No events recorded yet.</p>
              ) : (
                <ul style={{ listStyle: "none", padding: 0, margin: 0, display: "grid", gap: 8 }}>
                  {events.slice(0, 8).map((ev, i) => (
                    <li key={ev.id || `${ev.timestamp}-${i}`}>
                      <button
                        type="button"
                        onClick={() => setSelectedEvent(ev)}
                        style={{
                          width: "100%",
                          textAlign: "left",
                          padding: "8px 10px",
                          borderRadius: 6,
                          border: "1px solid #243052",
                          background: "#0f172a",
                          color: "#e2e8f0",
                          cursor: "pointer",
                          fontSize: 12,
                        }}
                      >
                        <strong>{ev.decision || ev.status || "event"}</strong> · {ev.method} {ev.path} ·{" "}
                        {ev.client_ip || "unknown"}
                      </button>
                    </li>
                  ))}
                </ul>
              )}
            </div>

            <div style={cardStyle}>
              <h2 style={{ margin: "0 0 10px", fontSize: 16 }}>Selected Event Details</h2>
              {selectedEvent ? (
                <pre style={{ margin: 0, fontSize: 12, overflowX: "auto", color: "#93c5fd" }}>
                  {JSON.stringify(selectedEvent, null, 2)}
                </pre>
              ) : (
                <p style={{ color: "#94a3b8", fontSize: 13, margin: 0 }}>
                  Click an event to inspect its decision reason, risk score, and metadata.
                </p>
              )}
            </div>
          </div>
        </section>
      )}

      {tab === "live" && (
        <section style={cardStyle}>
          <div style={{ display: "flex", justifyContent: "space-between", alignItems: "center", gap: 12, marginBottom: 12 }}>
            <h2 style={{ margin: 0, fontSize: 16 }}>Live Traffic & Security Events</h2>
            <select
              value={decisionFilter}
              onChange={(e) => setDecisionFilter(e.target.value)}
              style={{ padding: "6px 10px", borderRadius: 6, background: "#0f172a", color: "#e2e8f0", border: "1px solid #334155" }}
            >
              <option value="all">All decisions</option>
              <option value="allow">Allow</option>
              <option value="throttle">Throttle</option>
              <option value="block">Block</option>
            </select>
          </div>
          {filteredEvents.length === 0 ? (
            <p style={{ color: "#94a3b8", fontSize: 13, margin: 0 }}>No matching traffic events.</p>
          ) : (
            <div style={{ overflowX: "auto" }}>
              <table style={{ width: "100%", borderCollapse: "collapse", fontSize: 13 }}>
                <thead>
                  <tr style={{ textAlign: "left", borderBottom: "1px solid #243052", color: "#94a3b8" }}>
                    <th style={{ padding: 8 }}>Time</th>
                    <th style={{ padding: 8 }}>Client</th>
                    <th style={{ padding: 8 }}>Request</th>
                    <th style={{ padding: 8 }}>Status</th>
                    <th style={{ padding: 8 }}>Decision</th>
                    <th style={{ padding: 8 }}>Reason</th>
                  </tr>
                </thead>
                <tbody>
                  {filteredEvents.slice(0, 50).map((ev, idx) => (
                    <tr
                      key={ev.id || idx}
                      onClick={() => setSelectedEvent(ev)}
                      style={{ borderBottom: "1px solid #1b2542", cursor: "pointer" }}
                    >
                      <td style={{ padding: 8 }}>{ev.timestamp || "-"}</td>
                      <td style={{ padding: 8 }}>{ev.client_ip || "-"}</td>
                      <td style={{ padding: 8 }}>
                        {ev.method} {ev.path}
                      </td>
                      <td style={{ padding: 8 }}>{ev.status ?? "-"}</td>
                      <td style={{ padding: 8 }}>{ev.decision || "-"}</td>
                      <td style={{ padding: 8 }}>{ev.reason || "-"}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          )}
        </section>
      )}

      {tab === "clients" && (
        <section style={cardStyle}>
          <h2 style={{ margin: "0 0 12px", fontSize: 16 }}>Clients</h2>
          {clients.length === 0 ? (
            <p style={{ color: "#94a3b8", fontSize: 13, margin: 0 }}>No client activity recorded yet.</p>
          ) : (
            <pre style={{ margin: 0, fontSize: 12, overflowX: "auto" }}>{JSON.stringify(clients, null, 2)}</pre>
          )}
        </section>
      )}

      {tab === "incidents" && (
        <section style={cardStyle}>
          <h2 style={{ margin: "0 0 12px", fontSize: 16 }}>Incidents</h2>
          {incidents.length === 0 ? (
            <p style={{ color: "#94a3b8", fontSize: 13, margin: 0 }}>No active or past incidents.</p>
          ) : (
            <pre style={{ margin: 0, fontSize: 12, overflowX: "auto" }}>{JSON.stringify(incidents, null, 2)}</pre>
          )}
        </section>
      )}

      {tab === "endpoints" && (
        <section style={cardStyle}>
          <h2 style={{ margin: "0 0 12px", fontSize: 16 }}>Endpoint Analytics</h2>
          {endpoints.length === 0 ? (
            <p style={{ color: "#94a3b8", fontSize: 13, margin: 0 }}>No endpoint metrics recorded yet.</p>
          ) : (
            <pre style={{ margin: 0, fontSize: 12, overflowX: "auto" }}>{JSON.stringify(endpoints, null, 2)}</pre>
          )}
        </section>
      )}

      {tab === "policies" && (
        <section style={{ display: "grid", gap: 16 }}>
          <form onSubmit={createPolicy} style={{ ...cardStyle, display: "flex", gap: 10, flexWrap: "wrap", alignItems: "center" }}>
            <input
              type="text"
              placeholder="Policy name"
              value={newPolicyName}
              onChange={(e) => setNewPolicyName(e.target.value)}
              style={{ padding: "8px 10px", borderRadius: 6, background: "#0f172a", color: "#fff", border: "1px solid #334155" }}
            />
            <select
              value={newPolicyAction}
              onChange={(e) => setNewPolicyAction(e.target.value)}
              style={{ padding: "8px 10px", borderRadius: 6, background: "#0f172a", color: "#fff", border: "1px solid #334155" }}
            >
              <option value="block">block</option>
              <option value="throttle">throttle</option>
              <option value="monitor">monitor</option>
            </select>
            <input
              type="text"
              placeholder="Short description"
              value={newPolicyDesc}
              onChange={(e) => setNewPolicyDesc(e.target.value)}
              style={{ flex: 1, minWidth: 180, padding: "8px 10px", borderRadius: 6, background: "#0f172a", color: "#fff", border: "1px solid #334155" }}
            />
            <button
              type="submit"
              style={{ padding: "8px 14px", borderRadius: 6, background: "#2b4c8c", color: "#fff", border: "none", cursor: "pointer", fontWeight: 600 }}
            >
              Add Policy
            </button>
          </form>

          <div style={cardStyle}>
            <h2 style={{ margin: "0 0 12px", fontSize: 16 }}>Policies</h2>
            {policies.length === 0 ? (
              <p style={{ color: "#94a3b8", fontSize: 13, margin: 0 }}>No policies returned by control plane.</p>
            ) : (
              <div style={{ display: "grid", gap: 10 }}>
                {policies.map((pol) => (
                  <div
                    key={pol.id}
                    style={{
                      display: "flex",
                      justifyContent: "space-between",
                      alignItems: "center",
                      gap: 12,
                      flexWrap: "wrap",
                      padding: 12,
                      borderRadius: 8,
                      border: "1px solid #243052",
                      background: "#0f172a",
                    }}
                  >
                    <div>
                      <strong>{pol.name || pol.id}</strong>{" "}
                      <span style={{ fontSize: 12, color: "#94a3b8" }}>({pol.action || "rule"})</span>
                      {pol.description && <div style={{ fontSize: 12, color: "#cbd5e1" }}>{pol.description}</div>}
                    </div>
                    <div style={{ display: "flex", gap: 8 }}>
                      <button
                        type="button"
                        onClick={() => togglePolicy(pol)}
                        style={{ padding: "6px 10px", borderRadius: 6, border: "1px solid #334155", background: "#1e293b", color: "#fff", cursor: "pointer" }}
                      >
                        {pol.enabled ? "Disable" : "Enable"}
                      </button>
                      {pendingDeleteId === pol.id ? (
                        <button
                          type="button"
                          onClick={() => deletePolicy(pol.id)}
                          style={{ padding: "6px 10px", borderRadius: 6, border: "1px solid #dc2626", background: "#7f1d1d", color: "#fff", cursor: "pointer" }}
                        >
                          Confirm Delete
                        </button>
                      ) : (
                        <button
                          type="button"
                          onClick={() => setPendingDeleteId(pol.id)}
                          style={{ padding: "6px 10px", borderRadius: 6, border: "1px solid #475569", background: "transparent", color: "#fca5a5", cursor: "pointer" }}
                        >
                          Delete
                        </button>
                      )}
                    </div>
                  </div>
                ))}
              </div>
            )}
          </div>
        </section>
      )}

      {tab === "models" && (
        <section style={cardStyle}>
          <h2 style={{ margin: "0 0 8px", fontSize: 16 }}>ML Model Registry</h2>
          <p style={{ color: "#94a3b8", fontSize: 13, margin: "0 0 12px" }}>
            Active: <strong>{models.active_version || "none"}</strong> · Mode: <strong>{models.mode || "monitor"}</strong>
          </p>
          {(models.models || []).length === 0 ? (
            <p style={{ color: "#94a3b8", fontSize: 13, margin: 0 }}>No registered models found.</p>
          ) : (
            <div style={{ display: "grid", gap: 10 }}>
              {(models.models || []).map((m) => (
                <div
                  key={m.version}
                  style={{ display: "flex", justifyContent: "space-between", alignItems: "center", padding: 12, borderRadius: 8, border: "1px solid #243052", background: "#0f172a" }}
                >
                  <div>
                    <strong>{m.version}</strong> · {m.algorithm || "IsolationForest"}
                  </div>
                  <button
                    type="button"
                    onClick={() => activateModel(m.version)}
                    style={{ padding: "6px 12px", borderRadius: 6, background: "#2b4c8c", color: "#fff", border: "none", cursor: "pointer" }}
                  >
                    {m.active ? "Active" : "Activate"}
                  </button>
                </div>
              ))}
            </div>
          )}
        </section>
      )}

      {tab === "backends" && (
        <section style={cardStyle}>
          <h2 style={{ margin: "0 0 12px", fontSize: 16 }}>Backends</h2>
          {backends.length === 0 ? (
            <p style={{ color: "#94a3b8", fontSize: 13, margin: 0 }}>No backend records available.</p>
          ) : (
            <pre style={{ margin: 0, fontSize: 12, overflowX: "auto" }}>{JSON.stringify(backends, null, 2)}</pre>
          )}
        </section>
      )}

      {tab === "audit" && (
        <section style={cardStyle}>
          <h2 style={{ margin: "0 0 12px", fontSize: 16 }}>Audit Logs</h2>
          {auditLogs.length === 0 ? (
            <p style={{ color: "#94a3b8", fontSize: 13, margin: 0 }}>No audit entries recorded yet.</p>
          ) : (
            <pre style={{ margin: 0, fontSize: 12, overflowX: "auto" }}>{JSON.stringify(auditLogs, null, 2)}</pre>
          )}
        </section>
      )}

      {tab === "health" && (
        <section style={cardStyle}>
          <h2 style={{ margin: "0 0 12px", fontSize: 16 }}>System Health</h2>
          <pre style={{ margin: 0, fontSize: 12, overflowX: "auto" }}>{JSON.stringify({ control_plane_connected: connected, ...health }, null, 2)}</pre>
        </section>
      )}
    </main>
  );
}
