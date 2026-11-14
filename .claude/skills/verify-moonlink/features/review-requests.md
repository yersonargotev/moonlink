# Review requests

A pull request with a review request for the profile's user is the user's under the `mine` scope, next to the issues assigned to them and the pull requests they wrote. A review request is a standing request for a named user to review a pull request, draft or not; a request made to a team does not count. Every listed item carries `reviewRequests`, the logins whose review is requested, and a pull request waiting for the user's review reads `requested` in `pr list`, the TUI's PRs tab, and Today.

## Sub-features

- `review-json-key` puts `reviewRequests` on every item of `issue list --json`, `pr list --json`, and `issue status --json`: an array of logins, `[]` for issues and for pull requests with none, never `null`. `reviewDecision` is unchanged.
- `review-read` fills `reviewRequests` on every pull request MoonLink reads (project items, the pull requests that close a project's issues, the open ones of the project repositories) with user logins only. A request made to a team adds nothing.
- `review-mine` selects, in the mine scope of `pr list`, the PRs tab, and Today, a pull request someone else wrote that has a review request for the profile's user. A request for another user or a team does not select it.
- `review-label` prints `requested` in the `REVIEW` column of the `pr list` table, in the PRs tab's review column, and in the detail's summary line when the review request is for the profile's user; otherwise the review decision (`approved`, `changes`, `review`, or blank).
- `review-today` gives an open pull request with a review request for the user the marker `requested` in `today` (table and `--json`) and in the Today tab, in the group its project Status maps to.
- `review-cache` keeps review requests in the snapshot cache, so the first frame shows the same pull requests; a cache without the field loads with none.

## How to get to it (user POV)

- Run `moonlink pr list [--project <owner>/<n>] [--all] [--json]` or `moonlink today [--json]` in a terminal.
- Press `2` or `3` in the TUI.

## Driving it with moonlink-verify

Preconditions:

- Baseline preconditions hold.
- GitHub does not let a pull request's author be asked for a review, so the mine recipes need a pull request by another account with a review request for `$MOONLINK_VERIFY_USER`, in the sandbox project or in one of its project repositories. The stock sandbox has none. Find one with `gh search prs --review-requested "$MOONLINK_VERIFY_USER" --state open` (`yersonargotev/tracky` holds open dependabot pull requests that ask `yersonargotev`). Never create a pull request or request a review to get one. Without one, run the read-only recipes, and report `review-mine`, `review-label`, `review-today`, and `review-cache` as unreachable live, covered only by the tests in `internal/cli` and `internal/tui`.

- **Key on every item.** Run `scripts/moonlink-verify cli issue-list-json -- issue list --project "$MOONLINK_VERIFY_PROJECT" --all --json` and `scripts/moonlink-verify cli pr-list-json -- pr list --project "$MOONLINK_VERIFY_PROJECT" --all --json`. `jq -c '[.[] | select(.reviewRequests | type != "array")] | length'` prints `0` for both, and every issue has `"reviewRequests": []`. The Status round-trip of [status.md](./status.md) prints the key too.
- **Other people's requests (read-only).** Use a public project whose repositories have open pull requests with review requests, for example `opentofu/22`: run `scripts/moonlink-verify config org opentofu`, then `scripts/moonlink-verify cli pr-list-opentofu -- pr list --project opentofu/22 --all --json`. Compare with `gh api graphql` on the repository (`pullRequests(states: OPEN) { nodes { number reviewRequests(first: 20) { nodes { requestedReviewer { __typename ... on User { login } } } } } }`): a pull request whose requests name users lists exactly those logins, and one whose only requests are for teams (GitHub returns their reviewer as `null` to outsiders) has `[]`. `scripts/moonlink-verify cli pr-list-opentofu-mine -- pr list --project opentofu/22 --json` prints `[]`, and the table (`--all` without `--json`) shows the review decision for those rows, never `requested`: the requests are not for the sandbox user.
- **Mine (temporary fixture).** Add the pull request found above to the sandbox project and give it a Status, through gh, noting the item ID it prints: `gh project item-add <n> --owner <owner> --url <pull request URL> --format json`, then `gh project item-edit --project-id <project ID> --id <item ID> --field-id <Status field ID> --single-select-option-id <Todo option ID>` (IDs from `gh project view` and `gh project field-list`, both with `--format json`). Its repository becomes a project repository, so its other open pull requests show as related. Then:
  - `scripts/moonlink-verify cli review-pr-mine -- pr list --project "$MOONLINK_VERIFY_PROJECT" --json` lists it with `"reviewRequests": ["<user>"]`, an `author` that is not the user, and no assignee; related pull requests of that repository with the same request are listed too, `"inProject": false`.
  - `scripts/moonlink-verify cli review-pr-table -- pr list --project "$MOONLINK_VERIFY_PROJECT" --all` shows `requested` in their `REVIEW` column and `-` or a decision in the others, while `review-pr-mine.stdout` keeps their `reviewDecision` (`REVIEW_REQUIRED` on a protected branch).
  - `scripts/moonlink-verify cli review-today -- today --json` holds the item in `up_next` with `"status": "Todo"` and `"marker": "requested"`; `scripts/moonlink-verify cli review-today-table -- today` ends its row with `requested`.
  - `tui start`, `tui wait 'Updated [0-9]{2}:[0-9]{2}' 45`, `tui keys l 2`, `tui wait 'PRs · ' 10`, and capture `review-tui-prs-mine`: the mine counter counts those pull requests and their review column reads `requested`. Run `tui keys 3`, `tui wait 'Today · since' 10`, and capture `review-tui-today`: the row under `Up next` ends in `requested`. Run `tui stop`.
- **Cache.** Still with the fixture, after the TUI wrote the cache: `jq '[.boards[] | (.items + (.related // []))[] | select(.reviewRequests != null)] | length' <snapshot.json>` counts those pull requests. So that only the cache can be on screen, back up the run's `config.yaml` and `snapshot.json` and change the profile's `user:` to a login gh has no token for (`moonlink-verify-no-such-gh-login`), as in **Old cache** of [sub-issues.md](./sub-issues.md). Run `tui start`, `tui wait 'Refresh failed' 30`, `tui keys l 2`, and capture `review-cache-kept-mine`: the same mine list, with `requested`. Run `tui stop`, write `jq 'del(.boards[].items[].reviewRequests, .boards[].related[]?.reviewRequests)'` of the backup over `snapshot.json`, start again the same way, and capture `review-old-cache-mine` and, after `tui keys m`, `review-old-cache-all`: the mine scope no longer counts those pull requests, and in the all scope they show their review decision (`review`). Run `tui stop` and restore the config and the cache before anything else.
- **Remove the fixture.** Run `gh project item-delete <n> --owner <owner> --id <item ID>`, then confirm with `gh project item-list <n> --owner <owner> --format json` that the project holds its original items and with `gh pr view <number> --repo <owner>/<repo> --json projectItems` that the pull request has none.

## Gotchas

- Say in the report which case the run used: a pull request by another account inside the sandbox (the temporary fixture), or only the read-only public project, which proves `review-json-key` and `review-read` but not the mine scope.
- The fixture changes what every other recipe sees (item counts, a third project repository in the sidebar, the PRs tab), and other runs may share the sandbox. Drive it in one go and remove it at once; never leave it for `cleanup`, which does not know about it. Do not set the fixture's Status through `moonlink issue status`: `cleanup` would then try to restore a Status on an item that is gone.
- GitHub drops the review request once the user submits a review, so the fixture must still be waiting: check `gh pr view <number> --repo <owner>/<repo> --json reviewRequests` first.
- A merged or closed pull request can keep a review request nobody answered. It stays the user's and reads `requested` in the lists; in Today a merged one keeps the marker `merged`.
- Logins compare without regard to case, and `--json` prints them as GitHub returns them.
- `issue create --json` shares the schema, but creating an issue needs `MOONLINK_VERIFY_ALLOW=create`; without it the tests in `internal/cli` are its only cover.
