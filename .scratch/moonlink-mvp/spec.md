# Spec: MoonLink MVP

**Status:** ready-for-agent

## Problem Statement

Developers on a team track work in GitHub Projects (v2), issues, and pull requests spread across many repositories and, often, several organizations and GitHub accounts. Seeing "what am I working on, what is next, what got done" means hopping between browser tabs, project boards, and `gh` commands. Getting a new machine ready is its own chore: installing `gh`, logging in with the right scopes, authorizing SSO, generating SSH keys, keeping a personal and a work account apart, and signing commits. Each person does it by hand and does it differently, and mistakes (wrong account, wrong key, missing scope) waste time.

## Solution

MoonLink is a terminal application (`moonlink`, optional short alias `mlk`) that gives a keyboard-driven view of the user's GitHub Projects, issues, and pull requests across organizations and accounts, plus a guided, safe machine setup.

- Running `moonlink` with no arguments opens a TUI: a sidebar of pinned projects grouped by organization, tabs for **Issues**, **PRs**, and **Today**, a list, and a detail pane. The user can change an issue's status, assign themselves, comment, create issues, and open anything in the browser.
- Every view has a scriptable CLI equivalent (`moonlink issue list --json`, `moonlink today --json`, …) that shares the same domain logic, for scripts and agents.
- `moonlink setup` prepares a machine end to end (gh, auth scopes, SSO, per-profile SSH keys and host aliases, git URL rewrites, commit signing) and is idempotent, previewing every file change and backing files up. `moonlink doctor` diagnoses the same things without changing anything.
- It is organization-agnostic: nothing is hardcoded to one company. It uses `gh` as the authentication provider and talks to the GitHub API in-process.

## User Stories

1. As a developer, I want to run `moonlink` and immediately see my work, so that I don't open a browser to know what to do next.
2. As a developer, I want a sidebar of my pinned projects grouped by organization, so that I can switch context quickly.
3. As a developer, I want MoonLink to discover the Projects (v2) I can access across my organizations and my user account, so that I don't type project IDs.
4. As a developer, I want to pin and unpin projects, so that the sidebar only shows what I care about.
5. As a developer belonging to several organizations, I want projects from all of them in one place, so that I have a single view of my work.
6. As a developer with a personal and a work GitHub account, I want both visible at once without running `gh auth switch`, so that I never act with the wrong account.
7. As a developer, I want to define profiles that map a gh account to its organizations, so that each request uses the right token.
8. As a developer on GitHub Enterprise Server, I want MoonLink to work with my host, so that I am not limited to github.com.
9. As a developer, I want an Issues tab listing the selected project's issues, so that I can browse work.
10. As a developer, I want issues assigned to me shown by default, so that the list is relevant.
11. As a developer, I want to toggle between "mine" and "whole project" with one key, so that I can see team context when needed.
12. As a developer, I want to filter the list by typing, so that I find an item fast.
13. As a developer, I want a detail pane for the highlighted item (title, key, status, project, repo, branch/PR link, assignees), so that I get context without leaving the list.
14. As a developer, I want to open the highlighted item in my browser, so that I can do things MoonLink doesn't support.
15. As a developer, I want a PRs tab with the same navigation as Issues, so that I can follow my pull requests.
16. As a developer, I want a Today view grouped into "In progress", "Up next", and "Done since yesterday", so that I can plan my day and report at standup.
17. As a developer, I want merged PRs since yesterday included in "Done since yesterday", so that the summary reflects shipped work.
18. As a developer whose project uses custom status names, I want to map them to MoonLink's groups in config, so that Today works for any project.
19. As a developer, I want sensible default status mapping by name, so that most projects work with no configuration.
20. As a developer, I want to change an issue's project status from the TUI, so that I keep the board current without a browser.
21. As a developer, I want to assign myself to an issue with one key, so that I can claim work instantly.
22. As a developer, I want to comment on an issue from the TUI, so that I can leave updates quickly.
23. As a developer, I want to create an issue in a project from the TUI, so that I can capture work as it comes up.
24. As a developer, I want the TUI to start instantly from cached data and refresh in the background, so that I don't wait on the network.
25. As a developer, I want a visible "Refreshing…" indicator, so that I know whether data is current.
26. As a developer, I want manual refresh with one key and automatic refresh every few minutes, so that data stays fresh.
27. As a developer, I want vim-style navigation and a `?` help overlay, so that I can learn and use shortcuts efficiently.
28. As a developer, I want `tab` to move focus between the sidebar and the list, so that I can navigate without a mouse.
29. As a script or agent author, I want `moonlink issue list`, `pr list`, `project list`, and `today` with `--json`, so that I can consume MoonLink's data programmatically.
30. As a script author, I want CLI mutation commands (`issue status`, `issue assign`, `issue comment`, `issue create`), so that I can automate updates.
31. As a new team member, I want `moonlink setup` to install or verify `gh`, so that I don't hunt for install instructions.
32. As a new team member, I want `setup` to log me in to gh with the required scopes, so that MoonLink works on first run.
33. As a member of an SSO-protected organization, I want `setup` to guide me through SSO authorization, so that API calls don't fail mysteriously.
34. As a developer, I want `setup` to generate a passphrase-protected ed25519 SSH key per profile stored in the OS keychain/agent, so that my access is secure.
35. As a developer, I want `setup` to upload the key to GitHub for both authentication and signing, so that I don't copy keys by hand.
36. As a developer with multiple accounts, I want a per-profile SSH host alias in my SSH config, so that each account uses its own key.
37. As a developer who already has an SSH alias, I want `setup` to reuse it instead of duplicating it, so that my existing config keeps working.
38. As a developer, I want git URL rewrites per organization, so that `git clone git@github.com:org/repo` uses the right key automatically.
39. As a developer, I want `setup` to configure SSH commit signing, so that my commits are verified.
40. As a cautious developer, I want to preview every file change before `setup` writes it, and have backups made, so that I can trust it with my dotfiles.
41. As a developer, I want `setup` to be safe to re-run, so that I can fix a partial setup without side effects.
42. As a developer, I want `moonlink doctor` to report the health of gh, auth, scopes, SSO, keys, aliases, and signing per profile without changing anything, so that I can diagnose problems safely.
43. As a developer on macOS, Linux, or Windows, I want MoonLink and its setup to work on my OS, so that the whole team can use it.
44. As a developer, I want an optional short alias `mlk`, so that I type less.
45. As a team lead from another organization, I want nothing in MoonLink tied to a specific company, so that we can adopt it as-is.

