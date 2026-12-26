import Link from "next/link";
import OperatorConsole from "../components/OperatorConsole";

export default function ConsoleRoutePage() {
  return (
    <div className="page">
      <header className="header">
        <div className="container header-inner">
          <Link href="/" className="brand">
            <svg width="26" height="26" viewBox="0 0 26 26" aria-hidden="true">
              <circle cx="13" cy="13" r="10.5" fill="none" stroke="#0088ff" strokeWidth="1.6" />
              <circle cx="13" cy="13" r="4.5" fill="none" stroke="#e8dec8" strokeWidth="1.5" />
            </svg>
            <span>SentinelProxy</span>
          </Link>
          <nav className="nav">
            <Link href="/">Overview</Link>
            <Link href="/#config">Environment</Link>
            <Link href="/#run">Commands</Link>
          </nav>
        </div>
      </header>

      <main className="container" style={{ paddingTop: 48 }}>
        <div className="kicker mono">
          <span className="dot" />
          :8090 telemetry · :8080 ingress
        </div>
        <h1 style={{ margin: "14px 0 10px", fontSize: 34, letterSpacing: "-0.025em" }}>
          Traffic &amp; Policy Dashboard
        </h1>
        <p className="sec-copy" style={{ marginTop: 0, maxWidth: 620 }}>
          Inspect sample requests, adjust <code>ML_MODE</code>, and label triage outcomes before
          wiring live <code>:8090</code> endpoints.
        </p>
        <OperatorConsole />
      </main>
    </div>
  );
}
