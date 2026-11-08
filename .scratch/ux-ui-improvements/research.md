# UX/UI improvements: research

Researched 2026-11-08 against primary sources: library source at the exact tags MoonLink pins (read from the Go module cache and the upstream repos), the projects' own docs, and terminal and tmux docs. Versions: `charm.land/bubbletea/v2` v2.1.1, `charm.land/bubbles/v2` v2.2.1, `charm.land/lipgloss/v2` v2.0.6, `github.com/charmbracelet/x/ansi` v0.11.9, gh-dash v4.26.2, lazygit v0.66.3, gh v2.103.3, tmux 3.8.

Notation: `bubbletea@v2.1.1/clipboard.go:28-34` means file and lines at that tag. Bubble Tea's module path is `charm.land/bubbletea/v2`, and its repo is `github.com/charmbracelet/bubbletea` (the same holds for bubbles and lipgloss).

## Summary of recommendations

1. **Copy: use both paths in one command, and report what happened.** On `y` (copy URL) and `Y` (copy `owner/repo#N`), run the native clipboard (`atotto/clipboard`: `pbcopy`, `wl-copy`/`xclip`/`xsel`, `clip.exe`) when the session is local. Always emit OSC 52 as well, through `tea.SetClipboard`. Inside tmux, also send the OSC 52 sequence wrapped in tmux passthrough. Show "Copied <text>" in the existing status line. If the native copy fails over SSH, show "Sent to terminal clipboard (OSC 52)" instead: OSC 52 is write-only and gives no acknowledgement, so the app cannot know whether it worked. Put the copy behind `app.System` (for example `CopyToClipboard(text) error`) so tests can use a fake. `atotto/clipboard` is already compiled in through bubbles `textarea`/`textinput`, so it adds no new dependency.
2. **Keys: follow gh-dash.** gh-dash binds `y` to "copy number" and `Y` to "copy url" (MoonLink has no `y`/`Y` bindings yet). lazygit uses `<c-y>` for "Copy pull request URL" and `y` for a "copy attribute" menu. Choose `y` = URL (the common case) and `Y` = key, or copy gh-dash's mapping exactly. Either way, add the bindings to `keyMap` so `?` lists them, and add copy to `ShortHelp`.
3. **Keep the hand-rolled list.** `bubbles/table` has fixed-width columns, one style for every cell, and no mouse support. Its selected style wraps the whole row, which fights per-cell colors (state colors). `bubbles/list` pages instead of scrolling, uses fuzzy filtering, has no columns and no mouse support, and would drop MoonLink's grouped Today rows and mouse hit-testing. Copy two ideas instead: lipgloss `table.StyleFunc(row, col)` for per-cell styles, and gh-dash's "Grow" column rule (fixed columns, one or more growing ones).
4. **Adopt `bubbles/viewport` for the detail pane.** It is the one clear component win: soft wrap, mouse wheel, PgUp/PgDn, and room for a body or comments later. The detail pane is fixed at 9 lines and truncates every line, title included.
5. **Adopt `bubbles/spinner`** for "Loading…", "Refreshing…", "Assigning…" and "Posting…" (gh-dash shows a `spinner.Dot` in its table while loading). Give status messages a lifetime, like `list.NewStatusMessage` (default 1s; MoonLink would want about 3–5s), so stale "Opened …" lines clear.
6. **Fix 80x24 first.** In the default 80x24 layout the list's inner width is 48 cells, and `itemRows` gives the title its 8-cell minimum. On the PRs tab the line then truncates before the Status column. Hide or shrink columns by priority as the width shrinks: drop Repo when every row is from one repo, then shorten Status, then State to a glyph. Consider collapsing the sidebar below about 100 columns. Measure with the same width function the renderer uses (see §4.5).

## 1. Clipboard

### 1.1 Bubble Tea v2's API is OSC 52 only

