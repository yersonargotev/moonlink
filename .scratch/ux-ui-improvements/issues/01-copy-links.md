# 01: Copy links from the TUI

**What to build:** the `y` copy menu, the sidebar direct copy, the clipboard mechanism, and expiring status messages. See spec: `.scratch/ux-ui-improvements/spec.md`.

**Blocked by:** None (can start immediately)

**Status:** resolved

- [x] `app.System` copy method: atotto natively when not over SSH; OSC 52 otherwise or on native failure; tmux-wrapped OSC 52 too when `TMUX` is set; fake System records copies
- [x] `y` menu on Issues, PRs, and Today (list and detail): `y` URL, `#` item reference, `r` repo URL, `p` project URL, `1`–`9` linked PRs; previews truncated; inapplicable options hidden; `esc` closes
- [x] Sidebar `y` copies the highlighted project's URL directly
- [x] Status messages `Copied …` / `Sent … to the terminal clipboard` / `Could not copy: …`; success expires after ~4s via `app.Clock`, errors stay until the next action
- [x] `y copy link` in the short help, replacing `tab sidebar/list`; listed in `?` and the README keys
- [x] Live check with `/verify-moonlink` and its feature files updated
