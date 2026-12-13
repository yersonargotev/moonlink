# MoonLink

A terminal UI and CLI for your GitHub Projects (v2), issues, and pull requests across several organizations and GitHub accounts. It uses `gh` for authentication and never switches your active `gh` account.

## Install

You need the [GitHub CLI](https://cli.github.com/) (`gh`), logged in to an account that can read `yersonargotev/moonlink`. The repository is private, so download a release with `gh`, not a browser link or `curl`.

### From a release

Each release has one archive per platform and a checksums file. For version `0.1.0` (tag `v0.1.0`) the assets are:

| Platform | Asset |
|---|---|
| macOS, Apple silicon | `moonlink_0.1.0_darwin_arm64.tar.gz` |
| macOS, Intel | `moonlink_0.1.0_darwin_amd64.tar.gz` |
| Linux, arm64 | `moonlink_0.1.0_linux_arm64.tar.gz` |
| Linux, amd64 | `moonlink_0.1.0_linux_amd64.tar.gz` |
| Windows, amd64 | `moonlink_0.1.0_windows_amd64.zip` |
| Checksums (SHA-256) | `moonlink_0.1.0_checksums.txt` |

Download your platform's archive with the checksums file, check it, and put the binary on your `PATH` (this example is macOS on Apple silicon; replace `darwin_arm64` with yours):

```sh
gh release download v0.1.0 --repo yersonargotev/moonlink \
  --pattern 'moonlink_0.1.0_darwin_arm64.tar.gz' --pattern 'moonlink_0.1.0_checksums.txt'
shasum -a 256 --check --ignore-missing moonlink_0.1.0_checksums.txt   # Linux: sha256sum --check --ignore-missing
tar -xzf moonlink_0.1.0_darwin_arm64.tar.gz moonlink
mkdir -p ~/.local/bin && mv moonlink ~/.local/bin/                     # any directory on your PATH
moonlink version                                                       # v0.1.0
```

On Windows, download `moonlink_0.1.0_windows_amd64.zip` the same way, compare `(Get-FileHash moonlink_0.1.0_windows_amd64.zip).Hash` with its line in the checksums file, and extract `moonlink.exe`. For another release, replace `v0.1.0` and `0.1.0`; `gh release list --repo yersonargotev/moonlink` lists them, and [CHANGELOG.md](CHANGELOG.md) says what each one changed.

### From source

You need Go. The module is `github.com/yersonargotev/moonlink`, and the repository is private, so tell Go not to use the public proxy for it and let git reach GitHub with your credentials:

```sh
go env -w GOPRIVATE=github.com/yersonargotev/moonlink
go install github.com/yersonargotev/moonlink/cmd/moonlink@latest   # into $(go env GOPATH)/bin
```

From a clone, `go install ./cmd/moonlink` does the same, and `go run ./cmd/moonlink` runs it without installing. `moonlink --version` prints the same as `moonlink version`. A build from source prints `dev` for it; to stamp a version, pass `-ldflags "-X github.com/yersonargotev/moonlink/internal/app.Version=v1.2.3"`.

### Platforms

macOS and Linux are supported. Windows builds and passes the tests in CI, but it is not verified live.

### Versions

Versions follow [Semantic Versioning](https://semver.org/). Before `1.0`, nothing is promised to stay compatible: any release, minor or patch, may change commands, flags, `--json` output, or the config file. Read [CHANGELOG.md](CHANGELOG.md) before upgrading.

## First run

1. Log in to every GitHub account you use with `gh auth login`.
2. Create the config from those accounts:

   ```sh
   moonlink init
   ```

   This writes one profile per account, named after the login, with the organizations that account belongs to. It shows the file and asks before writing it, and it never overwrites an existing config.
3. Optionally, prepare the machine for each profile (scopes, SSO, SSH keys and host aliases, git URL rewrites, commit signing). It also offers to install [APM](https://github.com/microsoft/apm), which only `moonlink packages install` needs. Every change is previewed and backed up:

   ```sh
   moonlink setup
   ```

   An SSH key that is already one of the account's authentication keys is reused, with its `~/.ssh/config` Host when it has one, so a hand-made per-account setup is kept: no new key, and no git URL rewrite when that Host is the bare host (`Host github.com`). When no key is on the account yet, setup lists the key pairs in `~/.ssh` that no other profile uses and offers them or a new key; `--yes` makes a new one. Keys referenced only from files the ssh config `Include`s are not looked at.

   Commit signing made by hand is reused too. When the global git config, with the files its `include` and `includeIf` sections include, signs the profile's repositories with SSH (`gpg.format = ssh`, `commit.gpgsign = true`) and a `user.signingkey` that is one of the account's signing keys, setup writes no signing config. If that signing key is not the profile's SSH key, setup uploads the SSH key for authentication only. An `includeIf "hasconfig:remote.*.url:…"` counts for the profiles whose remotes it matches, and an `includeIf "gitdir:…"` counts for the profile whose account has its key. Otherwise setup adds MoonLink's own signing for the profile's remotes, which wins over the hand-made one there. Repository config (`.git/config`), `$GIT_CONFIG_*` overrides, and a relative `user.signingkey` path are not considered.

4. Check that every profile works. `doctor` changes nothing:

   ```sh
   moonlink doctor
   ```

   It exits non-zero when any check fails. Each profile's git checks (SSH keys, git rewrites, commit signing, and the setup-only scopes) are listed under `Git over SSH`; only git over SSH needs them. `moonlink doctor --json` prints the same report with an `area` on each check, `api` or `git`, and `apiOk`, per profile and at the root: `true` when every `api` check passed, so MoonLink's reads and writes can work even while `ok` is `false` for a git check.

5. Pin the projects you want in the sidebar:

   ```sh
   moonlink project list
   moonlink project pin <owner>/<number>
   ```

6. Open the TUI:

   ```sh
   moonlink
   ```

## The TUI

A sidebar tree of pinned projects grouped by owner, each expandable into its project repositories (the repositories its items come from, with their item counts), the **Issues**, **PRs**, and **Today** tabs, a list, and a detail pane for the highlighted item.

The Issues tab is a tree: each sub-issue is indented under its parent issue when the parent is in the list, and each parent shows its sub-issue progress (`completed/total`, counting sub-issues outside the project). A sub-issue whose parent is not in the list (outside the project, narrowed out, or hidden by `mine`) is a top-level row marked `↳ #<n>`, naming its parent; Today marks every sub-issue the same way. A parent shows `▾` while expanded and `▸` while collapsed. Every parent starts expanded, and what you collapse is kept for the session only. While a text filter is in use, each match shows with its ancestors (faint) and nothing can be collapsed.

Each issue and pull request in the Issues and PRs lists shows its Labels in a column of their own after the title, each as `●` in the Label's GitHub color followed by its name, lined up from row to row. On a narrow terminal the other columns hide first; then the column keeps whole Labels with a `+N` for the rest, and at its narrowest only their dots. The detail lists them under `Labels`. Today rows show no Labels. The `/` filter matches Label names as well as the reference, title, Status, and assignees.

The PRs tab lists the project's pull requests and its related pull requests: those that close one of its issues, and the open ones in its project repositories (the 50 most recently updated of each), even when they were never added to the project. A related pull request has no project Status, and its detail says `not in project`.

Each open pull request, draft or not, shows a `checks` cell in the PRs tab and Today with its worst signal: `conflict` (GitHub reports a Conflict with the base branch), then `failing` (a check failed or errored), `pending` (a check is running or expected), then `passing`. The cell is empty when a pull request has no checks and no Conflict, and for merged and closed pull requests; on a narrow terminal it is hidden after the repository and before the review. The detail of an open pull request shows `Checks` and `Conflict` separately. Right after a push GitHub may not have computed mergeability yet, so a Conflict can show only on the next refresh.

Lists start in the `mine` scope: issues assigned to you, pull requests you authored, and open pull requests with a review request for you (someone asked you by name, draft or not; a request to one of your teams does not count, and the pull request leaves the scope once you submit your review). Those read `requested` in the PRs tab's review column and as their marker in Today. Press `m` to see the whole project. The heading shows the scope and the count, for example `[mine 0/3]`.

### Keys

The bottom line shows the keys that act where the focus is; `?` lists them all.

| Key | Action |
|---|---|
| `j`/`k` or `↓`/`↑` | Move the cursor or highlight |
| `→`/`l`, `←`/`h` | Fold what is highlighted, or with nothing to fold move the focus one pane inwards (`→`/`l`: sidebar, list, detail) or back out (`←`/`h`). Sidebar: `→`/`l` expands a collapsed project, and otherwise selects the highlighted project or project repository as `enter` does and moves to the list; `←`/`h` collapses an expanded project, and on a project repository moves up to its project. List: `→`/`l` expands a collapsed parent issue, and otherwise focuses the detail pane; `←`/`h` collapses an expanded parent issue, on a sub-issue collapses its parent and moves the highlight to it, and otherwise moves to the sidebar. Detail: `←`/`h` returns to the list. The footer names what each does where you are |
| `enter` | Sidebar: make the project current, or narrow it to the highlighted project repository (Issues, PRs, and the project's rows in Today then show only that repository's items, and the heading reads `<project> › <repo>`; the narrowing survives refreshes until that repository has no items or is the project's only one), and move the focus to the list. List: focus the detail pane. Detail: return to the list (`esc` too) |
| `tab`, `shift+tab` | Next or previous tab (Issues, PRs, Today), wrapping around |
| `1` `2` `3` | Issues, PRs, Today |
| `m` | Switch between `mine` and `all` |
| `/` | Filter the list; `esc` clears the filter |
| `o` | Open the highlighted item in the browser |
| `y` | Copy a link: then `y` URL, `#` item reference (`owner/repo#n`), `r` repo, `p` project, `1`–`9` a linked pull request. In the sidebar, copies the project's URL, or on a project repository the repository's URL |
| `s` | Change the item's project Status (not on a related pull request, which has none) |
| `a` | Assign yourself |
| `c` | Comment |
| `n` | New issue in the current project (the repository starts at the narrowed project repository, if any) |
| `L` | Link or unlink a repository: type to filter, `enter` links it, or asks to unlink one already linked |
| `r` | Refresh now |
| `?` | Show all keys |
| `q` | Quit |

### Mouse

- Click a tab to open it.
- Click a project in the sidebar to make it current, or a project repository to narrow to it.
- Click a row to highlight it.
- Turn the wheel over the sidebar or the list to move through it.

The TUI captures the mouse, so plain dragging does not select text. To select text, hold Shift while dragging. Some macOS terminals use Option instead.

### Copying over SSH or in tmux

Locally, `y` uses the system clipboard (`pbcopy`, `wl-copy`, `xclip`, `xsel`, or the Windows clipboard). Over SSH, or when no such tool is available, MoonLink sends the value to your terminal with OSC 52 and the status line says it was sent, because the terminal gives no confirmation. Ghostty, kitty, and Alacritty accept OSC 52 by default; iTerm2 needs "Applications in terminal may access clipboard". In tmux, add `set -g set-clipboard on` (or `set -g allow-passthrough on`) to `~/.tmux.conf`.

## CLI

Every view has a scriptable command. The list commands accept `--json`.

```sh
moonlink today [--all] [--json]
moonlink issue list [--project <owner>/<number>] [--state open|closed|all] [--all] [--json]
moonlink pr list [--project <owner>/<number>] [--state open|closed|all] [--all] [--json]
moonlink issue create --project <owner>/<number> --repo <name> --title "..." [--body "..."] [--status "..."] [--parent <owner>/<repo>#<number>]
moonlink issue parent <owner>/<repo>#<number> <parent owner>/<repo>#<number> [--json]
moonlink issue status <owner>/<repo>#<number> <status> --project <owner>/<number> [--json]
moonlink issue assign <owner>/<repo>#<number>
moonlink issue comment <owner>/<repo>#<number>
moonlink issue unassign <owner>/<repo>#<number> [--user <login>] [--json]
moonlink pr assign <owner>/<repo>#<number> [--user <login>] [--json]
moonlink pr unassign <owner>/<repo>#<number> [--user <login>] [--json]
moonlink pr comment <owner>/<repo>#<number> --body "..." | --body-file <path> [--json]
moonlink pr status <owner>/<repo>#<number> <status> --project <owner>/<number> [--json]
moonlink project list [--json]
moonlink project pin|unpin <owner>/<number>
moonlink project link|unlink <owner>/<number> <owner>/<repo>
moonlink project repos <owner>/<number> [--json]
```

`unassign` undoes `assign`, with the same flags and `--json`; unassigning a login that is not assigned changes nothing and succeeds. `pr assign`, `pr unassign`, and `pr comment` work as `issue assign`, `issue unassign`, and `issue comment` do, with the same flags, output, and `--json`, on any pull request, in a project or not; `--body-file -` reads the comment from standard input. `pr status` works as `issue status` does, matching the Status by name without regard to case, but only on a pull request that is an item of the `--project` project: a related pull request is not an item and has no Status, so `pr status` on one fails and says so. Each write runs as the profile that owns the repository, whichever `gh` account is active. An `issue` command given a pull request, or a `pr` command given an issue, fails and names the right command. Reviewing, approving, and merging stay with `gh pr`; run it as `moonlink gh pr` to act as the profile that owns the repository.

`issue list` and `pr list` print only open items by default. `--state closed` prints closed issues and closed or merged pull requests, and `--state all` prints every state. `--state` is independent of `--all`, which chooses between your items and everyone's. `today` and the TUI tabs are not affected.

Without `--project`, `issue list` and `pr list` list across every project `project list` returns, one after another, each as its own profile's user; the table gains a `PROJECT` column. A related pull request has no Status, so `pr list` lists it once, under the first project that selects it (and under one profile's copy of a project two profiles reach); a pull request that is an item of two projects is listed for each. A project or owner that fails is a warning on stderr and the exit status is 1, after the rest is printed.

`today` groups your open items in the pinned projects by Status into In progress and Up next, and puts what you finished since the previous working day under Done. The previous working day is the most recent Monday to Friday before today: yesterday from Tuesday to Friday, and Friday on Saturday, Sunday, and Monday. The group reads `Done since yesterday` when that is yesterday and `Done since Friday` otherwise; there is no holiday calendar. An open item whose Status maps to no group (or that has no Status) is left out, and the table ends with a notice that counts them, for example `3 items hidden: Status not mapped (Backlog 2, QA 1)`; the TUI's Today tab shows the same notice under its heading. Add a `status_mapping` entry to place them. `today --json` lists them in `unmapped`, as `{ "project", "status", "count" }` (`status` is `""` for no Status), and `[]` when none are hidden.

The `today` table shows the same columns in every group, aligned as one table: key, title, profile, project, and marker. The profile column appears only when the config has more than one profile, and a column with no value in any row (no project when every item is My work, say) is left out. `today --json` always has every field.

`issue list` and `pr list` read only the projects your profiles reach, and `today` only the pinned ones. They leave out a project's draft issues, which have no repository and no item reference, and every issue or pull request that is in none of those projects, except the related pull requests `pr list` adds from a project's repositories. An empty list means nothing in those projects, not nothing on GitHub.

`issue list --json` and `pr list --json` print one object per item. Besides the key, kind, repo, number, title, state, Status, project, `inProject` (`false` for a related pull request, which `pr list` includes), author, assignees, branches, linked pull requests, draft, review decision, and URL, each item has:

- `parent`: the parent issue's item reference (`owner/repo#n`, possibly in another repository or outside the project), or `null`.
- `subIssues`: the sub-issue progress as GitHub reports it, `{"completed": 1, "total": 3}`, counting sub-issues outside the project; `null` for pull requests and issues without sub-issues.
- `profile`: the name of the profile the item was read as, as `project list --json` prints it. "The user" of an item is the profile's user. A project two profiles reach is listed once per profile, and the copies differ by `profile`.
- `reviewRequests`: the logins of the users whose review is requested on a pull request; `[]` for issues and for pull requests with none. Requests made to teams are left out.
- `labels`: the names of the item's Labels, in GitHub's order; `[]` when it has none.
- `checks` and `conflict`: an open pull request's Checks (`passing`, `failing`, `pending`, or `""` when it has none) and whether it has a Conflict; `""` and `false` for issues and for merged and closed pull requests. `today --json` has them too.

`issue view` and `pr view` print the item's Labels on a `Labels:` line under its URL (no line when it has none), and `--json` has `labels` as in the lists. `pr view` of an open pull request then prints `Checks:` (`—` when none) and `Conflict:` (`yes` or `no`) lines, and `--json` has `checks` and `conflict` as in the lists. The text tables of `issue list`, `pr list`, and `today` show no Labels, Checks, or Conflict.

`issue create --parent <owner>/<repo>#<number>` creates the issue as a sub-issue of that parent issue. The parent may be in another repository and need not be an item of any project; it must be an issue, not a pull request. It is checked with the other flags before anything is created, and the attach is made as the profile that owns the parent's repository. The output adds `Sub-issue of <parent>`, and `--json` sets `parent`. When the issue is created but cannot be added to the project, given its Status, or attached to its parent, the command prints it, exits 1, and names its URL so you can finish by hand.

`issue parent <issue> <parent>` attaches an existing issue to a parent issue, with the same rules for the parent: another repository and outside the project are fine, a pull request on either side, or an issue as its own parent, is refused, and the attach is made as the profile that owns the parent's repository. It prints `<issue> is now a sub-issue of <parent>`, and `--json` prints the issue in the list item schema with `parent` set (read by reference, so `project` and `status` are empty and `inProject` is `false`). Run again with the same parent, it says nothing changed and exits 0. An issue that already has a different parent fails and names it: MoonLink never replaces or removes a parent.

The CLI uses the same `mine` scope as the TUI. In the `pr list` table, the `REVIEW` column reads `requested` when an open pull request has a review request for you, and the review decision otherwise; in `today`, such an open pull request has the marker `requested` in place of its Status.

Run `moonlink <command> --help` for details.

## Packages

A package is a set of agent skills and instructions that a repository declares in its `apm.yml` and that [APM](https://github.com/microsoft/apm) installs into that repository. In the directory that holds the `apm.yml`, run:

```sh
moonlink packages install [-- <apm install flags>]
```

This runs `apm install` there. APM picks a token by the owner of each package, and on its own it only sees the active gh account. MoonLink gives it one `GITHUB_APM_PAT_<OWNER>` variable per owner of each profile, holding that profile's gh token, so private packages install whichever gh account is active. A variable you already set is left alone.

MoonLink does not read `apm.yml` and keeps no list of its own. Everything after `--` goes to `apm` unchanged (`--frozen`, `--dry-run`, `--target claude`), and the exit status is `apm`'s. Installs always go into the repository, never global (`-g` is refused). `moonlink setup` offers to install `apm`, and `moonlink doctor` warns when it is missing without failing.

## Agents in a repository

`gh` picks its token by host, never by repository, so in a repository of your work account `gh pr create` runs as whichever account is active, and `gh auth switch` changes it for every terminal and agent at once. Run gh through MoonLink instead:

```sh
moonlink gh <gh arguments>
# e.g. moonlink gh pr create --fill
#      moonlink gh pr checks 12
#      moonlink gh issue list -R your-org/your-repo
#      moonlink gh --profile work api user
```

This runs `gh` with `GH_TOKEN` (`GH_ENTERPRISE_TOKEN` on GitHub Enterprise Server) and `GH_HOST` set, for that one `gh` process, to the profile that owns the repository: the one whose `organizations`, user, or `collaborator_owners` include the owner of `-R`/`--repo` or `GH_REPO` when given, or else of the `origin` remote of the current directory, on that remote's host. A repository whose owner no profile includes runs as the profile saved with its pin (`moonlink repo pin <owner>/<repo> --profile <name>`). An SSH host alias such as `git@github.com-work:…` is resolved to its `HostName` with `ssh -G`. The active gh account never changes, so agents in repositories of different accounts can work at the same time. Any other owner is an error, never a fallback to the active account, and so is a directory with no `origin` when no repository is given. A `GH_TOKEN` you exported is replaced, with a warning when it held another token.

For a `gh` command that names no repository (`gh api`, `gh search`) or names it only as an argument (`gh repo view <owner>/<repo>`), put `--profile <name>` first: `moonlink gh --profile work repo view your-org/your-repo` runs as the profile `work` from any directory. MoonLink reads `--profile` only as the first argument and never passes it to `gh`. It chooses the profile when no repository resolves or no profile includes the repository owner, ahead of the profile saved with a pin; when a profile includes that owner, that profile acts and `--profile` is refused. Every other argument goes to `gh` unchanged, and the exit status is `gh`'s.

An owner whose repositories your account reaches only as an outside collaborator, not as a member, is not found by `moonlink init`: add it to the profile's `collaborator_owners` by hand, then run `moonlink setup` to route its SSH remotes through the profile's alias. `moonlink gh`, `issue`, and `pr` then act on every repository of that owner as the profile, and `doctor` runs no SSO check on it. To route only some repositories, pin each one with `moonlink repo pin <owner>/<repo> --profile <name>` instead. The design is in [ADR 0002](docs/adr/0002-pass-gh-through-with-the-profile-token.md).

## Config

The config file is `config.yaml` in your user config directory:

- macOS: `~/Library/Application Support/moonlink/config.yaml`
- Linux: `~/.config/moonlink/config.yaml`

Unknown keys are rejected. MoonLink writes only the `pinned` list (through `project pin`/`unpin`) and keeps your comments.

```yaml
profiles:                  # required: one per gh account
  - name: personal         # any unique name
    host: github.com       # default github.com; set it for GitHub Enterprise Server
    user: your-login       # the gh account
    organizations: [your-org]  # organizations reached with this account
    collaborator_owners: [their-org]  # optional: owners whose repositories this account reaches only as a collaborator
pinned:                    # projects shown in the sidebar
  - owner: your-org
    number: 12
    title: Roadmap
default_scope: mine        # mine (default) or all
refresh_minutes: 5         # how often the TUI refreshes (default 5)
status_mapping:            # optional: map custom Status names to Today groups
  your-org/12:
    Cooking: in_progress   # in_progress, up_next, or done
```

Today maps these Status names without configuration, ignoring case: `In progress`, `In review`, and `Doing` to `in_progress`; `Todo`, `Ready`, `Up next`, and `Backlog-ready` to `up_next`; `Done` and `Closed` to `done`. `status_mapping` overrides them per project and accepts only those three groups. Today counts the open items whose Status still maps to none in its `Status not mapped` notice.

A profile always reaches its own user's projects, so `organizations` lists only organizations. `collaborator_owners` lists owners (organizations or users) the account is not a member of but collaborates on some of their repositories: MoonLink acts on their repositories as this profile, but lists no projects of theirs and checks no SSO for them. If two profiles list the same owner, the first one is used.
