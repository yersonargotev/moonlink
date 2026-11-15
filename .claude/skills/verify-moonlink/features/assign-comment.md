# Assign and comment from the CLI

`moonlink issue assign` and `moonlink pr assign` assign the profile's user (or `--user`) to an issue or a pull request, and `moonlink issue comment` and `moonlink pr comment` post a comment on one. The `pr` commands take the same arguments and flags and print the same lines and JSON as the `issue` ones, and reach any pull request by reference, in the project or not. Each prints one line, or with `--json` one JSON document a script can read back. A failure prints nothing on stdout.

## Sub-features

- `assign-cli` prints `Assigned <user> to <item>`, or `<item> is already assigned to <user>` without making a request.
- `assign-json` prints `key`, `url`, `user`, `changed`, and `assignees` (everyone assigned afterwards).
- `comment-cli` prints `Commented on <item>: <url>`.
- `comment-json` prints `key`, `id`, `author`, `createdAt`, `body`, and `url`, the fields the comment has as an entry of `<kind> view --json`.
- `pr-assign` and `pr-comment` are the same for a pull request, with the same output and JSON.
- `wrong-kind` fails a `pr` write given an issue with `<item> is an issue, not a pull request: use `moonlink issue <verb>``, and an `issue` write given a pull request with `<item> is a pull request, not an issue: use `moonlink pr <verb>``, before any request that changes GitHub.
- `write-fail` exits non-zero with `Error: ...` on stderr and an empty stdout.

## How to get to it (user POV)

- Run `moonlink issue assign <owner>/<repo>#<n> [--user <login>] [--json]` or `moonlink pr assign <owner>/<repo>#<n> [--user <login>] [--json]` in a terminal.
- Run `moonlink issue comment <owner>/<repo>#<n> --body <text> | --body-file <path> [--json]` or the same with `pr comment`; `--body-file -` reads standard input.

## Driving it with moonlink-verify

Preconditions:

- Baseline preconditions hold.
- The user allowed these mutations: `MOONLINK_VERIFY_ALLOW` includes `assign` and `comment`.
- `MOONLINK_VERIFY_ITEM` has no assignee and you know its comment count. Read both as the sandbox user: `GH_TOKEN=$(gh auth token -u "$MOONLINK_VERIFY_USER") gh api repos/<owner>/<repo>/issues/<n> --jq '{assignees:[.assignees[].login],comments}'`. The `gh api` calls below use the same `GH_TOKEN`.
- For the pull request recipes, `MOONLINK_VERIFY_PR` is exported and has no assignee; read it the same way (`issues/<n>` also serves pull requests). In the stock sandbox it is the merged related pull request `yersonargotev/moonlink#23`.

