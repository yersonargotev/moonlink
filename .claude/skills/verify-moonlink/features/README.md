# MoonLink verification map

This directory is the maintained source for verifying MoonLink's user-facing behavior against real GitHub. Read this index before driving the app, then use the matching feature file as the recipe. Commands are relative to the `verify-moonlink` skill directory.

## Baseline preconditions

- The prerequisites in `../SKILL.md` hold, and `MOONLINK_VERIFY_USER`, `MOONLINK_VERIFY_PROJECT`, `MOONLINK_VERIFY_ITEM`, and `MOONLINK_VERIFY_STATUS` are exported.
- `scripts/moonlink-verify setup` ran, and its `MOONLINK_VERIFY_RUN_ID` is exported.
- `scripts/moonlink-verify doctor` prints only `ok` lines and the expected repo revision.
- The sandbox project has at least one open issue with a Status, plus the permanent worst-case issue (title starting `Worst-case:`) that [tui.md](./tui.md) **Worst case** uses, and items from at least two repositories for [tui.md](./tui.md) **Sidebar tree**. List counts include it.
- The sandbox keeps permanent sub-issue fixtures for [sub-issues.md](./sub-issues.md). Do not edit, close, or re-parent them, and keep the two outside the project out of it. In the stock sandbox (`yersonargotev/2`):
  - `yersonargotev/dots#560` (in the project) is the parent of `dots#484` (in the project) and of `dots#604` (open, not in the project), so its progress reads `0/2`.
  - `yersonargotev/mi-wiki#1` (another repository, not in the project) is the parent of `dots#504` (in the project). Whether any item is assigned to the sandbox user decides what the default "mine" scope shows. Recipes say which scope they need.
- Never drive a TUI or binary that this run did not start.

## Driving conventions

- Start every recipe from a fresh TUI (`tui start`) or a plain CLI call, unless its preconditions say otherwise.
- Prefer stable screen text (`Issues · <owner>/<n>`, `[all 3/3]`, `Set status · `, `Updated hh:mm`) over row or column positions.
- Treat every command as literal. Keep quoted names and flags unchanged.
- Run [init](./init.md) last in a run, or in its own run: it replaces the `sandbox` profile with one profile per gh account. The **Offline** recipe of [agent-guide](./agent-guide.md) also removes the run's config, so run it just before init.
- Run terminal actions through `scripts/moonlink-verify cli <label> -- <args>` and TUI actions through `scripts/moonlink-verify tui ...`.
- Restore every Status you change, and confirm it with `gh-status`. `cleanup` restores snapshotted items as a safety net, not as the plan.

## Proof and skip reporting

- CLI proof is the `<label>.cmd`, `.stdout`, `.stderr`, and `.exit` files the `cli` command writes.
- TUI proof is a `tui capture` before and after each action, plus `tui-keys.log`.
- Mutation proof includes a second view through `scripts/moonlink-verify gh-status`.
- Record the feature ID and entry point with every artifact.
- Report an unreachable path with the attempted command and the unmet precondition.
- Do not report a skipped entry point as verified through a different path.

## Feature entry contract

Each feature file starts with an H1 title and one paragraph that describes the user-visible behavior. It then has exactly four H2 sections, in this order:

1. `Sub-features` lists short IDs, with one line for each behavior.
2. `How to get to it (user POV)` lists every user entry point.
3. `Driving it with moonlink-verify` starts with `Preconditions:`, then has labeled bullets that pair each user action with an exact command and an observable result.
4. `Gotchas` lists traps that can waste or invalidate a verification run.

## Features

