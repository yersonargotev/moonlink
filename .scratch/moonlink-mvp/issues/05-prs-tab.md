# 05: PRs tab

**What to build:** The PRs tab lists pull requests in the selected project (number, title, repo, state: open/draft/merged/closed, review state), with the same navigation, scope toggle, filter, detail pane, and `o` as Issues. `moonlink pr list --project <owner>/<n> [--all] --json` returns the same data.

**Blocked by:** 03

**Status:** resolved

- [x] "Mine" means authored by or assigned to the profile's user
- [x] State is shown with distinct styling (merged vs. open vs. draft)
- [x] Same keymap behavior as Issues (teatest)
- [x] `pr list --json` has a stable schema

## Comments

Implementation notes:

- Labels: `app.Item.StateLabel()` ("draft" for an open draft PR, else the State) and `app.Item.ReviewLabel()` ("approved", "changes", "review", or "") are the shared display vocabulary for the CLI table, TUI rows, and detail pane. Reuse them (e.g. Today, 06) instead of re-deriving.
- CLI: `pr list` is `newItemListCmd(a, app.KindPullRequest, ...)` in `internal/cli/pr.go`. The table is `KEY TITLE STATE REVIEW STATUS` (empty cells print `-`). The `listedItem` JSON schema gained `draft` and `reviewDecision` (raw GitHub enum) for both issues and PRs; every key is always present (`TestItemListJSONHasAStableSchema`).
- TUI: `tabs[tabPRs].kind = app.KindPullRequest`, so the PRs tab gets scope, filter, j/k, detail, and `o` with no new key handling. `itemRows` builds columns from a list: PR rows add state and review between repo and status; state labels are colored via `stateStyles` (open green, draft faint italic, merged magenta, closed red), except on the highlighted row, which stays plain reverse video. The PR detail pane shows `key · state · review · status` and `Author` in place of `PRs`.
- Tests: both fixtures (`roadmapBoard` in `internal/cli/issue_test.go` and `internal/tui/tui_test.go`) now hold five PRs covering every state and review decision; three are the user's. PR TUI tests live in `internal/tui/pr_test.go`. `TestIssueListJSONMatchesTheIssuesTab` became `TestItemListJSONMatchesTheItemTabs` and covers both kinds. Color can be asserted on the unstripped `View().Content` (see `TestPRStatesHaveDistinctStyles`).
