# 04: Issues tab with filter, scope toggle, detail, open in browser

**What to build:** For the selected project, the Issues tab lists issue items (key, title, repo, status), defaulting to items assigned to the profile's user. `m` toggles mine/whole project, `/` filters by text, `j/k` move, the bottom pane shows details (title, key, status, project, repo, assignees, linked branch/PR), and `o` opens the item in the browser. `moonlink issue list --project <owner>/<n> [--all] --json` returns the same data.

**Blocked by:** 03

**Status:** ready-for-agent

- [ ] Default scope is "assigned to me"; `m` toggles and the header shows the current scope
- [ ] `/` filters live; `esc` clears
- [ ] Detail pane updates with the highlighted item
- [ ] `o` invokes the browser opener through the `System` port (asserted, not launched)
- [ ] `issue list --json` output matches what the TUI shows for the same fake data