- `tea.SetClipboard(s string) Cmd` "sets the system clipboard using OSC52. Note that OSC52 is not supported in all terminals." It also has `tea.SetPrimaryClipboard` (X11/Wayland primary selection), `tea.ReadClipboard` (reply arrives as `tea.ClipboardMsg`) and `tea.ReadPrimaryClipboard`. Source: https://github.com/charmbracelet/bubbletea/blob/v2.1.1/clipboard.go#L28-L34 and the rest of that file.
- The program writes `ansi.SetSystemClipboard(string(msg))` straight to its output buffer. It does not detect tmux or screen, and gets no success signal. Sources: https://github.com/charmbracelet/bubbletea/blob/v2.1.1/tea.go#L841-L842 and `execute`, https://github.com/charmbracelet/bubbletea/blob/v2.1.1/tea.go#L1246-L1250.
- The sequence is `ESC ] 52 ; c ; <base64> BEL`. Empty or invalid data resets the clipboard. Source: https://github.com/charmbracelet/x/blob/ansi/v0.11.9/ansi/clipboard.go#L11-L32; spec: https://invisible-island.net/xterm/ctlseqs/ctlseqs.html#h3-Operating-System-Commands.
- For tmux passthrough, `ansi.TmuxPassthrough(seq)` wraps a sequence in `ESC P tmux; … ESC \` and doubles each ESC. It "needs the `allow-passthrough` option to be set to `on`". `ansi.ScreenPassthrough` is the GNU screen equivalent. Send it with `tea.Raw(seq)`, which writes a raw sequence. Sources: https://github.com/charmbracelet/x/blob/ansi/v0.11.9/ansi/passthrough.go#L41-L49 and https://github.com/charmbracelet/bubbletea/blob/v2.1.1/raw.go#L33.

### 1.2 Terminal support for OSC 52 writes

| Terminal | OSC 52 write | Source |
|---|---|---|
| Ghostty | Allowed by default: `clipboard-write` defaults to allow, reads ask | https://ghostty.org/docs/config/reference (clipboard-read / clipboard-write) |
| kitty | Allowed by default: `clipboard_control` = `write-clipboard write-primary read-clipboard-ask read-primary-ask`; `clipboard_max_size` 512 MB | https://sw.kovidgoyal.net/kitty/conf/#opt-kitty.clipboard_control |
| kitty (older) | tmux wiki: appends rather than replaces; workaround `no-append` | https://github.com/tmux/tmux/wiki/Clipboard |
| Alacritty | `terminal.osc52` defaults to `"OnlyCopy"` (write allowed) | https://alacritty.org/config-alacritty.html |
| iTerm2 | Supported, but the user must enable "Applications in terminal may access clipboard" (General > Selection) | https://iterm2.com/documentation-preferences-general.html, https://github.com/tmux/tmux/wiki/Clipboard |
| xterm | Supported but off by default (`disallowedWindowOps`) | https://github.com/tmux/tmux/wiki/Clipboard |
| VTE (GNOME Terminal, Xfce, Terminator) | Not supported | https://github.com/tmux/tmux/wiki/Clipboard |
| rxvt-unicode | Not native (Perl extension) | https://github.com/tmux/tmux/wiki/Clipboard |
| st | Supported; length limit before 0.8.3 | https://github.com/tmux/tmux/wiki/Clipboard |
| macOS Terminal.app | **Unverified.** Apple does not document it. Secondary reports mostly say it is ignored, but one compatibility table disagrees. Test live before relying on it. | (no primary source found) |

Users on macOS Terminal.app and on GNOME's VTE terminals are why OSC 52 cannot be the only path.

### 1.3 tmux and SSH caveats

- `set-clipboard [on | external | off]`, from `man tmux` (3.8): "If set to on, tmux will both accept the escape sequence to create a buffer and attempt to set the terminal clipboard. If set to external, tmux will attempt to set the terminal clipboard but **ignore attempts by applications to set tmux buffers**." The tmux wiki says "The default is `external`" (since tmux 2.6) and that `external` "forbids applications inside from doing so". Source: https://github.com/tmux/tmux/wiki/Clipboard.
  - **Consequence:** with default tmux settings, a plain `tea.SetClipboard` from MoonLink running inside tmux is dropped. The user needs `set -g set-clipboard on`, or MoonLink must also send the passthrough-wrapped sequence, which works only when `allow-passthrough on` is set. `man tmux`: "allow-passthrough [on | off | all] Allow programs in the pane to bypass tmux using a terminal escape sequence (\ePtmux;...\e\\)."
  - tmux also needs the `Ms` capability for the outer terminal. It is added automatically for `TERM=xterm*`; check with `tmux info | grep Ms:`, and add it with `set -as terminal-features ',<term>:clipboard'`. Nested tmux needs the outer tmux at `on`, not `external`. Source: https://github.com/tmux/tmux/wiki/Clipboard.
- SSH: OSC 52 "works over an ssh(1) connection even if X11 forwarding is not configured" (tmux wiki). The native tools do the wrong thing over SSH: `pbcopy` or `xclip` on the remote host either fail (no display) or write the remote machine's clipboard. So skip native copy when `SSH_TTY` or `SSH_CONNECTION` is set.
- lazygit documents the same tmux workaround, a `printf "\033Ptmux;\033\033]52;c;…\a\033\\"` wrapper, and tells users to set `allow-passthrough on`: https://github.com/jesseduffield/lazygit/blob/v0.66.3/docs/Config.md#custom-command-for-copying-to-and-pasting-from-clipboard (lines 908-938).

### 1.4 atotto/clipboard: who pulls it in, and what it does

- `go mod why -m github.com/atotto/clipboard`, run in this repo: `moonlink/internal/tui` → `charm.land/bubbles/v2/textarea` → `github.com/atotto/clipboard`. `go mod graph` shows `charm.land/bubbles/v2@v2.2.1 github.com/atotto/clipboard@v0.1.4`. bubbles uses it in `textarea` (selection copy, `clipboard.WriteAll`, https://github.com/charmbracelet/bubbles/blob/v2.2.1/textarea/textarea.go#L1835; paste, L2013) and in `textinput` (paste, https://github.com/charmbracelet/bubbles/blob/v2.2.1/textinput/textinput.go#L789). It is therefore already linked into the binary.
- It runs OS tools. macOS: `pbcopy`/`pbpaste` (https://github.com/atotto/clipboard/blob/v0.1.4/clipboard_darwin.go). Linux/BSD: `wl-copy` when `WAYLAND_DISPLAY` is set, else `xclip`, then `xsel`, then Termux; otherwise the error "No clipboard utilities available…" (https://github.com/atotto/clipboard/blob/v0.1.4/clipboard_unix.go). Windows: native API.
- `github.com/aymanbagabas/go-osc52/v2` is also an indirect dependency, through `go-gh/v2/pkg/term` → `muesli/termenv`. It has `.Tmux()` and `.Screen()` modes and a `.Limit()` option (https://github.com/aymanbagabas/go-osc52/blob/v2.0.1/osc52.go#L174-L217). `x/ansi`, which MoonLink already imports directly, covers the same need, so MoonLink should not use go-osc52.
- Prior art: gh-dash calls `clipboard.WriteAll` only, with no OSC 52 (https://github.com/dlvhdr/gh-dash/blob/v4.26.2/internal/tui/ui.go#L358-L385). lazygit also defaults to `clipboard.WriteAll` and lets the user override it with `os.copyToClipboardCmd` (https://github.com/jesseduffield/lazygit/blob/v0.66.3/pkg/commands/oscommands/os.go#L241-L260). gh CLI uses atotto for `gh auth login --clipboard` only (https://github.com/cli/cli/blob/v2.103.3/pkg/cmd/auth/login/login.go#L185).

### 1.5 Recommended approach

```
copy(text):
  native := !ssh (SSH_TTY / SSH_CONNECTION unset)
  cmds := [tea.SetClipboard(text)]                          # always: harmless if ignored
  if TMUX set: cmds += tea.Raw(ansi.TmuxPassthrough(ansi.SetSystemClipboard(text)))
  if native: cmds += func() Msg { return copiedMsg{text, err: sys.CopyToClipboard(text)} }
  else:      cmds += func() Msg { return copiedMsg{text, osc52Only: true} }
