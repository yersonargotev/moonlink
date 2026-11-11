# Assign and comment from the CLI

`moonlink issue assign` assigns the profile's user (or `--user`) to an issue, and `moonlink issue comment` posts a comment on it. Each prints one line, or with `--json` one JSON document a script can read back. A failure prints nothing on stdout.

## Sub-features

- `assign-cli` prints `Assigned <user> to <item>`, or `<item> is already assigned to <user>` without making a request.
- `assign-json` prints `key`, `url`, `user`, `changed`, and `assignees` (everyone assigned afterwards).
- `comment-cli` prints `Commented on <item>: <url>`.
- `comment-json` prints `key`, `id`, `author`, `createdAt`, `body`, and `url`, the fields the comment has as an entry of `issue view --json`.
- `write-fail` exits non-zero with `Error: ...` on stderr and an empty stdout.

## How to get to it (user POV)

- Run `moonlink issue assign <owner>/<repo>#<n> [--user <login>] [--json]` in a terminal.
- Run `moonlink issue comment <owner>/<repo>#<n> --body <text> | --body-file <path> [--json]` in a terminal.

## Driving it with moonlink-verify

Preconditions:

- Baseline preconditions hold.
- The user allowed these mutations: `MOONLINK_VERIFY_ALLOW` includes `assign` and `comment`.
- `MOONLINK_VERIFY_ITEM` has no assignee and you know its comment count. Read both as the sandbox user: `GH_TOKEN=$(gh auth token -u "$MOONLINK_VERIFY_USER") gh api repos/<owner>/<repo>/issues/<n> --jq '{assignees:[.assignees[].login],comments}'`. The `gh api` calls below use the same `GH_TOKEN`.

- **Assign.** Run `scripts/moonlink-verify cli assign-json -- issue assign "$MOONLINK_VERIFY_ITEM" --json`. Exit code `0`. The JSON has `changed: true`, `user` equal to `MOONLINK_VERIFY_USER`, and that login in `assignees`. Second view: the `gh api` read above lists the login.
- **Assign again.** Run the same command with the label `assign-json-again`. `changed` is `false` and `assignees` is the same. Without `--json` (label `assign-plain`), stdout is `<item> is already assigned to <user>`.
- **Unassign.** Run `gh api -X DELETE repos/<owner>/<repo>/issues/<n>/assignees -f 'assignees[]=<user>'`. MoonLink cannot unassign.
- **Comment.** Run `scripts/moonlink-verify cli comment-json -- issue comment "$MOONLINK_VERIFY_ITEM" --body "verify-moonlink: comment --json (deleted right after)" --json`. Exit code `0`. The JSON has the item's `key`, `author` equal to `MOONLINK_VERIFY_USER`, the `body`, a `createdAt`, and a `url` ending in `#issuecomment-<id>`.
- **Second view.** Run `gh api repos/<owner>/<repo>/issues/comments/<id> --jq '{user:.user.login,created_at,body}'`. The three match the JSON. Run `scripts/moonlink-verify cli comment-view -- issue view "$MOONLINK_VERIFY_ITEM" --json`: one of its `entries` has the same `id`, `author`, `createdAt`, and `url`.
- **Delete the comment.** Run `gh api -X DELETE repos/<owner>/<repo>/issues/comments/<id>`, and confirm the item's comment count is back.
- **Failure.** Run `scripts/moonlink-verify cli comment-empty -- issue comment "$MOONLINK_VERIFY_ITEM" --body "  " --json`. Exit code `1`, stderr is `Error: comment is empty`, and `comment-empty.stdout` is empty.

## Gotchas

- The helper refuses `issue assign` and `issue comment` unless the mutation is in `MOONLINK_VERIFY_ALLOW` and the item is exactly `MOONLINK_VERIFY_ITEM`. Do not work around it.
- Neither mutation can be undone through MoonLink. **Unassign** and **Delete the comment** are part of the recipe, not optional cleanup; `cleanup` does not do them.
- A comment notifies the item's subscribers even when deleted right after. Use an item only the sandbox user watches.
- `issue status --json` is covered in [status.md](./status.md).
