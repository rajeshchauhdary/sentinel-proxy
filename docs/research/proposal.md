# Project Proposal: SentinelProxy

## 1. Title
**SentinelProxy: Intelligent Layer-7 Reverse Proxy with Machine Learning-Based Threat Detection and Adaptive Traffic Filtering**

## 2. Problem Statement
Modern web applications face automated bots, scrapers, credential-stuffing/login abuse, repetitive endpoint scraping, and application-layer HTTP floods. Traditional reverse proxies forward traffic based purely on routing rules, while static signature rules struggle when automated clients vary request patterns while keeping HTTP syntax valid.

SentinelProxy addresses how a Layer-7 reverse proxy can inspect incoming HTTP traffic in real time, combine deterministic security rules with behavioral machine learning anomaly detection, and automatically apply proportionate actions (`ALLOW`, `THROTTLE`, `BLOCK`) with minimal latency overhead and graceful fallback when supporting services fail.

## 3. Scope & Threat Boundary
- **In Scope:** Application-layer (Layer-7) HTTP traffic abuse including high-frequency request floods, repetitive bot scraping, authentication endpoint abuse, malformed requests, and anomalous request timing/path patterns.
- **Out of Scope:** Upstream volumetric network-layer (L3/L4) DDoS mitigation, which belongs at the network edge/ISP layer.
- **Classification Terminology:** Traffic is categorized behaviorally as `NORMAL`, `SUSPICIOUS`, or `MALICIOUS / HIGH-RISK` (avoiding claims of deterministic human detection).

## 4. Core Objectives
1. Build a high-concurrency Go Layer-7 reverse proxy with health-checked backend routing, structured logging, and runtime telemetry (`/_sentinel/stats`).
2. Enforce deterministic security controls (IP blocklist, method allowlist, payload limits, threat pattern filtering, and token-bucket rate limiting with optional Redis backing).
3. Implement a local Python ML pipeline (`simulator` -> behavioral feature extraction -> Isolation Forest training -> HTTP scoring service) with no external LLM/API on the critical request path.
4. Combine rule, rate-limit, and ML signals into explainable decisions (`monitor` / `shadow` / `enforce` modes) with graceful degradation when ML or Redis is unavailable.
