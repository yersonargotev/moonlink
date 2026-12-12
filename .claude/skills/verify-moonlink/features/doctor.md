# Doctor

`moonlink doctor` reports, per profile and without changing anything, the health of six things: gh, login, scopes, SSO per organization, SSH key and alias, and git rewrites and commit signing. Each check belongs to an area: `api` (gh, login, the API scopes `repo`, `read:org`, `project`, and SSO), which MoonLink's reads and writes need, or `git` (the setup-only scopes `admin:public_key` and `admin:ssh_signing_key`, SSH, rewrites, and signing), which only git over SSH needs. The human output lists each profile's `git` checks under a `Git over SSH` subheading. After the profiles it reports the machine's optional tools (`apm`) under `Optional`; those pass or warn and never fail the run. `--json` prints the same report as a stable schema, with `area` on each profile check and `apiOk` per profile and at the root (true when every `api` check passed). It exits non-zero when any check fails, whatever `apiOk` says.

## Sub-features

- `doctor-gh` covers gh installed, account logged in, and the API scopes (`scopes`), with a `gh auth refresh` fix line when any are missing.
- `doctor-sso` reports SSO per organization. The profile's own user login is skipped, because user accounts have no SAML SSO.
- `doctor-ssh-reuse` finds an SSH key made without MoonLink, the way `moonlink setup` reuses it: a `~/.ssh/config` Host for the profile's host whose key is one of the account's authentication keys, else such a key pair in `~/.ssh`. The `SSH key` line names where the key came from, and a Host that is the bare host needs no git rewrite.
- `doctor-signing-reuse` finds SSH commit signing made without MoonLink, the way `moonlink setup` reuses it. It reads the global git config and the files its `include` and `includeIf` sections include, and passes `commit_signing` when the `user.signingkey` there is one of the account's signing keys. The detail names the key and the include it comes from; a `gitdir:` include says it applies by directory. A key that is not on the account fails, naming that key. When commits are signed with another key than the SSH key, `ssh_upload` checks authentication only.
- `doctor-ssh-git` covers, under `Git over SSH`, the setup-only scopes (`git_scopes`, fixed with `gh auth refresh`), and the SSH key, host alias, key on GitHub, git rewrites, and signing, each with a `moonlink setup --profile <name>` fix line.
- `doctor-api-ok` reports `area` on every profile check and `apiOk` per profile and at the root, true when only `git` checks fail; `ok` and the exit status still mean every check passed.
- `doctor-apm` reports `apm` under `Optional`; [packages.md](./packages.md) drives it with and without `apm`.
- `doctor-readonly` makes no file writes and runs only read-only commands.

## How to get to it (user POV)

- Run `moonlink doctor [--json]` in a terminal.

## Driving it with moonlink-verify

Preconditions:

- Baseline preconditions hold.

- **Report.** Run `scripts/moonlink-verify cli doctor -- doctor`. stdout starts with `sandbox (<user> on <host>)` and then shows the following lines:
  - `✓ gh installed`.
  - `✓ logged in: <user> on <host>`.
  - A scopes line: `✓ scopes: repo, read:org, project`, or `✗ scopes: missing ...` with a `run: gh auth refresh ...` line.
  - No `SSO <user>` line when the project owner is the user.
  - A `  Git over SSH` subheading after those lines, and under it, indented four spaces: a `git scopes` line (`✓ git scopes: admin:public_key, admin:ssh_signing_key`, or `✗` with a `run: gh auth refresh ...` line), then `✗` SSH key, alias, git-rewrite, and signing lines, each pointing at `moonlink setup --profile sandbox`, because the disposable HOME has no `~/.ssh` or git config.
  - An `Optional` heading with one `apm installed` line, `✓` or `!`.
  - Exit code `1`, and the last line is `Some checks failed.`.
