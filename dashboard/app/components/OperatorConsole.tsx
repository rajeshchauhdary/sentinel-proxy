"use client";

import { useState } from "react";

type Feedback =
  | "unlabeled"
  | "true_positive"
  | "false_positive"
  | "true_negative"
  | "false_negative";

type EventItem = {
  id: string;
  status: "200" | "429" | "403";
  score: string;
  ip: string;
  path: string;
  reason: string;
  latency: string;
  userAgent: string;
  upstream: string;
  bucketRemaining: string;
};

const INITIAL_EVENTS: EventItem[] = [
  {
    id: "evt-901",
    status: "200",
    score: "0.14",
    ip: "10.0.4.18",
    path: "GET /api/v1/users",
    reason: "PASS",
    latency: "1.4 ms",
    userAgent: "curl/8.7.1",
    upstream: "http://backend:8081",
    bucketRemaining: "42 / 60",
  },
  {
    id: "evt-902",
    status: "429",
    score: "0.62",
    ip: "185.220.101.4",
    path: "POST /api/login",
    reason: "token_bucket",
    latency: "0.3 ms",
    userAgent: "python-httpx/0.27",
    upstream: "dropped@:8080",
    bucketRemaining: "0 / 60",
  },
  {
    id: "evt-903",
    status: "403",
    score: "0.91",
    ip: "45.155.205.9",
    path: "GET /.env?probe=1",
    reason: "rule:path",
    latency: "0.2 ms",
    userAgent: "masscan/1.3",
    upstream: "dropped@:8080",
    bucketRemaining: "59 / 60",
  },
  {
    id: "evt-904",
    status: "200",
    score: "0.09",
    ip: "10.0.4.22",
    path: "GET /api/v1/health",
    reason: "PASS",
    latency: "0.8 ms",
    userAgent: "kube-probe/1.31",
    upstream: "http://backend:8081",
    bucketRemaining: "58 / 60",
  },
  {
    id: "evt-905",
    status: "403",
    score: "0.87",
    ip: "194.26.135.12",
    path: "GET /wp-login.php",
    reason: "rule:path",
    latency: "0.2 ms",
    userAgent: "Mozilla/5.0 scanner",
    upstream: "dropped@:8080",
    bucketRemaining: "55 / 60",
  },
  {
    id: "evt-906",
    status: "429",
    score: "0.58",
    ip: "185.220.101.4",
    path: "POST /api/login",
    reason: "token_bucket",
    latency: "0.3 ms",
    userAgent: "python-httpx/0.27",
    upstream: "dropped@:8080",
    bucketRemaining: "0 / 60",
  },
];

const INITIAL_AUDIT = [
  { time: "12:28:04", actor: "system", msg: "ML_MODE initialized to monitor (fail-open)" },
  { time: "12:29:17", actor: "proxy:8080", msg: "token_bucket burst=60, rpm=120 active" },
  { time: "12:30:42", actor: "api:8090", msg: "JSONL telemetry sink healthy at /api/health" },
];

function nowStamp() {
  return new Date().toTimeString().slice(0, 8);
}

