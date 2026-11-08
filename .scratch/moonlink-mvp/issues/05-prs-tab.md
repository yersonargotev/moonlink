# 05: PRs tab

**What to build:** The PRs tab lists pull requests in the selected project (number, title, repo, state: open/draft/merged/closed, review state), with the same navigation, scope toggle, filter, detail pane, and `o` as Issues. `moonlink pr list --project <owner>/<n> [--all] --json` returns the same data.

**Blocked by:** 03

**Status:** ready-for-agent

- [ ] "Mine" means authored by or assigned to the profile's user
- [ ] State is shown with distinct styling (merged vs. open vs. draft)
- [ ] Same keymap behavior as Issues (teatest)
- [ ] `pr list --json` has a stable schema
