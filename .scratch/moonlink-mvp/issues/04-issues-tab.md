# 04: Issues tab with filter, scope toggle, detail, open in browser

**What to build:** For the selected project, the Issues tab lists issue items (key, title, repo, status), defaulting to items assigned to the profile's user. `m` toggles mine/whole project, `/` filters by text, `j/k` move, the bottom pane shows details (title, key, status, project, repo, assignees, linked branch/PR), and `o` opens the item in the browser. `moonlink issue list --project <owner>/<n> [--all] --json` returns the same data.

**Blocked by:** 03

**Status:** resolved

- [x] Default scope is "assigned to me"; `m` toggles and the header shows the current scope
- [x] `/` filters live; `esc` clears
- [x] Detail pane updates with the highlighted item
- [x] `o` invokes the browser opener through the `System` port (asserted, not launched)
- [x] `issue list --json` output matches what the TUI shows for the same fake data

## Comments

Implementation notes:

- Port: `GitHub.Board(ctx, auth, owner, number) (app.Board, error)` is the one call for a project's items. `app.Board{Project, Status: StatusField{ID, Options[{ID, Name}]}, Items []app.Item}`. `app.Item` covers issues and PRs (`Kind`): item `ID` (PVTI_), `ContentID` (I_/PR_), Repo, Number, Title, URL, `State` (open/closed/merged), Draft, ReviewDecision, `Status` name + `StatusOptionID`, Author, Assignees, Comments, `Branches` (issue linked branches or PR head), `PullRequests` (PRs closing the issue), ClosedAt/MergedAt/UpdatedAt. Draft issues, redacted, and archived items are skipped. The query uses `repositoryOwner { ... on ProjectV2Owner { projectV2(number:) } }` and was run live. Fake: `SetBoard(host, token, board)`; unscripted boards fail as not found.
- Port: `System.OpenBrowser(url)` (go-gh `browser`, output discarded). Fake records it; assert with `fake.System.Opened()`.
- Domain: `internal/board`. `board.Load(ctx, a, cfg, ref)` picks the owning profile and its token and returns `board.Board{app.Board, Profile}`; `b.Select(board.Query{Kind, All, Text})` filters in project order; `board.Mine` is "assigned to the profile user, or a PR they authored" (logins case-insensitive), so ticket 05 gets its "mine" rule for free. Today (06) can call `Load` per pin and group by `Status`.
- CLI: `newItemListCmd(a, kind, short)` in `internal/cli/issue.go` builds `list --project --all --json`; ticket 05 adds `pr list` by calling it with `app.KindPullRequest`. JSON schema `listedItem` (key, kind, repo, number, title, state, status, project, author, assignees, branches, pullRequests, url; arrays never null). PR fields (draft, reviewDecision) can be added there.
- TUI: a tab is an item tab when `tabs[t].kind` is set (PRs has no kind yet; set it to `app.KindPullRequest` in 05 and add PR state styling in `itemRows`). `items.go` holds list rows, the `[mine n/total]` heading tag, the filter line, and the detail pane. Scope and filter are shared by all tabs; the highlight is per tab (`sel`). Enter on a pin starts `loadBoard` (async `boardMsg`; stale refs ignored); the list shows Loading…/Error. Ticket 07 should replace the per-selection load with the cached snapshot plus refresh, keeping `m.board`. `m.status` is a one-line message above the help bar (used for "Opened …"); mutations (08–10) can report through it. While filtering, keys go to the input (only ctrl+c quits), so tests that end in filter mode quit with `ctrlCAndGolden`.
- Tests: `startBoards(t)` in `tui_test.go` wires alice's token and the `roadmapBoard()` fixture; `waitLoaded` waits for the `[mine `/`[all ` tag. `TestIssueListJSONMatchesTheIssuesTab` checks the CLI and the TUI against each other.

- Review fixes: on start the first pin in sidebar order is the current project. `enter` with the list focused focuses the detail pane (thick border; j/k still move the highlight; enter or esc back to the list, tab to the sidebar). The config's `default_scope: mine|all` (default mine) sets the starting scope of the TUI lists and Today and of `issue list`, `pr list`, and `today`; `--all` / `--all=false` override it.
