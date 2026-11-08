# 10: Create an issue in a project

**What to build:** `n` opens a form (repository from the project's repos, title, body, optional initial status). Submitting creates the issue, adds it to the current project, sets the status, assigns the user, and selects it in the list. `moonlink issue create --project <owner>/<n> --repo <r> --title <t> [--body] [--status] --json` does the same.

**Blocked by:** 04

**Status:** resolved

- [x] Repository choices come from repos already present in the project
- [x] Created issue is added to the project and gets the chosen status
- [x] A partial failure (created but not added to the project) is reported with the issue URL
- [x] CLI prints the created issue (key, URL) and supports `--json`

## Comments

Implementation notes:

- Ports: `GitHub.CreateIssue(ctx, auth, app.NewIssue{Repo, Title, Body, Assignees []string})` returns an `app.Item` with no project fields. The adapter resolves the repository and the assignee logins to node IDs in a single aliased query (`repository`, `u0: user(login:)`, …), then runs `createIssue`. `GitHub.AddToProject(ctx, auth, projectID, contentID) (itemID, error)` wraps `addProjectV2ItemById`. The status step reuses ticket 08's `SetItemStatus(app.StatusChange)`. None of this has been run against real GitHub yet.
- Fake: `CreateIssue` numbers issues from 100 in each repo and records the body (read it back with `IssueBody(repo, n)`). `AddToProject` appends the issue to the scripted board with the matching project ID and token, so a later `Board` call returns it. `FailMutation("CreateIssue"|"AddToProject", err)` makes those calls fail; use ticket 08's `FailStatusChanges` for the status step.
- Domain: `internal/board/create.go`. `b.Repos()` returns the project's distinct item repositories, sorted. `board.Create(ctx, a, b, board.NewIssue{Repo, Title, Body, Status})` checks the repo (`owner/name`, or a bare name if only one repo matches), the title (must not be blank), and the status (`b.StatusOption`) before calling GitHub. It assigns `b.Profile.User`. After the issue exists, any failure comes back as a `*board.PartialError{Issue, Step, Err}` together with the issue, and its message carries the key and URL.
- CLI: `issue create` prints `Created <key> <url>`, or with `--json` one object in the `listedItem` schema (`toListed` is now shared with `list --json`). On a partial failure it still prints the issue, then exits 1 with the error on stderr.
- TUI: `internal/tui/create.go`. `m.form` (a `*createForm`) takes keys before the filter and after ticket 08's picker. Repo and Status are ←/→ (or h/l) choices, Title and Body take text, tab/shift+tab move between fields, enter in Title jumps to Body, ctrl+s submits, esc cancels. A validation or creation error stays inside the form. On success or a partial failure the form closes and `m.status` reports the outcome. An issue that made it into the project is appended to `m.board`, the filter is cleared, and the new row is highlighted on the Issues tab. `n` is listed in the full help only, not the short help bar.