status line: "Copied https://…/issues/42" | "Sent to terminal clipboard (OSC 52): …" | "Could not copy: <err>"
```

- If tmux has `set-clipboard on` and also `allow-passthrough on`, the outer terminal can receive the copy twice. That is harmless, because the second copy sets the same content.
- Put `CopyToClipboard(text string) error` on `app.System` (production: `atotto/clipboard.WriteAll`; fake: record the text). This matches `OpenBrowser` (`internal/app/app.go:305-306`, `internal/system/system.go:96-101`).
- Optional: a config escape hatch like lazygit's `os.copyToClipboardCmd` for odd setups. Add it only when someone asks for it.

### 1.6 Testing

- **Unit/teatest with the fake System:** press `y` on a highlighted row, then check that `fake.System` recorded the URL and that the status line says "Copied …" (`waitText`, `internal/tui/tui_test.go:93-96`).
- **OSC 52 bytes:** teatest's `tm.Output()` is the program's raw output stream (https://github.com/charmbracelet/x/blob/main/exp/teatest/v2/teatest.go, `Output` L255, `WaitFor` L78), so a test can wait for `"\x1b]52;c;" + base64(url)`. Assert the escape bytes, not the rendered screen.
- **Live (verify-moonlink):** the skill already runs the TUI in a private tmux server. Set `set -g set-clipboard on` on that server, press `y`, then read the copy back with `tmux show-buffer` (tmux turns an accepted OSC 52 into a paste buffer when `set-clipboard on`; see `man tmux`). On macOS, also check `pbpaste`, because the native path runs locally. Record both in the evidence.

## 2. Bubbles v2 components

v2 changes that apply everywhere (https://github.com/charmbracelet/bubbles/blob/v2.2.1/UPGRADE_GUIDE_V2.md, sections 2a–2e and 4): `tea.KeyMsg` → `tea.KeyPressMsg`; exported `Width`/`Height` fields → `SetWidth()`/`Width()`; `DefaultKeyMap` variables → `DefaultKeyMap()` functions; `AdaptiveColor` → `DefaultStyles(isDark bool)` (find out isDark with `tea.RequestBackgroundColor` → `tea.BackgroundColorMsg.IsDark()`); `NewModel` aliases removed.

### table (`bubbles/v2/table`)
- **What it gives:** `Column{Title string; Width int}`, `Row []string`, a cursor, focus/blur, keys for line, page, half-page and top/bottom, and a `help.KeyMap`. Sources: https://github.com/charmbracelet/bubbles/blob/v2.2.1/table/table.go#L32-L38, L42-L100, L202-L231.
- **Limits:**
  - Column widths are fixed; it has no auto, grow or min/max sizing.
  - `Styles` is `{Header, Cell, Selected}`: one style for every cell, with no per-cell or per-column hook (L106-L110).
  - Each cell is cut with `ansi.Truncate` to the column width (ANSI-aware, so pre-styled strings do survive), and then the whole selected row is wrapped in `Selected` (L431-L449). Embedded color resets inside cells can break the selected row's reverse/foreground.
  - `Update` handles only `tea.KeyPressMsg`: no mouse (L208-L230).
  - It has no empty state, no loading state, and no group rows.
- **v1→v2:** width and height go through viewport getters and setters (Upgrade guide §Table).
- **Verdict:** not a good replacement. MoonLink would lose state colors on unselected rows, the Today group headings, the title-takes-the-rest layout, and mouse row hit-testing (`mouse.go`).
- **Alternative for rendering only:** lipgloss `table` has `StyleFunc func(row, col int) lipgloss.Style` with `table.HeaderRow = -1` (https://github.com/charmbracelet/lipgloss/blob/v2.0.6/table/table.go#L11-L37, L110), plus `Width`, `Height`, `YOffset`, `Wrap(false)` (L257-L306) and border toggles. It has no cursor or keys, so selection would be an extra style on one row index. It is worth it only if the columns get much more complex.

### list (`bubbles/v2/list`)
- **What it gives:**
  - Item interface `FilterValue() string`, and `ItemDelegate{Render, Height, Spacing, Update}` (https://github.com/charmbracelet/bubbles/blob/v2.2.1/list/list.go#L33-L60).
  - Built-in fuzzy filter, `DefaultFilter` via sahilm/fuzzy (L96-L98, L166), and an embedded `paginator.Model` (L182).
  - Title, status bar, `InfiniteScrolling` (L160), and a spinner (`StartSpinner`, L649).
  - Timed status messages: `NewStatusMessage(s) tea.Cmd`, `StatusMessageLifetime`, default `time.Second` (L190, L240, L669-L684).
- **Limits:**
  - It pages rather than scrolling continuously.
  - Each row is a delegate render, with no column model; the delegate must lay out columns itself.
  - No mouse.
  - Fuzzy filtering differs from MoonLink's `board.Select` text filter, which also scopes mine/all.
  - Keybindings and filter state are its own, and would clash with MoonLink's single `keyMap`.
- **v2 changes:** `DefaultStyles(isDark)`, `NewDefaultItemStyles(isDark)`, filter styles moved into `Styles.Filter` (a `textinput.Styles`) (Upgrade guide §List).
- **Verdict:** do not replace the list. Do copy the timed status message pattern.

### viewport (`bubbles/v2/viewport`)
- **What it gives:**
  - Scrollable content, `MouseWheelEnabled` (default true) and `MouseWheelDelta` (default 3) (https://github.com/charmbracelet/bubbles/blob/v2.2.1/viewport/viewport.go#L66-L69, L150-L151, L696-L716).
  - New in v2: `SoftWrap`, `SetContentLines`, `LeftGutterFunc`, highlights (`SetHighlights`/`HighlightNext`), `StyleLineFunc`, `FillHeight`, and horizontal scroll (Upgrade guide §Viewport).
  - Constructor is `viewport.New(viewport.WithWidth(w), viewport.WithHeight(h))`.
- **Verdict:** use it for the detail pane. A long title wraps instead of being cut; many assignees, branches or linked PRs scroll; the issue body or comments can come later. Route wheel events over the detail pane to it (today `mouse.go` only focuses the pane).

### paginator
- Page math (`SetTotalPages`, `GetSliceBounds`, `ItemsOnPage`) and a dots or "1/5" view (https://github.com/charmbracelet/bubbles/blob/v2.2.1/paginator/paginator.go#L63-L120, L177-L198). In v2, `DefaultKeyMap()` is a function.
- **Verdict:** not needed. MoonLink scrolls a window and already shows `[mine 12/40]`.

### spinner
- `spinner.New(opts...)`, presets `Line, Dot, MiniDot, Jump, Pulse, Points, Globe, Moon, Monkey, Meter, Hamburger, Ellipsis`, and `model.Tick()` as a method (v1 had a package-level `spinner.Tick()`) (https://github.com/charmbracelet/bubbles/blob/v2.2.1/spinner/spinner.go#L27-L80, L110, L170; Upgrade guide §Spinner).
- **Verdict:** use one spinner in the status line while `refreshing`, `sending` or `assigning`, and in the list while `loading`. Keep it ticking only while work runs, so idle frames stay static (and goldens stay stable).

### progress
- Bar with gradient or blend and `WithColorFunc` (Upgrade guide §Progress). MoonLink has no measurable progress. A refresh over N pins could show "2/5 projects", but text in the status line is enough. Skip it.

### key / help
- `key.NewBinding(WithKeys, WithHelp, WithDisabled)`, `SetEnabled`, `Unbind`, and a generic `key.Matches` (https://github.com/charmbracelet/bubbles/blob/v2.2.1/key/key.go#L54-L130). Disabled bindings are hidden from help, which helps context-aware discoverability: disable `y`, `o`, `s` and `a` when no row is highlighted.
- `help.Model` has `ShowAll`, `ShortHelpView`, `FullHelpView`, `SetWidth`, and an `Ellipsis` when the short help overflows (https://github.com/charmbracelet/bubbles/blob/v2.2.1/help/help.go#L78-L128, L234-L240). v2: `DefaultStyles(isDark)`, `SetWidth()`.
- **Verdict:** MoonLink already uses both well. Add Copy to `ShortHelp`, and make the short help contextual (sidebar keys vs list keys).

## 3. Link-copy UX in comparable tools

| Tool | Copy URL | Copy number/key | Feedback | Source |
|---|---|---|---|---|
| gh-dash | `Y` "copy url" | `y` "copy number" (bare number, e.g. `42`) | Footer task message "Copied <url> to clipboard"; on error "Failed copying to clipboard <err>"; with no row, "Current selection isn't associated with a PR/Issue" | https://github.com/dlvhdr/gh-dash/blob/v4.26.2/internal/tui/keys/keys.go#L201-L220, https://github.com/dlvhdr/gh-dash/blob/v4.26.2/internal/tui/ui.go#L358-L385, notify: https://github.com/dlvhdr/gh-dash/blob/v4.26.2/internal/tui/modelUtils.go#L345-L362 |
| lazygit | `<c-y>` "Copy pull request URL to clipboard" (branches); `y` opens a "Copy commit attribute" menu (hash, URL, diff, message, author); `<c-o>` copies a name, hash or path | (menu) | Toast "Pull request URL copied to clipboard" | https://github.com/jesseduffield/lazygit/blob/v0.66.3/docs/keybindings/Keybindings_en.md (lines 112, 186), https://github.com/jesseduffield/lazygit/blob/v0.66.3/pkg/gui/controllers/branches_controller.go#L480-L490, https://github.com/jesseduffield/lazygit/blob/v0.66.3/pkg/i18n/english.go#L2046 |
| gh CLI | `gh browse -n/--no-browser` "Print destination URL instead of opening the browser"; `gh issue view N --json url -q .url` | — | Prints to stdout; no clipboard | https://github.com/cli/cli/blob/v2.103.3/pkg/cmd/browse/browse.go#L175, L207-L220 |

Takeaways:
- `y` means yank, as in vim, in both TUIs. gh-dash's `y`/`Y` split is the closest analogue to MoonLink.
- Both put the copied value, or a truncated form of it, into a transient message. lazygit truncates the logged string to 40 cells (`os.go#L241-L243`).
- An empty selection gives an explicit message rather than silently doing nothing.
- A menu like lazygit's `y` scales if MoonLink later wants more options, for example "URL / key / title / branch name / `gh pr checkout N`". With only two values, two direct keys are faster.
- The CLI analogue would be `moonlink … --json` with `jq`, or a `--url` flag. That is out of scope here.

