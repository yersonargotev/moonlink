# Sub-issues

Each issue on a board carries its parent issue (an item reference that can be in another repository or outside the project) and its sub-issue progress (`completed/total` as GitHub reports it, counting sub-issues outside the project). Both load with the board and are kept in the snapshot cache. `issue list --json` and `pr list --json` show them as `parent` and `subIssues`, and the TUI detail pane of an issue shows `Parent` and `Sub-issues` lines when it has them.

## Sub-features

- `sub-issues-json` adds `parent` (`"<owner>/<repo>#<n>"` or `null`) and `subIssues` (`{"completed": c, "total": t}` or `null`) to every item of `issue list --json` and `pr list --json`. Pull requests and issues without sub-issues have `null`. The other keys are unchanged.
- `sub-issues-detail` shows, after `Repo` in the detail pane of an issue, `Parent     <owner>/<repo>#<n>` (followed by the parent's title when the parent is an item of the project) and `Sub-issues <c>/<t>`. An issue with neither shows neither line, and a pull request never shows them.
- `sub-issues-cache` stores both fields in the snapshot cache (`items[].parent`, `items[].subIssues`). A cache written before they existed still loads; its items have no parent and no progress until the next refresh.

## How to get to it (user POV)

- Run `moonlink issue list --project <owner>/<n> [--all] --json` or `moonlink pr list --project <owner>/<n> [--all] --json` in a terminal.
- In the TUI, highlight an issue in the Issues list (or Today) and read the detail pane.

## Driving it with moonlink-verify

Preconditions:

- Baseline preconditions hold, including the sub-issue fixtures listed in [README.md](./README.md).
- Read GitHub's own view first, as a second view: `gh api graphql -f query='query{repository(owner:"yersonargotev",name:"dots"){a:issue(number:560){subIssuesSummary{total completed} subIssues(first:10){nodes{number state repository{nameWithOwner}}}} b:issue(number:504){parent{number repository{nameWithOwner}}} c:issue(number:484){parent{number repository{nameWithOwner}}}}}'`. On the stock sandbox #560 has `total 2`, #504's parent is `yersonargotev/mi-wiki#1`, and #484's is `yersonargotev/dots#560`.

- **JSON.** Run `scripts/moonlink-verify cli issue-list-json-sub-issues -- issue list --project "$MOONLINK_VERIFY_PROJECT" --all --json` and read `jq -c '.[] | {key, parent, subIssues}'` of its stdout. Exit code `0`. On the stock sandbox: `dots#560` has `parent: null` and `subIssues: {"completed":0,"total":2}` (the total counts `dots#604`, which is not in the project), `dots#504` has `parent: "yersonargotev/mi-wiki#1"` (another repository, outside the project), `dots#484` has `parent: "yersonargotev/dots#560"`, and `dots#603` has both `null`. The values match the second view. `pr list --all --json` items, if any, have both `null`.
- **Detail.** Run `tui start`, `tui wait 'Updated [0-9]{2}:[0-9]{2}' 45`, `tui keys Tab m`, and `tui wait 'Sub-issues' 10`, then capture `sub-issues-progress`: the detail of `#560` reads `Sub-issues 0/2` under `Repo`, with no `Parent` line. Run `tui keys j`, `tui wait 'Parent +yersonargotev/mi-wiki#1' 10`, and capture `sub-issues-parent-cross-repo-outside`: only the reference, no title, since the parent is not in the project. Run `tui keys j`, `tui wait 'Parent +yersonargotev/dots#560 docs' 10`, and capture `sub-issues-parent-in-project`: the reference and the parent's title, wrapped under the value column. Run `tui keys j`, `tui wait 'dots#603 ·' 10`, and capture `sub-issues-none`: neither line.
- **Cache.** After **Detail**, run `tui keys q` and `tui stop`. Read `jq -c '[.boards[].items[] | {number, parent, subIssues}]'` of `$V_HOME/Library/Caches/moonlink/snapshot.json` (macOS; `$V_HOME/.cache/moonlink/` on Linux; `$V_HOME` is the run's `home`): the values match **JSON**, with an absent parent as `null` and no progress as `{"completed":0,"total":0}`.
- **Old cache.** Write the cache without the new fields to the evidence dir: `jq '.boards[].items[] |= del(.parent, .subIssues)' <snapshot.json> >| "$EVIDENCE/old-cache.json"`, and copy it over `snapshot.json`. So that only the cache can be on screen, back up the run's `config.yaml` and change the profile's `user:` to a login gh has no token for (`moonlink-verify-no-such-gh-login`). Run `tui start`, `tui wait 'Refresh failed' 30`, `tui keys Tab m`, `tui wait 'all 4/4' 10`, and capture `old-cache-loaded`: every sandbox issue is listed from the cache, the detail of `#560` has no `Sub-issues` line, and the status line reads `✗ Refresh failed: gh auth token -u moonlink-verify-no-such-gh-login …`. Run `tui stop` and restore the config before anything else.

## Gotchas

- The sandbox project auto-adds new `yersonargotev/dots` issues (with Status `Todo`). An issue created for a fixture that must stay outside the project is added within seconds; remove it with `gh project item-delete <n> --owner <owner> --id <PVTI_…>` and check `gh project item-list` again. Any later edit to it may add it back.
- GitHub counts every sub-issue in `subIssues`, in the project or not, so `total` can exceed the sub-issues listed in the project. That is correct.
- A parent outside the project shows no title in the detail pane: MoonLink only knows the titles of the board's items.
- Changing a sub-issue relationship updates the parent's and the sub-issue's `updatedAt`, so the Updated ages in [tui.md](./tui.md) reset for them.
- A live refresh takes about half a second, so a capture right after `tui start` already shows refreshed data. Prove the cache through the file and the failed-refresh launch, not through timing.
