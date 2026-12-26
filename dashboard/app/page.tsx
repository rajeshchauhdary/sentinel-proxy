"use client";

import { useState } from "react";
import Link from "next/link";

const SCENARIOS = {
  clean: {
    label: "Clean",
    path: "GET /api/v1/users",
    status: "200 OK",
    edgeLabel: "PASS",
    outLabel: "200 OK",
    color: "#34d399",
    bucket: "42 / 60",
    score: "0.14",
    latency: "1.4 ms",
    upstream: "backend:8081",
    scorer: "isoforest-v1 · normal",
    audit: "jsonl -> :8090",
  },
  burst: {
    label: "Burst",
    path: "POST /api/login",
    status: "429",
    edgeLabel: "LIMIT",
    outLabel: "HELD",
    color: "#fbbf24",
    bucket: "0 / 60",
    score: "0.62",
    latency: "0.3 ms",
    upstream: "dropped@:8080",
    scorer: "skipped (bucket)",
    audit: "incident -> :8090",
  },
  scanner: {
    label: "Scanner",
    path: "GET /.env",
    status: "403",
    edgeLabel: "RULE",
    outLabel: "BLOCKED",
    color: "#f87171",
    bucket: "59 / 60",
    score: "0.91",
    latency: "0.2 ms",
    upstream: "dropped@:8080",
    scorer: "skipped (rule)",
    audit: "audit -> :8090",
  },
} as const;

const ENV_CARDS = [
  ["LISTEN_ADDR", ":8080", "Reverse proxy listener for incoming HTTP traffic."],
  ["BACKEND_URLS", "http://backend:8081", "Upstream application hosts behind the gateway."],
  ["ML_SERVICE_URL", "http://ml-scorer:8002", "Local Isolation Forest scoring service."],
  ["ML_MODE", "monitor", "Scoring posture: off, monitor, shadow, or enforce."],
  ["RATE_LIMIT_RPM", "120", "Per-IP request cap every minute."],
  ["RATE_LIMIT_BURST", "60", "Short burst allowance before throttling."],
  ["REDIS_URL", "(optional)", "Shared counters with local fallback if unset."],
  ["CONTROL_PLANE_TOKEN", "(optional)", "Admin write auth header on :8090."],
];

const SERVICES = [
  ["Go Reverse Proxy", ":8080", "Routing, rules, token buckets", "Verified", true],
  ["Control Plane API", ":8090", "Stats, incidents, policies, audit log", "Verified", true],
  ["PostgreSQL & JSONL", "schema + log", "Stored events and audit trail", "Verified", true],
  ["ML Scorer", "isoforest-v1 :8002", "Local anomaly baseline", "Baseline", false],
  ["Redis Counters", "REDIS_URL", "Optional shared limits", "Optional", false],
  ["Web Preview", ":3000", "Local Next.js interface", "Active", false],
] as const;

const TRIAGE = [
  ["true_positive", "Real abuse caught as expected."],
  ["false_positive", "Safe traffic flagged by mistake."],
  ["true_negative", "Normal request passed cleanly."],
  ["false_negative", "Suspicious request missed."],
];

const COMPOSE_CMD = "docker compose up -d --build --remove-orphans";
const HEALTH_CMD = "curl http://127.0.0.1:8080/health\ncurl http://127.0.0.1:8090/api/health";

