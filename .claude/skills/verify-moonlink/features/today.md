# Today summary

`moonlink today` groups the user's items across all pinned projects into In progress, Up next, and Done since yesterday, using each project's Status field. `--all` includes items not assigned to the user, and `--json` prints a stable schema.

## Sub-features

- `today-json-all` prints all three groups as JSON, with every sandbox item that has a Status in its group.
- `today-json-mine` keeps the same schema in the default scope, limited to items assigned to the sandbox user.
- `today-missing-scope` prints one `Warning: profile <name>: token lacks the read:project scope; run "moonlink doctor" for the fix` line for a profile whose token lacks the `project` scope, however many of its projects are pinned, still prints the other profiles' items, and exits `1`.
- `today-table` prints the human table, with titles cleaned like `issue-list-table` ([issue-list.md](./issue-list.md)). `--json` keeps the text as received.

## How to get to it (user POV)

- Run `moonlink today [--all] [--json]` in a terminal.
- Press `3` in the TUI (see [tui.md](./tui.md)).

## Driving it with moonlink-verify

Preconditions:

- Baseline preconditions hold.
- You know the sandbox's items and their Status (`gh project item-list <n> --owner <owner> --format json`).

- **All scope as JSON.** Run `scripts/moonlink-verify cli today-json -- today --all --json`. Exit code `0`. stdout has `since`, plus `groups` with ids `in_progress`, `up_next`, and `done`, in that order, each with `count` equal to the length of `items`. Every item carries `key`, `kind`, `title`, `project` (equal to `$MOONLINK_VERIFY_PROJECT`), `state`, `status`, `marker`, and `url`. Items whose Status is "In Progress" are in `in_progress`, and items whose Status is "Todo" are in `up_next`.
- **Mine scope as JSON.** Run `scripts/moonlink-verify cli today-json-mine -- today --json`. Exit code `0`, with the same schema. Only items assigned to `$MOONLINK_VERIFY_USER` appear, so when the sandbox has none, all three groups are present with `count: 0` and `items: []`.
- **Table.** Run `scripts/moonlink-verify cli today-table -- today --all`. Exit code `0`. stdout has the headings `In progress (N)`, `Up next (N)`, and `Done since yesterday (N)`, with one `<owner>/<repo>#<n>  <title>  <project>  <status>` row per item.
- **Missing scope.** Read-only, and last, because it changes the run's config. It needs `MOONLINK_VERIFY_NOSCOPE_USER`. Run `scripts/moonlink-verify config noscope "$MOONLINK_VERIFY_NOSCOPE_USER"`, which pins two projects of that login, then `scripts/moonlink-verify cli today-noscope -- today --all --json`. Exit code `1`. stderr is exactly one line, `Warning: profile noscope: token lacks the read:project scope; run "moonlink doctor" for the fix`, not one per pin and without GitHub's own sentence (`Your token has not been granted the required scopes`). `cmp` reports stdout identical to `today-json.stdout`. `grep -c '^auth token' today-noscope.gh` prints `2`: three pins of two profiles, and one token lookup per profile. `scripts/moonlink-verify cli today-noscope-doctor -- doctor` names the fix: under `noscope (...)`, a `✗ scopes: missing project` line.

## Gotchas

- With no items assigned to the sandbox user, the default scope is empty. That is correct, not a failure. Use `--all` to prove grouping.
- `Done since yesterday` holds only two kinds of item, both counted from the start of yesterday, local time: items that closed or merged since then, and open items whose Status maps to done and that were updated since then. A sandbox with neither shows `count: 0`. Do not close issues or set `Done` to fill it.
- Status names map to groups case-insensitively. Projects with custom names need `status_mapping` in the config. The disposable config has none.
- A project that fails to load prints `Warning: ...` on stderr and exits `1` after printing the rest. A token problem shows up here first, so run `doctor`.
- Without a second gh login that lacks the `project` scope, `today-missing-scope` is unreachable live. Never remove a scope from a token to reach it; report it with that precondition, and the tests in `internal/cli` and `internal/github` as its only cover.
- An open pull request with a review request for the user is the user's too, and its `marker` is `requested`, not its Status name (see [review-requests.md](./review-requests.md)).
- The TUI's Today tab shows the same text once per profile, as `Error: profile noscope: token lacks ...`, and its status line reads `✗ Refresh failed: profile noscope: token lacks ...` without `(and 1 more)`.
