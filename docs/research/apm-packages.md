# Installing agent packages with Microsoft APM from a home repo

Research for letting MoonLink help a team install agent skills with Microsoft APM from private
GitHub repositories, at project scope, inside a home repo (a parent git repo where agent sessions
start, holding shared docs and gitignored child repo clones).
Gathered 2026-11-14. Sources:

- **microsoft/apm** source and docs at commit `f574a62` (2026-11-13), read from a local shallow
  clone. `pyproject.toml` at that commit says `version = "0.35.1"`. Cited as links of the form
  `https://github.com/microsoft/apm/blob/main/<path>#L<line>`; line numbers are those of
  `f574a62` and will drift on `main`. The docs under `docs/src/content/docs/` are the source of
  https://microsoft.github.io/apm/.
- **GitHub releases** of microsoft/apm, listed with `gh api repos/microsoft/apm/releases`. Cited
  as *releases*.
- **gh** `2.103.3` local `--help` output, and https://cli.github.com/manual/. Cited as *gh help*.
- **MoonLink** at commit `5b74afa`. Paths are relative to the repo root.
- Nothing here was verified by running `apm`: it was not installed or executed. Claims about
  runtime behaviour come from reading the source and docs, and anything that could not be traced
  to either is marked **UNCONFIRMED**.

Short links used below, all under `https://github.com/microsoft/apm/blob/main/`:

- `AUTHDOC` = `docs/src/content/docs/getting-started/authentication.md`
- `DEPSDOC` = `docs/src/content/docs/consumer/manage-dependencies.md`
- `INSTDOC` = `docs/src/content/docs/consumer/install-packages.md`
- `INSTREF` = `docs/src/content/docs/reference/cli/install.md`

## A. APM facts

### 1. Authentication and transport

#### 1.1 Token precedence on GitHub hosts

