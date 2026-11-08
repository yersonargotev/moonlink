# 09: Assign myself and comment

**What to build:** `a` assigns the profile's user to the highlighted issue; `c` opens a textarea to write a comment and submits it. CLI equivalents: `moonlink issue assign <ref> [--user]` and `moonlink issue comment <ref> --body <text>` (or `--body-file -`).

**Blocked by:** 04

**Status:** resolved

- [x] `a` is idempotent (already assigned → no-op message)
- [x] The comment textarea supports multiline input; `ctrl+s` submits and `esc` cancels
- [x] Mutations use the token of the profile that owns the item's organization
- [x] Detail pane reflects the new assignee and comment count after success

## Comments

Implementation notes:

- Port: `GitHub.Issue(ctx, auth, repo, number) (app.Item, error)` (issue by `owner/repo#n`, same fields as a board item, no project fields), `AddAssignee(ctx, auth, assignableID, login) ([]string, error)` (adapter resolves `user(login:){id}` then `addAssigneesToAssignable`; works for issues and PRs), `AddComment(ctx, auth, subjectID, body) (url, error)`. Not yet run live.
- Fake GitHub: `Issue` searches the boards scripted for the token; mutations update every scripted board item with that `ContentID` (so later reads reflect them) and are logged in `Mutations()` as `"<token> <Method> <args>"`, e.g. `tok-acme AddAssignee I_3 alice-acme`. Assert tokens/no-ops with it. Later mutation tickets can append to the same log via `updateContent`.
- Domain: `internal/issue`: `ParseRef("owner/repo#n")`, `Get`, `Assign(ctx, a, cfg, item, user)` (empty user = profile user; already assigned, case-insensitive, returns `Changed: false` without a request), `Comment` (blank body refused, comment count +1). The profile is the one owning the item's repository owner (`cfg.ProfileFor`), not the project's.
- CLI: `issue assign <ref> [--user]`, `issue comment <ref> --body | --body-file <path|->` (mutually exclusive) in `internal/cli/assign_comment.go`.
- TUI (`internal/tui/assign_comment.go`): `a`/`c` on any item tab (PRs too once 05 lands). The composer replaces the detail pane; keys go to it (ctrl+s send, esc cancel, ctrl+c quit; paste supported); on failure it stays open with the text. `m.replaceItem(it)` swaps the board's item by project item ID after a mutation; reuse it in 08/10. The detail's second line now shows the comment count.
- Test gotcha: the renderer only redraws changed cells, so a status that shares a prefix with the previous one ("Commenting…" → "Commented") never appears contiguous in the output; wait for a distinctive suffix.
- Merge with 07: `replaceItem` is gone. Assign/comment results go through `m.editItem(ref, itemID, set)` (a local edit settled at once that sets only the mutated field), so a background refresh keeps them and they compose with a pending status edit.

- Review fix: `a` and `c` also work in Today, on the highlighted row's own board and item.
