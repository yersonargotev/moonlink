# Issue list

`moonlink issue list --project <owner>/<n>` lists one project's issues, aggregated across all its repositories. `pr list` does the same for pull requests. Both default to the user's own items, take `--all` for everyone's, and print a stable JSON schema with `--json`.

## Sub-features

- `issue-list-json-all` prints every issue in the project with the full item schema.
- `issue-list-json-mine` prints `[]` or only the user's issues in the default scope.
- `issue-list-table` prints `KEY  TITLE  STATUS` rows, with control and bidi characters removed from titles and statuses and a tab shown as a space (see `tui-worst-case` in [tui.md](./tui.md)). `--json` keeps the text as received.
- `pr-list-json` prints the same schema for pull requests, with `draft` and `reviewDecision` filled in, and `parent` and `subIssues` always `null`.

## How to get to it (user POV)

- Run `moonlink issue list --project <owner>/<n> [--all] [--json]` in a terminal.
- Run `moonlink pr list --project <owner>/<n> [--all] [--json]` in a terminal.
- Press `1` or `2` in the TUI (see [tui.md](./tui.md)).

## Driving it with moonlink-verify

Preconditions:

- Baseline preconditions hold.

- **All issues as JSON.** Run `scripts/moonlink-verify cli issue-list-json -- issue list --project "$MOONLINK_VERIFY_PROJECT" --all --json`. Exit code `0`. stdout is a JSON array with one object per issue in the project. Each object has `key`, `kind: "issue"`, `repo`, `number`, `title`, `state`, `status`, `project`, `author`, `assignees`, `branches`, `pullRequests`, `draft`, `reviewDecision`, `url`, `parent`, and `subIssues`. The slices are `[]`, never `null`; only `parent` and `subIssues` may be `null` (see [sub-issues.md](./sub-issues.md)). The keys and statuses match `gh project item-list`.
- **Mine as JSON.** Run `scripts/moonlink-verify cli issue-list-mine -- issue list --project "$MOONLINK_VERIFY_PROJECT" --json`. Exit code `0`. stdout holds only issues whose `assignees` include `$MOONLINK_VERIFY_USER`, or `[]` when there are none.
- **Table.** Run `scripts/moonlink-verify cli issue-list-table -- issue list --project "$MOONLINK_VERIFY_PROJECT" --all`. Exit code `0`. The header is `KEY  TITLE  STATUS`, followed by one row per issue.
- **Pull requests.** Run `scripts/moonlink-verify cli pr-list-json -- pr list --project "$MOONLINK_VERIFY_PROJECT" --all --json`. Exit code `0`. stdout is a JSON array, `[]` when the project has no PRs.

## Gotchas

- `--project` is required. Without it, Cobra exits `1` with `required flag(s) "project" not set`.
- The project must be reachable by a profile. `organizations` in the config, or the profile's own user, must include the project's owner, or the command fails with `no profile includes "<owner>"`.
- The sandbox may hold no pull requests. An empty array then proves the schema path only, not PR rendering. Say so in the report.
