# 08: Change an item's project status

**What to build:** In Issues, PRs, or Today, `s` opens a picker with the project's Status options; choosing one updates the item in the GitHub Project and the list reflects it (moving groups in Today). `moonlink issue status <ref> <status>` does the same from the CLI.

**Blocked by:** 04

**Status:** resolved

- [x] Picker lists the project's actual Status options
- [x] The update calls the `GitHub` port's mutation with the right project, item, field, and option
- [x] The UI updates optimistically and reverts with an error message on failure
- [x] CLI accepts a status by name (case-insensitive) and errors clearly on an unknown name

## Comments

Implementation notes:

- Port: `GitHub.SetItemStatus(ctx, auth, app.StatusChange{ProjectID, ItemID, FieldID, OptionID}) error` (updateProjectV2ItemFieldValue with singleSelectOptionId). Fake records calls (`StatusChanges()`, with the Auth used) and applies them to the scripted board, so a later `Board` reflects them; `FailStatusChanges(err)` fails them; `HoldStatusChanges()` blocks them until `release()` so tests can see the optimistic state.
- Domain (`internal/board/status.go`): `b.Item("<owner>/<repo>#<n>")`, `b.StatusOption(name)` (case-insensitive; error lists the options), `board.SetStatus(ctx, a, b, item, opt)` (resolves the token of `b.Profile` via `project.Auth`), and `b.WithStatus(itemID, opt)` (copy with the item changed, for optimistic updates and reverts).
- CLI: `moonlink issue status <owner>/<repo>#<n> <status> --project <owner>/<n>` prints `<key>: <old> → <new>`. `--project` is required, like `issue list`; it accepts PR keys too.
- TUI (`internal/tui/status.go`): `s` on the highlighted item calls `m.openStatusPicker(board, item)`; the picker carries its own `board.Board`, so Today (06) can open it for an item of any loaded board. The picker replaces the detail pane; j/k move, enter sets, esc closes, ctrl+c quits. `setStatus` applies the change at once (`m.applyStatus(ref, itemID, opt)`), shows "Setting … to …" in `m.status`, and `statusSetMsg` reports "Set … to …" or reverts with "Error: …". Today should extend `applyStatus` to update its own boards (and regroup). Picking the current status is a no-op. `s change status` is in the full help only.
