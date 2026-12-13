---
name: verify-moonlink
description: "Build MoonLink and drive the real binary against a real GitHub sandbox project: CLI --json commands, the TUI in a private tmux server, the desktop app through playwright-cli and its native window, and a project Status round-trip, with an isolated HOME and captured evidence. Use to prove a MoonLink CLI, TUI, or desktop app change works end to end, not just in tests."
---

# Verify MoonLink

MoonLink is a Go CLI and Bubble Tea TUI (`moonlink`), and a Wails desktop app (`moonlink-desktop`, macOS), over GitHub Projects (v2). The tests use fakes and never touch the network. This skill proves the real binary against a real GitHub sandbox: build it, give it a disposable HOME and config that pin one sandbox project, run CLI commands, drive the TUI in tmux, and capture evidence.

Everything goes through one helper, `scripts/moonlink-verify` (paths below are relative to this skill directory). Run `scripts/moonlink-verify help` for its usage.

## Prerequisites

The sandbox belongs to whoever runs the skill. Nothing here is tied to one user or organization. Before you start, check these four things:

- `go`, `gh`, and `tmux` are on `PATH`, plus `apm` for the [packages](features/packages.md) recipes. The [desktop app](features/desktop.md) recipes run on macOS only and also need `npm` (Node 24), `playwright-cli`, and the Xcode command line tools (cgo); `desktop screenshot` needs Screen Recording permission, and `desktop set-frame`, `click`, `menu`, `key`, `type`, `ax`, and `sheet` need Accessibility permission, for the terminal that runs the helper.
- `gh auth status` lists the sandbox login on the host. MoonLink needs the `repo`, `read:org`, and `project` scopes to read and change Projects. Do not run `gh auth switch`, `gh auth login`, or `gh auth refresh` for verification. MoonLink reads each profile's token with `gh auth token -u <user>`, so the active account does not matter.
- A sandbox Project (v2) exists. It is owned by that login or one of its organizations, has a `Status` single-select field, and holds at least one issue you may change and then restore.
- These environment variables are exported:

| Variable | Meaning | Example |
| --- | --- | --- |
| `MOONLINK_VERIFY_USER` | gh login that can read and write the sandbox | `octocat` |
| `MOONLINK_VERIFY_PROJECT` | sandbox project as `<owner>/<number>` | `octocat/2` |
| `MOONLINK_VERIFY_HOST` | optional, defaults to `github.com` | |
| `MOONLINK_VERIFY_ITEM` | issue the Status journeys may change, as `<owner>/<repo>#<n>` | `octocat/sandbox#3` |
| `MOONLINK_VERIFY_STATUS` | a Status option to set temporarily, different from the item's current one; avoid `Done` if project workflows close issues | `In Progress` |
| `MOONLINK_VERIFY_PR` | only for the pull request assign, unassign, and comment recipes: a pull request the sandbox user may assign and comment on, then undo, as `<owner>/<repo>#<n>`; in a repository the profile reaches, in the project or not | `octocat/sandbox#4` |
| `MOONLINK_VERIFY_PACKAGE` | only for the packages recipes: a private APM package as `<owner>/<repo>`, owned by the sandbox user or the project's owner | `octocat/verify-package` |
| `MOONLINK_VERIFY_OTHER_USER` | only for the [moonlink gh](features/gh.md) recipes: another gh login on the host, not the active one, that can read `MOONLINK_VERIFY_OTHER_REPO` | `octocat-work` |
| `MOONLINK_VERIFY_OTHER_REPO` | only for the moonlink gh recipes: a repository `MOONLINK_VERIFY_OTHER_USER` can read and the active account cannot, as `<owner>/<repo>`; optionally `MOONLINK_VERIFY_OTHER_ALIAS`, an SSH host alias in your `~/.ssh/config` for that login | `acme/web` |
| `MOONLINK_VERIFY_COLLAB_REPO` | only for the collaborator-owner and pinned-repository recipes of moonlink gh: a repository `MOONLINK_VERIFY_OTHER_USER` reaches only as an outside collaborator (its owner is not in that login's `gh api user/orgs`) and the active account cannot read, as `<owner>/<repo>` | `partner/storefront` |
| `MOONLINK_VERIFY_NOSCOPE_USER` | only for the missing-scope recipes: another gh login on the host whose token lacks the `project` scope (`gh auth status` lists each login's scopes) | `octocat-bot` |
| `MOONLINK_VERIFY_ROOT` | optional state root, defaults to `$TMPDIR/moonlink-verify` | |
| `MOONLINK_VERIFY_CLAUDE_CONFIG_DIR` | optional directory, relative to the disposable HOME, passed as `CLAUDE_CONFIG_DIR`; unset by default | `.claude-custom` |

If any of these is missing, ask the user for it. Do not guess a project; a mutation lands in whatever you name.

Safety rules:

- The journeys make two live mutations, both on `MOONLINK_VERIFY_ITEM` in `MOONLINK_VERIFY_PROJECT`, and restore both: a Status change, and (in the TUI spinner recipe, only when the item has no assignee) assigning `MOONLINK_VERIFY_USER` with `a`, which is removed through gh afterwards. The [link](features/link.md) journeys also link and unlink repositories on `MOONLINK_VERIFY_PROJECT` and restore its original links. The [agent guide](features/agent-guide.md) omissions recipe adds a draft issue and a pull request to `MOONLINK_VERIFY_PROJECT` through gh, and removes both. The [today](features/today.md) unmapped-Status recipe adds a pull request the same way, clears its Status, and removes it. The [sub-issues](features/sub-issues.md) create recipe (only with `create` allowed) opens a temporary parent issue in `mi-wiki` through gh and two issues in the project through `issue create --parent`, then removes both from the project and closes all three; its attach recipe (only with `parent` allowed) opens the same kind of three temporary issues through gh, links them with `issue parent`, and undoes them the same way. The helper allows `issue parent` only when each side is an issue this run created (titled `verify <run id> …`), a pull request, or a reference that does not exist. The [desktop](features/desktop.md) pull request writes recipe adds `MOONLINK_VERIFY_PR` to the project with a Status, sets and restores it, assigns the sandbox user and comments on it and on a related pull request (undone through gh), sets and restores a sub-issue's Status, and removes the pull request from the project. The desktop link recipe (only with `link` allowed) links a repository of the owner to `MOONLINK_VERIFY_PROJECT` through the window and unlinks it, after `snapshot-links`, so `cleanup` restores the original links too. The desktop copy recipes overwrite the Mac's clipboard: save it with `pbpaste` first and put it back. The desktop writes recipe, and the desktop detail header recipe the same way, changes `MOONLINK_VERIFY_ITEM`'s Status and restores it through the app, and (with `assign`, `comment`, and `create` allowed) assigns the sandbox user and comments on it, undone through gh, and creates a temporary `verify <run id> …` issue in a project repository, which it removes from the project and closes through gh. The [checks](features/checks.md) fixture recipe creates three temporary branches in a project repository the sandbox user owns, opens two temporary pull requests from them through gh (one with a Conflict), adds a failing and an errored commit status to their temporary head commits, then closes both pull requests and deletes the three branches. The [status](features/status.md) pull request round-trip adds a pull request the same way as the today recipe, gives it a Status, changes and restores it, and removes it. `scripts/moonlink-verify cli` refuses `issue status` and `pr status` without `--project $MOONLINK_VERIFY_PROJECT`. It refuses `assign`, `comment`, and `create` unless the user has allowed them through `MOONLINK_VERIFY_ALLOW=assign,comment,create` (`assign` also allows `unassign`, its undo), and it allows `assign`, `unassign`, and `comment` (of `issue` and `pr`) only on `MOONLINK_VERIFY_ITEM` and `MOONLINK_VERIFY_PR`; the recipe undoes an assignment with `unassign` and a comment through gh ([features/assign-comment.md](features/assign-comment.md)). Two narrow exceptions are in their feature files: `issue create` without `--project` ([features/pinned-repos.md](features/pinned-repos.md)) and a `comment` with a blank `--body` ([features/assign-comment.md](features/assign-comment.md)). It refuses `project link` and `project unlink` unless `link` is in `MOONLINK_VERIFY_ALLOW` and the project is `MOONLINK_VERIFY_PROJECT`; the first one snapshots the linked repositories, and `cleanup` restores them. It always refuses `moonlink setup`, which edits `~/.ssh`, git, and gh config. It refuses `moonlink packages install` through plain `cli`, because that command writes into the current directory; `packages cli` runs it inside the run's own packages repository.
- Never run the binary without the helper: a bare `moonlink` reads the user's real config and cache.
- `moonlink skill setup` and `skill remove` write under HOME and `CLAUDE_CONFIG_DIR`. The helper never passes your own `CLAUDE_CONFIG_DIR` to the binary, so they stay inside the disposable HOME (see [features/skill-setup.md](features/skill-setup.md)).
- Leave `GH_CONFIG_DIR` and the user's dotfiles alone. The helper reads gh's config dir from your environment and passes it through unchanged.

## Launch

MoonLink has no server. A launch builds the binary once per run, then each drive starts its own process.

```sh
scripts/moonlink-verify setup          # prints: export MOONLINK_VERIFY_RUN_ID=<id>
export MOONLINK_VERIFY_RUN_ID=<id>     # every later command needs it
```

`setup` does the following:

- Builds `./cmd/moonlink` from this checkout into `$ROOT/runs/<id>/bin/moonlink`.
- Creates a disposable HOME at `$ROOT/runs/<id>/home`.
- Writes `config.yaml` there: one profile named `sandbox` (host, user, `organizations: [<project owner>]`) and one pin for the sandbox project, with its title read through gh.
- On macOS, links `home/Library/Keychains` to your real keychain directory so `gh auth token` resolves. Nothing is copied or changed.
- Writes the run's `env` file.

The config goes to `home/Library/Application Support/moonlink/` on macOS and to `home/.config/moonlink/` on Linux, because Go's `os.UserConfigDir` ignores XDG on macOS. The cache lives under the same disposable HOME.

Ready means `scripts/moonlink-verify doctor` prints only `ok` lines. Two runs can run side by side, because each run has its own HOME, binary, and tmux socket.

## Doctor

```sh
scripts/moonlink-verify doctor
```

This check is read-only. It confirms these six things, in order:

1. The binary runs and reports the repo revision it was built from.
2. HOME is the disposable one.
3. The config exists.
4. gh returns a working token for the sandbox user. The active account is never touched.
5. The sandbox project is readable.
6. `moonlink project list` loads with the run's config.

Run it first, and again whenever anything looks off. Any `FAIL` means the run is not worth driving.

`moonlink doctor`, the product's own command, is a feature under test, not this check. In a disposable HOME it reports missing SSH keys and git setup by design (see [features/doctor.md](features/doctor.md)).

## Drive

CLI:

```sh
scripts/moonlink-verify cli <label> -- <moonlink args...>
# e.g. scripts/moonlink-verify cli today-json -- today --all --json
```

Each call records `<label>.cmd`, `.stdout`, `.stderr`, and `.exit` in the evidence dir. It also echoes stdout and stderr, and exits with MoonLink's exit code. stdin is `/dev/null`.

Each call also records `<label>.gh`: the arguments of every gh command the binary ran, one per line (for example `auth token -u octocat --hostname github.com`), through a logging wrapper placed first on `PATH`. To see the binary's GitHub requests, export `GH_DEBUG=api` for that one call: the requests and their GraphQL queries land in `<label>.stderr`, next to MoonLink's own stderr, with the token masked.

TUI, in a private tmux server (socket `moonlink-verify-<id>`, session `moonlink`, 120x40, `set-clipboard on`). `tui start --ssh` launches it with `SSH_CONNECTION` set, so copying takes the OSC 52 path. `tui start -- <moonlink args>` runs that command on the tmux terminal instead of the TUI, for output that differs on a terminal (`issue view`); the pane stays after it exits, so `tui wait` and `tui capture` still read it:

```sh
scripts/moonlink-verify tui start
scripts/moonlink-verify tui wait 'Updated [0-9]{2}:[0-9]{2}' 45   # first refresh finished
scripts/moonlink-verify tui keys l m                           # tmux key names: Enter Escape Left Right Tab BTab h j k l 1 2 3 s q
scripts/moonlink-verify tui click 40 4                         # left-click a cell (0-based col and row, as in a capture)
scripts/moonlink-verify tui wheel down 40 10                   # turn the wheel (up or down) over a cell
scripts/moonlink-verify tui capture <label> [--all]            # <label>.txt plain, <label>.ansi with colors; --all adds the scrollback
scripts/moonlink-verify tui clipboard                          # what the TUI last sent with OSC 52 (newest tmux buffer)
scripts/moonlink-verify tui stop
```

`tui click` and `tui wheel` type SGR mouse reports into the pane and log them to `tui-keys.log`.

`tui wait` polls the screen for an extended regex. It fails, and prints the screen, if the pattern never appears or the TUI exits. To watch the TUI live, run `tmux -L moonlink-verify-$MOONLINK_VERIFY_RUN_ID attach -t moonlink`.

Second views of GitHub state, read through gh as the sandbox user:

```sh
scripts/moonlink-verify gh-status "$MOONLINK_VERIFY_ITEM"   # prints the Status, logs to gh-status.log
scripts/moonlink-verify snapshot "$MOONLINK_VERIFY_ITEM"    # record the original Status before a TUI change
scripts/moonlink-verify gh-links                             # the project's linked repositories, logs to gh-links.log
scripts/moonlink-verify snapshot-links                       # record the linked repositories before a TUI change
```

`cli ... issue status` and `cli ... pr status` take the snapshot automatically.

`moonlink packages install` runs in a disposable repository inside the run dir, with bare `apm` as the control:

```sh
scripts/moonlink-verify packages init                                  # writes apm.yml declaring MOONLINK_VERIFY_PACKAGE, prints the directory
scripts/moonlink-verify packages cli <label> -- packages install       # moonlink, inside that directory
scripts/moonlink-verify packages apm <label> -- install                # bare apm there, without MoonLink's tokens
```

`scripts/moonlink-verify config show <label>` prints the run's config as the binary left it and copies it to `<label>.yaml` in the evidence dir, the second view of a config write such as `repo pin`.

To drive a first run, `scripts/moonlink-verify config clear` moves the run's config into the run dir, so `moonlink init` and the no-config paths can run. Only the disposable HOME changes.

MoonLink picks a profile by the item's owner, so a read-only command about an item outside the sandbox (`pr view <owner>/<repo>#<n>`) fails with `no profile includes "<owner>"`. `scripts/moonlink-verify config org <owner>` adds that owner to the run profile's `organizations` (and refreshes the evidence copy of the config). Use it only for reads, never to aim a mutation outside the sandbox.

`scripts/moonlink-verify config other <user> [<org>,<org>...]` adds a profile, `other`, for another gh login and the organizations it reaches, with no pins, so [moonlink gh](features/gh.md) can run as a profile that is not the sandbox's. `cli` allows `moonlink gh` only for reads (`api` without a method or fields, `repo view`, `pr list|view|diff|checks|status`, `issue list|view|status`, `search`), after a leading `--profile <name>` if any, so nothing is written as that login. `scripts/moonlink-verify config collaborator <owner>` then lists `<owner>` in that profile's `collaborator_owners`, for the collaborator-owner recipe of [moonlink gh](features/gh.md).

`scripts/moonlink-verify config noscope <user>` adds a second profile, `noscope`, for a gh login whose token lacks the `project` scope, and pins `<user>/1` and `<user>/2`. GitHub refuses a token without the scope before it looks the projects up, so they need not exist. It drives the missing-scope warning of [today](features/today.md) and [issue list](features/issue-list.md); every command it enables is a read.

`scripts/moonlink-verify config map '<Status>' <group>` writes a `status_mapping` for the sandbox project that maps one Status name to `in_progress`, `up_next`, or `done`, replacing any earlier one, and `config unmap` removes it. It drives the `Status not mapped` notice of [today](features/today.md) without changing any item on GitHub.

`scripts/moonlink-verify config twin` adds a second profile, `twin`, for the run's own user, so two profiles reach the sandbox project. It drives the per-profile copies of [issue list](features/issue-list.md) without `--project`; a command that names a project still runs as the first profile, `sandbox`.

The desktop app (macOS only) is driven through its server-mode build: the same Go service and frontend, served over HTTP on a free local port in the run's tmux server, with the run's HOME and the gh shim (gh calls land in `desktop.gh`), and driven with `playwright-cli` in a browser session named after the run. The native window runs from the same build with the same environment; capturing it needs Screen Recording permission. `MOONLINK_VERIFY_DESKTOP_OFFLINE=1` on `desktop start` or `desktop window` sends the app's GitHub requests to a closed local port, so it is offline:

```sh
scripts/moonlink-verify desktop build                 # npm run build in desktop/frontend, then both binaries and MoonLink.app into the run
scripts/moonlink-verify desktop start [--finder]      # server mode; --finder: Finder's empty environment and minimal PATH
scripts/moonlink-verify desktop open                  # opens the page in the run's playwright-cli session
scripts/moonlink-verify desktop pw snapshot           # any playwright-cli command, run from the evidence dir and logged
scripts/moonlink-verify desktop pw screenshot --filename=<label>.png
scripts/moonlink-verify desktop window                # the native window, from MoonLink.app, brought to the front
scripts/moonlink-verify desktop screenshot <label>    # the native window to <label>.png
scripts/moonlink-verify desktop state                 # the app's remembered state (desktop-state.json in the run's HOME)
scripts/moonlink-verify desktop log                   # the app's log, copied to evidence/desktop-app.log
scripts/moonlink-verify desktop frame                 # the native window's x y width height
scripts/moonlink-verify desktop set-frame <x> <y> <w> <h>   # move and resize it (System Events: needs Accessibility)
scripts/moonlink-verify desktop click <x> <y>         # click the native window at x y points from its top-left (needs Accessibility)
scripts/moonlink-verify desktop menu <menu> <item>    # click a menu bar item (needs Accessibility)
scripts/moonlink-verify desktop key <key> [cmd|shift|ctrl|opt]...   # one key into the native window (needs Accessibility)
scripts/moonlink-verify desktop type <text>           # text into the native window (needs Accessibility)
scripts/moonlink-verify desktop ax <label>            # the native window's accessibility tree (what VoiceOver reads) to <label>.txt
scripts/moonlink-verify desktop sheet [<button>]      # the window's sheet text; click a button
scripts/moonlink-verify desktop clipboard <label>     # the Mac clipboard to evidence/<label>.txt
scripts/moonlink-verify desktop token expired|valid   # gh auth token answers a token GitHub refuses (401), or the real one
scripts/moonlink-verify desktop stop
```

The recipes live in [features/README.md](features/README.md). Start there.

## Evidence

Evidence goes to `$ROOT/evidence/<id>/`, outside the run dir, so cleanup keeps it. Override the location with `MOONLINK_VERIFY_EVIDENCE` at setup. The evidence dir also holds:

- `config.yaml`, the config the run used.
- `tui-keys.log`, every key sent to the TUI.
- `gh-status.log`, the second-view reads.
- `original-statuses.tsv` and `restored-statuses.tsv`.
- `gh-links.log`, `original-links.txt`, and `restored-links.txt`, when a journey changes linked repositories.

Proof standards:

- Drive the real user path: the built binary, real flags, keys typed into the TUI. Never call internal functions or use the test fakes.
- Capture the action and the resulting state, for example the picker screen and then the list after the change, not only the final screen.
- Verify side effects on GitHub through a second view (`gh-status`), not only through MoonLink's own output.
- No mocks: this run exists to cover what the fakes cannot.
- Report the feature ID and entry point for every artifact. A path you could not reach is reported with the command you tried and the precondition it lacked. It is never reported as verified through some other path.

## Cleanup

```sh
scripts/moonlink-verify cleanup
```

`cleanup` does the following, in order:

1. Closes the run's playwright-cli session and kills the run's own tmux server (the TUI and the desktop app), and nothing else.
2. Restores every snapshotted Status through `moonlink issue status`, or `moonlink pr status` for a pull request item.
3. Verifies each restored Status through gh and prints `ok` or `FAIL` for each item.
4. Restores the snapshotted linked repositories through `moonlink project link`/`unlink`, and verifies them through gh.
5. Deletes `$ROOT/runs/<id>`, unless a restore failed.
6. Lists the evidence it kept.

Run it after every attempt, failed ones included. A `FAIL` line means an item's Status is still wrong, and the run dir is kept: fix it with `scripts/moonlink-verify cli fix -- issue status <item> <status> --project $MOONLINK_VERIFY_PROJECT` (`pr status` for a pull request), then rerun `cleanup`. An item that had no Status cannot be cleared through MoonLink; clear it in the project's web UI.

## Helpers

- `scripts/moonlink-verify` is a bash script that works with macOS bash 3.2. Run `scripts/moonlink-verify help` for its subcommands. It never kills processes by name and never writes outside `$ROOT` (plus the macOS keychain symlink inside the disposable HOME, and `desktop build`'s git-ignored `desktop/frontend/node_modules` and `dist` in the checkout, which the desktop binary embeds). Its subcommands are `setup`, `doctor`, `cli`, `gh-status`, `snapshot`, `gh-links`, `snapshot-links`, `tui start [--ssh]|keys|click|wheel|wait|capture [--all]|clipboard|token expired|valid|stop`, `packages init|cli|apm`, `desktop build|start [--finder]|open|pw|window|screenshot|state|log|frame|set-frame|click|menu|key|type|ax|sheet|clipboard|stop`, `config clear|show <label>|org <owner>|noscope <user>|other <user> [<orgs>]|collaborator <owner>|map <Status> <group>|unmap|twin`, and `cleanup`.

## Maintenance

Use `/maintain-verification-skill` to keep `features/` honest as MoonLink's CLI and TUI change.
