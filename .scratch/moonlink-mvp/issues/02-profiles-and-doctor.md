# 02: Profiles, per-profile tokens, and read-only doctor

**What to build:** The user defines profiles in `moonlink/config.yaml` (host + gh account + organizations). MoonLink obtains each profile's token with `gh auth token -u <user>` (never `gh auth switch`). `moonlink doctor` reports, per profile, whether gh is installed, logged in, has the required scopes, and has SSO authorized for each organization, without changing anything.

**Blocked by:** 01

**Status:** resolved

- [x] Config file is loaded from the user config dir; a missing file yields a helpful message, not a crash
- [x] Two profiles on the same host resolve to different tokens
- [x] `moonlink doctor` prints a pass/fail checklist per profile; `--json` emits the same as structured data
- [x] Missing scopes and missing gh are reported with the fix command to run
- [x] `doctor` makes no writes and runs no mutating commands (asserted via the recording command runner)

## Comments

Implementation notes:

- Packages: `internal/config` (YAML load, `Profile{Name, Host, User, Organizations}`, host defaults to github.com, unknown keys rejected), `internal/gh` (read-only gh CLI wrappers: `Version`, `Status`, `Token`, `RequiredScopes`, `MissingScopes`), `internal/doctor` (checks and `Report`, reusable by setup), `internal/github` (go-gh adapter for the `GitHub` port).
- Ports: `System` gained `ConfigDir()` and `ReadFile()`; `GitHub` gained `OrgAccess(ctx, app.Auth{Host, Token}, org)`. Every GitHub call takes an explicit `app.Auth`.
- SSO detection queries `organization(login){projectsV2(first:1){totalCount}}` and treats a GraphQL `FORBIDDEN` mentioning SAML (or an `X-GitHub-SSO: required` header) as SSO required. Not yet verified against a real SAML-enforced org.
- `doctor` exits 1 when any check fails; the CLI returns `exitCode(n)` to exit without printing an error.

- Review fixes: doctor now also checks, per profile, the SSH key, its Host alias, the key on GitHub as authentication and signing key, the insteadOf rules, and commit signing (`ssh_key`, `ssh_alias`, `ssh_upload`, `git_rewrites`, `commit_signing`), through setup's read-only detection in `internal/setup/inspect.go`; each failure's fix is `moonlink setup --profile <name>`. The gh install hint follows the OS (`setup.GHInstall`): brew, winget, or the install docs on Linux. The login hint is the same `gh.LoginCommand` setup runs.
