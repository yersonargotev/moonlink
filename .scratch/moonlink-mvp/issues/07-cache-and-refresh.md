# 07: Disk cache, manual and automatic refresh

**What to build:** On launch the TUI renders the last snapshot from a JSON cache in the user cache dir, then refreshes in the background, showing "Refreshing…" in the status area. `r` refreshes manually; automatic refresh runs every N minutes (config, default 5). Refresh failures show a non-blocking error and keep the stale data.

**Blocked by:** 04

**Status:** resolved

- [x] First frame renders from cache before any `GitHub` call completes (teatest with a slow fake)
- [x] `r` triggers a refresh; concurrent refreshes are coalesced
- [x] Interval comes from config; ticks are driven by the injected clock in tests
- [x] A corrupt or missing cache is ignored without crashing
- [x] An error state is shown and cleared on the next successful refresh

## Comments

Implementation notes:

- Domain: `board.Snapshot{Boards []Board}` (pin order) holds every pinned project's board; `snap.Board(ref)` looks one up. `board.Refresh(ctx, a, cfg, prev)` loads all pins sequentially and returns the new snapshot plus `failed map[ref]error`; a failed project keeps its board from `prev`. `board.LoadCache(sys)` (missing/corrupt → empty) and `board.SaveCache` use `<CacheDir>/moonlink/snapshot.json`. Today (06) can read `m.snap.Boards` directly.
- Ports: `System.CacheDir()` (production `os.UserCacheDir`, fake `<home>/.cache`; `system.NewOS(home, configDir, cacheDir)`). `Clock.After(d)`; fake clock fires timers on `Advance`, with `Timers()` and `WaitTimers(t, n)`.
- Config: `refresh_minutes` (default 5), `cfg.RefreshInterval()`.
- TUI: `New` loads the cache; `Init` starts a refresh and the tick when pins exist. `m.startRefresh()` is the only entry (no-op while `m.refreshing`, so `r`/ticks coalesce). `m.syncBoard()` re-points `m.board` at the current pin's board in `m.snap` and derives `loading`/`loadErr`; call it after anything that changes `m.snap` or `m.current`. Mutations must not write `m.board`/`m.snap` directly: use local edits (`internal/tui/edits.go`). `id := m.addEdit(ref, func(board.Board) board.Board)` shows the change at once; `m.settleEdit(id, ok)` drops it on failure (revert) or keeps it until a refresh started after the success lands. `m.snap` = `m.base` (as fetched) + edits, so a refresh landing mid-mutation doesn't clobber it. 08 (status) and 10 (create) use this. The status line is `statusLine()`: `m.status` on the left, refresh state ("Refreshing…" / "Refresh failed: …" / "Updated hh:mm") right-aligned, capped at half width. `r` is in full help only.
- Fakes: `fake.GitHub.HoldBoards()` blocks `Board` until release; `BoardCalls()` counts calls.
- Tests: `startBoards` and `startStatus` serve all pins via `boardsGitHub()` (alice/4 too); `startBoards` waits for "Updated 09:00", so goldens never race the startup refresh. `newModel` starts without waiting; `startApp` waits for the first frame (it consumes output, so wait for text that appears only later). The renderer redraws only changed cells, so `WaitFor` on a changed suffix (e.g. "on Safari"), not the whole new string.

- Review fix: the cache has its own versioned format with explicit JSON keys (`internal/board/cache.go`, `cacheVersion`); a cache of another version, including the earlier unversioned one, is ignored like a corrupt one.
