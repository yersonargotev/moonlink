# Changelog

All notable changes to MoonLink are documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html). Before `1.0`, any release may change commands, flags, output, or the config file.

## [Unreleased]

### Added

- `moonlink repo pin <owner>/<repo>`, `repo unpin`, and `repo list` (with `--json`) manage pinned repositories, kept in the new `pinned_repos` config list. A repository is read as the profile that owns its owner; for one no profile covers, `repo pin --profile <name>` saves the profile to use.
- My work in `today`: for every profile at once, your items anywhere on GitHub (issues and pull requests assigned to you, pull requests you wrote, and open pull requests with a review request for you by name), found with GitHub search, so `today` works with no pinned project. An item in a pinned project is shown once, with its project Status; any other item is grouped by its own state. My work is cached with the pinned projects.
- `today --json` names the `profile` each item was read as.
- My work in the TUI: the first sidebar entry, and what the TUI opens on when no project is pinned. Its Issues and PRs tabs list the open My work items of every profile, each with the profile it was read as; `m` and `n` are not offered there. An item in no pinned project shows `not in project` in its detail and offers no `s`. My work starts from the cache and refreshes in the background.
- `issue|pr assign` and `issue|pr comment` take `--profile <name>` for a repository whose owner no profile includes, and refuse it, even naming that profile, when a profile includes the owner. Without it they run as the profile whose My work has the item (cached, else searched), or fail and ask for `--profile`. In the TUI, assigning and commenting on such an item runs as the profile whose My work found it.
- The TUI sidebar ends with a Repositories section of the pinned repositories, grouped by owner. Selecting one lists its 100 most recently updated open issues and as many open pull requests in Issues and PRs, whether or not they are in a project, with `m` for `mine` or `all`, and the heading says when a list was cut (`100 of 1.2k`). An item that is also in a pinned project keeps its Status there; the others show `not in project`. Pinned repositories are cached and refreshed like pinned projects, and leave Today unchanged.
- `issue create` without `--project` creates the issue in `--repo` (as `<owner>/<repo>`) only, assigned to you, as the profile that owns the repository owner or the profile saved with its pin; `--status` needs `--project`, and `--parent` works either way. In the TUI, `n` in a pinned repository creates an issue in that repository.
- `issue unassign` and `pr unassign` undo `assign`, with its flags (`--user`, `--profile`, `--json`), JSON, and acting profile. Unassigning a login that is not assigned prints `changed: false` and exits 0.
- `moonlink gh --profile <name> <gh arguments>` (or `--profile=<name>`, first argument only) runs `gh` as that profile when no repository resolves, as for `gh api`, `gh search`, or `gh repo view <owner>/<repo>` outside a clone, or when no profile includes the repository owner. It is refused when a profile includes that owner and never reaches `gh`. The no-origin error now points to it.
- `moonlink --version` prints what `moonlink version` prints.
- A profile's `collaborator_owners` lists owners whose repositories its account reaches only as an outside collaborator, not as a member. `moonlink gh`, `issue`, `pr`, and `repo pin` act on their repositories as that profile, with no `--profile`, `setup` routes their SSH remotes and signs their commits as for the profile's organizations, and `packages install` passes APM the profile's token for them; `doctor` runs no SSO check on them, and `project list` asks for no projects of theirs. The `no profile includes` errors now point to it.
- Labels on issues and pull requests, from projects, related pull requests, My work, and pinned repositories. The TUI's Issues and PRs lists show them after the title as a `●` in the Label's color and its name, cut with the title, and the detail has a `Labels` field; the desktop app's lists show them as pills in the Label's color. The list search of the TUI and the desktop app matches Label names. `issue list`, `pr list`, and `issue|pr view` carry `labels` (names) in `--json`, and `view` prints a `Labels:` line; the text tables are unchanged. Today rows show no Labels. The snapshot cache keeps Labels; an older cache loads with none until the next refresh.
- The desktop app's detail Pane starts with a header showing the TUI detail's fields: title, item reference, state, review, Status (or `not in project`), comment count, project, repository, parent issue and sub-issue progress, assignees, Labels, branches, and linked pull requests, or the author of a pull request. State, review, and Status use the list's colors; the header stays in sight above the item actions and the conversation and updates after a write or a refresh. The conversation no longer repeats the title and reference.
- `moonlink gh` runs a repository whose owner no profile includes as the profile saved with its pin (`repo pin --profile`), as `assign`, `unassign`, and `comment` do; a leading `--profile` still comes first.

### Changed

