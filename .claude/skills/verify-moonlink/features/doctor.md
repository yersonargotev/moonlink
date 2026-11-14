# Doctor

`moonlink doctor` reports, per profile and without changing anything, the health of six things: gh, login, scopes, SSO per organization, SSH key and alias, and git rewrites and commit signing. After the profiles it reports the machine's optional tools (`apm`) under `Optional`; those pass or warn and never fail the run. `--json` prints the same report as a stable schema. It exits non-zero when any check fails.

## Sub-features

- `doctor-gh` covers gh installed, account logged in, and the required scopes, with a `gh auth refresh` fix line when any are missing.
- `doctor-sso` reports SSO per organization. The profile's own user login is skipped, because user accounts have no SAML SSO.
- `doctor-ssh-git` covers the SSH key, host alias, key on GitHub, git rewrites, and signing, each with a `moonlink setup --profile <name>` fix line.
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
  - A scopes line: `✓` with all required scopes, or `✗ scopes: missing ...` with a `run: gh auth refresh ...` line.
  - No `SSO <user>` line when the project owner is the user.
  - `✗` SSH, alias, git-rewrite, and signing lines, each pointing at `moonlink setup --profile sandbox`, because the disposable HOME has no `~/.ssh` or git config.
  - An `Optional` heading with one `apm installed` line, `✓` or `!`.
  - Exit code `1`, and the last line is `Some checks failed.`.
- **JSON.** Run `scripts/moonlink-verify cli doctor-json -- doctor --json`. stdout parses as JSON with `ok: false` and one profile named `sandbox`, whose checks have the ids `gh_installed`, `logged_in`, `scopes`, `sso` (per org, with `org`), `ssh_key`, `ssh_alias`, `ssh_upload`, `git_rewrites`, and `commit_signing`. Each check has a `status` and a `detail`. A top-level `optional` array holds one check with the id `apm_installed` and the status `pass` or `warn`.
- **Read-only.** After the report, run `find "${TMPDIR%/}/moonlink-verify/runs/$MOONLINK_VERIFY_RUN_ID/home" -type f -newer "${TMPDIR%/}/moonlink-verify/evidence/$MOONLINK_VERIFY_RUN_ID/doctor.cmd"` (adjust the paths if you set `MOONLINK_VERIFY_ROOT`). It prints nothing: doctor wrote no file.

## Gotchas

- Failing SSH and git checks are expected in the disposable HOME. Prove them as reported failures, never by running `moonlink setup`, which the helper refuses.
- Doctor wants `admin:public_key` and `admin:ssh_signing_key` as well. A sandbox account without them reports `✗ scopes`. Do not run `gh auth refresh` to fix it during verification. Ask the user.
- Doctor is a feature under test. The skill's own `scripts/moonlink-verify doctor` is the readiness check.