## 4. General TUI UX improvements

### 4.1 Column layout (what MoonLink has today)
`itemRows` (`internal/tui/items.go`) renders `› #N  Title  Repo(≤20)  [State(≤6) Review(≤8)]  Status(≤14)`. The title takes the remaining width, with an 8-cell minimum. Each column's width is the widest value up to its cap, and lines are cut with `ansi.Truncate`. That is already close to gh-dash's model. gh-dash's `Column{Title, Width *int, Grow *bool, Hidden *bool}` splits the leftover width among the `Grow` columns, and its PR section includes Repo, Title(grow), Author, Labels, Assignees, Base, Comments, Review, CI, Lines, Updated, Created (https://github.com/dlvhdr/gh-dash/blob/v4.26.2/internal/tui/components/table/table.go#L32-L38, L218-L257; https://github.com/dlvhdr/gh-dash/blob/v4.26.2/internal/tui/components/prssection/prssection.go#L280-L332). gh-dash uses Nerd Font glyphs as column headers, which show as tofu without a patched font, so avoid that.

Suggestions:
- Add a one-line muted header row (`#  Title  Repo  Status`). It doubles as the explanation of the columns.
- Add **Updated** as a relative age (`3d`, `5h`, at most 3 cells). `app.Item.UpdatedAt` already exists (`internal/app/app.go:158`).
- Add **Assignee** as the first login, plus `+N`.
- **Labels** are not fetched today (`app.Item` has no labels field). Adding them means a GraphQL change. In the list, show at most one label plus `+N`; show the full set only in the detail view.
- Hide columns by priority when narrow: Repo (also when all rows share one repo), then Updated, Assignee, Review, Status. Keep at least about 20 cells for the title.
- Show state as a colored glyph plus text when wide, and as the glyph alone when narrow. Do not rely on color alone (the `NO_COLOR`/16-color profile; lipgloss downsamples via colorprofile).

