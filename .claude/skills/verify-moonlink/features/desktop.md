# Desktop app

The macOS desktop app (`cmd/moonlink-desktop`, a Wails window over `internal/desktop` and the React frontend in `desktop/frontend`) opens a window with a translucent sidebar Pane that lists the pinned projects under their owners, each read as the profile that owns the owner, with that profile's name, and the reason a project could not be read. The first project is selected and its title heads the list Pane. Colors are the TUI theme's semantic tokens: Catppuccin Latte in the system's light appearance and Mocha, the TUI's, in the dark one. Opened from Finder, with a minimal PATH, it finds gh in the login shell's PATH, then in Homebrew. Without gh, a gh login, or a profile, it shows an onboarding screen that points to `moonlink setup` instead. It opens where the user left it: the selected project, the Tab, the sidebar width, and the window frame are remembered in `~/Library/Application Support/MoonLink/desktop-state.json` (the same directory as the CLI's `config.yaml` on a case-insensitive volume; the app never writes `config.yaml`, so pins made with the CLI show up in the app). It logs to `~/Library/Logs/MoonLink/moonlink.log`, and Help → Copy Diagnostics puts the `moonlink doctor` report on the clipboard. It sends nothing anywhere but GitHub: no telemetry, no crash reporting.

## Sub-features

- `desktop.sidebar`: pinned projects grouped by owner, each with its owning profile's name; the first one selected (`aria-selected`) and its title as the list heading; a click selects another.
- `desktop.project-error`: a project that cannot be read keeps its pinned title and shows the error under it (for example a token without the `project` scope).
- `desktop.no-pins`: with no pinned projects, the list says so and shows `moonlink project pin <owner>/<number>`.
- `desktop.onboarding`: `Install the GitHub CLI` (gh not found or not running), `Log in to GitHub` (gh has no account), `Set up a profile` (no config, or no profile in it), each with `moonlink setup`, a Details fold with what MoonLink found, and `Check again`.
- `desktop.gh-resolution`: started with Finder's empty environment and minimal PATH, the app still finds gh (login shell PATH, then `/opt/homebrew/bin/gh`, `/usr/local/bin/gh`). `MOONLINK_GH` overrides it; the helper uses that for its gh shim.
- `desktop.appearance`: light and dark appearances from the theme tokens; system font; sidebar without a background of its own, so the window's vibrancy shows.
- `desktop.window`: the native window (1100x720, hidden inset title bar, translucent backdrop).
- `desktop.state`: the selected project and the sidebar width (drag its right edge, or focus the `separator "Resize the sidebar"` and press the arrow keys, Home, or End; 180 to 480 px) come back after a relaunch; a remembered project that is no longer pinned falls back to the first one. The Tab is stored too, for the Tabs to use.
- `desktop.window-frame`: the native window reopens at the position and size it had when it last moved or resized.
- `desktop.diagnostics`: Help → Copy Diagnostics copies exactly what `moonlink doctor` prints (or its `Error:` line without a config) and confirms with a `Diagnostics copied` sheet.
- `desktop.logs`: `~/Library/Logs/MoonLink/moonlink.log` gets a line per launch (version, resolved gh), each pinned project that could not be read, onboarding reasons, and diagnostics copies; Wails' own messages only from warnings up. It moves to `moonlink.log.1` past 5 MB.

## How to get to it (user POV)

- Open the app (in development: `go build -tags production ./cmd/moonlink-desktop` after `npm run build` in `desktop/frontend`, then run the binary). It loads the sidebar at once.
- Click a project in the sidebar.
- On the onboarding screen, run `moonlink setup` in a terminal, then click `Check again`.
- Switch macOS between light and dark (System Settings > Appearance).
- Select a project, drag the sidebar's edge, move or resize the window, quit, and open the app again.
- Help → Copy Diagnostics, then paste.
- Open `~/Library/Logs/MoonLink/moonlink.log` (Console.app shows it too).

## Driving it with moonlink-verify

Preconditions: macOS; the baseline in [README.md](./README.md), including a `doctor` with only `ok` lines (without the `project` scope, only `desktop.project-error` and the onboarding recipes are reachable); `npm`, `playwright-cli`, and the Xcode command line tools; `scripts/moonlink-verify desktop build` ran in this run.

