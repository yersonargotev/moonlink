# Agent guide

`moonlink skill show` prints the agent guide: the text that teaches a coding agent this version's CLI. The guide is built into the binary, so it prints without a config, a login, or the network.

## Sub-features

- `guide-show` prints the guide on stdout, with nothing on stderr and exit code `0`.
- `guide-offline` prints the same guide when no config exists.
- `guide-accurate` names commands that work as written: the guide's first step and its reads run against the sandbox.
- `guide-lists` documents what the lists answer: `--state`, the `profile` each item names, `reviewRequests` with the review-request rule of the user's own items, and `labels` (Label names in GitHub's order, `[]` when none) on the lists and `view`, but not `today`, and `checks` and `conflict` on the lists, `today --json`, and `view`.
- `guide-omissions` says what the lists and `today` leave out: draft issues, and outside the projects anything that is not My work (issues the user only opened, mentions, commented threads, team review requests).
- `guide-lists-my-work` says that `issue list` and `pr list` without `--project` add My work after the projects' items, with `project` and `status` `""`, `inProject` `false`, and `profile`, that `--all` widens only the projects, and that closed My work items are capped at 100 per kind and profile.
- `guide-my-work` describes My work in `today`: the user's items anywhere on GitHub for every profile, each item's `profile`, `project` `""` for an item in no pinned project, and how such an item is grouped.
- `guide-writes` tells the agent to run a write only when the user explicitly asked for it.
- `guide-doctor` tells the agent to read `doctor --json`'s `apiOk`, not the exit status, and that `doctor`'s fixes are for the person.

## How to get to it (user POV)

- Run `moonlink skill show` in a terminal, or have a coding agent run it.
- `moonlink skill --help` and `moonlink --help` list it.

## Driving it with moonlink-verify

Preconditions:

- Baseline preconditions hold.