- [Today summary](./today.md) covers `today` as a table (one column set aligned across groups, with a profile column for several profiles and no empty columns) and as JSON, in the mine and all scopes, My work (the user's items anywhere on GitHub, with or without pinned projects, each once, an item of a pinned project by its Status and any other by its derived state, each item's `profile`), My work in the cache and in the TUI's Today, and the one-line warning for a profile whose token lacks the `project` scope.
- [Issue list](./issue-list.md) covers `issue list` and `pr list` as tables and JSON, in the mine and all scopes, open by default and by `--state open|closed|all`, including the related pull requests `pr list` adds (`inProject: false`), listed once across projects, the `profile` each item names, and the form without `--project`, which lists across every reachable project with a `PROJECT` column, adds My work (the user's items anywhere on GitHub for every profile, open or by `--state`, `inProject: false` with no project), and warns about what failed, and what a list costs (one token lookup per profile, no pull request reads for `issue list`), with one line per profile whose token lacks the `project` scope (also in `project list`).
- [Review requests](./review-requests.md) covers `reviewRequests` on every listed item, pull requests with a review request for the user in the mine scope of `pr list`, the PRs tab, and Today, their `requested` label and marker, and review requests in the snapshot cache, with a read-only public project for other people's requests and a temporary fixture for the user's own.
- [Sub-issues](./sub-issues.md) covers each issue's parent and sub-issue progress in `issue list --json` and `pr list --json`, in the TUI detail pane, and in the snapshot cache, including a cache written before those fields existed, `issue create --parent` (with temporary fixtures, only with `MOONLINK_VERIFY_ALLOW=create`), `issue parent` (with temporary fixtures, only with `MOONLINK_VERIFY_ALLOW=parent`), plus the Issues tab's collapsible sub-issue tree, its `↳ #<n>` hints (also in Today), its fold keys, and the text filter over it (matches under faint ancestors, folds inert).
- [First run and init](./init.md) covers `moonlink init` (write, refuse, decline), the missing-config hint, and the TUI's no-config and no-pins sidebar.
- [TUI launch and browsing](./tui.md) covers startup from an empty cache, project auto-selection, My work (the first sidebar entry, opened without pins, its open items of every profile with their profile, no `m`/`n`/`L`, `not in project` without `s`, the cache, and the conversation of an item outside every profile read as the profile that found it), the sidebar tree of project repositories and the narrowing it selects (`enter` moving the focus to the list; with the new issue form, across refreshes, and beside a second pinned project), tabs, the PRs tab's related pull requests (closing a project issue, or open in a project repository), scope and its empty-mine hint, detail focus, wrapping and scrolling, mouse clicks and wheel, the responsive layout (collapsed sidebar, column priorities, too-small screen), the work-in-progress spinner, worst-case titles (control characters, bidi, ZWJ emoji), the help, and quitting.
- [Conversations](./conversation.md) covers the TUI conversation view (`enter` on the focused detail: description, comments, and reviews in order, entry headers, glamour Markdown in Catppuccin Mocha, `j`/`k` cursor, `pgup`/`pgdn` and wheel scroll, `r` reload, `c` comment and land on it, `o`/`y`, `?`, `esc` back, spinner and load errors; from Issues, PRs with related pull requests, and Today), pull request reviews among the comments (colored verdicts, pending and empty `COMMENTED` reviews left out), review threads, hidden comments folded to `hidden: <reason>` and reaction summaries, and `issue view` / `pr view` (rendered on a terminal, plain text when piped, `--json`).
- [Copy links](./copy.md) covers the TUI `y` copy menu, the sidebar project and project repository copy, native and OSC 52 copying, and the expiring status message.
- [Change status](./status.md) covers the `issue status` and `pr status` CLI round-trips (one line and `--json`, a related pull request, the wrong kind) and the TUI `s` picker round-trip, both checked through gh.
- [Link repositories](./link.md) covers `project link`, `project unlink`, and `project repos` (table and JSON), the TUI `L` picker (filter, link, confirm and unlink), and linked repositories in the new-issue form, all checked through gh and restored.
- [Pinned repositories](./pinned-repos.md) covers `repo pin` (with and without `--profile`, twice, the refusals), `repo unpin`, and `repo list` (table and JSON), the `pinned_repos` config list they write with its comments kept, and that a config with it still loads, plus the TUI's Repositories section: selecting a pinned repository, its open issues and pull requests in the mine and all scopes, Status kept for items of a pinned project and `not in project` for the rest, the `100 of 1.2k` cut notice, copying its link, the cache, Today left unchanged, and creating an issue in a repository without a project (`issue create` without `--project`, and `n` in a pinned repository).
- [Doctor](./doctor.md) covers `moonlink doctor` as a read-only health report against a disposable HOME.
- [Packages](./packages.md) covers `packages install` against a private package in a disposable repository (with bare `apm` as the control, forwarded flags, `apm`'s exit status, and the refused arguments) and the optional `apm` check in `doctor`.
- [Version](./version.md) covers `moonlink version` and `moonlink --version` printing the same line, with and without a config, and both in `moonlink --help`.
- [Agent guide](./agent-guide.md) covers `moonlink skill show`: the guide a coding agent reads, printed without a config, with its read commands run as written.
- [Skill setup](./skill-setup.md) covers `moonlink skill setup`, `status` (table and JSON), and `remove`: installing the `moonlink-cli` stub for Claude Code and `~/.agents`, updating an outdated one, refusing a foreign one, and `CLAUDE_CONFIG_DIR`, all inside the disposable HOME.
- [moonlink gh](./gh.md) covers `moonlink gh` running the real gh as the profile that owns the repository (from `origin` over HTTPS, SSH, or an SSH alias, from `-R`/`--repo` or `GH_REPO`), a leading `--profile` for commands with no repository or an owner in no profile, a pinned repository's saved profile, an owner in a profile's `collaborator_owners` (and doctor and `project list` leaving it out), the replaced `GH_TOKEN` warning, the no-profile and no-origin errors, gh's exit status, the unchanged active account, and the agent guide's section, with reads only.
- [Assign, unassign, and comment from the CLI](./assign-comment.md) covers `issue assign`, `issue unassign`, `issue comment`, `pr assign`, `pr unassign`, and `pr comment`, as one line and with `--json`, each one's refusal of the other item kind, and the acting profile for a repository outside every profile (the profile whose My work has the item, `--profile`, and their refusals, through blank-comment reads), checked through gh and undone afterwards (only with `MOONLINK_VERIFY_ALLOW=assign,comment`, on `MOONLINK_VERIFY_ITEM` and `MOONLINK_VERIFY_PR`).
- [Desktop app](./desktop.md) covers the macOS desktop app through its server-mode build and playwright-cli: the sidebar of pinned projects read as their owning profiles, the Issues tab, the PRs tab with review requests, an issue's or pull request's conversation in the detail Pane (with reviews and folded review threads for a pull request) (rendered from GitHub's HTML, sanitized, hidden comments folded, links opening in the default browser, related pull requests), the writes from the window (Status round-trip with its colour at once, a refresh, and a rolled-back failure with its advice, assign, comment, create, each undone; linking and unlinking repositories; copying an item's URL, reference, repo, project, or linked pull request; the same on a pull request, without Status on a related one, and on a sub-issue), a project's read error, the no-pins hint, the onboarding screens (gh missing, no gh login, no profile) that point to `moonlink setup`, gh resolution from Finder's minimal environment, the light and dark appearances from the theme tokens, the native window and its screenshot, the MoonLink.app bundle and its About panel, the remembered project, sidebar and list widths, and window frame, Help → Copy Diagnostics, the local log, and the keyboard and accessibility (⌘1–⌘3 and the View menu's Tabs, j/k, F6, ⌘F search, the ⌘K command palette, and the accessibility tree VoiceOver reads).
