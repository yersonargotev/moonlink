# Issue list

`moonlink issue list --project <owner>/<n>` lists one project's issues, aggregated across all its repositories. `pr list` does the same for pull requests, and adds the project's related pull requests (those that close one of its issues, and the open ones in its project repositories, though they are not project items). Both default to the user's own items, take `--all` for everyone's, and print a stable JSON schema with `--json`. Without `--project`, both list across every project `project list` returns, in its order, each loaded as the profile that reaches it (a project two profiles reach is listed once per profile, as `project list` shows it).

## Sub-features

- `issue-list-json-all` prints every issue in the project with the full item schema.
- `issue-list-json-mine` prints `[]` or only the user's issues in the default scope.
- `issue-list-table` prints `KEY  TITLE  STATUS` rows, with control and bidi characters removed from titles and statuses and a tab shown as a space (see `tui-worst-case` in [tui.md](./tui.md)). `--json` keeps the text as received.
- `pr-list-json` prints the same schema for pull requests, with `draft` and `reviewDecision` filled in, and `parent` and `subIssues` always `null`.
- `pr-list-related` lists the related pull requests after the project's own, with `"inProject": false` and `"status": ""` (`-` in the table). Issues, and pull requests that are project items, have `"inProject": true`.
- `list-across-json` prints, without `--project`, one flat array in the same item schema; each item's `project` tells the projects apart, and the items of one project equal what `--project` prints for it under the same `--all` setting.
- `item-profile` gives every item a `profile` key: the name of the profile the item was read as, as `project list --json` prints it. A project two profiles reach is listed once per profile, and the copies differ only by `profile`.
- `list-across-table` adds a leading `PROJECT` column to the table, only without `--project`.
- `list-across-partial` prints a `Warning: ...` line on stderr for each owner that cannot be listed and each project that fails to load, still prints the rest on stdout, and exits `1`.
- `list-across-missing-scope` prints, for a profile whose token lacks the `project` scope, one `Warning: profile <name>: token lacks the read:project scope; run "moonlink doctor" for the fix` line, however many owners the profile has, in `project list`, `issue list`, and `pr list`. With `--project`, the same text is the command's `Error:` line.

## How to get to it (user POV)

- Run `moonlink issue list [--all] [--json]` or `moonlink pr list [--all] [--json]` in a terminal, with no `--project`.

- Run `moonlink issue list --project <owner>/<n> [--all] [--json]` in a terminal.
- Run `moonlink pr list --project <owner>/<n> [--all] [--json]` in a terminal.
- Press `1` or `2` in the TUI (see [tui.md](./tui.md)).

## Driving it with moonlink-verify

Preconditions:

- Baseline preconditions hold.

- **All issues as JSON.** Run `scripts/moonlink-verify cli issue-list-json -- issue list --project "$MOONLINK_VERIFY_PROJECT" --all --json`. Exit code `0`. stdout is a JSON array with one object per issue in the project. Each object has `key`, `kind: "issue"`, `repo`, `number`, `title`, `state`, `status`, `project`, `profile` (`"sandbox"`), `inProject` (`true`), `author`, `assignees`, `branches`, `pullRequests`, `draft`, `reviewDecision`, `url`, `parent`, and `subIssues`. The slices are `[]`, never `null`; only `parent` and `subIssues` may be `null` (see [sub-issues.md](./sub-issues.md)). The keys and statuses match `gh project item-list`.
- **Mine as JSON.** Run `scripts/moonlink-verify cli issue-list-mine -- issue list --project "$MOONLINK_VERIFY_PROJECT" --json`. Exit code `0`. stdout holds only issues whose `assignees` include `$MOONLINK_VERIFY_USER`, or `[]` when there are none.
- **Table.** Run `scripts/moonlink-verify cli issue-list-table -- issue list --project "$MOONLINK_VERIFY_PROJECT" --all`. Exit code `0`. The header is `KEY  TITLE  STATUS`, followed by one row per issue.
- **Pull requests.** Run `scripts/moonlink-verify cli pr-list-json -- pr list --project "$MOONLINK_VERIFY_PROJECT" --all --json`. Exit code `0`. stdout is a JSON array, `[]` when the project has neither pull requests nor related ones. On the stock sandbox it holds `yersonargotev/moonlink#23` alone: `"state": "merged"`, `"status": ""`, `"inProject": false`. Without `--json` its row reads `yersonargotev/moonlink#23  …  merged  -  -`.
- **Related open pull requests.** Read-only: add `golang` to the run profile's `organizations` (back up `config.yaml` first and restore it after), then run `scripts/moonlink-verify cli pr-list-golang -- pr list --project golang/29 --all --json`. Exit code `0`; stdout holds 50 open `golang/go` pull requests, every one with `"inProject": false`.

