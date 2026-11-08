# 07: Status messages that expire, and a distinct error style

**What to build:** success status messages (`Opened …`, `Set …`, `Assigned …`, `Commented on …`, `Created …`) expire after a few seconds on `app.Clock`, as copy messages already do (`copiedFor`, `internal/tui/copy.go`), so stale lines clear. Errors stay until the next action and are visually distinct (for example a red `✗`). See research §2 (list) and §4.2.

**Blocked by:** 04

**Status:** needs-triage

- [ ] Success messages clear after the lifetime unless the status line has moved on
- [ ] Errors stay and are styled apart from successes and in-flight work
