# Desktop app

The macOS desktop app (`cmd/moonlink-desktop`, a Wails window over `internal/desktop` and the React frontend in `desktop/frontend`) opens a window with a translucent sidebar Pane that lists the pinned projects under their owners, each read as the profile that owns the owner, with that profile's name, and the reason a project could not be read. The first project is selected and its title heads the list Pane. Colors are the TUI theme's semantic tokens: Catppuccin Latte in the system's light appearance and Mocha, the TUI's, in the dark one. Opened from Finder, with a minimal PATH, it finds gh in the login shell's PATH, then in Homebrew. Without gh, a gh login, or a profile, it shows an onboarding screen that points to `moonlink setup` instead.

## Sub-features

- `desktop.sidebar`: pinned projects grouped by owner, each with its owning profile's name; the first one selected (`aria-selected`) and its title as the list heading; a click selects another.
- `desktop.project-error`: a project that cannot be read keeps its pinned title and shows the error under it (for example a token without the `project` scope).
- `desktop.no-pins`: with no pinned projects, the list says so and shows `moonlink project pin <owner>/<number>`.
- `desktop.onboarding`: `Install the GitHub CLI` (gh not found or not running), `Log in to GitHub` (gh has no account), `Set up a profile` (no config, or no profile in it), each with `moonlink setup`, a Details fold with what MoonLink found, and `Check again`.
- `desktop.gh-resolution`: started with Finder's empty environment and minimal PATH, the app still finds gh (login shell PATH, then `/opt/homebrew/bin/gh`, `/usr/local/bin/gh`). `MOONLINK_GH` overrides it; the helper uses that for its gh shim.
- `desktop.appearance`: light and dark appearances from the theme tokens; system font; sidebar without a background of its own, so the window's vibrancy shows.
- `desktop.window`: the native window (1100x720, hidden inset title bar, translucent backdrop).

## How to get to it (user POV)

- Open the app (in development: `go build -tags production ./cmd/moonlink-desktop` after `npm run build` in `desktop/frontend`, then run the binary). It loads the sidebar at once.
- Click a project in the sidebar.
- On the onboarding screen, run `moonlink setup` in a terminal, then click `Check again`.
- Switch macOS between light and dark (System Settings > Appearance).

## Driving it with moonlink-verify

Preconditions: macOS; the baseline in [README.md](./README.md), including a `doctor` with only `ok` lines (without the `project` scope, only `desktop.project-error` and the onboarding recipes are reachable); `npm`, `playwright-cli`, and the Xcode command line tools; `scripts/moonlink-verify desktop build` ran in this run.

- **Sidebar** (`desktop.sidebar`): `scripts/moonlink-verify desktop start`, `desktop open`, `desktop pw snapshot`. Expect `tree "Pinned projects"` > `treeitem "<owner>"` > `treeitem "<project title> sandbox …" [selected]` and `heading "<project title>" [level=1]` with `<owner>/<n> · read as sandbox`. `desktop pw screenshot --filename=desktop-sidebar.png`. `desktop.gh` lists `--version`, `auth status --json hosts`, and `auth token -u $MOONLINK_VERIFY_USER --hostname <host>`: the profile's own token, never `auth switch`.
- **Project error** (`desktop.project-error`): with a token that lacks the `project` scope (or `config noscope <user>`, then `desktop pw reload`), the project's treeitem ends with `profile <name>: token lacks the read:project scope; run "moonlink doctor" for the fix`.
- **Appearance** (`desktop.appearance`): `desktop pw set-color-scheme dark`, `desktop pw screenshot --filename=desktop-dark.png` (Mocha: background `#1e1e2e`), then `desktop pw set-color-scheme light` (Latte: `#eff1f5`).
- **No profile** (`desktop.onboarding`): `config clear`, `desktop pw reload`, `desktop pw snapshot`. Expect `heading "Set up a profile"`, `code: moonlink setup`, `button "Check again"`, and no tree. Put the config back by copying `config.yaml` from the evidence dir to the path `config clear` printed, then click `Check again` (`desktop pw click <ref>`): the sidebar returns.
- **gh missing** (`desktop.onboarding`): `desktop stop`, then `MOONLINK_VERIFY_DESKTOP_GH=/nonexistent/gh scripts/moonlink-verify desktop start`, `desktop open`, `desktop pw snapshot`. Expect `heading "Install the GitHub CLI"`. `desktop stop` afterwards.
- **Finder environment** (`desktop.gh-resolution`): `desktop stop`, `desktop start --finder`, `desktop open`, `desktop pw snapshot`. Expect the sidebar (not `Install the GitHub CLI`): the app found gh with `PATH=/usr/bin:/bin:/usr/sbin:/sbin` and no `MOONLINK_GH`. `desktop.gh` gets no lines from this server, because the shim is bypassed.
- **Native window** (`desktop.window`): `desktop window`, wait a few seconds, `desktop screenshot desktop-window`. Expect `desktop-window.png` with the sidebar. Without Screen Recording permission it fails with `could not create image from window`: report the window as unreachable with that error (the window id it found proves the window is on screen), never substitute the browser screenshot.
- `desktop stop` at the end; `cleanup` also closes the browser session and the tmux server.

## Gotchas

- The page in a plain browser at the Vite dev server (`npm run dev`) cannot call Go (`404 /wails/runtime`): drive the server-mode build that `desktop start` runs. Its console always shows Wails' `Browser Environment Detected` warning; that is expected.
- `desktop build` builds the frontend in the checkout (`desktop/frontend/dist`); rebuild after every frontend or Go change, then `desktop stop` and `desktop start`, because the binaries embed it.
- Every `desktop start` without `--finder` passes the run's gh shim through `MOONLINK_GH`; without it the app would resolve the real gh from the login shell and nothing would be logged.
- playwright-cli writes `.playwright-cli/` (snapshots, console logs) into its working directory; `desktop pw` runs it from the evidence dir, so call it only through the helper.