- `moonlink setup` and `setup ssh` reuse an SSH setup made without MoonLink. A `~/.ssh/config` Host for the profile's host whose key is one of the account's authentication keys is kept as is (a real alias wins over the bare host block), and such a key pair without a Host gets MoonLink's `<host>-<profile>` Host, so no second key is generated or uploaded. A profile on the bare host (`Host github.com`) gets no git URL rewrite. When no key is on the account yet, setup lists the key pairs in `~/.ssh` that no other profile uses beside a new key; `--yes` still makes a new one, and a key GitHub refuses as in use by another account is taken off the list. When profiles share a host, a reused Host without `IdentitiesOnly yes` is reported, and setup offers to add it. `doctor` finds keys the same way: its `ssh_key` detail names where the key came from, `ssh_alias` warns about the missing `IdentitiesOnly`, and without the account's key list it falls back to MoonLink's own naming and says why.
- `moonlink setup` and `doctor` recognize SSH commit signing made without MoonLink. They read the global git config and the files its `include` and `includeIf` sections include (`hasconfig:remote.*.url:` for the profile's remotes, and `gitdir:` when the key it sets is on the profile's account). When that config signs the profile's repositories with SSH and a `user.signingkey` that is one of the account's signing keys, setup writes nothing for signing and `commit_signing` passes, naming the key and where it comes from. Only when that key is not the profile's SSH key does setup upload the SSH key for authentication only, and `ssh_upload` checks authentication only. When the signing key is not on the account, is a relative path, or is left to the ssh agent, `commit_signing` fails and says so, and setup adds MoonLink's own signing as before. When the account's signing keys cannot be listed, only MoonLink's own signing is checked, and the detail says why. Repository config and `$GIT_CONFIG_*` overrides are not read.
- `doctor --json` gives each profile check an `area`, `api` (what MoonLink's reads and writes need) or `git` (what only git over SSH needs), and reports `apiOk`, per profile and at the root: true when every `api` check passed. `ok` and the exit status still mean every check passed. The `scopes` check now covers only `repo`, `read:org`, and `project`; the setup-only admin scopes `admin:public_key` and `admin:ssh_signing_key` moved to a new `git_scopes` check. The human output lists each profile's git checks under a `Git over SSH` subheading.
- The `today` table shows one column set in every group, aligned as one table: key, title, profile (only with more than one profile), project, and marker, leaving out a column no row has a value in. `today --json` is unchanged.
- `issue list` and `pr list` without `--project` now add My work after the projects' items: your issues or pull requests anywhere on GitHub, for every profile, that no listed project prints (an item a project's scope leaves out, such as one of a project read as another profile, is printed from My work). In `--json` such an item has `inProject: false`, an empty `project` and `status`, and the `profile` whose search found it; the table prints `-` as its project. Scripts that took `inProject: false` to mean a related pull request should also check `project`. `--state closed` and `--state all` include closed My work items, the 100 most recent of each kind per profile. A failed My work search is a warning and exits 1, like a project that fails to load. With `--project`, the output is unchanged.

### Fixed

- `moonlink setup` signs commits in clones whose remote uses the profile's Host alias (`git@<alias>:<owner>/<repo>`). It included its signing file for `hasconfig:remote.*.url:git@<alias>:**`, which git never matches against such a URL, because `**` after `:` does not cross `/`. Setup now writes `git@<alias>:*/**` and rewrites the old include in place. Until setup runs again, `doctor` fails `commit_signing` and names the missing include.

## [0.1.0] - 2026-11-14

The first release.

### Added

- Terminal UI for GitHub Projects (v2) across several organizations and `gh` accounts: a sidebar of pinned projects and their project repositories, the Issues, PRs, and Today tabs, a detail pane, the `mine` and `all` scopes, filtering, mouse support, and copying links (OSC 52 over SSH and in tmux).
- Issues tab as a tree of parent issues and sub-issues, with sub-issue progress.
- PRs tab with the project's pull requests and its related pull requests, and review requests for you.
- Today: your open items grouped into In progress and Up next, what you finished since the previous working day under Done, `status_mapping` for custom Status names, and a notice counting the items whose Status maps to no group.
- TUI actions: change an item's project Status, assign yourself, comment, create an issue, and link or unlink a repository to a project.
- `moonlink init`, `setup` (including `setup ssh`), and `doctor` to create the config from your `gh` accounts, prepare the machine for each profile, and check every profile.
- CLI with `--json` output: `today`, `issue list`, `pr list` (with `--state` and `--all`, across every project when `--project` is left out), `project list`, `project pin`/`unpin`, `project link`/`unlink`, and `project repos`.
- `issue create`, `issue status`, `issue assign`, and `issue comment`, each run as the profile that owns the repository.
- `issue create --parent <item reference>` creates the issue as a sub-issue of a parent issue, which may be in another repository or outside the project.
- `issue parent <item reference> <parent item reference>` attaches an existing issue to a parent issue; it succeeds without change when the issue already has that parent, and fails naming the current parent when it has another.
- `pr comment` and `pr assign`, with the same flags and output as their issue counterparts.
- `pr status` sets the project Status of a pull request that is an item of the project.
- An `issue` command given a pull request, or a `pr` command given an issue, fails and names the right command.
- `moonlink packages install` runs `apm install` with a token for every profile's owners.
- `issue view` and `pr view` print an item's conversation.
- `moonlink skill setup`, `status`, `remove`, and `show` install and manage the `moonlink-cli` skill that teaches Claude Code, Codex, and compatible agents the CLI.
- Release binaries for macOS and Linux (amd64 and arm64) and Windows (amd64), with a checksums file, and `moonlink version`.

[Unreleased]: https://github.com/yersonargotev/moonlink/compare/v0.1.0...HEAD
[0.1.0]: https://github.com/yersonargotev/moonlink/releases/tag/v0.1.0
