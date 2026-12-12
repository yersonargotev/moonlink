# Copy links

In the TUI, `y` copies links. On a list tab (Issues, PRs, Today), it opens a copy menu for the highlighted item in place of the detail pane, titled `Copy · <owner>/<repo>#<n> <title>`. Each line pairs a key with its value: `y` URL, `#` Reference (`<owner>/<repo>#<n>`), `r` Repo URL, `p` Project URL, and for an issue with linked pull requests, a `PRs` line with `1`–`9`. Options without a value are left out, and `esc` closes the menu. In the sidebar, `y` copies the highlighted project's URL without a menu, or on a project repository line the repository's URL; on `My work` it does nothing and the footer offers no `y`. Locally the value goes to the OS clipboard and the status line says `Copied <value>`. Over SSH, or when no OS clipboard tool works, the value goes to the terminal as OSC 52 and the status line says `Sent <value> to the terminal clipboard`. A success message clears after about 4 seconds, like every outcome (see `tui-status-lifetime` in [tui.md](./tui.md)).

## Sub-features

- `copy-menu` opens the menu with `y` on a list tab and shows each option's value. `esc` closes it, and `q` does not quit while it is open.
- `copy-item` copies the item's URL (`yy`) and its reference (`y#`).
- `copy-repo-project` copies the repo URL (`yr`) and the project URL (`yp`).
- `copy-linked-pr` copies a linked pull request's URL (`y1`…`y9`), only for issues that have them.
- `copy-sidebar` copies the highlighted project's URL with `y` in the sidebar (on a project repository line, `https://<host>/<owner>/<repo>`, taken from one of its items' URLs; the footer then reads `y copy repo link`).
- `copy-native` uses the OS clipboard when not over SSH and says `Copied <value>`.
- `copy-osc52` sends OSC 52 over SSH and says `Sent <value> to the terminal clipboard`.
- `copy-expiry` clears a success message after about 4 seconds.

## How to get to it (user POV)

- Open the TUI, highlight an item, and press `y`, then the option's key.
- Focus the sidebar (it has the focus at launch; from the list, `h`/`←` until it does), highlight a project or a project repository, and press `y`.

## Driving it with moonlink-verify

Preconditions:

- Baseline preconditions hold, and no TUI is running for this run.
- macOS for the native path (`pbpaste` is the second view). Copying replaces your clipboard: save it with `pbpaste > <scratch>/clip.txt` first and restore it with `pbcopy < <scratch>/clip.txt` at the end.

- **Menu.** Run `tui start`, `tui wait 'Updated [0-9]{2}:[0-9]{2}' 45`, `tui keys l m`, `tui keys y`, `tui wait 'Reference' 10`, and capture `copy-menu`. The detail pane shows `Copy · <item>` with the URL, Reference, Repo, and Project lines.
- **Native copy.** Press `y`. Run `tui wait 'Copied ' 10` and capture `copy-url`. The status line reads `Copied https://github.com/<owner>/<repo>/issues/<n>`, and `pbpaste` prints the same URL. Repeat with `y '#'`, `y r`, and `y p`, waiting about 5 seconds between them so the previous message has cleared. Each `pbpaste` matches its status line.
- **Sidebar.** Run `tui keys h h` (the first collapses the highlighted parent `#560`, the second crosses to the sidebar), `tui wait 'copy project link' 5`, and `tui keys y`. The status line reads `Copied https://github.com/<users|orgs>/<owner>/projects/<n>`, and `pbpaste` matches. About 5 seconds later run `tui keys j j`, `tui wait 'copy repo link' 5`, `tui keys y`, `tui wait 'Copied ' 10`, and capture `copy-repo`: the status line reads `Copied https://github.com/<owner>/<repo>` for the second project repository (`yersonargotev/moonlink` on the stock sandbox), and `pbpaste` matches.
- **Expiry.** About 5 seconds after a copy, capture `copy-expired`. The status line shows only `Updated hh:mm`.
- **OSC 52.** Run `tui stop`, then `pbcopy` a sentinel value, then `tui start --ssh` (it sets `SSH_CONNECTION`). Wait for `Updated`, run `tui keys l m y y`, then `tui wait 'terminal clipboard' 10`, and capture `copy-osc52`. `tui clipboard` prints the item URL (the tmux buffer that OSC 52 created), and `pbpaste` still prints the sentinel, so the OS clipboard was not used.

## Gotchas

- `tui start` turns on tmux's `set-clipboard` for the run's private server only. Without it, tmux drops OSC 52 by default (`set-clipboard external`).
- `tui clipboard` reads the newest tmux buffer. Before any OSC 52 copy it fails with `no tmux buffer`. That is correct.
- The sandbox has no linked pull requests, so `copy-linked-pr` is verified-unreachable there unless an issue gets one. The tests cover it.
- With the menu open, `q` is not a menu key. Close the menu with `Escape` (sent on its own) before `q`.