export default function HomePage() {
  const [mode, setMode] = useState<keyof typeof SCENARIOS>("clean");
  const [copied, setCopied] = useState<"compose" | "health" | null>(null);
  const s = SCENARIOS[mode];

  async function copy(text: string, id: "compose" | "health") {
    try {
      await navigator.clipboard.writeText(text);
      setCopied(id);
      setTimeout(() => setCopied(null), 1500);
    } catch {
      setCopied(null);
    }
  }

  return (
    <div id="top">
      <header className="header">
        <div className="container header-inner">
          <a href="#top" className="brand">
            <svg width="26" height="26" viewBox="0 0 26 26" aria-hidden="true">
              <circle cx="13" cy="13" r="10.5" fill="none" stroke="#0088ff" strokeWidth="1.6" />
              <circle cx="13" cy="13" r="4.5" fill="none" stroke="#e8dec8" strokeWidth="1.5" />
              <line x1="13" y1="1" x2="13" y2="6" stroke="#59b0ff" strokeWidth="1.6" strokeLinecap="round" />
            </svg>
            <span>SentinelProxy</span>
          </a>

          <nav className="nav">
            <a href="#config">Environment</a>
            <a href="#run">Commands</a>
            <a href="#status">Status</a>
            <a href="https://github.com/rajeshchauhdary/sentinel-proxy" target="_blank" rel="noreferrer" className="nav-gh">
              GitHub
            </a>
            <Link href="/dashboard">Dashboard</Link>
          </nav>
        </div>
      </header>

      <main className="container">
        <section id="topology" className="hero">
          <div className="hero-top">
            <div>
              <div className="eyebrow mono">
                <span className="dot" />
                layer-7 http gateway
              </div>
              <h1>
                Stop bad traffic before it hits <span>your backend</span>.
              </h1>
            </div>
            <p className="lead">
              SentinelProxy sits in front of your app on :8080, enforcing rate limits and block
              rules, checking anomalies with Isolation Forest (:8002), and streaming audit logs to
              :8090—without blocking clean users if the scorer slows down.
            </p>
            <div className="hero-points mono">
              <span><b />Go proxy on :8080</span>
              <span><b />Local ML scorer on :8002</span>
              <span><b />Audit &amp; control on :8090</span>
            </div>
          </div>

          <div className="gateway-card">
            <div className="gateway-bar">
              <div className="seg mono" role="tablist">
                {(Object.keys(SCENARIOS) as Array<keyof typeof SCENARIOS>).map((key) => (
                  <button
                    key={key}
                    type="button"
                    role="tab"
                    aria-selected={mode === key}
                    onClick={() => setMode(key)}
                    className={mode === key ? "active" : ""}
                  >
                    {SCENARIOS[key].label}
                  </button>
                ))}
              </div>
              <span className="mono" style={{ fontSize: 12.5, color: s.color }}>
                {s.path} · {s.status} · 1.4ms
              </span>
            </div>

            <div className="gateway-svg-wrap">
              <svg viewBox="0 0 680 265" role="img" aria-label="SentinelProxy request topology">
                <rect x="14" y="42" width="150" height="104" rx="12" fill="#141416" stroke="rgba(232,222,200,0.24)" />
                <text x="89" y="84" textAnchor="middle" fill="#e8dec8" fontSize="17" fontWeight="600">Client</text>
                <text x="89" y="114" textAnchor="middle" fill="#b4aa97" fontSize="12.5" fontFamily="monospace">{s.path}</text>

                <text x="202" y="84" textAnchor="middle" fill="#66b8ff" fontSize="12" fontFamily="monospace">{s.edgeLabel}</text>
                <line x1="168" y1="94" x2="236" y2="94" stroke="#3b82f6" strokeWidth="2.2" className="flow-line" />
                <polygon points="236,89 246,94 236,99" fill="#3b82f6" />

                <rect x="248" y="14" width="212" height="156" rx="12" fill="#141416" stroke="#0088ff" strokeWidth="2.2" />
                <text x="354" y="54" textAnchor="middle" fill="#e8dec8" fontSize="17.5" fontWeight="600">Go Proxy (:8080)</text>
                <text x="354" y="86" textAnchor="middle" fill="#66b8ff" fontSize="13.5" fontFamily="monospace">{s.bucket}</text>
                <text x="354" y="116" textAnchor="middle" fill="#b4aa97" fontSize="12.5" fontFamily="monospace">isoforest-v1 · {s.score}</text>
                <text x="354" y="144" textAnchor="middle" fill="#b4aa97" fontSize="12" fontFamily="monospace">fail-open</text>

                <text x="498" y="84" textAnchor="middle" fill={s.color} fontSize="12" fontFamily="monospace">{s.status}</text>
                <line x1="464" y1="94" x2="528" y2="94" stroke={s.color} strokeWidth="2.2" className={mode === "clean" ? "flow-line" : "flow-paused"} />
                <polygon points="528,89 538,94 528,99" fill={s.color} />

                <rect x="540" y="42" width="126" height="104" rx="12" fill="#141416" stroke="rgba(232,222,200,0.24)" />
                <text x="603" y="84" textAnchor="middle" fill="#e8dec8" fontSize="17" fontWeight="600">Backend</text>
                <text x="603" y="114" textAnchor="middle" fill="#b4aa97" fontSize="13" fontFamily="monospace">:8081</text>

                <path d="M354 170 V188 H239 V206 M354 188 H469 V206" fill="none" stroke="rgba(102,184,255,0.55)" strokeWidth="1.5" className="flow-line-slow" />

                <rect x="136" y="206" width="206" height="44" rx="9" fill="#141416" stroke="rgba(232,222,200,0.24)" />
                <text x="239" y="233" textAnchor="middle" fill="#e8dec8" fontSize="13" fontFamily="monospace">isoforest-v1 (:8002)</text>

                <rect x="366" y="206" width="206" height="44" rx="9" fill="#141416" stroke="rgba(0,136,255,0.5)" />
                <text x="469" y="233" textAnchor="middle" fill="#66b8ff" fontSize="13" fontFamily="monospace">{s.audit.toUpperCase().replace("->", "->")}</text>
              </svg>
            </div>

            <div className="stage-foot mono">
              <div><small>Token Bucket</small><strong>{s.bucket}</strong></div>
              <div><small>Anomaly Scorer</small><strong>isoforest-v1 · {s.score}</strong></div>
              <div><small>Upstream Hop</small><strong style={{ color: s.color }}>{s.upstream} · 1.4ms</strong></div>
              <div><small>Audit Sink</small><strong>{s.audit}</strong></div>
            </div>
          </div>
        </section>

        <section id="config" className="section">
          <div className="sec-head">
            <div>
              <span className="sec-label mono">Environment</span>
              <h2 className="sec-title">Runtime settings</h2>
            </div>
            <p className="sec-copy">
              Default variables used by Docker Compose and the local preview.
            </p>
          </div>

          <div className="env-grid">
            {ENV_CARDS.map(([key, val, desc]) => (
              <div key={key} className="env-card">
                <code className="key mono">{key}</code>
                <code className="val mono">{val}</code>
                <p>{desc}</p>
              </div>
            ))}
          </div>
        </section>

        <section id="run" className="section">
          <div className="sec-head">
            <div>
              <span className="sec-label mono">Operations</span>
              <h2 className="sec-title">Startup, health, and triage scope</h2>
            </div>
            <p className="sec-copy">
              Start the stack, check service health, and review the triage labels.
            </p>
          </div>

          <div className="ops-grid">
            <div>
              <div className="cmd-card">
                <div className="cmd-head">
                  <span>Compose stack</span>
                  <button type="button" onClick={() => copy(COMPOSE_CMD, "compose")} className="btn-outline btn-sm mono">
                    {copied === "compose" ? "Copied" : "Copy"}
                  </button>
                </div>
                <pre className="mono">{COMPOSE_CMD}</pre>
              </div>

              <div className="cmd-card">
                <div className="cmd-head">
                  <span>Health checks</span>
                  <button type="button" onClick={() => copy(HEALTH_CMD, "health")} className="btn-outline btn-sm mono">
                    {copied === "health" ? "Copied" : "Copy"}
                  </button>
                </div>
                <pre className="mono">{HEALTH_CMD}</pre>
              </div>

              <div className="triage-grid mono">
                {TRIAGE.map(([code, desc]) => (
                  <div key={code} className="triage-item">
                    <code>{code}</code>
                    <span>{desc}</span>
                  </div>
                ))}
              </div>
            </div>

            <div id="status" className="status-panel">
              {SERVICES.map(([name, meta, desc, state, ok]) => (
                <div key={name} className="status-row">
                  <div>
                    <strong>{name}</strong>
                    <small className="mono">{meta} · {desc}</small>
                  </div>
                  <span className={ok ? "chip ok mono" : "chip mono"}>{state}</span>
                </div>
              ))}
            </div>
          </div>
        </section>
      </main>

      <footer className="container footer-rich">
        <div>
          <a href="#top" className="brand" style={{ marginBottom: 10 }}>
            <svg width="22" height="22" viewBox="0 0 26 26" aria-hidden="true">
              <circle cx="13" cy="13" r="10.5" fill="none" stroke="#0088ff" strokeWidth="1.6" />
              <circle cx="13" cy="13" r="4.5" fill="none" stroke="#e8dec8" strokeWidth="1.5" />
              <line x1="13" y1="1" x2="13" y2="6" stroke="#59b0ff" strokeWidth="1.6" strokeLinecap="round" />
            </svg>
            <span>SentinelProxy</span>
          </a>
          <p style={{ margin: "10px 0 0", maxWidth: "40ch", lineHeight: 1.7 }}>
            HTTP gateway with static rules, token buckets, local anomaly scoring, and audit logs.
          </p>
        </div>

        <div>
          <h3>Navigate</h3>
          <div className="footer-links">
            <a href="#topology">Flow</a>
            <a href="#config">Environment</a>
            <a href="#run">Commands</a>
            <a href="#status">Status</a>
            <Link href="/dashboard">Dashboard</Link>
          </div>
        </div>

        <div>
          <h3>Default Ports</h3>
          <div className="footer-ports mono">
            <span>Proxy <code>:8080</code></span>
            <span>Backend <code>:8081</code></span>
            <span>ML Scorer <code>:8002</code></span>
            <span>Control Plane <code>:8090</code></span>
            <span>Web UI <code>:3000</code></span>
          </div>
        </div>

        <div className="footer-bottom">
          <span>MIT License · SentinelProxy</span>
          <span>Not a replacement for global DDoS scrubbing or a commercial WAF.</span>
        </div>
      </footer>
    </div>
  );
}
