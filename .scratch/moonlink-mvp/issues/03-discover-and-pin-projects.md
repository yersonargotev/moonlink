# 03: Discover and pin Projects (v2); sidebar grouped by org

**What to build:** `moonlink project list --json` discovers the Projects (v2) the user can access in each profile's organizations and user account. `moonlink project pin|unpin <owner>/<number>` updates config. The TUI sidebar shows pinned projects grouped by organization; `tab` moves focus between sidebar and list; selecting a project makes it the current context.

**Blocked by:** 02

**Status:** ready-for-agent

- [ ] Discovery covers organization-owned and user-owned projects across all profiles and hosts
- [ ] Pin/unpin persists to config and is idempotent
- [ ] Sidebar groups pinned projects by owner; `j/k` and `enter` select; `tab` switches focus (teatest)
- [ ] `project list --json` has a stable schema (owner, number, title, profile, host, url)