- **Across projects.** Run `scripts/moonlink-verify cli list-across-projects -- project list --json`, then `scripts/moonlink-verify cli list-across-issues -- issue list --json` and `scripts/moonlink-verify cli list-across-issues-all -- issue list --all --json`. Each stdout is one JSON array in the item schema. Every item's `project` is one of the projects `list-across-projects.stdout` lists (`jq -c '[.[].project] | unique'` against `jq -c '[.[] | "\(.owner)/\(.number)"]'`), and the projects appear in that file's order. The entries with `project` equal to `$MOONLINK_VERIFY_PROJECT` are identical to `issue-list-mine.stdout` and `issue-list-json.stdout` (`jq -S` and `diff`). Exit code `0` when stderr is empty; otherwise `1` with one `Warning:` line per failed owner or project, which is the partial recipe below happening on its own.
- **Pull requests across projects.** Run `scripts/moonlink-verify cli list-across-prs -- pr list --all --json`. The entries of `$MOONLINK_VERIFY_PROJECT` are identical to `pr-list-json.stdout`, the related `moonlink#23` (`"inProject": false`) included.
- **Table across projects.** Run `scripts/moonlink-verify cli list-across-table -- issue list --all`. The header is `PROJECT  KEY  TITLE  STATUS` and each row starts with its `<owner>/<n>`. `issue-list-table.stdout` (with `--project`) has no `PROJECT` column.
- **Partial failure.** Read-only, and last, because it changes the run's config: run `scripts/moonlink-verify config org moonlink-verify-no-such-org` (an organization that does not exist), then `scripts/moonlink-verify cli list-across-partial -- issue list --all --json`. Exit code `1`. stderr is exactly one line, `Warning: moonlink-verify-no-such-org (profile sandbox): no user or organization "moonlink-verify-no-such-org" on github.com`. stdout is still valid JSON and `cmp` reports it identical to `list-across-issues-all.stdout`.
- **Profile of each item.** In `issue-list-json.stdout`, `pr-list-json.stdout`, `list-across-issues-all.stdout`, and `list-across-prs.stdout`, every item has `"profile": "sandbox"` (`jq -c '[.[].profile] | unique'` prints `["sandbox"]`), the `profile` that `list-across-projects.stdout` gives each project.
- **Two profiles, one project.** Read-only, and late, because it changes the run's config: run `scripts/moonlink-verify config twin`, then `scripts/moonlink-verify cli twin-projects -- project list --json` and `scripts/moonlink-verify cli twin-issues -- issue list --all --json`. `twin-projects.stdout` lists each project twice, as `sandbox` and as `twin`. In `twin-issues.stdout`, `jq -c '[.[].profile] | unique'` prints `["sandbox","twin"]`; the `sandbox` items are identical to `list-across-issues-all.stdout`, and the `twin` items equal them once `profile` is set back to `sandbox` (`jq -S '[.[] | select(.profile == "twin") | .profile = "sandbox"]'` and `diff`). `scripts/moonlink-verify cli twin-one -- issue list --project "$MOONLINK_VERIFY_PROJECT" --all --json` prints only `sandbox` items: a named project is read as the first profile that reaches it.
- **Missing scope.** Read-only, after `config noscope` (see **Missing scope** in [today.md](./today.md); it needs `MOONLINK_VERIFY_NOSCOPE_USER`). Before it, keep a baseline: `scripts/moonlink-verify cli project-list-json -- project list --json`. After it, run `scripts/moonlink-verify cli noscope-project-list -- project list --json` and `scripts/moonlink-verify cli noscope-issues -- issue list --all --json`. Each exits `1` with exactly one stderr line, `Warning: profile noscope: token lacks the read:project scope; run "moonlink doctor" for the fix`, and `cmp` reports each stdout identical to its baseline (`project-list-json.stdout`, `list-across-issues-all.stdout`). `scripts/moonlink-verify cli noscope-one -- issue list --project "$MOONLINK_VERIFY_NOSCOPE_USER/1" --json` exits `1` with `Error: profile noscope: token lacks the read:project scope; run "moonlink doctor" for the fix`.

## Gotchas

- Only `issue list` and `pr list` take an optional `--project`. `issue status`, `issue create`, and the other commands that act on one project still fail without it: `required flag(s) "project" not set`. The helper refuses `issue status` without `--project`, so the tests in `internal/cli` cover that, not a live drive.
- The cross-project form loads the projects one after another, so it takes about as long as one `--project` run per project of the run profile. On an account with many projects, give it time before calling it stuck.
- A project that fails to load (rather than an owner that cannot be listed) is the other partial failure. The sandbox has no project that lists but does not load, so only the tests in `internal/cli` cover it; say so in the report.
- The project must be reachable by a profile. `organizations` in the config, or the profile's own user, must include the project's owner, or the command fails with `no profile includes "<owner>"`.
- The stock sandbox holds no pull request item, only the related `moonlink#23` (merged). It proves the closing kind; the open-in-repository kind needs an open pull request in a project repository, hence the read-only `golang/29` recipe. Say which kinds a run covered.
- A related pull request cannot take `issue status`: it fails with `<item> is not in project <owner>/<n>`.