- **Assign.** Run `scripts/moonlink-verify cli assign-json -- issue assign "$MOONLINK_VERIFY_ITEM" --json`. Exit code `0`. The JSON has `changed: true`, `user` equal to `MOONLINK_VERIFY_USER`, and that login in `assignees`. Second view: the `gh api` read above lists the login.
- **Assign again.** Run the same command with the label `assign-json-again`. `changed` is `false` and `assignees` is the same. Without `--json` (label `assign-plain`), stdout is `<item> is already assigned to <user>`.
- **Unassign.** Run `gh api -X DELETE repos/<owner>/<repo>/issues/<n>/assignees -f 'assignees[]=<user>'`. MoonLink cannot unassign.
- **Comment.** Run `scripts/moonlink-verify cli comment-json -- issue comment "$MOONLINK_VERIFY_ITEM" --body "verify-moonlink: comment --json (deleted right after)" --json`. Exit code `0`. The JSON has the item's `key`, `author` equal to `MOONLINK_VERIFY_USER`, the `body`, a `createdAt`, and a `url` ending in `#issuecomment-<id>`.
- **Second view.** Run `gh api repos/<owner>/<repo>/issues/comments/<id> --jq '{user:.user.login,created_at,body}'`. The three match the JSON. Run `scripts/moonlink-verify cli comment-view -- issue view "$MOONLINK_VERIFY_ITEM" --json`: one of its `entries` has the same `id`, `author`, `createdAt`, and `url`.
- **Delete the comment.** Run `gh api -X DELETE repos/<owner>/<repo>/issues/comments/<id>`, and confirm the item's comment count is back.
- **Failure.** Run `scripts/moonlink-verify cli comment-empty -- issue comment "$MOONLINK_VERIFY_ITEM" --body "  " --json`. Exit code `1`, stderr is `Error: comment is empty`, and `comment-empty.stdout` is empty.
- **PR assign.** Run `scripts/moonlink-verify cli pr-assign-plain -- pr assign "$MOONLINK_VERIFY_PR"`: stdout is `Assigned <user> to <pr>`. Then `scripts/moonlink-verify cli pr-assign-json -- pr assign "$MOONLINK_VERIFY_PR" --json`: `changed` is `false`, `user` is `MOONLINK_VERIFY_USER`, `assignees` lists it, and `url` is the pull request's `/pull/<n>` URL. Second view: the `gh api` read lists the login. Unassign it the same way as the issue.
- **PR assign JSON, changed.** After unassigning, run `scripts/moonlink-verify cli pr-assign-json-changed -- pr assign "$MOONLINK_VERIFY_PR" --json`: `changed` is `true`, with the same keys as `assign-json`. Unassign again.
- **PR comment.** Write a two-line body to a file (`f=$(mktemp); printf 'verify-moonlink: pr comment --body-file\n(deleted right after)\n' >| "$f"`), then run `scripts/moonlink-verify cli pr-comment-json -- pr comment "$MOONLINK_VERIFY_PR" --body-file "$f" --json`. Exit code `0`; `body` is the file's two lines; the JSON has the same keys as `comment-json`, `key` equal to the pull request, and a `url` under `/pull/<n>#issuecomment-<id>`. Second view: `gh api repos/<owner>/<repo>/issues/comments/<id>` shows the same user and body, and `scripts/moonlink-verify cli pr-comment-view -- pr view "$MOONLINK_VERIFY_PR" --json` has an entry with that `id`. Delete the comment as above.
- **Wrong kind.** Run `scripts/moonlink-verify cli pr-comment-on-issue -- pr comment "$MOONLINK_VERIFY_ITEM" --body x`, `cli pr-assign-on-issue -- pr assign "$MOONLINK_VERIFY_ITEM"`, `cli issue-comment-on-pr -- issue comment "$MOONLINK_VERIFY_PR" --body x`, and `cli issue-assign-on-pr -- issue assign "$MOONLINK_VERIFY_PR"`. Each exits `1` with an empty stdout and stderr `Error: <item> is an issue, not a pull request: use `moonlink issue comment`` (or `assign`), or `Error: <pr> is a pull request, not an issue: use `moonlink pr comment`` (or `assign`). Second view: neither item's assignees nor comment count changed.

## Gotchas

- The helper refuses `assign` and `comment` (of `issue` and `pr`) unless the mutation is in `MOONLINK_VERIFY_ALLOW` and the item is exactly `MOONLINK_VERIFY_ITEM` or `MOONLINK_VERIFY_PR`. Do not work around it.
- None of these mutations can be undone through MoonLink. **Unassign** and **Delete the comment** are part of each recipe, not optional cleanup; `cleanup` does not do them.
- A comment notifies the item's subscribers even when deleted right after. Use items only the sandbox user watches.
- Assigning the sandbox user to `MOONLINK_VERIFY_PR` puts it in the user's mine scope (`pr list`, the PRs tab) until it is unassigned, which other recipes running at the same time would see. Unassign right away.
- The helper gives the binary `/dev/null` as stdin, so `--body-file -` cannot be driven through it; use a file. The tests cover standard input.
- A pull request comment is an issue comment on GitHub: read and delete it under `repos/<owner>/<repo>/issues/comments/<id>`, not `pulls/comments`.
- `issue status --json` is covered in [status.md](./status.md).
