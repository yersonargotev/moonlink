# 06: Today view and configurable status mapping

**What to build:** The Today tab (and `moonlink today --json`) shows, across all pinned projects, the user's items grouped into **In progress**, **Up next**, and **Done since yesterday** (with counts), including PRs merged since yesterday. Each project's Status options map to these groups with name-based defaults, overridable per project in config.

**Blocked by:** 04, 05

**Status:** ready-for-agent

- [ ] Default mapping by case-insensitive name as described in the spec
- [ ] Per-project override in config changes grouping (test with a custom status name)
- [ ] "Since yesterday" uses the injected `Clock` (start of the previous local day)
- [ ] Merged PRs appear in Done with a `merged` marker; closed issues with `done`
- [ ] Each row shows key, title, project, and status marker; navigation, detail, and `o` work as in Issues