For `github.com`, `*.ghe.com` and a GHES host named by `GITHUB_HOST`, the resolver walks this
chain and stops at the first token
([auth.py#L1378-L1421](https://github.com/microsoft/apm/blob/main/src/apm_cli/core/auth.py#L1378),
[AUTHDOC#L77-L84](https://github.com/microsoft/apm/blob/main/docs/src/content/docs/getting-started/authentication.md#L77)):

| Order | Source | Notes |
| --- | --- | --- |
| 1 | `GITHUB_APM_PAT_{ORG}` | Only when the dependency has an owner. The suffix is the owner uppercased with `-` turned into `_` ([auth.py#L2005-L2007](https://github.com/microsoft/apm/blob/main/src/apm_cli/core/auth.py#L2005)). The name carries no host. |
| 2 | `GITHUB_APM_PAT` | |
| 3 | `GITHUB_TOKEN` | |
| 4 | `GH_TOKEN` | Orders 2 to 4 are the `"modules"` list in [token_manager.py#L106](https://github.com/microsoft/apm/blob/main/src/apm_cli/core/token_manager.py#L106). |
| 5 | `gh auth token --hostname <host>` | Run with no `--user` ([token_manager.py#L271-L283](https://github.com/microsoft/apm/blob/main/src/apm_cli/core/token_manager.py#L271)). Skipped silently when `gh` is missing, fails, or times out. |
| 6 | `git credential fill` | Host-scoped by default; the repository path is added on some paths (§1.3). |

So yes: `GITHUB_TOKEN` and `GH_TOKEN` are both read, after `GITHUB_APM_PAT`, and the per-org
variable beats all three.

The owner used for order 1 is the dependency's repository owner
(`dependency_repository_owner(dep_ref)`,
[auth.py#L515-L539](https://github.com/microsoft/apm/blob/main/src/apm_cli/core/auth.py#L515)),
so `acme/standards` looks up `GITHUB_APM_PAT_ACME`
([AUTHDOC#L150-L156](https://github.com/microsoft/apm/blob/main/docs/src/content/docs/getting-started/authentication.md#L150)).
Results are cached per `(host, port, org, path)` for the process
([auth.py#L443-L450](https://github.com/microsoft/apm/blob/main/src/apm_cli/core/auth.py#L443)),
so two dependencies owned by different organizations can use different tokens in one run.

#### 1.2 `github.com` is tried anonymously first

For exact-host `github.com`, HTTPS repository operations are attempted with no credentials before
the chain above is consulted. A 401, 403, 404 or equivalent git authentication failure unlocks the
chain; DNS, TLS, timeout and throttle failures do not
([AUTHDOC#L15-L17](https://github.com/microsoft/apm/blob/main/docs/src/content/docs/getting-started/authentication.md#L15),
[auth.py#L1030-L1062](https://github.com/microsoft/apm/blob/main/src/apm_cli/core/auth.py#L1030)).
A private repository therefore costs one extra anonymous request and then resolves credentials.
`--auth-first`, `APM_GITHUB_AUTH_FIRST=1` or `apm config set github-auth-first true` skip the
anonymous attempt
([AUTHDOC#L529-L545](https://github.com/microsoft/apm/blob/main/docs/src/content/docs/getting-started/authentication.md#L529)).
`*.ghe.com` hosts skip it always
([AUTHDOC#L219-L221](https://github.com/microsoft/apm/blob/main/docs/src/content/docs/getting-started/authentication.md#L219)).

#### 1.3 Two gh accounts on one host: APM uses the active one only

APM calls `gh auth token --hostname <host>` and nothing else
([token_manager.py#L272](https://github.com/microsoft/apm/blob/main/src/apm_cli/core/token_manager.py#L272)).
gh documents that "Without the `--user` flag, the active account for the host is chosen"
(*gh help*: `gh auth token --help`, https://cli.github.com/manual/gh_auth_token). The docs name
the source the same way: "GitHub CLI active account"
([AUTHDOC#L25](https://github.com/microsoft/apm/blob/main/docs/src/content/docs/getting-started/authentication.md#L25)).
There is no APM flag, config key or environment variable that names a gh account (searched
`src/apm_cli` for `--user` near the gh call and for `GH_CONFIG_DIR`; none found).

When that token is rejected, APM does not try another gh account. The secondary chain is skipped
for tokens that already came from gh or from git:

```python
if ctx.source in ("gh-auth-token", "git-credential-fill", "none"):
    raise exc
```

([auth.py#L819-L820](https://github.com/microsoft/apm/blob/main/src/apm_cli/core/auth.py#L819)).
So with a personal account active on `github.com` and no token variables set, a dependency on a
private repository of the corporate organization fails, even though gh holds a working token for
the corporate account.

What does select an account per organization, without switching the active gh account:

- **`GITHUB_APM_PAT_{ORG}`**, the documented mechanism for "different orgs require different PATs"
  ([AUTHDOC#L141-L156](https://github.com/microsoft/apm/blob/main/docs/src/content/docs/getting-started/authentication.md#L141)).
  The value can be any token APM accepts, including a gh OAuth token: APM's own gh fallback feeds
  one through the same path, and `detect_token_type` knows an `oauth` kind
  ([AUTHDOC#L567](https://github.com/microsoft/apm/blob/main/docs/src/content/docs/getting-started/authentication.md#L567)).
- **Git Credential Manager with `credential.useHttpPath true`** and one
  `credential.https://github.com/<org>.username` entry per organization. APM forwards the
  repository path to `git credential fill`
  ([AUTHDOC#L158-L175](https://github.com/microsoft/apm/blob/main/docs/src/content/docs/getting-started/authentication.md#L158)).
  This only helps when nothing earlier in the chain returned a token: a gh token for the wrong
  account is found at order 5 and its failure is final (above). It is reachable when gh has no
  account for the host, or when a global variable (orders 2 to 4) was the failing source
  ([auth.py#L846-L864](https://github.com/microsoft/apm/blob/main/src/apm_cli/core/auth.py#L846)).

A global `GITHUB_TOKEN` or `GH_TOKEN` exported in the developer's shell for another account is
picked at orders 3 and 4, before gh. If it is rejected, APM retries with the active gh account and
then `git credential fill`. A per-org variable still wins over it.

**Consequence for MoonLink.** Plain `apm install` cannot pick the right account in a setup with
two accounts on `github.com`, unless the corporate account happens to be the active one or the
developer has set a token variable. A caller that knows which account owns which organization can
fix this without touching gh state by exporting `GITHUB_APM_PAT_<ORG>` for the child process.
MoonLink already has both halves: `config.Profile.Owners()` lists a profile's organizations and
user (`internal/config/config.go`), and `gh.Token` runs `gh auth token -u <user> --hostname <host>`
"without switching the active account" (`internal/gh/gh.go`).

Limits of the per-org variable:

- It is consulted only for GitHub-class hosts
  ([auth.py#L1379](https://github.com/microsoft/apm/blob/main/src/apm_cli/core/auth.py#L1379)).
- Its name has no host component, so the same organization name on two hosts (for example
  `github.com` and a GHES host) maps to one variable. MoonLink profiles are per host, so this
  collision is possible in principle.
- It is keyed by the owner of each dependency, not by the repository `apm install` runs in. A
  home repo owned by `acme` whose `apm.yml` lists a private package from `partner` needs
  `GITHUB_APM_PAT_PARTNER`. Exporting one variable per owner of every configured profile covers
  this without reading the manifest.

#### 1.4 Transport: HTTPS by default, and what happens to MoonLink's rewrites

Authentication and transport are separate decisions
([AUTHDOC#L696-L713](https://github.com/microsoft/apm/blob/main/docs/src/content/docs/getting-started/authentication.md#L696)).
APM shells out to `git` for clones; over HTTPS it passes the token "through a process-scoped
Authorization header, never URL userinfo", and over SSH it uses the existing ssh-agent and
`~/.ssh/config` and does "whatever `git clone` would do on the same machine".

Initial transport per dependency
([DEPSDOC#L346-L351](https://github.com/microsoft/apm/blob/main/docs/src/content/docs/consumer/manage-dependencies.md#L346),
[transport_selection.py#L113-L125](https://github.com/microsoft/apm/blob/main/src/apm_cli/deps/transport_selection.py#L113)):

| Dependency form | Initial transport |
| --- | --- |
| `ssh://...` or `user@host:...` | SSH |
| `https://...` or `http://...` | that scheme |
| Shorthand with `--ssh`, `APM_GIT_PROTOCOL=ssh`, or saved `prefer-ssh` | SSH |
| Other shorthand (`owner/repo`) | **HTTPS** |

Cross-protocol retry is off by default (`--allow-protocol-fallback` or
`APM_ALLOW_PROTOCOL_FALLBACK=1` turn it on)
([DEPSDOC#L365-L369](https://github.com/microsoft/apm/blob/main/docs/src/content/docs/consumer/manage-dependencies.md#L365)).

Git `url.<base>.insteadOf` rules do apply: APM reads them with the user's normal git environment
([transport_selection.py#L191-L226](https://github.com/microsoft/apm/blob/main/src/apm_cli/deps/transport_selection.py#L191))
and "preserves safe `url.<base>.insteadOf` rules, including HTTPS-to-SSH and local mirror
rewrites". But it rejects, before git contacts the remote, any rule whose result has credentials,
downgrades to `http://` or `git://`, uses remote-helper syntax, or lands on **a different network
host**
([AUTHDOC#L39-L47](https://github.com/microsoft/apm/blob/main/docs/src/content/docs/getting-started/authentication.md#L39)).
The host check compares the literal host of the source and rewritten URLs, including the SCP form
`git@host:path`
([git_env.py#L973-L982](https://github.com/microsoft/apm/blob/main/src/apm_cli/utils/git_env.py#L973),
[git_env.py#L773-L783](https://github.com/microsoft/apm/blob/main/src/apm_cli/utils/git_env.py#L773)).

MoonLink writes rules of the form `url."git@<alias>:<owner>/".insteadOf = "git@<host>:<owner>/"`
(`internal/setup/git.go`, `rewrites`). Read against the code above:

- **Default HTTPS shorthand is unaffected.** The candidate URL is `https://github.com/acme/repo`,
  which does not start with `git@github.com:acme/`, so the rule does not match and the dependency
  is fetched over HTTPS with the resolved token.
- **SSH shorthand would be rejected.** With `--ssh`, `APM_GIT_PROTOCOL=ssh` or `prefer-ssh`, the
  candidate becomes `git@github.com:acme/repo.git`, MoonLink's rule rewrites it to
  `git@<alias>:acme/repo.git`, the hosts differ (`github.com` against the alias), and
  `validate_resolved_git_url_rewrite` raises `cross-host` "Git remote must not rewrite to a
  different network host". An SSH host alias is a different literal host to APM even though it
  resolves to the same server. This follows from the source; it was not run. APM's docs say the
  same from the other side: "APM does not map SSH aliases to web hostnames"
  ([consumer/authentication.md#L70](https://github.com/microsoft/apm/blob/main/docs/src/content/docs/consumer/authentication.md#L70)).
- **Writing the alias into `apm.yml`** (`git: git@<alias>:acme/repo.git`) would clone over SSH
  with the alias's key and need no token, but the alias is a per-machine name and would be
  versioned in the home repo. Not portable across teammates unless they all use the same alias.

So the route that works with MoonLink's existing machine setup is: shorthand dependencies, HTTPS,
and a token for the right account. The SSH alias and the rewrites play no part in APM installs.

### 2. Transitive dependencies

Yes. A package's own `apm.yml` can declare `dependencies.apm`, and `apm install` "resolves the
full dependency graph, not just your top-level entries"; "Transitive **APM** packages flow through
automatically"
([INSTDOC#L169-L195](https://github.com/microsoft/apm/blob/main/docs/src/content/docs/consumer/install-packages.md#L169)).
The quickstart shows a package pulling in a second one in the same pass
([quickstart.mdx#L135-L138](https://github.com/microsoft/apm/blob/main/docs/src/content/docs/quickstart.mdx#L135)).
An organization "kit" package that lists several others is therefore a supported shape. Each
transitive dependency is authenticated by its own owner (§1.1), so a kit that spans organizations
needs a token per organization.

Conflicts and limits:

- **One version per package identity.** "If two dependency paths require tags or commit SHAs that
  resolve to different commits, install fails with both root-to-package paths and requested refs."
  Different tag names that identify the same commit are compatible. "Side-by-side versions are not
  supported." The fix is to align the refs
  ([DEPSDOC#L292-L307](https://github.com/microsoft/apm/blob/main/docs/src/content/docs/consumer/manage-dependencies.md#L292)).
- **Transitive MCP servers are gated.** If a deep dependency declares a new MCP server, "install
  pauses and asks you to re-declare it in your top-level `apm.yml`", unless
  `--trust-transitive-mcp` is passed
  ([INSTDOC#L189-L193](https://github.com/microsoft/apm/blob/main/docs/src/content/docs/consumer/install-packages.md#L189)).
  Skills are not affected.
- **File collisions.** A differing user-owned skill file at the destination fails the install by
  default; `--force` overwrites
  ([INSTREF#L161-L170](https://github.com/microsoft/apm/blob/main/docs/src/content/docs/reference/cli/install.md#L161)).
- The lockfile records `depth` and `resolved_by` for transitive entries, and `apm deps why
  <package>` explains one
  ([lockfile-spec.md#L286-L287](https://github.com/microsoft/apm/blob/main/docs/src/content/docs/reference/lockfile-spec.md#L286),
  [DEPSDOC#L552-L577](https://github.com/microsoft/apm/blob/main/docs/src/content/docs/consumer/manage-dependencies.md#L552)).

### 3. Project-scope install

#### 3.1 What is written and what to commit

A project-scope `apm install` writes, relative to the current directory
([quickstart.mdx#L124-L133](https://github.com/microsoft/apm/blob/main/docs/src/content/docs/quickstart.mdx#L124),
[INSTDOC#L80-L98](https://github.com/microsoft/apm/blob/main/docs/src/content/docs/consumer/install-packages.md#L80)):

| Path | Commit? | Source |
| --- | --- | --- |
| `apm.yml` | Yes | Only modified when packages are named on the command line. |
| `apm.lock.yaml` | Yes | Resolved commit, content hash and deployed files with per-file hashes, for direct and transitive dependencies. |
| Target-owned directories (`.claude/`, `.agents/`, `.github/`, ...) | Yes | "reviewable and discoverable after clone, not necessarily self-contained". |
| `apm_modules/` | No | "gitignored automatically; restored from the lockfile by `apm install`". |
| `.gitignore` | (edited) | APM adds `apm_modules/` for project-scope installs ([pipeline.py#L825-L829](https://github.com/microsoft/apm/blob/main/src/apm_cli/install/pipeline.py#L825)). |

The commit column is APM's recommendation
([quickstart.mdx#L167-L174](https://github.com/microsoft/apm/blob/main/docs/src/content/docs/quickstart.mdx#L167),
[INSTDOC#L156-L163](https://github.com/microsoft/apm/blob/main/docs/src/content/docs/consumer/install-packages.md#L156)).
Note the caveat in the second source: committed agent files may link into `apm_modules/`, so a
teammate still runs `apm install` after cloning "to restore linked package context".

Where skills land depends on the target. Claude keeps its native directory,
`.claude/skills/<name>/SKILL.md`; Copilot, Cursor, OpenCode, Gemini, Codex and Windsurf share
`.agents/skills/<name>/SKILL.md`
([targets-matrix.md#L37-L40](https://github.com/microsoft/apm/blob/main/docs/src/content/docs/reference/targets-matrix.md#L37),
[targets-matrix.md#L142-L155](https://github.com/microsoft/apm/blob/main/docs/src/content/docs/reference/targets-matrix.md#L142)).

Targets are detected from files in the project: `.claude/` or `CLAUDE.md` for Claude, `.codex/`
for Codex, `.cursor/` for Cursor, and so on
([targets-matrix.md#L83-L92](https://github.com/microsoft/apm/blob/main/docs/src/content/docs/reference/targets-matrix.md#L83)).
With no `--target`, no `targets:` in `apm.yml`, no saved default and no signal in the project,
`apm install` exits `2`
([INSTREF#L435](https://github.com/microsoft/apm/blob/main/docs/src/content/docs/reference/cli/install.md#L435)).
A home repo should therefore pin `targets:` in its `apm.yml` so the result does not depend on
which marker files a clone happens to have.

#### 3.2 What a teammate runs after cloning

`apm install`, with no arguments. It "installs everything from `apm.yml`" and replays the locked
commits for unchanged dependencies, so every clone gets the same bytes
([INSTREF#L18](https://github.com/microsoft/apm/blob/main/docs/src/content/docs/reference/cli/install.md#L18),
[INSTDOC#L176-L186](https://github.com/microsoft/apm/blob/main/docs/src/content/docs/consumer/install-packages.md#L176)).
It does not check whether upstream branches moved; `apm update` or `apm install --refresh` do
that.

`apm install --frozen` is the CI form: it requires `apm.lock.yaml`, never rewrites it, and fails
on drift, "like `npm ci`"
([INSTREF#L56](https://github.com/microsoft/apm/blob/main/docs/src/content/docs/reference/cli/install.md#L56),
[quickstart.mdx#L154-L155](https://github.com/microsoft/apm/blob/main/docs/src/content/docs/quickstart.mdx#L154)).
On a developer machine it would turn an out-of-date lockfile into an error instead of a diff to
commit.

#### 3.3 No `apm.yml`, and `apm init`

`apm install` with no arguments in a directory without `apm.yml` prints "No apm.yml found",
suggests `apm init` or `apm install <org/repo>`, and exits `1`
([install.py#L1543-L1550](https://github.com/microsoft/apm/blob/main/src/apm_cli/commands/install.py#L1543)).
With a package argument it creates a minimal `apm.yml` named after the directory
([install.py#L1521-L1541](https://github.com/microsoft/apm/blob/main/src/apm_cli/commands/install.py#L1521)).

`apm init` exists: it "creates a minimal `apm.yml` in the current directory or in a new
`PROJECT_NAME` subdirectory", and `apm init --yes` takes `--name`, `--description`, `--version`
and `--author`. Plain `apm init --yes` overwrites an existing `apm.yml`
([init.md#L14-L43](https://github.com/microsoft/apm/blob/main/docs/src/content/docs/reference/cli/init.md#L14)).

Repositories that hold `skills/<name>/SKILL.md` are installable as dependencies without a root
`apm.yml`
([package-types.md#L128-L134](https://github.com/microsoft/apm/blob/main/docs/src/content/docs/reference/package-types.md#L128)).

### 4. Machine-readable output, exit codes, version

Flags found in the click definitions under `src/apm_cli/commands/` (searched for `--json`,
`--format`, `--output`):

| Command | Machine-readable output | Source |
| --- | --- | --- |
| `apm install` | **None.** No `--json` or `--format` option. | absence in `commands/install.py` |
| `apm deps list`, `tree`, `info` | **None.** | absence in `commands/deps/cli.py` |
| `apm deps why <pkg>` | `--json` (logs and errors go to stderr) | [why.py#L196](https://github.com/microsoft/apm/blob/main/src/apm_cli/commands/deps/why.py#L196), [deps.md#L123](https://github.com/microsoft/apm/blob/main/docs/src/content/docs/reference/cli/deps.md#L123) |
| `apm outdated` | **None.** "There is no `--json` output or package filter." | [outdated.md#L55-L56](https://github.com/microsoft/apm/blob/main/docs/src/content/docs/reference/cli/outdated.md#L55) |
| `apm audit` | `--format text\|json\|sarif\|markdown`, `--output PATH` | [audit.py#L1300-L1314](https://github.com/microsoft/apm/blob/main/src/apm_cli/commands/audit.py#L1300) |
| `apm targets` | `--json` | [targets.py#L32](https://github.com/microsoft/apm/blob/main/src/apm_cli/commands/targets.py#L32) |
| `apm policy status` | `--json`, `-o table\|json` | [policy.py#L308-L319](https://github.com/microsoft/apm/blob/main/src/apm_cli/commands/policy.py#L308) |
| `apm lock export` | `--format` (SBOM formats), `--output` | [lock.py#L257-L270](https://github.com/microsoft/apm/blob/main/src/apm_cli/commands/lock.py#L257) |
| `apm init --discover` | `--format text\|json\|yaml` | [discover.py#L24-L29](https://github.com/microsoft/apm/blob/main/src/apm_cli/commands/discover.py#L24) |
| `apm pack` | `--json` | [pack.py#L292](https://github.com/microsoft/apm/blob/main/src/apm_cli/commands/pack.py#L292) |
| `apm experimental list` | `--json` | [experimental.py#L170](https://github.com/microsoft/apm/blob/main/src/apm_cli/commands/experimental.py#L170) |
| `apm config`, `apm doctor`, `apm view` | **None** found. | absence in the grep above |

The durable machine-readable state is the lockfile, which is plain YAML with a published schema
([lockfile-spec.md](https://github.com/microsoft/apm/blob/main/docs/src/content/docs/reference/lockfile-spec.md)).

Documented exit codes:

| Command | Codes | Source |
| --- | --- | --- |
| `apm install` | `0` success or `--dry-run` preview; `1` install failure (auth error, resolution error, blocked security finding, `--frozen` drift, any reported error); `2` usage error, including no detectable target | [INSTREF#L429-L435](https://github.com/microsoft/apm/blob/main/docs/src/content/docs/reference/cli/install.md#L429) |
| `apm audit` (content scan) | `0` clean; `1` critical findings or failed drift checks; `2` warnings only or usage error; `3` configuration error | [audit.md#L366-L373](https://github.com/microsoft/apm/blob/main/docs/src/content/docs/reference/cli/audit.md#L366) |
| `apm audit --ci` | `0` all checks passed; `1` a check failed | [audit.md#L375-L380](https://github.com/microsoft/apm/blob/main/docs/src/content/docs/reference/cli/audit.md#L375) |
| `apm outdated` | `0` check completed, even with outdated dependencies; `1` no lockfile | [outdated.md#L135-L140](https://github.com/microsoft/apm/blob/main/docs/src/content/docs/reference/cli/outdated.md#L135) |
| `apm doctor` | `0` git and network checks passed; `1` otherwise. The authentication check never changes the exit code. | [doctor.md#L25-L50](https://github.com/microsoft/apm/blob/main/docs/src/content/docs/reference/cli/doctor.md#L25) |
| `apm deps why` | `0`; `1` package not installed or ambiguous; `2` no lockfile | [deps.md#L125](https://github.com/microsoft/apm/blob/main/docs/src/content/docs/reference/cli/deps.md#L125) |

`apm audit --ci` checks the lockfile against the deployed files (presence, hashes, orphans) and
must be run from the directory that holds `apm.yml`; without one it fails `manifest-missing`
([audit.md#L149](https://github.com/microsoft/apm/blob/main/docs/src/content/docs/reference/cli/audit.md#L149),
[audit.md#L355](https://github.com/microsoft/apm/blob/main/docs/src/content/docs/reference/cli/audit.md#L355)).
It is the closest thing to an "is this project in sync" probe with a stable exit code and JSON.
Whether it needs network access or a token on a machine whose `apm_modules/` is empty is
**UNCONFIRMED**; the docs mention a "cold replay" that uses the declared transport
([DEPSDOC#L353-L356](https://github.com/microsoft/apm/blob/main/docs/src/content/docs/consumer/manage-dependencies.md#L353)).

`apm --version` prints one line, `Agent Package Manager (APM) CLI version <version>`, with
` (<build sha>)` appended when a build SHA is known. It goes through a Rich console when one is
available, so a caller should parse the token after `version ` and not match the whole line
([version_output.py#L17-L37](https://github.com/microsoft/apm/blob/main/src/apm_cli/version_output.py#L17)).
Extra lines (Python, platform, install path) appear only with the `verbose_version` experimental
flag.

### 5. Manifest discovery

`apm install` reads `apm.yml` from the **current directory only**. The manifest path is
`get_source_root(scope) / "apm.yml"`, and the source root for project scope is `Path.cwd()`
([scope.py#L147-L162](https://github.com/microsoft/apm/blob/main/src/apm_cli/core/scope.py#L147),
[scope.py#L204-L220](https://github.com/microsoft/apm/blob/main/src/apm_cli/core/scope.py#L204)).
The lockfile, `apm_modules/` and deployed files also go under the current directory
([scope.py#L165-L201](https://github.com/microsoft/apm/blob/main/src/apm_cli/core/scope.py#L165)),
or under `--root DIR` when given
([INSTREF#L72](https://github.com/microsoft/apm/blob/main/docs/src/content/docs/reference/cli/install.md#L72)).

A helper that walks up parent directories exists (`_find_apm_yml`,
[_helpers.py#L751-L768](https://github.com/microsoft/apm/blob/main/src/apm_cli/commands/_helpers.py#L751)),
but at this commit only `apm lock` and `apm update` call it
([lock.py#L202](https://github.com/microsoft/apm/blob/main/src/apm_cli/commands/lock.py#L202),
[update.py#L498](https://github.com/microsoft/apm/blob/main/src/apm_cli/commands/update.py#L498)).
`apm list` and `apm audit --ci` also document the current directory
([list.md#L18](https://github.com/microsoft/apm/blob/main/docs/src/content/docs/reference/cli/list.md#L18),
[audit.md#L149](https://github.com/microsoft/apm/blob/main/docs/src/content/docs/reference/cli/audit.md#L149)).

For a home repo with gitignored child clones this means:

- `apm install` must be run with the home repo root as the working directory. Run inside a child
  clone that has no `apm.yml`, it fails with "No apm.yml found" (§3.3) and does not use the
  parent's manifest.
- Run inside a child clone that versions its own `apm.yml`, it installs into that child only.
- `apm update` and `apm lock` behave differently: from a child clone without `apm.yml` they would
  find and act on the home repo's manifest.

APM has no workspace notion that spans a parent repo and independent child repos. What it has is
for package authors: a "monorepo-hybrid" repo shape with a root `apm.yml` plus per-plugin
`apm.yml` subdirectories, and a `git: parent` sibling reference between packages of one repo
([repo-shapes.md#L103-L114](https://github.com/microsoft/apm/blob/main/docs/src/content/docs/producer/repo-shapes.md#L103),
[manifest-schema.md#L590-L593](https://github.com/microsoft/apm/blob/main/docs/src/content/docs/reference/manifest-schema.md#L590)).
Neither applies to gitignored clones.

### 6. Version, cadence, stability

- **Current release:** `v0.35.1`, published 2026-11-11 (*releases*). The clone at `f574a62` is two
  days newer and its changelog has an `[Unreleased]` section
  ([CHANGELOG.md](https://github.com/microsoft/apm/blob/main/CHANGELOG.md)), so some behaviour
  cited here may not be in `v0.35.1`. No `v0.36.0` tag existed on 2026-11-14.
- **Cadence:** 23 minor releases (`v0.13.0` to `v0.35.0`) between 2026-05-11 and 2026-10-22, about
  one a week, with occasional patch releases (*releases*). The repository was created 2025-09-18.
- **Stability:** the changelog says the project "adheres to Semantic Versioning"
  ([CHANGELOG.md#L5-L6](https://github.com/microsoft/apm/blob/main/CHANGELOG.md#L5)), and the
  version is `0.x`. The only explicit compatibility statement found is in the OpenAPM
  specification, an "editor's Working Draft": "no backward-compatibility guarantee applies until
  version 1.0. Each `0.x` minor MAY introduce breaking changes"
  ([openapm-v0.1.md#L12-L21](https://github.com/microsoft/apm/blob/main/docs/src/content/docs/specs/openapm-v0.1.md#L12)).
  A compatibility policy for the CLI's flags and output was not found in `README.md`,
  `GOVERNANCE.md`, `CONTRIBUTING.md` or the docs: **UNCONFIRMED** that one exists.
- **Install channels:** `brew install apm` (Homebrew core), `curl -sSL https://aka.ms/apm-unix | sh`
  (accepts `@v1.2.3` to pin), pip, WinGet and Scoop
  ([installation.md#L16-L40](https://github.com/microsoft/apm/blob/main/docs/src/content/docs/getting-started/installation.md#L16),
  [installation.md#L85](https://github.com/microsoft/apm/blob/main/docs/src/content/docs/getting-started/installation.md#L85)).
  The PyPI distribution is `apm-cli` and needs Python 3.11 or later
  ([pyproject.toml#L6-L10](https://github.com/microsoft/apm/blob/main/pyproject.toml#L6)).

## B. CLI contract for MoonLink

### 7. How comparable CLIs name this

| Tool | Command | Shape | Scope and state | Source |
| --- | --- | --- | --- | --- |
| gh | `gh extension install <repo>` | noun, then verb | User scope; no manifest. `--pin` for a tag or commit. | *gh help*, https://cli.github.com/manual/gh_extension_install |
| gh | `gh skill install <repository> [<skill[@version]>]` (aliases `gh skill add`, `gh skills`), with `list`, `preview`, `publish`, `search`, `update` | noun, then verb | Exists in gh 2.103.3, marked "in preview and subject to change without notice". `--scope {project\|user}`, default `project`; `--agent`; `--pin`. No manifest or lockfile is mentioned in the help. | *gh help*, https://cli.github.com/manual/gh_skill_install |
| mise | `mise install [TOOL@VERSION]...` | verb | "With no arguments, installs every tool version your config requests that is not installed yet." | https://mise.jdx.dev/cli/install.html |
| Homebrew | `brew bundle` (short for `brew bundle install`), with `check`, `list`, `cleanup`, `dump`, `add`, `remove`, `exec`, `sh`, `env` | noun, then verb | Declarative `Brewfile`: "you can specify the state you wish to reach". `check` reports whether an install would do anything. `exec` runs a command in the Brewfile's environment. | https://docs.brew.sh/Brew-Bundle-and-Brewfile |
| vercel-labs/skills | `npx skills add <source>`, with `list`, `find`, `remove`, `update`, `check`, `init` | verb | Project scope by default, `-g` for all projects. `skills-lock.json` records a hash per project skill; `npx skills experimental_install` restores from it. | https://github.com/vercel-labs/skills |
| Claude Code | `claude plugin install <plugin>`, with `uninstall`, `enable`, `disable`, `update`, `list`, `marketplace add` | noun, then verb | `--scope user\|project\|local`, default `user`. Project scope writes `.claude/settings.json`, which is committed so teammates run the same command. | https://code.claude.com/docs/en/plugins/cli-reference.md |
| uv | `uv sync`, `uv lock`; `uv run` locks and syncs first | verb | Project `uv.lock`. `--locked` errors when the lockfile is stale; `--frozen` uses it without checking. | https://docs.astral.sh/uv/concepts/projects/sync/ |
| devbox | `devbox install` | verb | "Install all packages mentioned in devbox.json". Takes no arguments. | https://github.com/jetify-com/devbox/blob/main/internal/boxcli/install.go |
| APM | `apm install [PACKAGE_REF...]`, `apm update`, `apm audit`, `apm deps list` | verb | §3. | [INSTREF](https://github.com/microsoft/apm/blob/main/docs/src/content/docs/reference/cli/install.md) |

The devbox docs page (`jetify.com/docs/devbox/cli-reference/devbox-install`) returned 404; the
row comes from the command's source.

Patterns:

- **Tools whose whole job is dependencies use a bare verb** (`mise install`, `uv sync`,
  `devbox install`, `apm install`). **Tools that do something else and also manage add-ons put
  them under a noun** (`gh extension`, `gh skill`, `claude plugin`, `brew bundle`). MoonLink is in
  the second group.
- **"Bring this project to the state its manifest declares" is `install` with no arguments** in
  mise, devbox, Homebrew and APM, and `sync` in uv. The read-only counterpart is `check`
  (Homebrew, vercel-labs/skills) or `list`.
- **Project scope is the default** in the newer skill installers (`gh skill`, `npx skills`) and
  an explicit `--scope project` in Claude Code.
- **Running another command inside a prepared environment is `exec` or `run`**
  (`brew bundle exec`, `uv run`).
- None of these tools wraps another package manager's manifest. The nearest precedent is inside
  MoonLink: `moonlink setup` installs `gh` with Homebrew or winget and `moonlink doctor` checks it
  (`internal/setup/gh.go`), while everything gh-specific is left to gh.

### 8. MoonLink's current conventions

Read from `internal/cli/*.go`, `internal/cli/agent_guide.md`, `internal/setup/session.go`,
`internal/doctor/doctor.go` and `GLOSSARY.md` at `5b74afa`.

- **Commands** (`internal/cli/cli.go`): `version`, `init`, `doctor`, `setup` (with `setup ssh`),
  `skill` (`show`, `setup`, `status`, `remove`), `project`, `issue`, `pr`, `today`, and the TUI
  when no command is given.
- **Everything is machine-level or account-level.** No command reads the working directory:
  `internal/` has no `os.Getwd` call outside tests, and `app.Command` has no directory field. A
  command that acts on "the repo I am in" would be the first of its kind.
- **No profile flag on data commands.** "MoonLink picks the profile from the owner in the
  reference you pass" (`agent_guide.md`); `config.ProfileFor(owner)` does the lookup. Only
  `setup` and `setup ssh` take `--profile`, to narrow which profiles they prepare.
- **Tokens per profile without switching accounts.** `gh.Token` runs
  `gh auth token -u <user> --hostname <host>` (`internal/gh/gh.go`). Setup states the rule:
  "MoonLink never switches accounts" (`internal/setup/session.go`).
- **`--json`** exists on `doctor`, `skill status`, `project list`, `project repos`, `today`,
  `issue list`, `issue view`, `issue create`, `issue comment`, `issue assign`, `issue status`,
  `pr list` and `pr view`. It does not exist on `init`, `setup`, `skill setup`, `skill remove`, or
  the `project` writes (`link`, `unlink`, `pin`, `unpin`), which print one line and use the exit
  status (`agent_guide.md`). All JSON goes through `writeJSON`, indented.
- **`setup` previews and asks.** `Session.Edit` shows a file change as a unified diff, asks,
  backs the file up and writes it; `Session.Do` shows a mutating command, asks and runs it;
  `--yes` answers every question; a declined question aborts with exit `1`; a second run changes
  nothing. Setup ends by running doctor. `skill setup` and `skill remove` are the exception: they
  never ask.
- **`doctor` is read-only and per profile.** Checks: `gh_installed`, `logged_in`, `scopes`,
  `sso` (per organization), `ssh_key`, `ssh_alias`, `ssh_upload`, `git_rewrites`,
  `commit_signing`. Each has a status of `pass`, `fail` or `skip` ("a prerequisite check
  failed"), a detail, and the exact commands that fix it. The JSON form is "part of the stable
  `moonlink doctor --json` schema". Any `fail` makes the exit status `1`. Doctor is designed to
  pass "exactly when setup has nothing left to do".
- **Errors:** a failed command prints `Error: ...` on standard error and exits non-zero.
- **Vocabulary.** `GLOSSARY.md` defines **Agent guide** and tells writers to avoid "Skill" for
  it: a skill "is the wrapper an agent installs to reach the guide". The `moonlink skill` group is
  about that one wrapper, installed at user scope (`~/.claude/skills/moonlink-cli`,
  `~/.agents/skills/moonlink-cli`; `internal/skill`). The glossary has no entry for "package" or
  "home repo".

### 9. Three contracts

Constraints taken as settled: the package list lives only in the home repo's versioned `apm.yml`;
install is project scope, never global; MoonLink runs `apm` itself with the token of the profile
that owns the repo, as a thin layer that does not interpret the manifest; MoonLink does not
create home repos or clone child repos; a child repo gets nothing unless it versions its own
`apm.yml`.

One finding from §1.3 refines "the token of the profile that owns the repo". APM chooses the
token by the owner of each **dependency**, not by the repository it runs in. The mechanism that
fits is one `GITHUB_APM_PAT_<OWNER>` per owner of each configured profile, set only in the
environment of the `apm` child process. For the usual case (home repo and packages in the same
organization) this is the same token the owner had in mind. It also covers a manifest that mixes
organizations of two profiles, and it needs neither the home repo's remote nor the manifest to be
read. All three contracts below assume this mechanism wherever MoonLink supplies tokens.

#### (i) No new command group

- **Commands.** None new. `moonlink setup` gains a machine step that installs `apm`
  (`brew install apm` on macOS, a hint elsewhere), like the existing gh step. `moonlink doctor`
  gains an `apm_installed` check. The developer then runs `apm install` in the home repo.
- **Package list.** Home repo `apm.yml`.
- **Doctor.** `apm_installed`: pass with the version, fail with the install command.
- **Problem: token selection.** This contract leaves authentication to APM, and APM cannot pick
  the right account when two accounts share `github.com` (§1.3): it uses the active gh account,
  and a rejected gh token is final. `apm install` works only while the corporate account is the
  active one, or after the developer exports a token variable by hand, for example
  `GITHUB_APM_PAT_ACME="$(gh auth token -u <corp-login>)" apm install`. It therefore conflicts
  with the settled decision that MoonLink supplies the token. It also makes doctor fail for a
  MoonLink user who has no use for APM.

#### (ii) Repo-level noun group: `moonlink packages`

- **`moonlink packages install [-- <apm install flags>]`**, run at the home repo root.
  1. Fails with a clear error when the current directory has no `apm.yml` (APM does not walk up
     either, §5), or when `apm` is not on `PATH`, naming the install command.
  2. For each profile on a GitHub host, fetches its token as MoonLink already does and sets
     `GITHUB_APM_PAT_<OWNER>` for each of the profile's owners. A variable the developer already
     set is left alone.
  3. Runs `apm install` with that environment, attached to the terminal, and exits with APM's
     exit status (`0`, `1` or `2`, §4). Anything after `--` goes to APM unchanged, for example
     `--frozen`, `--dry-run` or `--target`.

  MoonLink does not parse `apm.yml` or `apm.lock.yaml`, never passes `-g`, and writes no state of
  its own. Because APM's install has no JSON output (§4), this command has no `--json`.
- **`moonlink packages status [--json]`**, read-only, same directory. Reports what MoonLink can
  know without interpreting APM's files: `apm` found and its version, or the command that
  installs it; whether `apm.yml` and `apm.lock.yaml` exist here; and which owners would get a
  token from which profile (names only). Whether the deployed files match the lockfile stays
  APM's question (`apm audit --ci`), and can be added later as one more line that reports that
  command's exit status.
- **Package list.** Home repo `apm.yml`.
- **Doctor.** Unchanged. Doctor stays per profile and independent of the working directory, and
  its existing checks (logged in, scopes, SSO) are already the prerequisites of the tokens this
  command passes. `packages status` is where `apm` is reported, so a machine without APM does not
  fail doctor.
- **Naming.** "Package" is APM's own noun and does not collide with `moonlink skill`, which
  stays the group for MoonLink's own wrapper. `GLOSSARY.md` would gain **Package** and
  **Home repo**. A variant with the same behaviour and a smaller surface is a pass-through,
  `moonlink apm <any apm arguments>`, in the style of `brew bundle exec` and `uv run`: it also
  covers `apm update`, `apm outdated` and `apm audit` with the right tokens, at the price of
  naming the tool in MoonLink's interface and having no place for `status`.

#### (iii) A `setup` sub-step: `moonlink setup packages`

- **Command.** `moonlink setup packages`, beside `moonlink setup ssh`: installs `apm` if missing
  (previewed, as setup does), then runs `apm install` in the current directory with the same
  environment as (ii). Plain `moonlink setup` would install `apm` but not run the project
  install.
- **Package list.** Home repo `apm.yml`.
- **Doctor.** `apm_installed` as in (i). Nothing repo-level, because doctor has no working
  directory.
- **Problem: it mixes two levels.** Every other setup step prepares the machine for a profile,
  runs about once, and is verified by doctor. A package install belongs to one repository and is
  repeated after every pull that changes `apm.yml` or the lockfile. `moonlink setup packages`
  would be the only setup step whose result depends on the working directory, that doctor cannot
  verify, and that is expected to be re-run routinely. It would also break "doctor passes exactly
  when setup has nothing left to do".

#### Comparison

| Criterion | (i) no command | (ii) `packages` | (iii) `setup packages` |
| --- | --- | --- | --- |
| Simplest thing that meets the requirements | Least code, but does not meet the token requirement | One new group, two commands, no state | One command, but bends what setup means |
| Project scope, not global | Depends on what the developer types | Enforced: runs in the home repo, never passes `-g` | Same as (ii) |
| Token selection with two accounts | **Fails** unless the corporate account is active or the developer exports a variable (§1.3) | Solved with per-owner variables in the child environment | Same as (ii) |
| No duplicated APM state | Yes | Yes | Yes |
| Clash with `moonlink skill` | None | None; needs two glossary entries | None, but overloads `setup` |
| Doctor | New check that fails for users without APM | Unchanged | New check as in (i) |
| Fits existing conventions | Yes | First command that depends on the working directory | Setup step that is repo-level and recurring |

#### Recommendation

**Contract (ii): `moonlink packages install` and `moonlink packages status`.**

1. It is the only one that satisfies both settled decisions at once. APM cannot choose between
   two gh accounts on one host, so MoonLink has to supply the token, and (i) does not.
2. The work is small and uses what exists: `Profile.Owners()`, `gh.Token`, and `app.Command`
   with `Env` and `Interactive`. The token never reaches a file or the developer's shell.
3. A repo-level, repeatable action gets its own repo-level place, as it does in `gh skill`,
   `claude plugin` and `brew bundle`, and `setup` and `doctor` keep their meaning.
4. It holds no state and reads no APM file, so it cannot drift from `apm.yml` or the lockfile.

Start with `packages install` alone if the smallest first increment is wanted; `status` adds no
capability, only a diagnosis.

**Main risk.** MoonLink would depend on the behaviour of a `0.x` tool that ships about weekly
and states no compatibility policy for its CLI (§6): specifically on `GITHUB_APM_PAT_{ORG}`
ranking above every other source, on `apm install` reading `apm.yml` from the working directory,
and on its exit codes. If the precedence changed, installs would start using the wrong account or
failing, with nothing in MoonLink's code having changed. Keeping the layer to "set variables, run
`apm install`, return its status" limits what can break, and a live check in `verify-moonlink`
against a private package would catch it.

Secondary points to settle when this is built:

- The tokens passed are gh OAuth tokens with MoonLink's scopes (`repo`, `read:org`, `project`,
  `admin:public_key`, `admin:ssh_signing_key`; `internal/gh/gh.go`), wider than the read-only
  fine-grained PAT that APM's docs describe
  ([AUTHDOC#L185-L198](https://github.com/microsoft/apm/blob/main/docs/src/content/docs/getting-started/authentication.md#L185)).
  APM would use the active account's gh token of the same breadth by default (§1.1, order 5), so
  this widens which account is exposed, not what kind of token. APM blocks variables whose names
  match `TOKEN`, `SECRET`, `PAT` and similar from package lifecycle scripts
  ([lifecycle-scripts.md#L183-L184](https://github.com/microsoft/apm/blob/main/docs/src/content/docs/enterprise/lifecycle-scripts.md#L183)).
- The per-owner variable has no host in its name (§1.3). Two profiles on different hosts that
  share an organization name need a rule; skipping the variable for the second one and saying so
  is enough.
- A home repo should set `targets:` in `apm.yml`, or `apm install` exits `2` on a clone with no
  agent marker files (§3.1).
- The home repo's `.gitignore` already lists the child clones; APM adds `apm_modules/` to it on
  the first install (§3.1), which is a change to commit.
