# 09: Assign myself and comment

**What to build:** `a` assigns the profile's user to the highlighted issue; `c` opens a textarea to write a comment and submits it. CLI equivalents: `moonlink issue assign <ref> [--user]` and `moonlink issue comment <ref> --body <text>` (or `--body-file -`).

**Blocked by:** 04

**Status:** ready-for-agent

- [ ] `a` is idempotent (already assigned → no-op message)
- [ ] The comment textarea supports multiline input; `ctrl+s` submits and `esc` cancels
- [ ] Mutations use the token of the profile that owns the item's organization
- [ ] Detail pane reflects the new assignee and comment count after success
