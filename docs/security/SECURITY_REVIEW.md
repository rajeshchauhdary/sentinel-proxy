# Security Review Checklist (SECURITY-REVIEW-001)

- Proxy framing: validate Content-Length and Transfer-Encoding; reject ambiguous requests.
- Forwarding headers: trust X-Forwarded-For and X-Real-IP only from configured trusted proxies.
- Backend targets: validate scheme, host, and SSRF boundaries before registration.
- Control plane auth: require token on mutating routes; keep admin secrets out of browser bundles.
- Logging hygiene: redact authorization headers, tokens, passwords, cookies, and unneeded bodies.
