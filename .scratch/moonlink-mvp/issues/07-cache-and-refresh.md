# 07: Disk cache, manual and automatic refresh

**What to build:** On launch the TUI renders the last snapshot from a JSON cache in the user cache dir, then refreshes in the background, showing "Refreshing…" in the status area. `r` refreshes manually; automatic refresh runs every N minutes (config, default 5). Refresh failures show a non-blocking error and keep the stale data.

**Blocked by:** 04

**Status:** ready-for-agent

- [ ] First frame renders from cache before any `GitHub` call completes (teatest with a slow fake)
- [ ] `r` triggers a refresh; concurrent refreshes are coalesced
- [ ] Interval comes from config; ticks are driven by the injected clock in tests
- [ ] A corrupt or missing cache is ignored without crashing
- [ ] An error state is shown and cleared on the next successful refresh