- **Sidebar** (`desktop.sidebar`): `scripts/moonlink-verify desktop start`, `desktop open`, `desktop pw snapshot`. Expect `tree "Pinned projects"` > `treeitem "<owner>"` > `treeitem "<project title> sandbox …" [selected]` and `heading "<project title>" [level=1]` with `<owner>/<n> · read as sandbox`. `desktop pw screenshot --filename=desktop-sidebar.png`. `desktop.gh` lists `--version`, `auth status --json hosts`, and `auth token -u $MOONLINK_VERIFY_USER --hostname <host>`: the profile's own token, never `auth switch`.
- **Project error** (`desktop.project-error`): with a token that lacks the `project` scope (or `config noscope <user>`, then `desktop pw reload`), the project's treeitem ends with `profile <name>: token lacks the read:project scope; run "moonlink doctor" for the fix`.
- **Appearance** (`desktop.appearance`): `desktop pw set-color-scheme dark`, `desktop pw screenshot --filename=desktop-dark.png` (Mocha: background `#1e1e2e`), then `desktop pw set-color-scheme light` (Latte: `#eff1f5`).
- **No profile** (`desktop.onboarding`): `config clear`, `desktop pw reload`, `desktop pw snapshot`. Expect `heading "Set up a profile"`, `code: moonlink setup`, `button "Check again"`, and no tree. Put the config back by copying `config.yaml` from the evidence dir to the path `config clear` printed, then click `Check again` (`desktop pw click <ref>`): the sidebar returns.
- **gh missing** (`desktop.onboarding`): `desktop stop`, then `MOONLINK_VERIFY_DESKTOP_GH=/nonexistent/gh scripts/moonlink-verify desktop start`, `desktop open`, `desktop pw snapshot`. Expect `heading "Install the GitHub CLI"`. `desktop stop` afterwards.
- **Finder environment** (`desktop.gh-resolution`): `desktop stop`, `desktop start --finder`, `desktop open`, `desktop pw snapshot`. Expect the sidebar (not `Install the GitHub CLI`): the app found gh with `PATH=/usr/bin:/bin:/usr/sbin:/sbin` and no `MOONLINK_GH`. `desktop.gh` gets no lines from this server, because the shim is bypassed.
- **Native window** (`desktop.window`): `desktop window`, wait a few seconds, `desktop screenshot desktop-window`. Expect `desktop-window.png` with the sidebar. Without Screen Recording permission it fails with `could not create image from window`: report the window as unreachable with that error (the window id it found proves the window is on screen), never substitute the browser screenshot.
- **Remembered state** (`desktop.state`): needs two pins; without the `project` scope, add a second `pinned:` entry to the run's `config.yaml` by hand (the CLI's `project pin` reads the project first), so the app shows it: that is also the "pinned outside the app appears in it" check. `desktop pw snapshot` shows the first project `[selected]` and `separator "Resize the sidebar"`. `desktop state` says there is no state yet on a first launch. Click the second project, then `desktop pw click <separator ref>`, `desktop pw press ArrowRight` twice (272), and drag with `desktop pw mousemove 275 300`, `mousedown`, `mousemove 315 300`, `mouseup` (312). `desktop state` shows `"project": "<owner>/<n>"` and `"panes": {"sidebar": 312}`. `desktop stop`, `desktop start`, `desktop open`: the second project is `[selected]` and heads the list, and `desktop pw eval "getComputedStyle(document.querySelector('nav')).width"` is `312px`. The run's `config.yaml` is unchanged (`diff` it with the evidence copy).
- **Window frame** (`desktop.window-frame`, needs Accessibility for System Events): `desktop window`, `desktop frame` (first launch: 1099x719, centered; Wails makes windows one point smaller than asked), `desktop set-frame 300 120 1000 650`, wait a second, `desktop state` shows `"window": {"x": 300, "y": 120, "width": 1000, "height": 650}`. Quit (`tmux -L moonlink-verify-$MOONLINK_VERIFY_RUN_ID kill-session -t window`), `desktop window` again: `desktop frame` prints `300 120 1000 650`.
- **Copy Diagnostics** (`desktop.diagnostics`, needs Accessibility): this overwrites the Mac's real clipboard, so save it first (`pbpaste > <somewhere>`) and put it back after. With `desktop window` running: `desktop menu Help "Copy Diagnostics"`, `desktop sheet OK` (prints `Diagnostics copied, The moonlink doctor report is on the clipboard…` and dismisses it), `desktop clipboard desktop-diagnostics`, then `cli doctor -- doctor` and `diff evidence/doctor.stdout evidence/desktop-diagnostics.txt`: no difference.
- **Logs** (`desktop.logs`): `desktop log` copies the log to `desktop-app.log`. Expect `msg=starting version=…`, `msg="gh resolved" path=…/gh-shim/gh`, `msg="pinned project not read" project=<owner>/<n>` for an unreadable pin, and `msg="diagnostics copied"`; no `[AssetFileServerFS]` lines.
- **No telemetry** (`desktop.logs`): with `desktop window` running, `lsof -nP -a -i -p <window pid>` (`tmux -L moonlink-verify-$MOONLINK_VERIFY_RUN_ID display-message -p -t window '#{pane_pid}'`) lists only connections to GitHub (`140.82.112.0/20`, port 443).
- `desktop stop` at the end; `cleanup` also closes the browser session and the tmux server.

## Gotchas

- The page in a plain browser at the Vite dev server (`npm run dev`) cannot call Go (`404 /wails/runtime`): drive the server-mode build that `desktop start` runs. Its console always shows Wails' `Browser Environment Detected` warning; that is expected.
- `desktop build` builds the frontend in the checkout (`desktop/frontend/dist`); rebuild after every frontend or Go change, then `desktop stop` and `desktop start`, because the binaries embed it.
- Every `desktop start` without `--finder` passes the run's gh shim through `MOONLINK_GH`; without it the app would resolve the real gh from the login shell and nothing would be logged.
- `desktop set-frame`, `desktop menu`, and `desktop sheet` drive System Events, which needs Accessibility permission for the terminal; without it they fail with System Events' error. `desktop frame` needs no permission.
- The window saves its frame 300 ms after it stops moving or resizing, and when it closes: read `desktop state` after a short wait.
- playwright-cli writes `.playwright-cli/` (snapshots, console logs) into its working directory; `desktop pw` runs it from the evidence dir, so call it only through the helper.
