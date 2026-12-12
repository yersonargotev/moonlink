# MoonLink agent guide

MoonLink (`moonlink`) reads and changes GitHub Projects (v2), their issues, and their pull requests, across several GitHub accounts. This guide describes the commands of the installed version. For a command's flags, run it with `--help`.

## Start here

Run `moonlink doctor --json` first. It lists each profile (a GitHub account and the organizations reached through it) and whether its login works. MoonLink picks the profile from the owner in the reference you pass, so commands take no profile flag; the exceptions are `repo pin --profile` and the `--profile` of `issue|pr assign` and `issue|pr comment`, for a repository whose owner no profile includes. A non-zero exit means some check failed; reads can still work when only SSH or git checks fail, so read which check it was.

Running `moonlink` with no command opens a terminal UI that needs a person at the keyboard. Always pass a command. `moonlink init` and `moonlink setup` are assistants for the person to run; if doctor reports no config or a broken login, ask them to run those.

## References

- A project is `<owner>/<number>`, for example `acme/7`.
- An item (an issue or pull request) is `<owner>/<repo>#<number>`, for example `acme/shop#123`. Quote it in the shell.

## Reads

Run these freely. Each takes `--json`; use it and parse the result.

- `moonlink project list --json`: the open projects each profile can reach.
- `moonlink project repos <owner>/<number> --json`: the repositories linked to a project.
- `moonlink repo list --json`: the pinned repositories (`repo`, `owner`, `name`), each with the `profile` that reads it, its `host`, and its `url`.
- `moonlink today --json`: the daily view of the pinned projects and My work (the user's items anywhere on GitHub, for every profile at once): in-progress, up-next, and recently done items.
- `moonlink issue list --json`: the user's open issues across every project `project list` returns, then their My work issues that none of those projects has. Each item names its `project` (`""` for a My work item, which also has `inProject` `false` and no `status`). Use this to answer what the user has to do.
- `moonlink pr list --json`: the same for pull requests.
- `moonlink issue list --project <owner>/<number> --json`: one project's issues.
- `moonlink pr list --project <owner>/<number> --json`: one project's pull requests.
- `moonlink issue view <owner>/<repo>#<number> --json`: an issue's description and comments.
- `moonlink pr view <owner>/<repo>#<number> --json`: a pull request's description, comments, and reviews.

`today`, `issue list`, and `pr list` show only the user's own items unless the config says otherwise. Pass `--all` for the whole project (every reachable project, whole, when `--project` is omitted), or `--all=false` for only the user's. My work is always only the user's own items, even with `--all`. The user is the user of the profile that reaches each project, so a list without `--project` can span several users. Each item of `issue list` and `pr list` names that profile in `profile`, as `project list --json` and `doctor --json` name it: the user of an item is the profile's user. A project two profiles reach is listed once per profile, and its two copies differ by `profile`. A related pull request (`inProject: false`, with its `project` named) has no Status, so a list without `--project` prints it once, under the first project that selects it, even when several projects share its repository or two profiles reach its project; a pull request that is an item of two projects is printed for each.

Without `--project`, `issue list` and `pr list` add My work after the projects' items, for every profile at once: the user's own items anywhere on GitHub that no listed project has as an item, each once, read as the `profile` whose search found it (the one that owns the repository's owner when two did), with `project` and `status` `""` and `inProject` `false`. An item in a listed project is left to that project, even when the project's scope leaves it out. `--all` widens only the projects. With `--project`, the lists show that project only.

`issue list` and `pr list` print only open items. Pass `--state closed` for closed issues and closed or merged pull requests, or `--state all` for every state; each item's `state` still tells `merged` from `closed`. Closed My work items are capped at the 100 most recently updated issues and as many pull requests per profile. `--state` and `--all` are independent, so any pair of them works. `today` takes no `--state`.

Use `today` for the daily view: the pinned projects and My work, with what was finished since the previous working day (yesterday from Tuesday to Friday, Friday on Saturday, Sunday, and Monday; `since` in `today --json` is that day's start). My work is, for every profile at once, the user's own items anywhere on GitHub, found with GitHub search, so `today` works with no pinned project. Each item is printed once and names the `profile` it was read as. An item in a pinned project is placed by its project Status and names that `project`. Any other item, including one in a project that is not pinned, has `project` `""` and is placed by its own state: open pull requests the user wrote or is assigned to (draft or not) and assigned open issues that an open pull request closes are in progress; other assigned open issues, and open pull requests with a review request for the user, are up next; issues closed and pull requests merged since the previous working day where the user is assignee or author are done; closed, unmerged pull requests are left out. An item two profiles find counts both users: either user's review request gives it the `requested` marker. Open items of a pinned project whose Status maps to no group are not in any group; `today --json` counts them in `unmapped` (`project`, `status`, `count`, with `status` `""` for no Status), so a group that looks empty may only mean the project uses its own Status names, which `status_mapping` in the config can map. Use `issue list` and `pr list` for everything open, in every reachable project, pinned or not.

`today`, `issue list`, and `pr list` leave out a project's draft issues: they have no repository and no item reference. Outside the projects, they list only My work: issues the user only opened, mentions, threads they only commented on, and review requests to their teams are not listed. With `--all` without `--project`, everyone's items come only from the projects.

The user's own items are the issues assigned to them, the pull requests they wrote, and the open pull requests with a review request for them: someone asked that user, by name, for a review they have not submitted yet. A request made to a team does not count. Each listed item has `reviewRequests`, the logins whose review is requested (`[]` for issues). In `today --json`, an open pull request with a review request for the user has the `marker` `requested`.

`issue list` and `pr list` without `--project`, like `today` and `project list`, still print what loaded when a project, an owner, or a profile's My work search fails: each failure is a `Warning:` line on standard error and the exit status is 1. A profile whose token lacks a scope is one line, `Warning: profile <name>: token lacks the <scope> scope; run "moonlink doctor" for the fix`, and `moonlink doctor` prints the `gh` command that adds it.

## Writes

These change GitHub, where other people see the result, or change the user's config. Run one only when the user explicitly asked for that change. When they did not, describe the command you would run and ask.

- `moonlink issue create --project <owner>/<number> --repo <repo> --title <title> --json`: creates an issue, adds it to the project, and assigns it to the user. `--body` and `--status` are optional. Without `--project` it creates the issue in `--repo` only, which must then be `<owner>/<repo>`, with no project and no Status (`--status` is refused): it is created as the profile whose organizations or user include the repository owner, or else as the profile saved with that repository's `repo pin --profile`, and its JSON has `project` and `status` `""` and `inProject` `false`. `--parent <owner>/<repo>#<number>` creates it as a sub-issue of that issue, which may be in another repository and outside the project; use it instead of `gh` to break an issue down. A parent that is malformed, not found, or a pull request fails before anything is created. The JSON's `parent` names the parent. If the issue was created but a later step (adding it to the project, its Status, or attaching it to the parent) failed, the command still prints the issue, exits non-zero, and the error gives its URL: fix that step, do not create it again.
- `moonlink issue parent <owner>/<repo>#<number> <parent owner>/<repo>#<number> --json`: makes an existing issue a sub-issue of the parent issue, which may be in another repository and outside the project; use it instead of `gh` to attach an issue to a breakdown. It prints the issue as `issue list --json` does, with `parent` set; it was read by reference, so `project` and `status` are `""` and `inProject` is `false`. Running it again with the same parent exits 0 and changes nothing. An issue that already has another parent fails, names that parent, and changes nothing: MoonLink never replaces or removes a parent. Both must be issues, and not the same one; a pull request on either side, or an issue as its own parent, fails before anything changes.
- `moonlink issue comment <owner>/<repo>#<number> --body-file <path> --json`: comments on an issue and prints the comment, with its `url`. `--body-file -` reads standard input; `--body` takes short text.
- `moonlink issue assign <owner>/<repo>#<number> --json`: assigns the user, or `--user <login>`, and prints the `assignees` afterwards. `changed` is false when that login was already assigned.
- `assign` and `comment` run as the profile whose organizations or user include the repository owner. For a repository no profile includes (a third-party project in My work, say), they run as the profile saved with it by `repo pin --profile`, else the profile whose My work has the item, which `today --json` names in `profile`; when no profile has it, they fail and ask for `--profile <name>`, the profile to act as. Never pass `--profile` for a repository a profile includes: it fails and names that profile.
- `moonlink pr comment <owner>/<repo>#<number> --body-file <path> --json` and `moonlink pr assign <owner>/<repo>#<number> --json`: the same for a pull request, with the same flags and JSON. They work on any pull request, in a project or not. Use them instead of `gh pr comment` and `gh pr edit --add-assignee`.
- `moonlink issue status <owner>/<repo>#<number> <status> --project <owner>/<number> --json`: sets the project Status, matched by name without regard to case, and prints the item as `issue list --json` does.
- `moonlink pr status <owner>/<repo>#<number> <status> --project <owner>/<number> --json`: the same for a pull request that is an item of the project, printing it as `pr list --json` does. A related pull request is not an item and has no Status, so it fails. Use it instead of `gh project item-edit`.
- `moonlink project link <owner>/<number> <owner>/<repo>` and `moonlink project unlink <owner>/<number> <owner>/<repo>`: link or unlink a repository.
- `moonlink project pin <owner>/<number>` and `moonlink project unpin <owner>/<number>`: change which projects the user's terminal UI and `today` show.
- `moonlink repo pin <owner>/<repo>` and `moonlink repo unpin <owner>/<repo>`: change which repositories the user's terminal UI shows in its Repositories section, each with its 100 most recently updated open issues and as many open pull requests, in a project or not. Pinned repositories do not change `today`, `issue list`, or `pr list`. A pinned repository is read as the profile whose organizations or user include its owner; when none does, `repo pin` fails and asks for `--profile <name>`, which the config then keeps for that repository. Pinning an already pinned repository changes nothing.
- `moonlink packages install`: in the directory that holds a repository's `apm.yml`, runs `apm install` with each profile's token and writes the declared packages' files into that repository. Flags for `apm` go after `--`. It has no `--json`, shows `apm`'s own output, and exits with `apm`'s status.

Each `issue` command takes only issues and each `pr` command only pull requests: given the other kind, it fails and names the command to use, for example `moonlink pr comment` for a pull request given to `issue comment`. Reviewing, approving, and merging pull requests are not MoonLink commands; run them as `moonlink gh pr review` and `moonlink gh pr merge`.

The `project` and `repo` writes have no `--json`. Exit status 0 means the change was made; they print one line saying what changed. A write that fails prints nothing on standard output.

## gh in a repository

Inside a repository, run `gh` as `moonlink gh <gh arguments>`, for example `moonlink gh pr create --fill`, `moonlink gh pr checks 12`, or `moonlink gh pr diff 12`. It runs the real `gh` as the profile that owns the repository (the owner of `-R`/`--repo` or `GH_REPO` when given, otherwise of the `origin` remote; a repository named only as a positional argument, as in `gh repo view <owner>/<repo>`, does not count, so pass `-R` there), whichever gh account is active; plain `gh` runs as the active account, which may be another user. Never run `gh auth switch`: it changes the account for every other terminal and agent. The arguments, output, and exit status are `gh`'s, so use `gh`'s own flags such as `--json`. The rules of Writes still apply to the `gh` commands that change GitHub. `no profile includes "<owner>" on <host>` means no profile reaches that repository's owner; ask the user to add it to a profile.

## Errors

A failed command exits non-zero and prints `Error: ...` on standard error. `no profile includes "<owner>"` means no configured account reaches that owner: check the reference, then `moonlink doctor --json`. From `assign` or `comment` it ends `pass --profile <name>`: ask the user which profile should act, unless the item is theirs in `today --json`, which names its `profile`.
