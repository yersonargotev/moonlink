# Pinned repositories

`moonlink repo pin <owner>/<repo>`, `repo unpin`, and `repo list` manage the repositories the user pins to the sidebar, kept in the `pinned_repos` list of the config. A pinned repository is read as the profile whose organizations or user include its owner; for a repository no profile covers, `repo pin` fails and asks for `--profile <name>`, and the config keeps that profile for it. The commands only edit the config: they make no GitHub request, and the file keeps its comments and other keys. In the TUI, the sidebar ends with a `Repositories` section of the pinned repositories under owner headings; selecting one lists its open issues and pull requests (the 100 most recently updated of each kind, in a project or not) in Issues and PRs, read as its profile, cached, and refreshed like a pinned project. Today does not change.

## Sub-features

- `repos.pin`: `repo pin` adds `{owner, name}` to `pinned_repos` and prints `Pinned <owner>/<repo> (profile <name>)`; pinning it again (in any letter case) prints `<owner>/<repo> is already pinned` and leaves the file unchanged.
- `repos.profile`: a repository no profile covers fails with `no profile includes "<owner>"` naming `--profile`; with `--profile <name>` it pins and saves `profile: <name>`. A `--profile` that names no profile, or another profile than the one that covers the owner, fails and changes nothing.
- `repos.unpin`: `repo unpin` removes it and prints `Unpinned <owner>/<repo>`; one that is not pinned prints `<owner>/<repo> is not pinned`.
- `repos.list`: `repo list` prints `REPOSITORY` and `PROFILE` columns, or `No pinned repositories; pin one with \`moonlink repo pin <owner>/<repo>\``; `--json` prints an array of `repo`, `owner`, `name`, `profile`, `host`, and `url` (`[]` when none).
- `repos.config`: a config with `pinned_repos` loads (`doctor` and every other command still run); an entry without `name`, with an unknown key, or with a `profile` that names no profile fails to load.
- `repos.comments`: the writes keep the config's comments, as `project pin` does.
- `repos.sidebar`: after the pinned projects, a blank line, `Repositories`, then each owner heading and its pinned repositories named without the owner, in config order within an owner. On one, the footer reads `enter select repo`, `→ list`, and `y copy repo link`, without `L` or `n`; `y` copies `https://<host>/<owner>/<repo>`.
- `repos.list-items`: `enter` (or `l`) on a pinned repository lists its open issues in Issues and its open pull requests in PRs under `Issues · <owner>/<repo>`, closed ones left out, in the scope `m` switches (`[mine n/N]`, `[all N/N]`). `n` and `L` there say `Select a project first`.
- `repos.status`: an item that is also in a pinned project shows its Status in the list and the detail (`Project    <owner>/<number> <title>`), and `s` is offered; any other shows `not in project`, `Project    —`, and no `s`.
- `repos.cut`: when a kind has more than 100 open items, its heading adds ` · 100 of <total>` (`1.2k` from 1,000 on); otherwise nothing.
- `repos.cache`: the repository's items are in the snapshot cache (`repos` in `snapshot.json`), so the next launch lists them before its refresh ends; a repository that fails to load keeps its cached items and the status line names the error.
- `repos.today`: pinning a repository leaves Today as it was.

## How to get to it (user POV)

- Run `moonlink repo pin <owner>/<repo>` (and `--profile <name>`), `moonlink repo unpin <owner>/<repo>`, or `moonlink repo list [--json]` in a terminal.
- `moonlink repo --help` lists the three; `moonlink skill show` describes them under Reads and Writes.
- Edit `pinned_repos` in `config.yaml` by hand.
- In the TUI, move the sidebar cursor to a repository under `Repositories` and press `enter` or `l`, or click it.

## Driving it with moonlink-verify

Preconditions:

- Baseline preconditions hold. Pick `<repo>`, a repository of the sandbox project's owner (for example `yersonargotev/dots`), and `<outside>`, a public repository whose owner is in no profile of the run (for example `golang/go`).

