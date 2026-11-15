# Change status

A user sets an issue's project Status by name from the CLI (`issue status`), or with the `s` picker in the TUI. `pr status` does the same for a pull request that is an item of the project. The change is written to GitHub and shows in every view. Every journey here restores the original Status.

## Sub-features

- `status-cli` runs `issue status <item> <status> --project <ref>`, which matches the name case-insensitively and prints `<item>: <from> → <to>`.
- `status-cli-json` prints, with `--json`, the item with its new Status in the `issue list --json` item schema, and nothing on stdout when the change fails.
- `status-cli-visible` makes the new Status show in `today --json` and `issue list --json`.
- `status-tui` uses `s` to open `Set status · <item>`, marks the current option `(current)`, and on `enter` sets the Status, updates the row, and shows `Set <item> to <status>`, which clears after about 4 seconds. A failure reverts the row and shows `✗ Could not set <item> to <status>: <error>` until the next status.
- `status-restore` returns the item to its original Status, confirmed through gh.
- `status-pr` runs `pr status <item> <status> --project <ref>` on a pull request item, with the same output and `--json` (in the `pr list --json` schema). On a related pull request it fails with `<item> is a related pull request, not an item of project <ref>, so it has no Status`.
- `status-wrong-kind` makes `pr status` on an issue fail with `<item> is an issue, not a pull request: use \`moonlink issue status\``, and `issue status` on a pull request with `<item> is a pull request, not an issue: use \`moonlink pr status\``.

## How to get to it (user POV)

- Run `moonlink issue status <owner>/<repo>#<n> <status> --project <owner>/<n>` in a terminal.
- In the TUI Issues or Today tab, highlight the item and press `s`, then `j`/`k` and `enter`. Press `esc` to cancel.

## Driving it with moonlink-verify

Preconditions:

- Baseline preconditions hold.
- `MOONLINK_VERIFY_ITEM` is an issue in `MOONLINK_VERIFY_PROJECT`, and `MOONLINK_VERIFY_STATUS` is an option different from its current Status.

