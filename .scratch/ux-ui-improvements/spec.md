# Spec: UX/UI improvements, starting with copying links

**Status:** ready-for-agent

Research: `.scratch/ux-ui-improvements/research.md` (primary sources at the pinned Charm, gh-dash, lazygit, and gh tags).

## Problem Statement

The TUI can open an item in the browser (`o`), but it cannot copy anything. To paste an item's URL, its item reference, its repo, its project, or a linked pull request into a chat or a comment, the user opens the browser and copies from the address bar, or selects text in the terminal while holding Shift past the mouse capture. Beyond copying, the detail pane cuts every line (the title included), an 80x24 terminal leaves issue titles 8 cells, loading has no motion, and worst-case data (control characters, many assignees, ZWJ emoji) can break the layout.

## Solution

- `y` opens a copy menu for the highlighted item in the list or detail of Issues, PRs, and Today, styled like the Status picker:
  - `y` the item's URL (so `yy` is the fast path)
  - `#` the item reference (`owner/repo#number`)
  - `r` the repo URL
  - `p` the project URL
  - `1`–`9` a linked pull request's URL (issues only; at most nine shown)
  - Each option previews its value, truncated. Options that do not apply are hidden. `esc` closes.
- In the sidebar, `y` copies the highlighted project's URL at once, without the menu.
- The status line reports the outcome; success messages expire after about 4 seconds, errors stay until the next action:
  - native copy succeeded: `Copied <value>`
  - otherwise: `Sent <value> to the terminal clipboard` (OSC 52 cannot confirm delivery; the full value stays visible so it can be selected by hand)
  - (`Could not copy` was dropped while implementing: OSC 52 can always be sent, so no failure is observable)
- The short help shows `y copy link` in place of `tab sidebar/list`.
- The remaining improvements are a backlog, one issue each, in priority order (issues 02–07).

## User Stories

1. As a user, I want `yy` to copy the highlighted item's URL, so that I can paste it into a chat in two keystrokes.
2. As a user, I want to copy an item reference, so that GitHub links it when I paste it into a comment.
3. As a user, I want to copy the item's repo URL and its project URL from the same menu.
4. As a user looking at an issue, I want to copy a linked pull request's URL without opening the issue.
5. As a user in the sidebar, I want `y` to copy the highlighted project's URL.
6. As a user over SSH or in tmux, I want copying to reach my local clipboard when my terminal allows it, and to be told honestly when it cannot be confirmed.
7. As a user whose copy failed, I want to see the full value, so that I can select it by hand.
8. As a user, I want to discover copying from the help line.

## Implementation Decisions

- Copying goes through a new `app.System` method, so tests use the fake System.
- Mechanism: native clipboard through `github.com/atotto/clipboard` (already compiled in through bubbles' textinput/textarea) when not over SSH (`SSH_TTY`/`SSH_CONNECTION` unset); otherwise, or when the native copy fails, OSC 52 through `tea.SetClipboard`. Inside tmux (`TMUX` set) also send the tmux-passthrough-wrapped sequence.
- The repo URL derives from the item's URL (scheme, host, `owner/repo`), so it is correct on any GitHub host.
- Expiring status messages are driven by `app.Clock`.
- Copy is keyboard-only; no mouse actions.

## Testing Decisions

- TUI tests through `tui.New(fake.NewApp(t))` with teatest: each menu option copies the right value to the fake System, hidden options, `esc`, the sidebar direct copy, each status message, and its expiry through the fake clock.
- A test asserts the OSC 52 bytes in the output for the OSC 52 path.
- Live check with `/verify-moonlink`: tmux with `set-clipboard on`, read back with `tmux show-buffer`, and `pbpaste` on macOS. Update the verify-moonlink feature files per `.claude/skills/maintain-verification-skill/SKILL.md`.

## Out of Scope

- A CLI copy command (`--json` already exposes URLs).
- Markdown links (`[title](url)`).
- Copying branches or owner URLs.
- Migrating the list to `bubbles/table` or `bubbles/list`: fixed column widths, one style per cell, and no mouse would regress the current list.
- A labels column (labels are not fetched today).
