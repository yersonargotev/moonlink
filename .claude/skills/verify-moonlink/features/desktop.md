# Desktop app

The macOS desktop app (`cmd/moonlink-desktop`, a Wails window over `internal/desktop` and the React frontend in `desktop/frontend`) opens a window with a translucent sidebar Pane that lists the pinned projects under their owners, each read as the profile that owns the owner, with that profile's name, and the reason a project could not be read. A project with more than one project repository folds over them, with each one's item count; the scope (Mine or All, starting from the config's `default_scope`) sits at the sidebar's foot. The first project is selected and its title heads the list Pane, whose Issues tab lists the project's issues as in the TUI: each sub-issue under its parent issue, which folds and shows its sub-issue progress, with Status (colored by its Today group), assignees, and age. Draft issues stay hidden, as in the TUI. Colors are the TUI theme's semantic tokens: Catppuccin Latte in the system's light appearance and Mocha, the TUI's, in the dark one. Opened from Finder, with a minimal PATH, it finds gh in the login shell's PATH, then in Homebrew. Without gh, a gh login, or a profile, it shows an onboarding screen that points to `moonlink setup` instead.

## Sub-features

- `desktop.sidebar`: pinned projects grouped by owner, each with its owning profile's name; the first one selected (`aria-selected`) and its title as the list heading; a click selects another.
- `desktop.issues`: the Issues tab (`tab "Issues" [selected]`) lists the selected project's issues as `tree "Issues"`, one `treeitem "#<n> <title>"` per issue with `[level=N]`, its repository (when the list spans several), assignees, Status, and age; the heading's tag reads `<mine|all> <shown>/<total>`. With the mine scope hiding every issue it says `None of the <n> issues are yours.` with a `Show all` button.
- `desktop.issue-tree`: a parent issue is `[expanded]` with a `Collapse #<n>` button and its sub-issue progress (`0/2`); collapsing hides its sub-issues. An issue whose parent is outside the list shows `↳ #<n>`.
- `desktop.narrowing`: a project with several project repositories is a `[expanded]` treeitem (only the selected project starts unfolded) over `treeitem "<repo> <count>"` rows, the owner left out when it is the project's; clicking one narrows the list (heading `<project> › <owner>/<repo>`), clicking the project returns to the whole project.
- `desktop.scope`: `radiogroup "Scope"` with `Mine` and `All` in the sidebar; switching it reloads the list in that scope.
- `desktop.project-error`: a project that cannot be read keeps its pinned title and shows the error under it (for example a token without the `project` scope).
- `desktop.no-pins`: with no pinned projects, the list says so and shows `moonlink project pin <owner>/<number>`.
- `desktop.onboarding`: `Install the GitHub CLI` (gh not found or not running), `Log in to GitHub` (gh has no account), `Set up a profile` (no config, or no profile in it), each with `moonlink setup`, a Details fold with what MoonLink found, and `Check again`.
- `desktop.gh-resolution`: started with Finder's empty environment and minimal PATH, the app still finds gh (login shell PATH, then `/opt/homebrew/bin/gh`, `/usr/local/bin/gh`). `MOONLINK_GH` overrides it; the helper uses that for its gh shim.
- `desktop.appearance`: light and dark appearances from the theme tokens; system font; sidebar without a background of its own, so the window's vibrancy shows.
- `desktop.window`: the native window (1100x720, hidden inset title bar, translucent backdrop).

## How to get to it (user POV)

- Open the app (in development: `go build -tags production ./cmd/moonlink-desktop` after `npm run build` in `desktop/frontend`, then run the binary). It loads the sidebar at once.
- Click a project in the sidebar, or one of its project repositories under it; fold a project or a parent issue with its ▸/▾ button.
- Switch the scope with Mine / All at the foot of the sidebar.
- On the onboarding screen, run `moonlink setup` in a terminal, then click `Check again`.
- Switch macOS between light and dark (System Settings > Appearance).

## Driving it with moonlink-verify

Preconditions: macOS; the baseline in [README.md](./README.md), including a `doctor` with only `ok` lines (without the `project` scope, only `desktop.project-error` and the onboarding recipes are reachable); `npm`, `playwright-cli`, and the Xcode command line tools; `scripts/moonlink-verify desktop build` ran in this run.

- **Sidebar** (`desktop.sidebar`): `scripts/moonlink-verify desktop start`, `desktop open`, `desktop pw snapshot`. Expect `tree "Pinned projects"` > `treeitem "<owner>"` > `treeitem "<project title>" [selected]` (showing `sandbox`) and `heading "<project title>" [level=1]` with `<owner>/<n> · read as sandbox`. `desktop pw screenshot --filename=desktop-sidebar.png`. `desktop.gh` lists `--version`, `auth status --json hosts`, and `auth token -u $MOONLINK_VERIFY_USER --hostname <host>`: the profile's own token, never `auth switch`.
- **Issues tab** (`desktop.issues`, `desktop.issue-tree`, `desktop.narrowing`, `desktop.scope`): after the sidebar recipe, `desktop pw snapshot`: `tabpanel "Issues"` > `tree "Issues"` with the sandbox's issues in the configured scope (`mine` by default: only the ones assigned to `$MOONLINK_VERIFY_USER`). `desktop pw click` the `radio "All"` ref: the tag becomes `all <n>/<n>` and `dots#560` is `[expanded]` with `0/2` over `#484` at `[level=2]`; `dots#504` shows `↳ #1` (its parent is `mi-wiki#1`). Click `button "Collapse #560"`: `#484` is gone. Click `treeitem "moonlink <n>"`: heading `<project title> › yersonargotev/moonlink` and only that repository's issues. `desktop pw screenshot --filename=issues-<step>.png` after each step.
- **Project error** (`desktop.project-error`): with a token that lacks the `project` scope (or `config noscope <user>`, then `desktop pw reload`), the project's treeitem ends with `profile <name>: token lacks the read:project scope; run "moonlink doctor" for the fix`.
- **Appearance** (`desktop.appearance`): `desktop pw set-color-scheme dark`, `desktop pw screenshot --filename=desktop-dark.png` (Mocha: background `#1e1e2e`), then `desktop pw set-color-scheme light` (Latte: `#eff1f5`).
- **No profile** (`desktop.onboarding`): `config clear`, `desktop pw reload`, `desktop pw snapshot`. Expect `heading "Set up a profile"`, `code: moonlink setup`, `button "Check again"`, and no tree. Put the config back by copying `config.yaml` from the evidence dir to the path `config clear` printed, then click `Check again` (`desktop pw click <ref>`): the sidebar returns.
- **gh missing** (`desktop.onboarding`): `desktop stop`, then `MOONLINK_VERIFY_DESKTOP_GH=/nonexistent/gh scripts/moonlink-verify desktop start`, `desktop open`, `desktop pw snapshot`. Expect `heading "Install the GitHub CLI"`. `desktop stop` afterwards.
- **Finder environment** (`desktop.gh-resolution`): `desktop stop`, `desktop start --finder`, `desktop open`, `desktop pw snapshot`. Expect the sidebar (not `Install the GitHub CLI`): the app found gh with `PATH=/usr/bin:/bin:/usr/sbin:/sbin` and no `MOONLINK_GH`. `desktop.gh` gets no lines from this server, because the shim is bypassed.
- **Native window** (`desktop.window`): `desktop window`, wait a few seconds, `desktop screenshot desktop-window`. Expect `desktop-window.png` with the sidebar. Without Screen Recording permission it fails with `could not create image from window`: report the window as unreachable with that error (the window id it found proves the window is on screen), never substitute the browser screenshot.
- `desktop stop` at the end; `cleanup` also closes the browser session and the tmux server.

## Gotchas

- The Issues tab reads the snapshot the sidebar's refresh left, without a GitHub call of its own: a project whose refresh fails keeps its last board (from the cache at `home/Library/Caches/moonlink/snapshot.json`), so its issues still list under the error; a project never read lists `MoonLink could not load the issues: project <ref> has not been read yet`.

- The page in a plain browser at the Vite dev server (`npm run dev`) cannot call Go (`404 /wails/runtime`): drive the server-mode build that `desktop start` runs. Its console always shows Wails' `Browser Environment Detected` warning; that is expected.
- `desktop build` builds the frontend in the checkout (`desktop/frontend/dist`); rebuild after every frontend or Go change, then `desktop stop` and `desktop start`, because the binaries embed it.
- Every `desktop start` without `--finder` passes the run's gh shim through `MOONLINK_GH`; without it the app would resolve the real gh from the login shell and nothing would be logged.
- playwright-cli writes `.playwright-cli/` (snapshots, console logs) into its working directory; `desktop pw` runs it from the evidence dir, so call it only through the helper.