- **Before.** Run `scripts/moonlink-verify gh-status "$MOONLINK_VERIFY_ITEM"` and note the printed Status as `ORIG`.
- **Set from the CLI.** Run `scripts/moonlink-verify cli status-set -- issue status "$MOONLINK_VERIFY_ITEM" "$MOONLINK_VERIFY_STATUS" --project "$MOONLINK_VERIFY_PROJECT"`. Exit code `0`, and stdout is `<item>: ORIG → <STATUS>`. The helper snapshots `ORIG` first, in `original-statuses.tsv`.
- **Second view.** Run `scripts/moonlink-verify gh-status "$MOONLINK_VERIFY_ITEM"`. It prints `MOONLINK_VERIFY_STATUS`.
- **JSON.** Run **Set from the CLI** with `--json` added (label `status-json`), from `ORIG`. Exit code `0`, and stdout is one JSON object with the item's `key`, `status` equal to `MOONLINK_VERIFY_STATUS`, `project` equal to the sandbox project, and `profile` equal to `sandbox`. Run `scripts/moonlink-verify cli status-list -- issue list --project "$MOONLINK_VERIFY_PROJECT" --all --json`: the entry with that `key` is identical to it (`jq -S` and `diff`). `gh-status` prints the new Status.
- **JSON failure.** Run `scripts/moonlink-verify cli status-bad -- issue status "$MOONLINK_VERIFY_ITEM" Nope --project "$MOONLINK_VERIFY_PROJECT" --json`. Exit code `1`, stderr starts with `Error: unknown status "Nope"`, and `status-bad.stdout` is empty.
- **Visible in Today.** Run `scripts/moonlink-verify cli status-today -- today --all --json`. The item's key sits in the group that `MOONLINK_VERIFY_STATUS` maps to, with that `status`.
- **Restore from the CLI.** Run `scripts/moonlink-verify cli status-restore -- issue status "$MOONLINK_VERIFY_ITEM" "ORIG" --project "$MOONLINK_VERIFY_PROJECT"`. Exit code `0`, and stdout is `<item>: <STATUS> → ORIG`. Then `gh-status` prints `ORIG`.
- **Set from the TUI.** Run `scripts/moonlink-verify snapshot "$MOONLINK_VERIFY_ITEM"`, then launch as in [tui.md](./tui.md) (`tui start`, wait for `Updated`, then `tui keys l m`). Move the cursor to the item with `tui keys j` until the detail pane shows its key. Run `tui keys s`, then `tui wait 'Set status · <item>' 10`, and capture `tui-status-picker`. `› ORIG (current)` is highlighted. Move to the target with `tui keys j` or `k`, then run `tui keys Enter` and `tui wait 'Set <item> to <STATUS>' 20`, and capture `tui-status-set`. The row and the detail show the new Status. `gh-status` prints it.
- **Restore from the TUI.** Run `tui keys s`, `tui wait '<STATUS> \(current\)' 10`, and move back to `ORIG`. Then run `tui keys Enter` and `tui wait 'Set <item> to ORIG' 20`, and capture `tui-status-restored`. `gh-status` prints `ORIG`.
- **Proof of restore.** Run `scripts/moonlink-verify cleanup`. It prints `ok    <item> Status is ORIG` for every snapshotted item.
- **Pull request round-trip (temporary fixture).** The stock sandbox has no pull request item, so add one and remove it at the end. Pick a pull request in a project repository that is not `MOONLINK_VERIFY_PR` (on the stock sandbox, `yersonargotev/moonlink#59`; `PR` below). Run `gh project item-add <n> --owner <owner> --url <PR URL> --format json` and note its `id`. Wait until `gh project item-list <n> --owner <owner> --format json` lists it, then give it a Status (`ORIG`, not `MOONLINK_VERIFY_STATUS`): `gh project item-edit --project-id <project ID> --id <item ID> --field-id <Status field ID> --single-select-option-id <option ID>` (IDs from `gh project view` and `gh project field-list`, both with `--format json`), until `gh-status "$PR"` prints `ORIG`. Then:
  - `cli pr-status-set -- pr status "$PR" "<STATUS in another case>" --project "$MOONLINK_VERIFY_PROJECT"`: exit `0`, stdout `<PR>: ORIG → <STATUS>`, and `gh-status "$PR"` prints `<STATUS>`. The helper snapshots `ORIG` first.
  - `cli pr-status-json -- pr status "$PR" ORIG --project "$MOONLINK_VERIFY_PROJECT" --json`: exit `0`, one JSON object with `key` `PR`, `kind` `pull_request`, `status` `ORIG`, `project` the sandbox, `profile` `sandbox`. `gh-status "$PR"` prints `ORIG`.
  - `cli pr-status-bad -- pr status "$PR" Nope --project "$MOONLINK_VERIFY_PROJECT"`: exit `1`, stderr `Error: unknown status "Nope" …; want one of: …`, empty stdout, `gh-status` still `ORIG`.
  - `cli pr-status-related -- pr status "$MOONLINK_VERIFY_PR" Todo --project "$MOONLINK_VERIFY_PROJECT"` (a related pull request, not an item): exit `1`, stderr names it as a related pull request that is not an item of the project.
  - `cli pr-status-on-issue -- pr status "$MOONLINK_VERIFY_ITEM" Todo --project "$MOONLINK_VERIFY_PROJECT"` and `cli issue-status-on-pr -- issue status "$PR" Todo --project "$MOONLINK_VERIFY_PROJECT"`: both exit `1` naming `moonlink issue status` and `moonlink pr status`; `gh-status` of both is unchanged.
  - Run `cleanup` (it restores a pull request through `pr status`), then `gh project item-delete <n> --owner <owner> --id <item ID>`, and confirm with `gh project item-list` that the project holds its original items.

## Gotchas

- `cli` refuses `issue status` and `pr status` unless `--project "$MOONLINK_VERIFY_PROJECT"` is passed exactly. Do not work around it. It snapshots any item of the project, and skips the snapshot of a reference that is not one (a related pull request), which MoonLink then refuses to change.
- GitHub's project item list lags a few seconds behind `item-add` and `item-delete`. Wait until `gh project item-list` shows the change before driving.
- Avoid `Done` as the temporary Status. A project workflow may close the issue, and that is not restorable through MoonLink.
- An item with no Status cannot be put back to "no Status" through MoonLink. Pick an item that has one.
- After a change, the TUI list may re-sort, and the cursor follows the item. Assert the row by key, not by position.
- In the picker, `j` and `k` stop at the last and first options instead of wrapping. Count rows from the `(current)` line. Choosing the current option closes the picker without a change.