export default function OperatorConsole() {
  const [tab, setTab] = useState<"events" | "policies" | "audit">("events");
  const [statusFilter, setStatusFilter] = useState<"all" | "200" | "429" | "403">("all");
  const [selectedId, setSelectedId] = useState<string>("evt-903");
  const [mlMode, setMlMode] = useState<"off" | "monitor" | "shadow" | "enforce">("monitor");
  const [tokenGuard, setTokenGuard] = useState(true);
  const [rpm, setRpm] = useState(120);
  const [burst, setBurst] = useState(60);
  const [probeState, setProbeState] = useState<"idle" | "checking" | "offline" | "online">("idle");
  const [copiedJsonl, setCopiedJsonl] = useState(false);
  const [audit, setAudit] = useState(INITIAL_AUDIT);
  const [labels, setLabels] = useState<Record<string, Feedback>>({
    "evt-901": "true_negative",
    "evt-902": "true_positive",
    "evt-903": "true_positive",
    "evt-904": "true_negative",
    "evt-905": "true_positive",
    "evt-906": "true_positive",
  });

  function pushAudit(actor: string, msg: string) {
    setAudit((prev) => [{ time: nowStamp(), actor, msg }, ...prev]);
  }

  async function pingControlPlane() {
    setProbeState("checking");
    const controller = new AbortController();
    const timer = setTimeout(() => controller.abort(), 1500);
    try {
      const res = await fetch("http://127.0.0.1:8090/api/health", {
        signal: controller.signal,
      });
      clearTimeout(timer);
      if (res.ok) {
        setProbeState("online");
        pushAudit("probe", "GET :8090/api/health returned 200 OK");
        return;
      }
      setProbeState("offline");
      pushAudit("probe", `GET :8090/api/health returned ${res.status} (sample fallback)`);
    } catch {
      clearTimeout(timer);
      setProbeState("offline");
      pushAudit("probe", ":8090 unreachable; keeping local sample fallback");
    }
  }

  function exportLabels() {
    const payload = JSON.stringify(
      {
        generated_at: new Date().toISOString(),
        ml_mode: mlMode,
        rate_limit_rpm: rpm,
        rate_limit_burst: burst,
        labels,
      },
      null,
      2,
    );
    const blob = new Blob([payload], { type: "application/json" });
    const url = URL.createObjectURL(blob);
    const a = document.createElement("a");
    a.href = url;
    a.download = "sentinel-triage-labels.json";
    a.click();
    URL.revokeObjectURL(url);
    pushAudit("export", "downloaded sentinel-triage-labels.json");
  }

  const visibleEvents =
    statusFilter === "all"
      ? INITIAL_EVENTS
      : INITIAL_EVENTS.filter((e) => e.status === statusFilter);

  const selectedEvent =
    INITIAL_EVENTS.find((e) => e.id === selectedId) ?? INITIAL_EVENTS[0];

  const blockedCount = INITIAL_EVENTS.filter((e) => e.status === "403").length;
  const throttledCount = INITIAL_EVENTS.filter((e) => e.status === "429").length;
  const labelCounts = Object.values(labels).reduce<Record<Feedback, number>>(
    (acc, v) => {
      acc[v] += 1;
      return acc;
    },
    {
      unlabeled: 0,
      true_positive: 0,
      false_positive: 0,
      true_negative: 0,
      false_negative: 0,
    },
  );

  const jsonlRecord = JSON.stringify({
    id: selectedEvent.id,
    ip: selectedEvent.ip,
    path: selectedEvent.path,
    status: Number(selectedEvent.status),
    anomaly_score: Number(selectedEvent.score),
    reason: selectedEvent.reason,
    feedback: labels[selectedEvent.id] ?? "unlabeled",
  });

  async function copySelectedJsonl() {
    try {
      await navigator.clipboard.writeText(jsonlRecord);
      setCopiedJsonl(true);
      setTimeout(() => setCopiedJsonl(false), 1500);
    } catch {
      setCopiedJsonl(false);
    }
  }

  return (
    <div>
      <div className="dash-kpis mono">
        <div className="dash-kpi">
          <small>Sample Events</small>
          <strong>{INITIAL_EVENTS.length}</strong>
          <span>:8080 ingress</span>
        </div>
        <div className="dash-kpi">
          <small>Blocked (403)</small>
          <strong style={{ color: "var(--block)" }}>{blockedCount}</strong>
          <span>static path/UA rules</span>
        </div>
        <div className="dash-kpi">
          <small>Throttled (429)</small>
          <strong style={{ color: "var(--warn)" }}>{throttledCount}</strong>
          <span>{rpm} RPM · {burst} burst</span>
        </div>
        <div className="dash-kpi">
          <small>True Positives</small>
          <strong style={{ color: "var(--ok)" }}>{labelCounts.true_positive}</strong>
          <span>ML_MODE={mlMode}</span>
        </div>
      </div>

      <div className="console-shell">
        <div className="console-bar">
          <div className="console-tabs mono" role="tablist">
            <button
              type="button"
              className={tab === "events" ? "active" : ""}
              onClick={() => setTab("events")}
            >
              Live Events ({INITIAL_EVENTS.length})
            </button>
            <button
              type="button"
              className={tab === "policies" ? "active" : ""}
              onClick={() => setTab("policies")}
            >
              Policies (:8090)
            </button>
            <button
              type="button"
              className={tab === "audit" ? "active" : ""}
              onClick={() => setTab("audit")}
            >
              Audit Log ({audit.length})
            </button>
          </div>

          <div className="console-tabs mono">
            <button type="button" onClick={pingControlPlane}>
              {probeState === "checking"
                ? "Pinging :8090..."
                : probeState === "online"
                  ? ":8090 Online"
                  : probeState === "offline"
                    ? ":8090 Offline (Sample)"
                    : "Ping :8090"}
            </button>
            <button type="button" onClick={exportLabels}>
              Export JSON
            </button>
          </div>
        </div>

        <div className="dash-triage-bar mono">
          <div className="dash-triage-pill">
            <span style={{ color: "var(--ok)" }}>true_positive</span>
            <strong>{labelCounts.true_positive}</strong>
          </div>
          <div className="dash-triage-pill">
            <span style={{ color: "var(--sand-dim)" }}>true_negative</span>
            <strong>{labelCounts.true_negative}</strong>
          </div>
          <div className="dash-triage-pill">
            <span style={{ color: "var(--warn)" }}>false_positive</span>
            <strong>{labelCounts.false_positive}</strong>
          </div>
          <div className="dash-triage-pill">
            <span style={{ color: "var(--block)" }}>false_negative / open</span>
            <strong>{labelCounts.false_negative + labelCounts.unlabeled}</strong>
          </div>
        </div>

        {tab === "events" && (
          <div className="mono">
            <div className="dash-toolbar">
              <span
                style={{
                  fontSize: 11,
                  color: "var(--sand-faint)",
                  textTransform: "uppercase",
                  letterSpacing: "0.1em",
                }}
              >
                Click a row to inspect · Filter by status
              </span>
              <div className="dash-filters">
                {(["all", "200", "429", "403"] as const).map((st) => (
                  <button
                    key={st}
                    type="button"
                    className={statusFilter === st ? "active" : ""}
                    onClick={() => setStatusFilter(st)}
                  >
                    {st === "all" ? "All" : st}
                  </button>
                ))}
              </div>
            </div>

            {visibleEvents.map((e) => (
              <div
                key={e.id}
                onClick={() => setSelectedId(e.id)}
                className={
                  selectedId === e.id
                    ? "event-row-rich is-selected"
                    : "event-row-rich"
                }
                style={{ cursor: "pointer" }}
              >
                <span
                  style={{
                    color:
                      e.status === "200"
                        ? "var(--ok)"
                        : e.status === "429"
                          ? "var(--warn)"
                          : "var(--block)",
                  }}
                >
                  {e.status} · {e.score}
                </span>
                <span style={{ color: "var(--sand-dim)" }}>{e.ip}</span>
                <span>{e.path}</span>
                <span style={{ color: "var(--blue-hi)" }}>{e.reason}</span>
                <span style={{ color: "var(--sand-dim)" }}>{e.latency}</span>
                <select
                  aria-label={`Feedback for ${e.id}`}
                  value={labels[e.id] ?? "unlabeled"}
                  onClick={(ev) => ev.stopPropagation()}
                  onChange={(ev) => {
                    const val = ev.target.value as Feedback;
                    setLabels((prev) => ({ ...prev, [e.id]: val }));
                    pushAudit("operator", `labeled ${e.id} as ${val}`);
                  }}
                  className="label-select mono"
                >
                  <option value="unlabeled">unlabeled</option>
                  <option value="true_positive">true_positive</option>
                  <option value="false_positive">false_positive</option>
                  <option value="true_negative">true_negative</option>
                  <option value="false_negative">false_negative</option>
                </select>
              </div>
            ))}

            <div className="event-inspector">
              <div className="event-inspector-top">
                <span style={{ fontSize: 12.5, fontWeight: 600 }}>
                  Event Inspector · {selectedEvent.id}
                </span>
                <div className="console-tabs">
                  <button type="button" onClick={copySelectedJsonl}>
                    {copiedJsonl ? "Copied JSONL" : "Copy JSONL"}
                  </button>
                </div>
              </div>
              <div className="event-inspector-grid">
                <div>
                  <small>User-Agent</small>
                  <span>{selectedEvent.userAgent}</span>
                </div>
                <div>
                  <small>Upstream Target</small>
                  <span>{selectedEvent.upstream}</span>
                </div>
                <div>
                  <small>Bucket Remaining</small>
                  <span>{selectedEvent.bucketRemaining}</span>
                </div>
              </div>
              <pre>{jsonlRecord}</pre>
            </div>
          </div>
        )}

        {tab === "policies" && (
          <div className="policy-grid">
            <div className="policy-box">
              <strong>ML_MODE (isoforest-v1 @ :8002)</strong>
              <small>Unreachable scorer typically fails open to protect availability.</small>
              <div className="console-tabs mono" style={{ marginTop: 12 }}>
                {(["off", "monitor", "shadow", "enforce"] as const).map((m) => (
                  <button
                    key={m}
                    type="button"
                    className={mlMode === m ? "active" : ""}
                    onClick={() => {
                      setMlMode(m);
                      pushAudit("policy", `ML_MODE updated to ${m}`);
                    }}
                  >
                    {m}
                  </button>
                ))}
              </div>
            </div>

            <div className="policy-box">
              <strong>CONTROL_PLANE_TOKEN</strong>
              <small>Require X-Sentinel-Token on admin write calls to :8090.</small>
              <div className="console-tabs mono" style={{ marginTop: 12 }}>
                <button
                  type="button"
                  className={tokenGuard ? "active" : ""}
                  onClick={() => {
                    setTokenGuard((v) => {
                      pushAudit(
                        "policy",
                        `X-Sentinel-Token set to ${!v ? "REQUIRED" : "DISABLED"}`,
                      );
                      return !v;
                    });
                  }}
                >
                  {tokenGuard ? "Required" : "Disabled"}
                </button>
              </div>
            </div>

            <div className="policy-box">
              <strong>RATE_LIMIT_RPM</strong>
              <small>Per-client-IP requests per minute enforced on :8080.</small>
              <input
                type="number"
                className="policy-input mono"
                value={rpm}
                min={10}
                max={10000}
                onChange={(e) => {
                  const next = Number(e.target.value) || 120;
                  setRpm(next);
                  pushAudit("policy", `RATE_LIMIT_RPM set to ${next}`);
                }}
              />
            </div>

            <div className="policy-box">
              <strong>RATE_LIMIT_BURST</strong>
              <small>Short burst allowance before returning 429 Too Many Requests.</small>
              <input
                type="number"
                className="policy-input mono"
                value={burst}
                min={1}
                max={5000}
                onChange={(e) => {
                  const next = Number(e.target.value) || 60;
                  setBurst(next);
                  pushAudit("policy", `RATE_LIMIT_BURST set to ${next}`);
                }}
              />
            </div>

            <div className="policy-preview mono">
              <strong style={{ fontSize: 12.5 }}>Control Plane Request Preview (:8090)</strong>
              <pre>{`PATCH http://127.0.0.1:8090/api/policies
${tokenGuard ? "X-Sentinel-Token: <token>\n" : ""}Content-Type: application/json

{"ml_mode":"${mlMode}","rate_limit_rpm":${rpm},"rate_limit_burst":${burst}}`}</pre>
            </div>
          </div>
        )}

        {tab === "audit" && (
          <div className="mono">
            <div className="dash-toolbar">
              <span style={{ fontSize: 11.5, color: "var(--sand-dim)" }}>
                Local session trail (synced with policy &amp; triage edits)
              </span>
              <div className="console-tabs">
                <button
                  type="button"
                  onClick={() => {
                    setAudit(INITIAL_AUDIT);
                  }}
                >
                  Reset Log
                </button>
              </div>
            </div>
            {audit.map((row, idx) => (
              <div key={`${row.time}-${idx}`} className="audit-row">
                <span>{row.time}</span>
                <strong>{row.actor}</strong>
                <span>{row.msg}</span>
              </div>
            ))}
          </div>
        )}
      </div>
    </div>
  );
}
