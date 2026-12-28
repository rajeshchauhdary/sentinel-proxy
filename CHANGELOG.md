# Changelog

- CHANGE-001: Organized and embedded four UI screenshots (homepage.png, dashboard-overview.png, environment.png, status.png) in README.md on main.
- CHANGE-002: Aligned documentation plan with SentinelProxy V2 master specification, enforcing sequential IDs and removing calendar dates from docs.

- CHANGE-003: Added starter dataset source manifest, security review checklist, and supervised ML plan for SentinelProxy V2.

- CHANGE-004: Fixed Windows PATH handling in control-plane pytest subprocess test, synced V2 root docs, and removed calendar dates from docker and testing docs.

- CHANGE-005: Inherited full process environment in control-plane pytest subprocess so Windows socket/runtime variables resolve cleanly.

- CHANGE-006: Inherited full os.environ and bypassed system HTTP proxy for loopback calls in control-plane pytest test.
