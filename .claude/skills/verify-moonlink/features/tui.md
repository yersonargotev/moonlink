# TUI launch and browsing

Running `moonlink` with no arguments opens the TUI, which has five parts:

- A sidebar of pinned projects grouped by owner.
- Tabs `1` Issues, `2` PRs, and `3` Today.
- A list.
- A detail pane.
- A status line that shows the refresh state.

On start, the TUI selects the first pinned project and refreshes from GitHub.

## Sub-features

- `tui-launch` starts from an empty cache, selects the first pin, and shows `Updated hh:mm` after the first refresh.
- `tui-scope` toggles mine and all with `m`. The counter `[mine x/y]` or `[all y/y]` updates.
- `tui-tabs` switches between Issues, PRs, and Today with `1`, `2`, and `3`.
- `tui-detail` shows the highlighted item in the detail pane. `enter` focuses the detail, and `esc` or `enter` returns to the list.
- `tui-quit` exits with status `0` on `q`.

## How to get to it (user POV)

- Run `moonlink` in a terminal, at least 100 columns wide.

## Driving it with moonlink-verify

Preconditions:

- Baseline preconditions hold, and no TUI is running for this run.

- **Launch.** Run `scripts/moonlink-verify tui start`, then `scripts/moonlink-verify tui wait 'Updated [0-9]{2}:[0-9]{2}' 45`. Run `scripts/moonlink-verify tui capture tui-launch`. The tab bar shows `[ Issues ]`. The sidebar shows `Projects`, the owner, and `›● <title> #<n>` (selected and current, with no key pressed). The list heading reads `Issues · <owner>/<n> <title>`.
- **Scope.** Run `scripts/moonlink-verify tui keys Tab m`, then `scripts/moonlink-verify tui wait 'all [0-9]+/[0-9]+' 10`. The list pane now has the heavy border (focus), the counter reads `[all N/N]`, and every sandbox issue is listed with its repo and Status. Capture `tui-issues-all`. The detail pane shows the highlighted issue: title, `<owner>/<repo>#<n> · open · <Status>`, Project, Repo, and Assignees.
- **Move.** Run `scripts/moonlink-verify tui keys j`. The `›` cursor moves one row down, and the detail pane follows it.
- **Detail focus.** Run `scripts/moonlink-verify tui keys Enter` and capture `tui-detail-focus`. The detail pane has the heavy border. Then run `scripts/moonlink-verify tui keys Escape` on its own and capture `tui-detail-back`. The list has the heavy border again.
- **Today tab.** Run `scripts/moonlink-verify tui keys 3`, then `scripts/moonlink-verify tui wait 'Today · since' 10`, and capture `tui-today`. The groups `In progress (N)`, `Up next (N)`, and `Done since yesterday (N)` match `today --all --json`, because scope carries over.
- **PRs tab.** Run `scripts/moonlink-verify tui keys 2`, then `scripts/moonlink-verify tui wait 'PRs · ' 10`, and capture `tui-prs`. The tab shows the project's PRs, or `No pull requests`.
- **Quit.** Run `scripts/moonlink-verify tui keys q`, then `tmux -L moonlink-verify-$MOONLINK_VERIFY_RUN_ID display-message -p -t moonlink '#{pane_dead} #{pane_dead_status}'`. Output is `1 0`.

## Gotchas

- Send `Escape` in its own `tui keys` call. `tui keys Escape q` arrives as alt+q, and both keys are lost.
- The first screen can show `Refreshing…` before any list. Wait for `Updated`, not a fixed sleep. A failed load shows `Refresh failed: ...` in the status line. Run `doctor` when you see it.
- Focus starts on the sidebar, so `m` and `j` do nothing until `Tab` moves focus to the list.
- In the default mine scope, an unassigned sandbox shows `No issues` and `[mine 0/N]`. That is correct, so prove the list in the all scope.
- `tui capture` expands the hard tabs the renderer uses for cursor jumps. Read `.txt` for columns and `.ansi` for colors and focus borders.
- `o` opens a real browser. Do not press it during verification.