- **JSON.** Run `scripts/moonlink-verify cli doctor-json -- doctor --json`. stdout parses as JSON with `ok: false` and `apiOk: true`, and one profile named `sandbox` with `ok: false` and `apiOk: true`, whose checks have, in order, the ids `gh_installed`, `logged_in`, `scopes`, `sso` (per org, with `org`), all with `area: "api"` and `status: "pass"`, then `git_scopes`, `ssh_key`, `ssh_alias`, `ssh_upload`, `git_rewrites`, and `commit_signing`, all with `area: "git"`. Each check has a `status` and a `detail`. A top-level `optional` array holds one check with the id `apm_installed`, no `area`, and the status `pass` or `warn`. Exit code `1`: only `git` checks failed, so `apiOk` is true while `ok` is false.
- **Reused SSH key.** Seed the disposable HOME's `~/.ssh` with the public half of a key the sandbox account has for authentication and signing, and a placeholder private file (doctor only checks it exists). Pick the key with `GH_TOKEN=$(gh auth token -u "$MOONLINK_VERIFY_USER") gh api user/ssh_signing_keys --jq '.[0].key'` and check that `gh api user/keys` lists it too. Then, with `H="${TMPDIR%/}/moonlink-verify/runs/$MOONLINK_VERIFY_RUN_ID/home"`, write `$H/.ssh/id_verify` (any text) and `$H/.ssh/id_verify.pub` (that key), and drive these states, each with `scripts/moonlink-verify cli <label> -- doctor`:
  - `$H/.ssh/config` holding `Host gh-verify`, `HostName github.com`, `IdentityFile ~/.ssh/id_verify`, and `IdentitiesOnly yes`: `✓ SSH key: ~/.ssh/id_verify (from Host gh-verify)`, `✓ SSH alias: Host gh-verify`, `✓ key on GitHub: authentication and signing`, and `✗ git rewrites` (no rule yet).
  - The config holding only `Host github.com` and `IdentityFile ~/.ssh/id_verify`: the key and alias lines name `Host github.com`, and `✓ git rewrites: not needed, Host github.com uses ~/.ssh/id_verify`.
  - No config file: `✓ SSH key: ~/.ssh/id_verify (an authentication key of the account)` and `✗ SSH alias`, which setup fixes by writing `Host github.com-sandbox`.
  - Control: a `.pub` on no account (any other ed25519 public key) with the first config falls back to MoonLink's naming: `✗ SSH key: no key at ~/.ssh/id_ed25519_sandbox`.

  Remove `$H/.ssh` afterwards, so later recipes see the usual disposable HOME. Copy only the public half of the key; never copy a private key into the run.
- **Reused signing.** Pick a signing key of the sandbox account with `GH_TOKEN=$(gh auth token -u "$MOONLINK_VERIFY_USER") gh api user/ssh_signing_keys --jq '.[0].key'`. With `H` as above, write it to `$H/.ssh/id_verify_signing.pub` (public half only), and write `$H/.gitconfig` with `[includeIf "hasconfig:remote.*.url:git@github.com:$MOONLINK_VERIFY_USER/**"]` and `path = ~/.gitconfig-sign`. Write `$H/.gitconfig-sign` with `[gpg] format = ssh`, `[commit] gpgsign = true`, and `[user] signingkey = ~/.ssh/id_verify_signing.pub`, one key per line under its section. Then drive these states, each with `scripts/moonlink-verify cli <label> -- doctor`:
  - As written: `✓ commit signing: SSH key ~/.ssh/id_verify_signing.pub, from includeIf "hasconfig:remote.*.url:git@github.com:<user>/**" (~/.gitconfig-sign)`.
  - `signingkey` pointing at a `.pub` on no account (any other ed25519 public key): `✗ commit signing: <that path> (from includeIf "hasconfig:…" (~/.gitconfig-sign)) is not a signing key of <user>; commits show as Unverified`, with the `moonlink setup --profile sandbox` fix line.
  - The include's condition changed to `gitdir:~/work/`, with the signing key restored: the same `✓` line, naming `includeIf "gitdir:~/work/"` and ending `, which applies by directory`.
  - Add `$H/.ssh/id_verify` (any text), `$H/.ssh/id_verify.pub` holding an authentication key of the account (`gh api user/keys`) that is not the signing key, and `$H/.ssh/config` with `Host gh-verify`, `HostName github.com`, `IdentityFile ~/.ssh/id_verify`, `IdentitiesOnly yes`: `✓ key on GitHub: authentication (commits are signed with ~/.ssh/id_verify_signing.pub)`. Skip this state when the account has no such second key.

  Remove `$H/.ssh`, `$H/.gitconfig`, and `$H/.gitconfig-sign` afterwards. Never copy a private key into the run.
- **Read-only.** After the report, run `find "${TMPDIR%/}/moonlink-verify/runs/$MOONLINK_VERIFY_RUN_ID/home" -type f -newer "${TMPDIR%/}/moonlink-verify/evidence/$MOONLINK_VERIFY_RUN_ID/doctor.cmd"` (adjust the paths if you set `MOONLINK_VERIFY_ROOT`). It prints nothing: doctor wrote no file.

## Gotchas

- Setup's reuse of hand-made signing (writing no signing config, uploading the SSH key for authentication only) cannot be driven here either; doctor's `doctor-signing-reuse` states prove the shared resolution, and setup's path is proved by a manual run on a real machine recorded in the PR.
- Setup's interactive key choice (no key on the account yet, several key pairs in `~/.ssh`) cannot be driven here, since the helper refuses `moonlink setup`. Prove it with a manual run on a real machine and record that run in the PR.
- Failing SSH and git checks are expected in the disposable HOME. Prove them as reported failures, never by running `moonlink setup`, which the helper refuses.
- Doctor wants `admin:public_key` and `admin:ssh_signing_key` as well, in `git_scopes`. A sandbox account without them reports `✗ git scopes` and keeps `apiOk: true`; one without `repo`, `read:org`, or `project` reports `✗ scopes` and `apiOk: false`. Do not run `gh auth refresh` to fix either during verification. Ask the user.
- `apiOk` true and `ok` false is the expected state in the disposable HOME. `apiOk` false there means the sandbox login or its API scopes broke: stop and report it.
- Doctor is a feature under test. The skill's own `scripts/moonlink-verify doctor` is the readiness check.
