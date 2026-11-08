# Spec: Onboarding and mouse support

**Status:** ready-for-agent

## Problem Statement

A first-time user cannot get from "binary installed" to "seeing my work" without help. No command creates the config file: every command fails with `no config file` and an example to copy, and `setup` assumes the profiles already exist. Once the config exists, the TUI shows empty panes with no hint of what to do: an empty sidebar when no project is pinned, and "No issues" when the `mine` scope hides every item. The repository has no README, so nothing explains the first-run sequence, the config file, or the keys. The TUI ignores the mouse, which surprises users who try to click a tab or a row.

## Solution

- `moonlink init` writes a starting config from the accounts gh is logged in to: one profile per account on every host, named after the login, listing the organizations that account belongs to. It previews the YAML, asks to confirm (`-y/--yes` skips the question), never overwrites an existing config, and ends with next steps.
- The `no config file` error points to `moonlink init`.
- Empty TUI states say what to do: how to pin a project, and that `m` shows the whole project when `mine` hides everything.
- The TUI accepts the mouse: clicking a tab opens it, clicking a sidebar project or a list row selects it and focuses that pane, and the wheel scrolls the pane under the pointer. Mouse capture is always on.
- A root `README.md` covers install, first run, the config reference, and the key and mouse bindings; the `?` help mentions the mouse.

## User Stories

1. As a new user, I want `moonlink init` to create my config from my gh accounts, so that I don't write YAML by hand.
2. As a new user, I want to see the config before it is written and confirm it, so that nothing surprises me.
3. As a user with an existing config, I want `init` to refuse to overwrite it, so that my edits and pins are never lost.
4. As a user whose account cannot list its organizations (missing `read:org`, SSO), I want the profile written anyway with a warning and the fixing command, so that I can finish later.
5. As a user with two accounts in the same organization, I want the organization kept on the first account only and a warning, so that requests use one predictable token.
6. As a user with no gh accounts, I want `init` to tell me to run `gh auth login`, so that I know the prerequisite.
7. As a user who runs any command without a config, I want the error to name `moonlink init`, so that I find the fix.
8. As a user with no pinned projects, I want the sidebar to tell me how to pin one.
9. As a user whose `mine` scope hides every item, I want the list to tell me how many items exist and that `m` shows them.
10. As a user, I want to click tabs, sidebar projects, and list rows, and scroll with the wheel, so that the TUI works the way I reach for it.
11. As a user, I want a README that walks me through install, first run, config, and keys.

## Implementation Decisions

- `init` reads accounts with `gh auth status` (all hosts) and organizations with a new `GitHub.Organizations(auth)` port method (`GET /user/orgs`, every page), using each account's own token.
- Profile name = login. `organizations` excludes the account's own login (its user is already an owner). `pinned` stays empty.
- The organization of two accounts stays on the account listed first: per host in `gh auth status` order, hosts sorted.
- If no account is logged in, `init` exits 1 and writes nothing. `init` neither installs gh nor logs in; that stays with `setup`.
- Mouse capture uses Bubble Tea's cell-motion mode. Text selection then needs Shift (or Option in some macOS terminals) while dragging; the README documents it. No config switch.
- No double-click, drag, or footer clicks.

## Testing Decisions

- `init`: CLI tests through `cli.Run` with the fake System (scripted `gh auth status` / `gh auth token`) and the fake GitHub (organizations per token), asserting the written file and output, for each story above.
- Empty states and mouse: TUI tests sending `tea.MouseClickMsg` / `tea.MouseWheelMsg` and asserting the selected tab, project, row, and focus.
- Live check with `/verify-moonlink`.

## Out of Scope

- Pinning projects from the TUI.
- A `mouse: false` config switch.
- Merging `init` into `setup`.
