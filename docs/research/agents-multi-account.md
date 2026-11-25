# Running coding agents as the right GitHub account per repository

Research for letting coding agents (Claude Code, Codex CLI, GitHub Copilot CLI and others) create,
list, read and comment on pull requests and issues as the account that owns the repository they
run in, with several `gh` accounts logged in on `github.com`, without ever running
`gh auth switch`, while other agents in other repositories use another account at the same time.
Gathered 2026-11-25. Sources:

- **gh** `2.105.0` (2026-11-17), local `--help` output, cited as *gh help* (the same text is at
  https://cli.github.com/manual/).
- **cli/cli** source at tag `v2.105.0` (commit `e121949`), read from a local shallow clone. Cited as
  links of the form `https://github.com/cli/cli/blob/v2.105.0/<path>#L<line>`.
- **go-gh** `v2.17.0` (commit `6058590`), the version cli/cli pins in its `go.mod`. Cited as
  `https://github.com/cli/go-gh/blob/v2.17.0/<path>#L<line>`.
- **Claude Code docs** at https://code.claude.com/docs/en/, read 2026-11-25 (the `.md` form of each page).
- **Codex CLI** docs at https://developers.openai.com/codex/ and **openai/codex** source at commit
  `e8fb104` (`main`, 2026-11-25). Local binary: `codex-cli 0.170.0`.
- **GitHub Copilot CLI** docs at docs.github.com, and the local `copilot help environment` output of
  `GitHub Copilot CLI 1.0.81`. Cited as *copilot help*.
- **direnv** man pages and source at commit `3d0b4ae` (`master`). direnv is not installed on this
  machine; nothing here was verified by running it.
- **MoonLink** at commit `431b57d`. Paths are relative to the repo root.
- **Live checks** (read-only, no account switch): `GH_TOKEN=$(gh auth token -u <login> --hostname github.com) gh api ...`
  run for each logged-in account. Cited as *live*.
- Claims that could not be traced to a source are marked **UNCONFIRMED**.

Short links used below:

- `CCTOOLS` = https://code.claude.com/docs/en/tools-reference#what-persists-between-commands
- `CCENV` = https://code.claude.com/docs/en/settings-reference#env
- `CCHOOKS` = https://code.claude.com/docs/en/hooks
- `CODEXADV` = https://developers.openai.com/codex/config-advanced
- `COPAUTH` = https://docs.github.com/en/copilot/how-tos/copilot-cli/set-up-copilot-cli/authenticate-copilot-cli

## 0. The machine as found

Three accounts are logged in on `github.com` (*live*, `gh auth status --json hosts`):
`yargote355_exito` (active), `yargotev`, `yersonargotev`. The MoonLink config maps them as
`personal` = `yersonargotev` (`sparkydevs`), `ge-sites` = `yargotev` (`ge-sites`),
`exito` = `yargote355_exito` (`ti-grupoexito`).

The example work repository `/Users/argote/Documents/exito/faststore/exito.store` has
`origin git@exito.github.com:vtex-sites/exito.store.git`: an SSH host alias, and owner `vtex-sites`.
Read with each account's token, `repos/vtex-sites/exito.store` returns 404 for `yersonargotev`
and `yargote355_exito`, and `push=true` for `yargotev` (*live*). So for that repository the right
account is `yargotev`, which is **not** the active one, and `vtex-sites` is in **no** MoonLink
profile's `organizations` today. Anything that maps owner to profile through the MoonLink config
(§3, §4c) fails for this repository until `vtex-sites` is added to the `ge-sites` profile.

## A. Facts

### 1. gh

#### 1.1 Token precedence

For `github.com`, `*.ghe.com` and `github.localhost`, gh reads `GH_TOKEN`, then `GITHUB_TOKEN`, then
the stored credentials. For any other host (GHES) it reads `GH_ENTERPRISE_TOKEN`, then
`GITHUB_ENTERPRISE_TOKEN`. A variable "takes precedence over previously stored credentials"
(*gh help*: `gh help environment`). The code is
[pkg/auth/auth.go#L63-L84](https://github.com/cli/go-gh/blob/v2.17.0/pkg/auth/auth.go#L63) (`GH_TOKEN` at
[L69](https://github.com/cli/go-gh/blob/v2.17.0/pkg/auth/auth.go#L69), `GITHUB_TOKEN` at [L73](https://github.com/cli/go-gh/blob/v2.17.0/pkg/auth/auth.go#L73)), called
first by `AuthConfig.ActiveToken` ([internal/config/config.go#L316](https://github.com/cli/cli/blob/v2.105.0/internal/config/config.go#L316)).
Only when no variable is set does gh use the **active user** of the host
(`ActiveUser`, [config.go#L423](https://github.com/cli/cli/blob/v2.105.0/internal/config/config.go#L423), which reads `hosts.<host>.user`).

Every API request gets the token for **the request's host**, nothing else:
`AddAuthTokenHeaderWithRefresh` calls `cfg.ActiveTokenWithRefresh(host)`
([api/http_client.go#L206](https://github.com/cli/cli/blob/v2.105.0/api/http_client.go#L206); the older entry point
[#L186](https://github.com/cli/cli/blob/v2.105.0/api/http_client.go#L186) is the same with `ActiveToken(host)`).

Verified *live*: `GH_TOKEN=$(gh auth token -u yargotev --hostname github.com) gh api user --jq .login`
prints `yargotev`, and the same with `-u yersonargotev` prints `yersonargotev`, while
`yargote355_exito` stays active.

#### 1.2 `gh auth token -u`

"Without the `--user` flag, the active account for the host is chosen" (*gh help*: `gh auth token --help`).
With `-u`, it reads that user's own stored credential (`TokenForUser`,
[pkg/cmd/auth/token/token.go#L184-L186](https://github.com/cli/cli/blob/v2.105.0/pkg/cmd/auth/token/token.go#L184)) and changes no state.
An expiring token is refreshed before printing unless `--no-refresh` (*gh help*). This is the call
MoonLink makes ([internal/gh/gh.go#L86](internal/gh/gh.go)).

Note that go-gh's own fallback, used by gh extensions and go-gh programs, runs
`gh auth token --secure-storage --hostname <host>` **without** `--user`
([pkg/auth/auth.go#L102](https://github.com/cli/go-gh/blob/v2.17.0/pkg/auth/auth.go#L102)), so those programs get the active account unless
`GH_TOKEN` is set.

#### 1.3 `GH_CONFIG_DIR`

"the directory where gh will store configuration files", defaulting to `$XDG_CONFIG_HOME/gh` or
`$HOME/.config/gh` (*gh help*: `gh help environment`). `hosts.yml` (accounts and the active user) lives
there ([pkg/config/config.go#L255-L256](https://github.com/cli/go-gh/blob/v2.17.0/pkg/config/config.go#L255)). A per-agent
`GH_CONFIG_DIR` is therefore a second way to give an agent its own active account, but each
directory needs its own `gh auth login`, and tokens kept in the OS keyring are keyed by host and user,
not by config directory (`keyring.Get(keyringServiceName(hostname), user)`,
[config.go#L661-L683](https://github.com/cli/cli/blob/v2.105.0/internal/config/config.go#L661)). Whether two config directories logged in
to the same user share one keyring entry is **UNCONFIRMED**; `GH_TOKEN` is simpler.

#### 1.4 No per-directory or per-repository account selection

- `gh config` has no key that names an account. Its keys are `api_host`, `git_protocol`, `editor`,
  `prompt`, `prefer_editor_prompt`, `expiring_credentials`, `pager`, `http_unix_socket`, `browser`,
  `clipboard`, `color_labels`, `accessible_colors`, `accessible_prompter`, `spinner`, `telemetry`
  (*gh help*: `gh config --help`).
- The environment variables that steer auth are `GH_TOKEN`/`GITHUB_TOKEN`,
  `GH_ENTERPRISE_TOKEN`/`GITHUB_ENTERPRISE_TOKEN`, `GH_HOST` and `GH_CONFIG_DIR`; none names a user
  (*gh help*: `gh help environment`).
- The active account is one value per host: "Each host section will indicate the active account,
  which will be used when targeting that host" (*gh help*: `gh auth status --help`).

#### 1.5 `-R`, `GH_REPO` and the repository owner do not choose the account

`-R [HOST/]OWNER/REPO` and `GH_REPO` only replace the base repository
([pkg/cmdutil/repo_override.go#L36](https://github.com/cli/cli/blob/v2.105.0/pkg/cmdutil/repo_override.go#L36),
[#L75-L77](https://github.com/cli/cli/blob/v2.105.0/pkg/cmdutil/repo_override.go#L75)). The token is then picked by host (§1.1), so the
owner has no effect. A git remote that uses an SSH alias such as `exito.github.com` is mapped back to
its real host with `ssh -G <alias>` ([go-gh pkg/ssh/ssh.go#L26](https://github.com/cli/go-gh/blob/v2.17.0/pkg/ssh/ssh.go#L26),
[#L78](https://github.com/cli/go-gh/blob/v2.17.0/pkg/ssh/ssh.go#L78); wired in
[pkg/cmd/factory/remote_resolver.go#L46](https://github.com/cli/cli/blob/v2.105.0/pkg/cmd/factory/remote_resolver.go#L46)), which only fixes
the host. In `exito.store` a bare `gh pr list` therefore runs as the active `yargote355_exito`, which
cannot see `vtex-sites/exito.store` (§0).

#### 1.6 `GH_HOST`

"specify the GitHub hostname for commands where a hostname has not been provided, or cannot be
inferred from the context of a local Git repository" (*gh help*: `gh help environment`). It picks a
host, not an account; with one host (`github.com`) it is irrelevant here. MoonLink sets it beside
the token when it runs `gh ssh-key add` ([internal/setup/ssh.go#L215-L218](internal/setup/ssh.go)).

#### 1.7 `gh auth switch` with parallel agents

`gh auth switch` is global state, so it is unsafe with agents running in parallel:

- It writes `hosts.<host>.user` and rewrites `hosts.yml` (`activateUser`,
  [config.go#L642-L654](https://github.com/cli/cli/blob/v2.105.0/internal/config/config.go#L642)), and moves the user's keyring token into
  the host's unkeyed "active" slot (`setActiveCredential`,
  [config.go#L661-L683](https://github.com/cli/cli/blob/v2.105.0/internal/config/config.go#L661)). Every later gh process on the machine,
  in any directory, reads that (§1.1).
- `hosts.yml` is written in place with `O_TRUNC`, not to a temporary file and renamed, and `SwitchUser`
  takes no lock ([go-gh pkg/config/config.go#L353-L366](https://github.com/cli/go-gh/blob/v2.17.0/pkg/config/config.go#L353),
  [config.go#L567](https://github.com/cli/cli/blob/v2.105.0/internal/config/config.go#L567)). The only cross-process lock gh has,
  `refresh.lock`, guards token refreshes and logout
  ([internal/config/refreshable.go#L40-L46](https://github.com/cli/cli/blob/v2.105.0/internal/config/refreshable.go#L40)).
- The failure is not only a torn file: agent A switches to the work account, then agent B in a personal
  repository runs `gh pr create` and creates the pull request **as the work account**. There is no error
  to notice.
- `gh auth switch` refuses when the token comes from the environment ("currently active token for
  %s is from %s", [config.go#L573-L578](https://github.com/cli/cli/blob/v2.105.0/internal/config/config.go#L573)), so a `GH_TOKEN`
  in an agent's environment also protects that agent from an accidental switch.

#### 1.8 git push: HTTPS credential helper vs SSH aliases

- `gh auth git-credential`, the helper `gh auth setup-git` installs (*gh help*: `gh auth setup-git --help`),
  answers only `https` requests ([pkg/cmd/auth/gitcredential/helper.go#L110](https://github.com/cli/cli/blob/v2.105.0/pkg/cmd/auth/gitcredential/helper.go#L110))
  and hands git `ActiveTokenWithRefresh(host)` ([#L123](https://github.com/cli/cli/blob/v2.105.0/pkg/cmd/auth/gitcredential/helper.go#L123)):
  `GH_TOKEN` if set (username `x-access-token`, [#L16](https://github.com/cli/cli/blob/v2.105.0/pkg/cmd/auth/gitcredential/helper.go#L16),
  [#L138](https://github.com/cli/cli/blob/v2.105.0/pkg/cmd/auth/gitcredential/helper.go#L138)), otherwise the active account. So over
  HTTPS, `GH_TOKEN` in the agent's environment also makes `git push` use the right account; without it,
  the push uses the active account.
- `gh pr create` pushes the branch itself ([pkg/cmd/pr/create/create.go#L1348](https://github.com/cli/cli/blob/v2.105.0/pkg/cmd/pr/create/create.go#L1348))
  through `git -c credential.helper= -c credential.helper='!gh auth git-credential' push ...`
  ([git/client.go#L136-L148](https://github.com/cli/cli/blob/v2.105.0/git/client.go#L136), [#L908-L910](https://github.com/cli/cli/blob/v2.105.0/git/client.go#L908)), so the same rule holds.
- Over SSH, neither `GH_TOKEN` nor the active account matters: the key comes from the SSH host alias.
  `moonlink setup` writes one alias per profile (`<host>-<profile>`, [internal/setup/ssh.go#L28](internal/setup/ssh.go))
  and a global `url.git@<alias>:<owner>/.insteadOf = git@<host>:<owner>/` rule per owner of the profile
  ([internal/setup/git.go#L41-L45](internal/setup/git.go), [#L103-L108](internal/setup/git.go)).
  `exito.store` already uses a hand-made alias, `exito.github.com` (§0), so its pushes are already
  per-account. Only the GitHub API calls (`gh pr create`'s API part, `gh pr list`, comments) need the token.

### 2. Agents and per-directory environment

#### 2.1 direnv

- direnv loads `.envrc` "Before each prompt" ([man/direnv.1.md#L22](https://github.com/direnv/direnv/blob/3d0b4ae1ed83064a10ada052949596e7463a8768/man/direnv.1.md#L22)).
  Its zsh hook is registered in `precmd_functions` and `chpwd_functions`
  ([internal/cmd/shell_zsh.go#L28](https://github.com/direnv/direnv/blob/3d0b4ae1ed83064a10ada052949596e7463a8768/internal/cmd/shell_zsh.go#L28),
  [#L32](https://github.com/direnv/direnv/blob/3d0b4ae1ed83064a10ada052949596e7463a8768/internal/cmd/shell_zsh.go#L32)) and returns at once in a non-interactive shell or a subshell:
  `if [[ ! -o interactive || $ZSH_SUBSHELL -ne 0 ]]; then return`
  ([#L18](https://github.com/direnv/direnv/blob/3d0b4ae1ed83064a10ada052949596e7463a8768/internal/cmd/shell_zsh.go#L18)).
- Agent tools run commands in non-interactive shells (Claude Code: "Claude Code starts a non-interactive
  shell", `CCTOOLS`). So **the direnv hook never fires inside an agent's tool shell**, even when
  `.zshrc` installs it. What an agent's commands see is the environment the agent process was
  started with, plus what the agent itself injects (§2.2 to §2.4).
- Consequence: `cd exito.store && claude` from an interactive shell with direnv hooked gives Claude Code
  the `.envrc` variables at launch, and its child shells inherit them. An agent started elsewhere,
  or one that `cd`s into the repository mid-session, does not get them.
- `direnv exec DIR COMMAND [...ARGS]` "Executes a command after loading the first .envrc or .env found
  in DIR" ([man/direnv.1.md#L147-L148](https://github.com/direnv/direnv/blob/3d0b4ae1ed83064a10ada052949596e7463a8768/man/direnv.1.md#L147)), so `direnv exec . codex` launches
  any agent with the directory's environment without a hooked shell.
- An `.envrc` is not loaded until `direnv allow`; changed files are blocked again
  ([man/direnv.1.md#L183-L188](https://github.com/direnv/direnv/blob/3d0b4ae1ed83064a10ada052949596e7463a8768/man/direnv.1.md#L183)), and the approvals live in
  `$XDG_DATA_HOME/direnv/allow` ([#L231-L232](https://github.com/direnv/direnv/blob/3d0b4ae1ed83064a10ada052949596e7463a8768/man/direnv.1.md#L231)).
- `export GH_TOKEN=$(gh auth token -u yargotev --hostname github.com)` in `.envrc` stores no secret in
  the file: the token is read from gh's store each time direnv loads it. The file still names the
  account, so whether to commit it is a team choice; the token itself ends up in the environment of
  every process started from that shell (§4 security).

#### 2.2 Claude Code

- Bash tool: "Environment variables don't persist. An `export` in one command won't be available in
  the next", and it "sources `~/.zshrc` for Zsh or `~/.bashrc` for Bash" in a non-interactive shell
  (`CCTOOLS`). Commands inherit Claude Code's own environment
  (https://code.claude.com/docs/en/env-vars: "Claude Code reads shell environment variables at startup").
- `env` in settings: "Set environment variables for every session and for the subprocesses Claude Code
  starts from it", in any settings file (`CCENV`). Project scope is `.claude/settings.json` (shared,
  committed) and `.claude/settings.local.json` (personal, kept out of git;
  https://code.claude.com/docs/en/settings). Values are literal: "No shell processes them, so shorthand
  such as `~` or `$HOME` stays as typed" (https://code.claude.com/docs/en/env-vars), so
  `"GH_TOKEN": "$(gh auth token -u yargotev)"` does **not** work; only a pasted token would, and
  "Values here are plain text in the settings file and reach every subprocess Claude Code starts"
  (`CCENV`, "How `env` values interact with your shell"). Project and local `env` apply "after you trust
  the workspace" (`CCENV`, "When Claude Code applies `env` values"). `GH_TOKEN` is not in the list of
  variables project settings cannot set (`CCENV`, "Variables Claude Code ignores in `env`").
- `CLAUDE_ENV_FILE`: a SessionStart hook can append `export` lines to it, and "Each Bash command runs
  the file's contents as shell code before the command itself" (`CCHOOKS`, "Persist environment
  variables"). Because it is shell code, a line such as
  `export GH_TOKEN="$(gh auth token -u yargotev --hostname github.com)"` keeps no token on disk and is
  evaluated per command. The `CwdChanged` hook fires when Claude `cd`s and is documented as the pair of
  `FileChanged` "for tools like direnv"; variables it writes "persist into subsequent Bash commands until
  the next CwdChanged event, when Claude Code clears them" (`CCHOOKS`, "CwdChanged"). That is the only
  agent here with a documented hook to follow directory changes.
- Hooks are configured in settings, so a hook in `.claude/settings.local.json` of the work repository
  gives every Claude Code session started there the work token, without a committed file.

#### 2.3 Codex CLI

- Codex builds the environment of every spawned command from `shell_environment_policy` (`CODEXADV`,
  "Shell environment policy"). The default is `inherit = all`, `ignore_default_excludes = true`,
  `use_profile = false` ([codex-rs/protocol/src/config_types.rs#L261-L269](https://github.com/openai/codex/blob/e8fb104cd6ba34cc3652a12609d59225584cad54/codex-rs/protocol/src/config_types.rs#L261)):
  commands get Codex's whole environment, and variables named `*KEY*`, `*SECRET*`, `*TOKEN*` are kept
  ("`ignore_default_excludes` defaults to `true`, so Codex doesn't automatically remove variable names
  containing `KEY`, `SECRET`, or `TOKEN`", `CODEXADV`; code at
  [codex-rs/protocol/src/shell_environment.rs#L122-L150](https://github.com/openai/codex/blob/e8fb104cd6ba34cc3652a12609d59225584cad54/codex-rs/protocol/src/shell_environment.rs#L122)).
  So an inherited `GH_TOKEN` reaches `gh` unless the user set `ignore_default_excludes = false`.
- `shell_environment_policy.set` injects literal values after the exclusions
  ([shell_environment.rs#L161](https://github.com/openai/codex/blob/e8fb104cd6ba34cc3652a12609d59225584cad54/codex-rs/protocol/src/shell_environment.rs#L161); `CODEXADV`). Like
  Claude Code's `env`, it is a map of strings, not shell code, so it could only hold a pasted token.
- Project config: "Codex reads project-scoped overrides from `.codex/config.toml` files inside your repo",
  only when the project is trusted (`CODEXADV`, "Project config files").
- Codex documents no hook that runs on directory change, and `experimental_use_profile` ("Use the user
  shell profile when spawning subprocesses", https://developers.openai.com/codex/config-reference) would
  not run direnv either (§2.1). The practical route is launching it with the variable:
  `direnv exec . codex` or `GH_TOKEN=... codex`.
- In the `workspace-write` sandbox, outbound network needs `sandbox_workspace_write.network_access`
  ("Allow outbound network access inside the workspace-write sandbox",
  https://developers.openai.com/codex/config-reference); `gh` needs the network. Whether `gh auth token`
  can reach the macOS keychain from inside Codex's sandbox is **UNCONFIRMED**; a `GH_TOKEN` set before
  launch sidesteps the question.

#### 2.4 GitHub Copilot CLI

- Copilot CLI's own credential order is `COPILOT_GITHUB_TOKEN`, `GH_TOKEN`, `GITHUB_TOKEN`, the OAuth
  token from the system keychain (from `/login` or `copilot login`), then `gh auth token` (`COPAUTH`;
  *copilot help*: `copilot help environment`). It has its own multi-account login: "You can log in with
  multiple accounts, and the CLI will remember the last-used account", switched with `/user switch`
  (`COPAUTH`).
- "An environment variable silently overrides a stored OAuth token. If you set GH_TOKEN for another
  tool, the CLI uses that token instead of the OAuth token from copilot login" (`COPAUTH`). So a
  `GH_TOKEN` meant for `gh` also becomes the account Copilot bills and authorizes against. If that
  account has no Copilot access, Copilot stops working in that directory. Fix: set
  `COPILOT_GITHUB_TOKEN` to the Copilot account's token, which wins over `GH_TOKEN` for Copilot only,
  while `gh` keeps reading `GH_TOKEN` (§1.1). Supported types are OAuth (`gho_`), fine-grained PATs and
  GitHub App user tokens; classic PATs (`ghp_`) are "Not supported by Copilot CLI" (`COPAUTH`). gh's
  browser login stores a `gho_` token, so `gh auth token -u <login>` output qualifies (**UNCONFIRMED**
  for every account: the prefix depends on how each was logged in).
- Copilot CLI documents no per-project `env` setting and no directory-change hook (none in
  *copilot help* or `COPAUTH`). Whether its shell tool passes its whole environment to commands is
  **UNCONFIRMED**; it inherits at least what it was launched with in practice, but no doc says so.

#### 2.5 Other agents

Any agent that runs `gh` as a child process gets the token the same way: from the environment it was
launched with. The common denominator for all agents is therefore "launch the agent with `GH_TOKEN`
set for this repository" (`direnv exec`, a wrapper, or a hooked interactive shell), plus Claude Code's
`CLAUDE_ENV_FILE` hooks for sessions that move between repositories.

### 3. MoonLink today

#### 3.1 Commands

Root registers `version`, `init`, `doctor`, `project`, `issue`, `pr`, `today`, `setup`, `skill`,
`packages` ([internal/cli/cli.go#L63](internal/cli/cli.go)). Full list (`rg 'Use:' internal/cli`;
README "CLI"):

| Command | Notes |
| --- | --- |
| `moonlink` | TUI |
| `version`, `init`, `doctor` | `doctor` changes nothing |
| `setup`, `setup ssh` | Per-profile SSH keys, aliases, `insteadOf` rewrites, signing |
| `project list` / `pin` / `unpin` / `link` / `unlink` / `repos` | |
| `issue list` | Only items of projects the profiles reach ([README.md](README.md), "CLI") |
| `issue view <owner>/<repo>#<n>` | Conversation |
| `issue create --project --repo --title` | `--project` and `--repo` required; the repo must already be in the project ([internal/cli/issue.go#L160-L169](internal/cli/issue.go)) |
| `issue parent`, `issue status`, `issue assign`, `issue comment` | |
| `pr list` | Project items plus "related" PRs of the project's repositories (README) |
| `pr view`, `pr assign`, `pr comment`, `pr status` | ([internal/cli/pr.go#L10-L17](internal/cli/pr.go)) |
| `today` | Pinned projects |
| `skill show` / `setup` / `status` / `remove` | Installs the moonlink-cli agent skill |
| `packages install` | Runs `apm install` with per-owner tokens |

"Reviewing, approving, and merging stay with `gh pr`" ([README.md](README.md), "CLI").

#### 3.2 How the profile is chosen

- Every token comes from `gh auth token -u <user> --hostname <host>` ([internal/gh/gh.go#L86-L95](internal/gh/gh.go)).
- A profile is chosen from an **owner** that the command already has: `AuthFor(owner)` → `ProfileFor(owner)`,
  the first profile whose organizations or user include it, case-insensitively
  ([internal/gh/gh.go#L147-L154](internal/gh/gh.go), [internal/config/config.go#L141](internal/config/config.go)).
- Item commands (`view`, `assign`, `comment`, `parent`) take the owner of the `<owner>/<repo>#<n>`
  argument (`authFor`, [internal/issue/issue.go#L195-L198](internal/issue/issue.go)). Project commands
  (`issue create`, `status`, `list --project`) take the project's owner
  ([internal/board/board.go#L64](internal/board/board.go)). `list` without `--project` walks every profile.
- **No command reads the current directory's git remote.** There is no `git remote` call anywhere in the
  non-test Go code (searched for `remote get-url`, `git remote`, `Getwd`).
- MoonLink already injects a token into a child process twice: `GITHUB_APM_PAT_<OWNER>` for `apm`
  ([internal/apm/apm.go#L60-L66](internal/apm/apm.go), [ADR 0001](docs/adr/0001-delegate-package-installs-to-apm.md))
  and `GH_HOST` + `GH_TOKEN` (or `GH_ENTERPRISE_TOKEN` off `github.com`) for `gh ssh-key add`
  ([internal/setup/ssh.go#L215-L218](internal/setup/ssh.go)). The runner appends `Env` to the parent
  environment ([internal/system/system.go#L81](internal/system/system.go)).

#### 3.3 What an agent in a repository is missing

| Need | MoonLink today |
| --- | --- |
| Create a PR from the current branch | None. No `pr create`. |
| List PRs or issues of *this* repository | Only through projects; a repository in no project is invisible (README "CLI": "An empty list means nothing in those projects, not nothing on GitHub"). |
| PR checks / CI status | None. |
| PR diff / changed files | None (`pr view` prints the conversation). |
| Create an issue outside a project | None: `issue create` requires `--project` and a project repository. |
| Review, approve, merge, edit, close, reopen | None, by design (README). |
| Default to the current repository | None: every item command needs an explicit `<owner>/<repo>#<n>`. |
| Read and comment on a known item, as the right account | Yes: `issue view`/`pr view`, `comment`, `assign`, with the owner's profile. |

## B. Options

### 4. Comparison

Options: **(a)** direnv `.envrc` with `export GH_TOKEN=$(gh auth token -u <login> --hostname github.com)`,
agents launched from a hooked shell or with `direnv exec`. **(b)** Per-agent project settings
(Claude Code `env` / `CLAUDE_ENV_FILE` hook, Codex `shell_environment_policy.set`). **(c)** MoonLink as
a token broker: a hypothetical `moonlink gh -- <gh args>` that reads the cwd's `origin`, resolves
`ssh -G` aliases as gh does (§1.5), maps the owner with `ProfileFor`, and execs `gh` with `GH_TOKEN`
(`GH_ENTERPRISE_TOKEN` off `github.com`, as `setup/ssh.go` does); plus `moonlink env` printing
`export GH_TOKEN=...` for `.envrc` (`eval "$(moonlink env)"`) or a `CLAUDE_ENV_FILE` hook. **(d)** Extend
the MoonLink CLI with `pr create`, repository-scoped `pr list`/`issue list`, `pr checks`, `pr diff`.

| | (a) direnv + `GH_TOKEN` | (b) agent settings | (c) MoonLink broker | (d) MoonLink commands |
| --- | --- | --- | --- | --- |
| Works with every agent | Yes, if the agent is launched with the env (§2.1) | Claude Code fully (hook), Codex only with a pasted token, Copilot not at all | Yes: any agent can run `moonlink gh -- ...` | Yes, but agents must use MoonLink instead of `gh` |
| Follows `cd` mid-session | No (hook does not fire in agent shells) | Claude Code `CwdChanged` hook only | Yes: resolved per command from the cwd | Yes, if commands default to the cwd's repository |
| Parallel agents, different accounts | Safe: per-process env | Safe | Safe | Safe |
| Account chosen by | A hand-written login per directory | A hand-written login or pasted token per repo | Repository owner via the MoonLink config (one source of truth) | Same |
| Covers all of `gh` (`pr create`, `checks`, `diff`, `api`, `release`) | Yes | Yes | Yes | Only what MoonLink re-implements |
| HTTPS `git push` inside `gh pr create` | Right account (§1.8) | Right account | Right account | Must handle push itself, or call git |
| Token at rest | None (read from gh store at load time) | Pasted token in `settings*.json` / `config.toml` is plain text; hook form stores none | None | None |
| Token in env of every child process | Yes, all processes from that shell | Yes, all agent subprocesses | Only the one `gh` child | No |
| Copilot side effect | `GH_TOKEN` also becomes Copilot's account (§2.4) | Same if set in the launch env | None (token only in the `gh` child) | None |
| Fails for `exito.store` today | No (names `yargotev` directly) | No | Yes, until `vtex-sites` is in a profile (§0) | Same as (c) |
| Cost | A file per repository and `direnv allow` | A file per repository per agent | Small: reuses `AuthFor`/`Token`, `App.System.Exec` with `Env` | Large: re-implements gh pr flows |

Security notes:

- `GH_TOKEN` in an environment is readable by every process the agent starts, including scripts,
  `npm` lifecycle hooks and MCP servers that inherit the environment (Claude Code's
  `CLAUDE_CODE_MCP_ALLOWLIST_ENV` exists to stop stdio MCP servers inheriting the shell environment,
  https://code.claude.com/docs/en/env-vars). An agent can also print it. A broker (c) narrows exposure
  to the one `gh` process.
- gh's tokens from `gh auth login` carry the account's full OAuth scopes (MoonLink requires `repo`,
  `read:org`, `project`, `admin:public_key`, `admin:ssh_signing_key`,
  [internal/gh/gh.go#L24](internal/gh/gh.go)). Handing one to an agent hands it all of those, for every
  repository the account reaches. A fine-grained PAT limited to the repository is narrower, but must be
  stored somewhere and rotated, and loses the "nothing at rest" property.
- A committed `.envrc` with `$(gh auth token -u <login>)` leaks no secret, but runs on every teammate's
  machine after `direnv allow`, and names a personal login that is wrong for them. Keep it uncommitted
  (or `.envrc` in `.git/info/exclude`), or commit a generic `eval "$(moonlink env)"` that resolves
  each person's own profile.
- A pasted token in `.claude/settings.json` or `.codex/config.toml` is a plain-text secret in the repo
  tree; `.claude/settings.local.json` is kept out of git by Claude Code only when Claude Code created it
  (https://code.claude.com/docs/en/settings). Prefer the hook form.
- Never `gh auth switch` from an agent (§1.7); a `GH_TOKEN` in the agent's env makes gh refuse it anyway.

### 5. Reading of the options

- (a) is available today with no MoonLink change and works for every agent, provided the agent starts
  in the repository from a direnv-hooked shell or through `direnv exec`. Its gaps are `cd` mid-session
  and the Copilot side effect; `COPILOT_GITHUB_TOKEN` closes the second.
- For Claude Code specifically, a `SessionStart` + `CwdChanged` hook writing
  `export GH_TOKEN="$(...)"` to `CLAUDE_ENV_FILE` (§2.2) also follows `cd`.
- (c) is the smallest MoonLink change that makes the account follow the repository for every gh feature
  and every agent, and it keeps the config as the single owner-to-account map that MoonLink's own writes
  already use ("Each write runs as the profile that owns the repository, whichever `gh` account is
  active", README "CLI"). It needs: remote parsing (`origin`, or `-R`/`GH_REPO` when given), alias
  resolution (`ssh -G`, or the `<host>-<profile>` aliases MoonLink writes), a clear error when the owner
  is in no profile, and passing gh's exit status through, as `packages install` does with apm.
  `moonlink env` is the same resolution printed for `.envrc` or `CLAUDE_ENV_FILE`.
- (d) duplicates gh for the pull request flows and still leaves `git push`, checks and diff to build;
  it fits only the parts MoonLink adds value to (project Status, sub-issues), which already exist.
