# Link repositories

A user links a repository to a project, or unlinks it, from the CLI (`project link`, `project unlink`) or with the `L` picker in the TUI, and lists the linked repositories with `project repos`. Linked repositories also appear in the new-issue form's repo choices, so an empty project can still create issues. Every journey here restores the project's original links.

## Sub-features

- `link-cli` runs `project link <owner>/<n> <owner>/<repo>`, which prints `Linked <repo> to <project>`, or `<repo> is already linked to <project>` with exit `0` and no mutation.
- `unlink-cli` runs `project unlink <owner>/<n> <owner>/<repo>`, which prints `Unlinked <repo> from <project>`, or `<repo> is not linked to <project>` with exit `0`.
- `repos-cli` runs `project repos <owner>/<n> [--json]`: one repository per line (or `No repositories linked to <project>`), and with `--json` an array of `{"repo", "url"}`.
- `link-tui` uses `L` to open `Link repositories · <project>`, listing the linked repositories first, marked `(linked)`, then the rest of the owner's. Typing filters, `↑`/`↓` move, and `enter` on an unlinked repository links it and shows `Linked <repo> to <project>`.
- `unlink-tui` uses `enter` on a `(linked)` repository to ask `Unlink <repo> from <project>?`. `y` unlinks it and shows `Unlinked <repo> from <project>`, and `n` keeps it.
- `link-new-issue` makes linked repositories selectable in the `n` form's Repo field.

## How to get to it (user POV)

- Run `moonlink project link|unlink <owner>/<number> <owner>/<repo>` or `moonlink project repos <owner>/<number> [--json]` in a terminal.
- In the TUI, make the project current and press `L`. Press `esc` to close the picker.

## Driving it with moonlink-verify

Preconditions:

- Baseline preconditions hold.
- `MOONLINK_VERIFY_ALLOW` includes `link`. The helper refuses `project link` and `project unlink` otherwise, and on any project but `MOONLINK_VERIFY_PROJECT`.
- `LINKED` is a repository already linked to the sandbox project, and `SPARE` is an unarchived repository of the project owner that is not linked. Read the links first with `scripts/moonlink-verify gh-links`.

- **Before.** Run `scripts/moonlink-verify gh-links` and note the list. The first `cli` link call snapshots it to `original-links.txt`.
- **List.** Run `scripts/moonlink-verify cli repos -- project repos "$MOONLINK_VERIFY_PROJECT"` and `cli repos-json -- project repos "$MOONLINK_VERIFY_PROJECT" --json`. Both match `gh-links`, and each JSON `url` is `https://<host>/<repo>`.
- **Idempotent link.** Run `scripts/moonlink-verify cli link-again -- project link "$MOONLINK_VERIFY_PROJECT" LINKED`. Exit `0`, and stdout is `LINKED is already linked to <project>`.
- **Unlink from the CLI.** Run `cli unlink -- project unlink "$MOONLINK_VERIFY_PROJECT" LINKED`. Exit `0`, and stdout is `Unlinked LINKED from <project>`. `gh-links` no longer lists it.
- **Link from the CLI.** Run `cli link -- project link "$MOONLINK_VERIFY_PROJECT" LINKED`. Exit `0`, and stdout is `Linked LINKED to <project>`. `gh-links` lists it again.
- **Link from the TUI.** Run `scripts/moonlink-verify snapshot-links`, then `tui start` and wait for `Updated`. Run `tui keys L` and `tui wait 'Link repositories · ' 10`. Wait for `\(linked\)` and capture `tui-link-picker`: the linked repositories lead the list, marked `(linked)`, followed by the owner's others. Type part of `SPARE`'s name with `tui keys <letters>`, capture `tui-link-filtered`, then run `tui keys Enter` and `tui wait 'Linked SPARE to ' 20`, and capture `tui-link-done`. `gh-links` lists `SPARE`.
- **New-issue form.** Run `tui keys n`, then `tui keys Right` until the Repo field shows `‹ SPARE ›`, capture `tui-link-new-issue`, and press `tui keys Escape`. Do not submit.
- **Unlink from the TUI.** Wait for `Issues · ` (so `Escape` and `L` do not arrive together), then run `tui keys L`, wait for `SPARE \(linked\)`, type its name, and run `tui keys Enter`. Then `tui wait 'Unlink SPARE from .*\?' 10` and capture `tui-unlink-confirm`. Run `tui keys y` and `tui wait 'Unlinked SPARE from ' 20`. `gh-links` matches the **Before** list.
- **Proof of restore.** Run `scripts/moonlink-verify cleanup`. It prints `ok    <project> linked repositories restored (<n>)`.

## Gotchas

- Linking needs admin rights on the repository. For one the user can't administer (for example `cli/cli`), the CLI exits `1` with GitHub's ``does not have the correct permissions to execute `LinkProjectV2ToRepository` ``. The picker lists only the project owner's unarchived repositories.
- Linking a repository that is already linked, or unlinking one that is not, makes no API call. The board the TUI shows decides that, so a stale board (before `Updated`) can disagree with GitHub.
- `tui keys Escape` sent right before another key can arrive as Alt+key, which the TUI ignores. After `Escape`, wait for the screen to change before the next key.
- In the picker, `j` and `k` are typed into the filter. Move with the arrow keys (`tui keys Down`, `tui keys Up`).
- The picker shows the change at once, before GitHub answers. Assert the outcome with the `Linked`/`Unlinked` status line and `gh-links`, not the mark alone.
