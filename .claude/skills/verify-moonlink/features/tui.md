# TUI launch and browsing

Running `moonlink` with no arguments opens the TUI, which has five parts:

- A sidebar of pinned projects grouped by owner.
- Tabs `1` Issues, `2` PRs, and `3` Today.
- A list.
- A detail pane.
- A status line that shows the refresh state.

On start, the TUI selects the first pinned project and refreshes from GitHub.

## Sub-features

- `tui-launch` starts from an empty cache, selects the first pin, and shows `Updated hh:mm` after the first refresh.
- `tui-scope` toggles mine and all with `m`. The counter `[mine x/y]` or `[all y/y]` updates.
- `tui-tabs` switches between Issues, PRs, and Today with `1`, `2`, and `3`.
- `tui-detail` shows the highlighted item in the detail pane. Every line wraps, the title included, and a field's value wraps under its value column (11-cell indent). Nothing ends in a truncation `…`. When lines are hidden below, the pane's last line is a muted `↓ N more`. `enter` focuses the detail. There `j`/`k`/`↑`/`↓` scroll it one line and `pgup`/`pgdn` one page, without moving the list highlight. `esc` or `enter` returns to the list. The scroll goes back to the top when the highlighted item or the current project changes, and stays across a refresh of the same item. `?` lists `pgup` and `pgdn`.
- `tui-quit` exits with status `0` on `q`.
- `tui-empty-mine` explains an empty mine scope: `None of the N issues are yours. Press m to show all.` (also on PRs and Today).
- `tui-mouse` selects by clicking: a tab opens it, a sidebar project becomes current and focused, a list row (Today rows too; group headings are inert) is highlighted and focused, the detail pane takes focus. The wheel moves the sidebar cursor or the list highlight under the pointer, and scrolls the detail pane under the pointer without focusing it. Clicks are ignored while the Status picker, a form, the composer, the filter, or the help is open.
- `tui-layout` fits the terminal. Below 100 columns the sidebar shows (at 28 columns) only while it has focus, and the list and detail take the full width otherwise. List rows keep a title of at least 20 cells by hiding columns: Issues and PRs hide Updated, then Repo, then Review, then State, after Status shrinks from 14 to 8 cells (`In Prog…`); Status is never hidden. Today hides the project, then the marker. Repo (Today: project) is also hidden at any width when every row shares it. The detail pane is 9 rows tall, down to 5 in a 16-row terminal. Below 60x16 the whole screen reads `Terminal too small: WxH (need 60x16)`: only `q`/`ctrl+c` and resizes act, and growing the terminal back restores the tab, scope, focus, and highlight.
- `tui-updated` ends each Issues and PRs row with the item's age since its issue's or pull request's `updatedAt` (not the project item's, so a Status change does not reset it): `now`, `Nm`, `Nh`, `Nd`, `Nw`, or `Ny`, rounded down, right-aligned in 3 cells, and muted except on the highlighted row. The age is taken at each redraw, so it advances on any key, resize, or refresh. Today rows have no age.
- `tui-spinner` shows one animated `⣾` glyph (frames `⣾⣽⣻⢿⡿⣟⣯⣷`, about 10 per second) before the text of work in flight, with no trailing `…`: `Loading` in the list and Today, `Refreshing` on the right of the status line, `Assigning <item>`, `Commenting on <item>`, and `Setting <item> to <status>` on its left, and `Creating` in the new issue form. The outcome or error replaces the text without a glyph. When another status replaces an in-flight one on the left (another operation's outcome, a copy), the glyph goes with it.
- `tui-worst-case` draws user-sourced text (titles, repos, statuses, logins, branches, project names) as plain text: a tab, newline, or CR becomes one space, other control characters and bidi overrides or isolates are removed, and every pane border stays in its column on rows with ZWJ emoji, flags, VS16 emoji, CJK, and combining marks. Until the terminal reports Unicode core mode 2027 (tmux does not), a cluster whose grapheme width and wcwidth differ is drawn decomposed: `👩‍💻` shows as `👩💻` and `❤️` as `❤`. In a terminal that reports 2027 it is drawn whole.
- `tui-help-mouse` lists the mouse and Shift-drag text selection in the `?` help.

## How to get to it (user POV)

- Run `moonlink` in a terminal of at least 60x16. At 100 columns and wider the sidebar is always shown.

## Driving it with moonlink-verify

Preconditions:

- Baseline preconditions hold, and no TUI is running for this run.

- **Launch.** Run `scripts/moonlink-verify tui start`, then `scripts/moonlink-verify tui wait 'Updated [0-9]{2}:[0-9]{2}' 45`. Run `scripts/moonlink-verify tui capture tui-launch`. The tab bar shows `[ Issues ]`. The sidebar shows `Projects`, the owner, and `›● <title> #<n>` (selected and current, with no key pressed). The list heading reads `Issues · <owner>/<n> <title>`.
- **Scope.** Run `scripts/moonlink-verify tui keys Tab m`, then `scripts/moonlink-verify tui wait 'all [0-9]+/[0-9]+' 10`. The list pane now has the heavy border (focus), the counter reads `[all N/N]`, and every sandbox issue is listed with its repo and Status. Capture `tui-issues-all`. The detail pane shows the highlighted issue: title, `<owner>/<repo>#<n> · open · <Status>`, Project, Repo, and Assignees.
- **Move.** Run `scripts/moonlink-verify tui keys j`. The `›` cursor moves one row down, and the detail pane follows it.
- **Detail focus.** Run `scripts/moonlink-verify tui keys Enter` and capture `tui-detail-focus`. The detail pane has the heavy border. Then run `scripts/moonlink-verify tui keys Escape` on its own and capture `tui-detail-back`. The list has the heavy border again.
- **Detail scroll.** The sandbox titles fit at 120 columns, so narrow the window until they wrap: run `tmux -L moonlink-verify-$MOONLINK_VERIFY_RUN_ID resize-window -t moonlink -x 60 -y 22`, then `tui wait '↓ [0-9]+ more' 10`, and capture `detail-narrow`. The sidebar is hidden (list focused, under 100 columns), the detail pane is 7 rows, the title wraps over two lines, and the last line reads `↓ N more` (`↓ 4 more` on the stock sandbox). Do not create long-titled sandbox issues for this. With the list focused:
  - Run `tui keys Enter`, then `tui keys j`, `tui wait '↓ <N-1> more' 5`, and capture `detail-key-j`. The detail scrolled one line, and the `›` highlight did not move.
  - Run `tui keys PageDown` and capture `detail-key-pgdn`. The last field (`PRs`) shows, and the `↓` line is gone. `tui keys PageUp` brings back the top and `↓ N more`.
  - Run `tui keys Escape` on its own, then `tui wheel down 30 16` twice, `tui wait '↓ <N-2> more' 5`, and capture `detail-wheel`. The detail scrolled two lines, and the list keeps the heavy border.
  - Run `tui keys r`, `tui wait 'Refreshing' 10`, `tui wait 'Updated [0-9]{2}:[0-9]{2}' 45`, and capture `detail-after-refresh`. The detail is still scrolled.
  - Run `tui wheel down 30 4` (over the list), `tui wait '› #<next>' 5`, and capture `detail-reset-other-item`. The highlight moved, and the new item's detail starts at its title.
  - Resize back with `resize-window -x 120 -y 40` before the steps that use 120x40 coordinates. The sidebar returns, still unfocused.
- **Today tab.** Run `scripts/moonlink-verify tui keys 3`, then `scripts/moonlink-verify tui wait 'Today · since' 10`, and capture `tui-today`. The groups `In progress (N)`, `Up next (N)`, and `Done since yesterday (N)` match `today --all --json`, because scope carries over.
- **PRs tab.** Run `scripts/moonlink-verify tui keys 2`, then `scripts/moonlink-verify tui wait 'PRs · ' 10`, and capture `tui-prs`. The tab shows the project's PRs, or `No pull requests`.
- **Empty mine.** Right after **Launch**, before `m`, an unassigned sandbox shows `[mine 0/N]` and `None of the N issues are yours. Press m to show all.` in the list. It is in the `tui-launch` capture.
- **Mouse.** Coordinates are 0-based screen cells, as counted in a `.txt` capture (row 0 is the tab bar). After **Scope**:
  - Run `tui click 40 4` and capture `mouse-click-row`. The `›` highlight is on the second issue.
  - Run `tui wheel down 40 10` and capture `mouse-wheel-list`. The highlight moved one row down.
  - Run `tui click 60 35` and capture `mouse-click-detail`. The detail pane has the heavy border.
  - Run `tui click 8 4` and capture `mouse-click-sidebar`. The sidebar has the heavy border, and the highlight is back on the first row (selecting a project resets it).
  - Run `tui click 13 0`, `tui wait 'PRs · ' 10`, and capture `mouse-click-tab-prs`. Then `tui click 22 0`, `tui wait 'Today · since' 10`, and capture `mouse-click-tab-today`.
  - On Today, run `tui click 40 5` (a group heading) and `tui click 40 6`, and capture `mouse-click-today-row`. The highlight is on the row at screen row 6.
  - In the [status](./status.md) TUI journey, with the picker open, run `tui click 40 3` and capture `mouse-ignored-in-picker`. The picker still shows `Set status · <item>`.
- **Layout.** After **Scope** (list focused, all scope), resize with `tmux -L moonlink-verify-$MOONLINK_VERIFY_RUN_ID resize-window -t moonlink -x 80 -y 24`, `tui wait '^┏' 10` (the list's heavy border now starts the row: no sidebar), and capture `layout-80x24-issues`. Press `2` and `3` and capture `layout-80x24-prs` and `layout-80x24-today`. The titles keep at least 20 cells, Status is whole or ends in `…` at 8 cells, never cut by the border, and a single-repo sandbox shows no Repo column (single-project Today: no project column).
  - Run `tui keys 1 Tab`, `tui wait 'Projects' 10`, and capture `layout-80x24-sidebar-focused`: the sidebar is back at 28 columns and the list narrows. `tui keys Tab` hides it again.
  - With the sidebar hidden, run `tui click 10 4` and capture `mouse-80x24-hidden-sidebar`: the second row is highlighted (column 10 is the list).
  - Resize to `-x 99 -y 24` and capture each tab: the same collapsed layout, wider. Resize to `-x 100 -y 24` and capture `layout-100x24`: the sidebar is shown with the list focused, as at 120 columns.
  - Resize to `-x 58 -y 15`, `tui wait 'Terminal too small: 58x15' 10`, and capture `layout-58x15`. Run `tui keys j j 2 m` and `tui click 10 4`, then resize to `-x 80 -y 24` and capture `layout-restored-80x24`: the tab, scope, and highlight are as before the shrink.
  - Resize to `-x 58 -y 15` again and run **Quit** there: `q` still exits with `1 0`. Run the Layout steps last, or resize back to 120x40 before the 120x40 coordinates.
- **Updated.** After **Scope** at 120x40, capture `updated-issues-120`. Every row ends in its age, right-aligned. Read the update times with `gh api graphql -f query='query{user(login:"<owner>"){projectV2(number:<n>){items(first:50){nodes{content{... on Issue{number updatedAt} ... on PullRequest{number updatedAt}}}}}}}'` and `date -u`: each age is the difference rounded down (59m40s is `59m`, 34h is `1d`). In `updated-issues-120.ansi` the unselected rows' ages are faint (`ESC[2m59mESC[0m`) and the highlighted row's is not. Press `3`, `tui wait 'Today · since' 10`, and capture `updated-today-120`: Today rows end at their marker, with no age.
  - The stock sandbox has one repo and no PRs, so its Issues rows keep a 20-cell title down to 60 columns and Updated never hides with the list focused. To see it hide, resize to `-x 76 -y 24`, `tui keys Tab`, `tui wait 'Projects' 10`, and capture `updated-sidebar-76x24`: Status is cut to `In Prog…` and the age still shows. Resize to `-x 70 -y 24` and capture `updated-sidebar-70x24`: the age is gone, the rows end at Status. `tui keys Tab` hides the sidebar again.
- **Spinner.** After **Launch**, run `tui keys r`, then capture the pane eight times about 70 ms apart, for example `for i in 1 2 3 4 5 6 7 8; do tmux -L moonlink-verify-$MOONLINK_VERIFY_RUN_ID capture-pane -p -t moonlink >| "$EVIDENCE/spin-refresh-$i.txt"; sleep 0.07; done` (`$EVIDENCE` is the run's evidence dir). Consecutive captures show different glyphs before `Refreshing`. Then `tui wait 'Updated [0-9]{2}:[0-9]{2}' 45` and capture `spin-after-refresh`: no glyph is left.
  - Assigning is a live mutation, so do it only on `MOONLINK_VERIFY_ITEM` and only when it has no assignee (`gh issue view <n> --repo <owner>/<repo> --json assignees`). After **Scope**, move the highlight to that item, run `tui keys a`, and capture the same way (`spin-assign-$i`). The captures show `⣾ Assigning <item>` with turning glyphs, and `tui wait 'Assigned|Could not assign' 20` then shows the outcome without a glyph. Confirm the assignee with `gh issue view`, then restore it with `gh issue edit <n> --repo <owner>/<repo> --remove-assignee $MOONLINK_VERIFY_USER` and confirm it is empty again. `cleanup` does not restore assignees.
- **Worst case.** The sandbox keeps one permanent issue for this, the one whose title starts `Worst-case:` (`yersonargotev/dots#603` in the stock sandbox; find it with `cli` `issue list --all --json`). Its title holds a tab, ESC sequences, BEL, U+202E, `👩‍💻`, `🇨🇴`, CJK, `é`, and `❤️`. Do not edit or close it. After **Scope**, move the highlight to it with `j` and `tui wait '› #<n>' 5`, and capture `worst-case-list`. The row reads `Worst-case: tab here ^[[31mred^[[0m bell^G rloab 👩💻 🇨🇴 日本語 é ❤` and every `│`/`┃` on the screen, that row's and the detail title's included, sits in the same column as on the rows above. Then:
  - Run `tui keys y`, `tui wait 'Reference' 5`, and capture `worst-case-copy`: the `Copy · <item> Worst-case: …` heading ends in `esc` inside the border. Run `tui keys Escape` on its own and `tui wait 'Assignees' 5` before the next key.
  - Run `tui keys s`, `tui wait 'Set status' 5`, and capture `worst-case-picker`: the heading is truncated with `…` inside the border. `Escape` and wait for `Assignees` again.
  - Run `tui keys 3`, `tui wait 'Today · since' 10`, and capture `worst-case-today`: the row under `Up next` keeps the Status column aligned.
  - Run `cli worst-case-issue-list -- issue list --project "$MOONLINK_VERIFY_PROJECT" --all` and `cli worst-case-today -- today --all`: the title shows `tab here` with a space, `rloab`, and no raw tab. `cli worst-case-issue-json -- issue list --project "$MOONLINK_VERIFY_PROJECT" --all --json` keeps the title as received: `tab\there`, `rlo\u202eab`, `👩\u200d💻`.
- **Help.** Run `tui keys '?'` and capture `help-mouse`. The keys include `pgup page up detail` and `pgdn page down detail`. Under the keys it shows `Mouse: click a tab, project, or row to select it;` and the Shift-drag line. Press `?` again to close it.
- **Quit.** Run `scripts/moonlink-verify tui keys q`, then `tmux -L moonlink-verify-$MOONLINK_VERIFY_RUN_ID display-message -p -t moonlink '#{pane_dead} #{pane_dead_status}'`. Output is `1 0`.

## Gotchas

- Send `Escape` in its own `tui keys` call. `tui keys Escape q` arrives as alt+q, and both keys are lost.
- The first screen can show `⣾ Refreshing` before any list. Wait for `Updated`, not a fixed sleep. A failed load shows `Refresh failed: ...` in the status line. Run `doctor` when you see it.
- Focus starts on the sidebar, so `m` and `j` do nothing until `Tab` moves focus to the list.
- In the default mine scope, an unassigned sandbox shows `[mine 0/N]` and the `Press m to show all` hint. That is correct, so prove the list in the all scope.
- Mouse coordinates depend on the 120x40 size and the sidebar width (28 columns, or 0 below 100 columns while the sidebar is unfocused). Read the row from a fresh capture before clicking, rather than reusing numbers from another sandbox.
- tmux delivers `tui click` and `tui wheel` as SGR mouse reports typed into the pane. They work while the TUI runs, whatever tmux's own `mouse` option is.
- `tui capture` expands the hard tabs the renderer uses for cursor jumps, stopping a tab at the last column as the terminal does, so a pane's right border stays aligned at any width. Read `.txt` for columns and `.ansi` for colors and focus borders.
- After a resize, wait for a pattern of the new layout (such as `↓ [0-9]+ more`) before capturing. Keys sent in one `tui keys` call can land before the redraw, so wait between steps rather than capturing straight after them.
- `tui capture` is too slow to catch two spinner frames in a refresh against the sandbox, which takes about half a second. Use raw `tmux capture-pane -p` in a loop, as in **Spinner**.
- The live title cannot carry a raw ESC or BEL to MoonLink: GitHub stores them, but go-gh's HTTP client rewrites C0 and C1 controls (other than tab, LF, and CR) to caret text (`^[`, `^G`) before MoonLink parses the response, so the TUI and `--json` both show `^[[31m`. The tab, U+202E, and the emoji arrive raw. Raw ESC, BEL, and C1 controls are covered by the teatest fixture `fake.WorstCaseTitle` only. `gh issue view` and `gh api` sanitize the same way, so read the stored title with `curl` and `gh auth token` when in doubt.
- tmux does not report mode 2027, so a live run only proves the wcwidth path. The grapheme path is covered by teatest.
- `o` opens a real browser. Do not press it during verification.