### 4.2 Status bar and toast feedback
MoonLink's `statusLine()` already shows the last action on the left and the refresh state on the right. To improve it:
- Make action messages expire after a few seconds, like `list.StatusMessageLifetime` (§2) or gh-dash's task finish. Use the app clock (`app.Clock.After`) so tests stay deterministic.
- Separate success, in-flight and error states visually: spinner, plain text, and a red `✗` with the text.
- Keep the copied URL in the message, truncated, as gh-dash and lazygit do.

### 4.3 Spinners on loading
Replace static "Loading…" and "Refreshing…" with a `spinner` (§2). gh-dash shows its table spinner (`spinner.Dot`) while a section loads (https://github.com/dlvhdr/gh-dash/blob/v4.26.2/internal/tui/components/table/table.go#L63-L64, L90).

### 4.4 Keyboard discoverability
- Short help should depend on context. In the sidebar: `enter select · tab list · ? help`. In the list: `o open · y copy url · s status · / filter · ? help`. In the detail pane: `esc back · ↑↓ scroll`.
- Disable bindings that cannot act (no highlighted row, no pins), so help hides them (`key.SetEnabled`, §2).
- Number keys `1/2/3` already switch tabs. Show them in the tab labels (`1 Issues  2 PRs  3 Today`) so they can be found without `?`.

### 4.5 "Break the UI" checklist
1. **80x24.** sidebar 28 → list pane 52 → inner 48 (`listWidth`, `items.go`).
   - Issues: fixed columns take 2 + Repo(≤20)+2 + Status(≤14)+2 = 40, plus `#NNN` 4 + 2, so the title width is `max(48-46, 8)` = 8 cells.
   - PRs: State(6+2) and Review(8+2) push the line past 48, and `ansi.Truncate` then cuts the Status column off.
   - Height: 24 − tab bar 1 − footer 2 (status + help) = 21 body rows. The list pane gets 12 (10 inner, minus the heading, so 9 rows), and the detail pane gets 9.
   - Fixes: column priorities (§4.1), and collapse the sidebar (or let `tab` toggle it) under about 100 columns.
2. **Very narrow (<60).** `listWidth` clamps at 10 and `titleW` at 8, so rows become pure ellipsis. Show a "Terminal too small (need ≥ 60x16)" placeholder instead of a broken layout.
3. **Long titles.** The list truncates correctly with `…`. The detail pane truncates the title too, so the full title is never visible. A viewport with soft wrap fixes this (§2).
4. **Many labels or assignees.** Use `first +N` in the list. The detail pane's `field()` joins and truncates, so the long tail is lost; wrap it inside the viewport.
5. **Non-Latin, CJK and emoji.** MoonLink measures with `ansi.StringWidth`/`ansi.Truncate`, which use grapheme clusters (https://github.com/charmbracelet/x/blob/ansi/v0.11.9/ansi/width.go#L62-L66; `truncate.go#L49-L53`). The Bubble Tea v2 renderer switches to grapheme width only if the terminal reports Unicode core mode 2027 (`tea.go#L822-L825`, `cursed_renderer.go#L757-L767`); otherwise it uses wcwidth. On terminals without mode 2027, ZWJ emoji (👩‍💻) and flags can measure differently from how they render, so borders shift. Test titles with CJK, combining marks, and ZWJ emoji in the tmux verify run. If panes misalign, measure with the `…Wc` variants (`StringWidthWc`, `TruncateWc`).
6. **Zero items.** This is already handled ("No issues", "None of the N … are yours. Press m"). Also handle copy, open, status and assign on an empty list, with an explicit "No item selected" message as gh-dash does (§3).
7. **Huge lists (1000+ items).** `rows()` rebuilds and filters on every `View`, and `listContent` renders every row before windowing. Render only the visible window. It is cheap now but grows linearly.
8. **Control characters in titles.** GitHub titles can contain tabs and, rarely, raw escape-like text. Strip or replace `\t` and C0 control characters before rendering, so a title cannot inject sequences or break the alignment (bubbles textinput sanitizes pastes for the same reason; `textinput.go` comment near L309).
9. **Light terminals.** `selectedRow` is `Reverse(true)`, which is safe. State colors use the ANSI basic palette, which follows the user's theme. Keep that, and if you add custom colors, use `DefaultStyles(isDark)`-style LightDark selection (Upgrade guide §4).

## Sources checked, but not used

- Emil Kowalski's design-engineering skill: not loaded (retrieval refused), and it is web-focused.
- Apple documentation on Terminal.app OSC 52: none found; see §1.2.