## Implementation Decisions

- **Language and libraries:** Go, Bubble Tea (TUI runtime), Bubbles (list, table, viewport, textinput, textarea, help, key, spinner), Lip Gloss (styling), Cobra (CLI), `cli/go-gh` (GitHub API using gh's hosts and tokens).
- **Repository:** standalone, local-only for now. Module path `github.com/moonlink-cli/moonlink` (neutral and changeable later). Binary `moonlink`; `setup` can optionally install a `mlk` alias.
- **gh is the auth provider, not the data layer:** API calls (GraphQL for Projects v2, REST where simpler) are made in-process via go-gh. MoonLink shells out to `gh` only for what gh does best: `gh auth login`, `gh auth token -u <user>`, `gh ssh-key add`, SSO refresh.
- **Profiles:** config defines profiles, each binding a host plus a gh account to a set of organizations. Each profile's token comes from `gh auth token -u <user>`. MoonLink never runs `gh auth switch`. Requests to an organization use the token of the profile that owns it.
- **Configuration:** a single YAML file in the user config directory (`moonlink/config.yaml`) holds profiles, pinned projects, per-project status mapping overrides, refresh interval, and the default scope ("mine").
- **Source of truth:** a "project" is a GitHub Project (v2), owned by an organization or a user. Issues and PRs are the project's items, aggregated across all the repositories it contains. The project's Status single-select field drives grouping.
- **Status mapping:** MoonLink groups map Status options to `in_progress`, `up_next`, and `done`. Defaults match by case-insensitive name: "In progress"/"In review"/"Doing" → in_progress; "Todo"/"Ready"/"Up next"/"Backlog-ready" → up_next; "Done"/"Closed" → done. Overrides are per project in config. "Done since yesterday" uses item/issue close time and PR merge time against the injected clock.
- **Default scope:** lists and Today show items assigned to the current profile's user; one key toggles to the whole project.
- **Single domain layer:** the TUI and the CLI both call the same domain service (projects, items, today summary, mutations). Neither talks to GitHub directly.
- **Composition root with injected adapters:** the app is constructed from a `GitHub` port (projects, items, PRs, mutations), a `System` port (filesystem rooted at a configurable home, command runner for `gh`/`ssh-keygen`/`git`/`ssh-add`), and a `Clock`. Production wires go-gh, the real fs, and exec. Tests wire fakes.
- **Data and refresh:** state lives in memory. On start, the last snapshot loads from a JSON cache file in the user cache directory and renders immediately, then a background refresh runs. Manual refresh is `r`; automatic refresh runs every N minutes (configurable). No database.
- **TUI layout:** a sidebar with pinned projects grouped by organization, a tab bar (`1` Issues, `2` PRs, `3` Today), a main list, a bottom detail pane, and a status area showing refresh state.
- **Keymap:** `j/k` move, `enter` focus/detail, `tab` switch sidebar/list focus, `o` open in browser, `s` change status, `a` assign me, `c` comment, `n` new issue, `/` filter, `m` mine/all, `r` refresh, `?` help, `q` quit. Defined once with `bubbles/key` and shown via `bubbles/help`.
- **CLI surface:** `moonlink` (TUI), `version`, `project list|pin|unpin`, `issue list|status|assign|comment|create`, `pr list`, `today`, `doctor`, `setup`. Every list command supports `--json` with a stable schema.
- **Setup:** idempotent steps per profile:
  1. Verify or install gh (Homebrew, winget, or a link on Linux).
  2. `gh auth login` with the required scopes (`repo`, `read:org`, `project`, `admin:public_key`, `admin:ssh_signing_key`).
  3. Guide SSO authorization.
  4. Generate an ed25519 key with a passphrase, named per profile, and add it to the agent/keychain.
  5. Upload the key as both an authentication and a signing key.
  6. Write a `Host <host>-<profile>` alias block in the SSH config, reusing an existing alias that already points to the same host and key.
  7. Add per-organization `url.<alias>.insteadOf` rules to the global git config.
  8. Configure SSH commit signing.
  9. Optionally install the `mlk` alias.

  Every file change is shown as a diff and confirmed before writing, and files are backed up first. `doctor` runs the same checks read-only.
- **Platform handling:** macOS, Linux, and Windows from day one. Keychain/agent integration and gh installation branch per OS inside the `System` adapter.
- **Language:** UI strings, code, docs, and commits in English. No i18n in the MVP.

## Testing Decisions

- Good tests exercise external behavior only: what a user sees in the TUI, what a CLI command prints, and what files and commands `setup` produces. They never assert on internal structs or private functions.
- **One seam, entered from the top.** All tests build the app through the composition root with fakes (in-memory `GitHub`, temp-home `System` with a recording command runner, fixed `Clock`), then drive it:
  - **CLI:** run the Cobra root command with arguments and assert on `--json` output and exit codes.
  - **TUI:** drive the root Bubble Tea model with `teatest`, sending key messages, and assert on golden-file renders and final state.
  - **Setup and doctor:** run against a temporary home and assert on resulting files (SSH config, git config, keys, backups) and the recorded external commands. Re-running must produce no further changes.
- No network in tests. Real end-to-end verification against GitHub is handled by a project verification skill generated with `create-verification-skill` once the app is functional.
- Prior art: none in this repo yet (greenfield). `teatest` golden files and Cobra in-process execution are the established patterns in their ecosystems.

## Out of Scope

- The "Sessions" view (agent/terminal sessions) from the reference screenshot.
- Merging pull requests, reviewing, approving, and bulk editing.
- Integration with TerraLink, the Golang API, IT-area guidelines repositories, and Gentle-AI from the broader requirements flow.
- Publishing to a remote repository, release automation, and package distribution (Homebrew tap, goreleaser).
- Internationalization of UI strings.
- A local database or offline editing.

## Further Notes

- The reference screenshot (sidebar plus Issues / Backlog / Sessions / Today tabs with a bottom detail pane) is the visual target for layout density and feel, not a design to copy.
- MoonLink is the "developer" component in a broader requirements flow (POs create requirements → GitHub Projects → developer fetches tasks, reads guidelines, plans, builds). The MVP covers fetching and managing tasks. The domain layer should not preclude later steps, but nothing is built for them now.
- One profile → one gh account. Two profiles may share a host (for example, a personal and a work account on github.com), which is the main reason for per-profile tokens and SSH aliases.