- **Show.** Run `scripts/moonlink-verify cli guide-show -- skill show`. Exit code `0`, `guide-show.stderr` is empty, and stdout starts with `# MoonLink agent guide` and has the headings `## Start here`, `## References`, `## Reads`, `## Writes`, and `## Errors`.
- **Writes rule.** In `guide-show.stdout`, the `## Writes` section says `Run one only when the user explicitly asked for that change.` and lists `issue create`, `issue comment`, `issue assign`, `issue unassign`, `pr comment`, `pr assign`, `pr unassign`, `issue status`, `pr status`, `project link`, `project unlink`, `project pin`, `project unpin`, `repo pin`, `repo unpin`, and `packages install`, and says `repo pin` takes `--profile` for a repository no profile includes, that the terminal UI shows each pinned repository's 100 most recently updated open issues and pull requests, and that pinned repositories do not change `today`, `issue list`, or `pr list`; and that `issue create` without `--project` creates the issue in `--repo` (`<owner>/<repo>`) only, refuses `--status`, and prints `inProject` `false`.
- **State and which read.** In `guide-show.stdout`, the `## Reads` section says the lists print only open items, names `--state closed` and `--state all`, and says to use `today` for the daily view of the pinned projects and My work and the lists for everything open in every reachable project.
- **Profile.** In `guide-show.stdout`, the `## Reads` section says each item of `issue list` and `pr list` names its profile in `profile`, as `project list --json` and `doctor --json` name it, that the user of an item is the profile's user, and that a project two profiles reach is listed once per profile, its copies differing by `profile`.
- **Review requests.** In `guide-show.stdout`, the `## Reads` section says the user's own items are the issues assigned to them, the pull requests they wrote, and the pull requests with a review request for them, that a request made to a team does not count, that each listed item has `reviewRequests` (`[]` for issues), and that in `today --json` an open pull request with a review request for the user has the `marker` `requested`.
- **Labels.** In `guide-show.stdout`, the `## Reads` section says each item of `issue list` and `pr list` and the output of `issue view` and `pr view` has `labels`, the names in GitHub's order (`[]` when it has none), that `today --json` has none, and that the text of `view` names them on a `Labels:` line. Check the claims against **JSON and tables** and **View** in [labels.md](./labels.md).
- **Checks and Conflict.** In `guide-show.stdout`, the `## Reads` section says each item of `issue list`, `pr list`, and `today --json` and the output of `pr view` and `issue view` has `checks` (`passing`, `failing`, `pending`, or `""`) and `conflict`, read for open pull requests only (drafts included; `""` and `false` otherwise), that `UNKNOWN` mergeability reads `false` until the next read, and that `pr view` prints `Checks:` and `Conflict:` lines while the tables do not. Check the claims against **JSON and tables** and **View** in [checks.md](./checks.md).
- **Omissions.** In `guide-show.stdout`, the `## Reads` section says that `today`, `issue list`, and `pr list` leave out a project's draft issues (no repository and no item reference), and that outside the projects they list only My work, not issues the user only opened, mentions, commented threads, or team review requests.
- **Lists and My work.** In `guide-show.stdout`, the `## Reads` section says that `issue list` and `pr list` without `--project` add My work after the projects' items, each once, with `project` and `status` `""`, `inProject` `false`, and the `profile` whose search found it, that `--all` widens only the projects, that `--project` shows that project only, and that closed My work items are capped at the 100 most recently updated issues and as many pull requests per profile. Check the claims against **My work** in [issue-list.md](./issue-list.md).
- **My work.** In `guide-show.stdout`, the `## Reads` section says that `today` shows the pinned projects and My work (the user's own items anywhere on GitHub, for every profile at once, found with GitHub search, so it works with no pinned project), that each item is printed once and names its `profile`, that an item in a pinned project is placed by its Status and any other has `project` `""` and is placed by its own state (in progress, up next, done, with closed unmerged pull requests left out), that an item two profiles find counts both users, and that My work stays the user's own items with `--all`. Check the claims against `today-json.stdout` of [today.md](./today.md).
- **Omissions, live (temporary fixtures).** Prove the two omissions on the sandbox, and remove each fixture right after:
  - Draft issue: `gh project item-create <n> --owner <owner> --title "moonlink-verify draft probe" --format json` (note its `id`), and wait until `gh project item-list <n> --owner <owner> --format json` lists it with `content.type` `DraftIssue`. Then `scripts/moonlink-verify cli draft-issues -- issue list --project "$MOONLINK_VERIFY_PROJECT" --all --state all --json` and `scripts/moonlink-verify cli draft-today -- today --all --json` both exit `0` without the probe title. Remove it with `gh project item-delete <n> --owner <owner> --id <id>`.
  - In no project: with a pull request that asks `$MOONLINK_VERIFY_USER` for a review in a repository with no item in the sandbox (see [review-requests.md](./review-requests.md), for example `yersonargotev/tracky`), `scripts/moonlink-verify cli outside-before -- pr list --json` lists that repository's pull requests only through My work (`"project": ""`). Add it with `gh project item-add` as in **Mine (temporary fixture)** there: `outside-with` lists it with `"inProject": true` under the project, once, and the repository's other requested pull requests as related (`"inProject": false`, the project named). Remove it as in **Remove the fixture**: `outside-after` again lists them only with `"project": ""`.
- **Help.** Run `scripts/moonlink-verify cli guide-help -- skill --help`. stdout lists `show` with `Print the agent guide`.
- **Doctor rule.** In `guide-show.stdout`, the `## Start here` section has, after its first paragraph, a three-item list (the `--profile` exceptions, the `apiOk` rule, the fix rule), and says to read `apiOk`, not the exit status, to decide whether to go on, that it stays `true` when only `area` `git` checks fail, and that each failed check's `fix` commands are for the person to run: show them, never run them (`gh auth switch`, `gh auth refresh`, `gh auth login`, `moonlink setup`).
- **Follow it.** Run the guide's own commands, with the sandbox project in place of `<owner>/<number>`:
  - `scripts/moonlink-verify cli guide-doctor -- doctor --json` prints JSON with one profile named `sandbox` and `apiOk: true` (exit code `1` in the disposable HOME, see [doctor.md](./doctor.md)), so by the guide's rule the agent goes on.
  - `scripts/moonlink-verify cli guide-projects -- project list --json` exits `0` and its JSON includes the sandbox project.
  - `scripts/moonlink-verify cli guide-issues -- issue list --project "$MOONLINK_VERIFY_PROJECT" --all --json` exits `0` and prints a JSON array of items, each with a `key` of the form `<owner>/<repo>#<number>`, a `profile` that is the `profile` `guide-projects.stdout` gives the sandbox project and a profile name of `guide-doctor.stdout` (`sandbox`), and `"reviewRequests": []`.
  - `scripts/moonlink-verify cli guide-issues-across -- issue list --json` (no `--project`) prints a JSON array of the user's open issues across the projects of `guide-projects.stdout`, each with its `project`, then their My work issues with `"project": ""` (see **Across projects** and **My work** in [issue-list.md](./issue-list.md)).
  - `scripts/moonlink-verify cli guide-view -- issue view "$MOONLINK_VERIFY_ITEM" --json` exits `0` and prints JSON.
- **Offline.** Run `scripts/moonlink-verify config clear`, then `scripts/moonlink-verify cli guide-no-config -- skill show`. Exit code `0`, and `cmp` reports `guide-no-config.stdout` identical to `guide-show.stdout`.

## Gotchas

- GitHub's project item list lags a few seconds behind `item-create` and `item-delete`. Wait until `gh project item-list` shows the change before driving, or an absent draft proves nothing.
- **Offline** removes the run's config, like [init](./init.md). Run it last in a run, or in its own run.
- The guide's writes are covered by their own features ([status](./status.md), [link](./link.md), [conversation](./conversation.md)). Do not run a write here to prove the guide.
- A test in `internal/cli` fails when the guide names a command that does not exist, but it cannot tell whether a command works. **Follow it** is the live half.
