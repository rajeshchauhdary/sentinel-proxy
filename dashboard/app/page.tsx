import Link from "next/link";

const FEATURES = [
  {
    title: "Layer-7 Forwarding & Health",
    detail: "Forwards HTTP traffic with X-Forwarded-For headers, timeouts, graceful shutdown, and /health backend checks.",
  },
  {
    title: "Rules & Rate Limiting",
    detail: "Blocks bad paths, scanner user agents, and oversized bodies (403/413/405), and slows bursts with token buckets (429).",
  },
  {
    title: "Local Anomaly Scoring",
    detail: "Runs isoforest-v1 locally in monitor, shadow, or enforce mode while failing open if Redis or ML is offline.",
  },
  {
    title: "Live Control Plane",
    detail: "Exposes traffic totals, client profiles, endpoint metrics, incidents, audit logs, and policy toggles on :8090.",
  },
];

const STACK = [
  "Go (proxy & demo backend)",
  "Python (control plane, simulator & Isolation Forest)",
  "Next.js & TypeScript (homepage & dashboard)",
  "JSONL logs, PostgreSQL schema & Redis (optional)",
];

export default function HomePage() {
  return (
    <main style={{ maxWidth: 1080, margin: "0 auto", padding: "48px 24px 72px" }}>
      <header style={{ display: "flex", justifyContent: "space-between", alignItems: "center", gap: 16, marginBottom: 56, flexWrap: "wrap" }}>
        <strong style={{ fontSize: 18, letterSpacing: "0.02em" }}>SentinelProxy</strong>
        <nav style={{ display: "flex", gap: 16, alignItems: "center", fontSize: 14 }}>
          <a href="#how-it-works" style={{ color: "#cbd5e1", textDecoration: "none" }}>How It Works</a>
          <a href="#status" style={{ color: "#cbd5e1", textDecoration: "none" }}>Status</a>
          <Link
            href="/dashboard"
            style={{
              padding: "8px 14px",
              borderRadius: 6,
              background: "#2b4c8c",
              color: "#fff",
              textDecoration: "none",
              fontWeight: 600,
            }}
          >
            Explore Dashboard
          </Link>
        </nav>
      </header>

      <section style={{ marginBottom: 64 }}>
        <p style={{ color: "#38bdf8", fontSize: 13, fontWeight: 600, marginBottom: 10 }}>
          Open-Source Layer-7 Security Gateway
        </p>
        <h1 style={{ fontSize: "clamp(2.2rem, 5vw, 3.5rem)", lineHeight: 1.08, margin: "0 0 18px" }}>
          Intelligent Security for Your Web Traffic.
        </h1>
        <p style={{ maxWidth: 700, fontSize: 18, lineHeight: 1.6, color: "#cbd5e1", margin: "0 0 28px" }}>
          SentinelProxy monitors incoming web requests, detects suspicious activity, and helps protect applications using security rules, traffic analysis, and machine learning.
        </p>
        <div style={{ display: "flex", gap: 12, flexWrap: "wrap" }}>
          <Link
            href="/dashboard"
            style={{
              padding: "12px 20px",
              borderRadius: 8,
              background: "#2b4c8c",
              color: "#fff",
              textDecoration: "none",
              fontWeight: 600,
            }}
          >
            Explore Dashboard
          </Link>
          <a
            href="#how-it-works"
            style={{
              padding: "12px 20px",
              borderRadius: 8,
              border: "1px solid #334155",
              color: "#e2e8f0",
              textDecoration: "none",
              fontWeight: 600,
            }}
          >
            How It Works
          </a>
        </div>
      </section>

      <section id="how-it-works" style={{ display: "grid", gridTemplateColumns: "repeat(auto-fit, minmax(240px, 1fr))", gap: 16, marginBottom: 56 }}>
        {FEATURES.map((item) => (
          <article key={item.title} style={{ background: "#141c33", border: "1px solid #243052", borderRadius: 10, padding: 20 }}>
            <h2 style={{ margin: "0 0 8px", fontSize: 17 }}>{item.title}</h2>
            <p style={{ margin: 0, fontSize: 14, lineHeight: 1.55, color: "#cbd5e1" }}>{item.detail}</p>
          </article>
        ))}
      </section>

      <section style={{ display: "grid", gridTemplateColumns: "repeat(auto-fit, minmax(300px, 1fr))", gap: 20, marginBottom: 56 }}>
        <div style={{ background: "#141c33", border: "1px solid #243052", borderRadius: 10, padding: 22 }}>
          <h2 style={{ margin: "0 0 10px", fontSize: 19 }}>What Problem It Solves</h2>
          <p style={{ margin: "0 0 12px", fontSize: 14, lineHeight: 1.6, color: "#cbd5e1" }}>
            SentinelProxy checks requests before they reach your application so you can catch scanner probes, burst floods, and login abuse without flying blind.
          </p>
          <pre style={{ margin: 0, fontSize: 12, lineHeight: 1.5, overflowX: "auto", color: "#93c5fd" }}>
{`Client --> Proxy (:8080) --> Backend (:8081)
               |  ^
               |  +-- Redis / ML (fail-open)
               v
         Logs --> Control Plane (:8090) --> /dashboard`}
          </pre>
        </div>

        <div style={{ background: "#141c33", border: "1px solid #243052", borderRadius: 10, padding: 22 }}>
          <h2 style={{ margin: "0 0 10px", fontSize: 19 }}>Technology Stack</h2>
          <ul style={{ margin: "0 0 16px", paddingLeft: 18, fontSize: 14, lineHeight: 1.7, color: "#cbd5e1" }}>
            {STACK.map((s) => (
              <li key={s}>{s}</li>
            ))}
          </ul>
          <div id="status" style={{ fontSize: 13, color: "#94a3b8", borderTop: "1px solid #243052", paddingTop: 12 }}>
            <strong style={{ color: "#e2e8f0" }}>Honest Scope:</strong> Built for Layer-7 HTTP inspection and observability—not a replacement for upstream DDoS protection or a commercial WAF.
          </div>
        </div>
      </section>

      <footer style={{ borderTop: "1px solid #243052", paddingTop: 20, display: "flex", justifyContent: "space-between", flexWrap: "wrap", gap: 12, fontSize: 13, color: "#94a3b8" }}>
        <span>MIT License · SentinelProxy</span>
        <div style={{ display: "flex", gap: 16 }}>
          <a href="https://github.com/rajeshchauhdary/sentinel-proxy" target="_blank" rel="noreferrer" style={{ color: "#93c5fd", textDecoration: "none" }}>
            GitHub
          </a>
          <Link href="/dashboard" style={{ color: "#93c5fd", textDecoration: "none" }}>
            Dashboard
          </Link>
        </div>
      </footer>
    </main>
  );
}
