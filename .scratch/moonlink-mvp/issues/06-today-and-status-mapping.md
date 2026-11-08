# 06: Today view and configurable status mapping

**What to build:** The Today tab (and `moonlink today --json`) shows, across all pinned projects, the user's items grouped into **In progress**, **Up next**, and **Done since yesterday** (with counts), including PRs merged since yesterday. Each project's Status options map to these groups with name-based defaults, overridable per project in config.

**Blocked by:** 04, 05

**Status:** resolved

- [x] Default mapping by case-insensitive name as described in the spec
- [x] Per-project override in config changes grouping (test with a custom status name)
- [x] "Since yesterday" uses the injected `Clock` (start of the previous local day)
- [x] Merged PRs appear in Done with a `merged` marker; closed issues with `done`
- [x] Each row shows key, title, project, and status marker; navigation, detail, and `o` work as in Issues

## Comments

Implementation notes:

- Domain: `internal/today`. `today.Build(cfg, boards, now, board.Query{All, Text})` returns a `Summary{Since, Groups}` with exactly three groups in `app.StatusGroups` order (`in_progress`, `up_next`, `done`); each `Row` carries its `board.Board`, `Item`, and `Marker`. `today.Since(now)` is the start of the previous day in now's location. `today.GroupOf(cfg, ref, status)` is the mapping: config override first, then the spec's default names (case-insensitive).
- Rules: open items go to their Status's group, and items with an unmapped Status are left out. Done since yesterday holds issues closed (marker `done`) and PRs merged (marker `merged`) at or after `Since`, plus open items whose Status maps to done. Older closed items and closed, unmerged PRs are left out. "Mine" is `board.Mine`, so `m` toggles Today too.
- `board.Query.Kind == ""` now selects both kinds.
- Config: `status_mapping: {<owner>/<n>: {<Status name>: in_progress|up_next|done}}`. Refs and names compare case-insensitively, and an unknown group is a load error. Read it with `cfg.StatusOverride(ref, status)`. `cfg.PinsByOwner()` is the sidebar order. Today follows snapshot order, which is config pin order.
- CLI: `moonlink today [--all] [--json]` loads boards with `board.Refresh(ctx, a, cfg, board.Snapshot{})`. It does not read or write the cache. The JSON schema is `{since, groups: [{id, title, count, items: [{key, kind, title, project, state, status, marker, url}]}]}`, and every group and array is always present. A failed project prints a `Warning:` on stderr and exits 1, and the rest still prints.
- TUI: Today renders from `m.snap.Boards` (`m.summary(q)`), so local edits (`addEdit`) and refreshes regroup it with no extra code. Item tabs and Today share `m.rows() []today.Row`, `m.highlighted()` (row with its board), `m.viewList`, and `viewDetail(board, item, width)`. j/k, `/`, `m`, `o`, and `s` work in Today. `a`, `c`, and `n` stay item-tab only. Pins whose last refresh failed show `Error:` lines at the top of Today.

- Review fix: an open item whose Status maps to done is in Done since yesterday only when its `UpdatedAt` is at or after `Since`.