- **Empty.** `scripts/moonlink-verify cli repos-empty -- repo list` prints `No pinned repositories; pin one with \`moonlink repo pin <owner>/<repo>\``; `cli repos-empty-json -- repo list --json` prints `[]`.
- **Pin** (`repos.pin`, `repos.comments`). `cli repos-pin -- repo pin <repo>` prints `Pinned <repo> (profile sandbox)` and `repos-pin.gh` is empty (no GitHub request). `config show repos-config-pinned`: the first line is still `# moonlink-verify run <id> (disposable)`, `profiles` and `pinned` are as before, and the file ends with `pinned_repos:` and the `owner`/`name` of `<repo>`, with no `profile`.
- **Again.** `cli repos-pin-again -- repo pin <REPO in upper case>` prints `<repo> is already pinned`; `config show repos-config-again` is identical to `repos-config-pinned.yaml` (`cmp`).
- **Outside a profile** (`repos.profile`). `cli repos-outside -- repo pin <outside>` exits `1` with `no profile includes "<owner>"` and `--profile` on stderr. `cli repos-outside-bad -- repo pin <outside> --profile nobody` exits `1` with `no profile named "nobody"`. `cli repos-covered-other -- repo pin <repo> --profile nobody` exits `1` too. Then `cli repos-outside-pin -- repo pin <outside> --profile sandbox` prints `Pinned <outside> (profile sandbox)`, and `config show repos-config-outside` has `profile: sandbox` under `<outside>` only.
- **List** (`repos.list`). `cli repos-list -- repo list` prints both under `REPOSITORY  PROFILE`, each with `sandbox`. `cli repos-list-json -- repo list --json` has `<repo>` and `<outside>` with `"profile": "sandbox"`, `"host": "github.com"`, and `"url": "https://github.com/<owner>/<name>"`.
- **Still loads** (`repos.config`). With both pinned, `cli repos-doctor -- doctor --json` prints the same checks as without them (exit code `1` in the disposable HOME, see [doctor.md](./doctor.md)), and `cli repos-projects -- project list` exits `0`.
- **Unpin** (`repos.unpin`). `cli repos-unpin -- repo unpin <repo>` prints `Unpinned <repo>`; `cli repos-unpin-again -- repo unpin <repo>` prints `<repo> is not pinned`; `cli repos-unpin-outside -- repo unpin <outside>` prints `Unpinned <outside>`, and `config show repos-config-unpinned` keeps the comment and `pinned`, with `pinned_repos: []`.
- **TUI sidebar and lists** (`repos.sidebar`, `repos.list-items`, `repos.status`). Pin `<repo>` (a repository with items in the sandbox project, such as `yersonargotev/dots`) and `<outside>` as above. `tui start`, `tui wait 'Updated [0-9]{2}:[0-9]{2}' 45`, `tui capture repos-tui-sidebar`: `Repositories` follows the projects, with each owner heading and the repository names. Press `j` until the cursor (`›`) is on `<repo>`'s line; `tui capture repos-tui-cursor` shows the footer `enter select repo` and `y copy repo link`. `tui keys Enter`, `tui wait 'Issues · <repo>' 30`, `tui capture repos-tui-mine`; `tui keys m`, `tui wait '\[all ' 10`, `tui capture repos-tui-all`: the counts match `gh issue list -R <repo> --state open --limit 100 --json number` (`[all N/N]` with N at most 100). Move to an item the sandbox project has (`j`) and capture `repos-tui-in-project`: its Status and `Project    <project ref>`, and `s status` in the footer; one outside it shows `not in project` and `Project    —` (`repos-tui-not-in-project`). `tui keys 2`, `tui wait 'PRs · <repo>' 10`, `tui capture repos-tui-prs`.
- **Cut notice** (`repos.cut`). Select `<outside>` (`golang/go` has thousands of open issues and hundreds of open pull requests): from the list, click its sidebar line with `tui click 6 <row>` (the row of its line in a capture), since `Left` on a parent issue folds it instead of leaving the list. `tui wait 'Issues · <outside> · 100 of [0-9.]+k' 60`, `tui capture repos-tui-cut`, then `tui keys 2` and `tui capture repos-tui-cut-prs` (`PRs · <outside> · 100 of <n>`). Compare the totals with `gh api graphql -f query='{repository(owner:"<owner>",name:"<name>"){issues(states:OPEN){totalCount} pullRequests(states:OPEN){totalCount}}}'` (`9262` reads `9.2k`).
- **Cache** (`repos.cache`). `tui keys q`, `tui stop`, then `tui start --ssh` and at once `tui keys j … Enter` onto `<repo>` and `tui capture repos-tui-cached`: its items are listed while the status line still says `Refreshing`. Then, after `Updated`, `tui keys Left y` on its sidebar line: `Sent https://github.com/<repo> to the terminal clipboard`, and `tui clipboard` prints that URL (`repos.sidebar`). `tui keys Enter n` says `Select a project first`.
- **Today** (`repos.today`). `cli repos-today -- today --all --json` before pinning and after pinning are identical (`cmp` the two `.stdout` files), and the TUI's Today tab (`3`) shows no item only the pinned repository has.

## Gotchas

- `config noscope` appends project pins to the end of the file, assuming `pinned:` is last; after a `repo pin` they would land in `pinned_repos` and the config would not load. Run it before these recipes, or in another run.
- The writes touch only the run's config, so nothing on GitHub needs restoring; `repos-pin.gh` proves no request was made.
- `repo pin` does not check that the repository exists on GitHub; a missing one shows its load error in the TUI's list and status line.
- Each pinned repository costs one GraphQL request per refresh (100 issues and 100 pull requests with their fields); `golang/go` is large but public, and reading it is safe.
- `tui start` refuses while the previous TUI's pane is still there (even after `q`); run `tui stop` first.
- The first refresh after pinning loads the repository; select it after `Updated hh:mm` appears, or the list says `Loading`.
