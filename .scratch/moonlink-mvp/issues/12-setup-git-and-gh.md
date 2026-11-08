# 12: `setup` gh, auth, git rewrites, signing, alias

**What to build:** `moonlink setup` runs the full flow per profile:
1. Verify or install gh (brew/winget, or print instructions on Linux).
2. `gh auth login` with the required scopes for the profile's account.
3. Guide SSO authorization for each organization.
4. Run the SSH step (ticket 11).
5. Add per-organization `url.<alias>.insteadOf` rules to the global git config.
6. Configure SSH commit signing with the profile key.
7. Optionally install the `mlk` alias.

Finish with a `doctor` run. It uses the same preview, backup, and idempotence guarantees as ticket 11.

**Blocked by:** 11

**Status:** resolved

- [x] Missing scopes trigger `gh auth refresh -s …` instead of a full re-login
- [x] `insteadOf` rules route `git@<host>:<org>/` to the profile alias; existing rules are preserved
- [x] Commit signing is configured (`gpg.format ssh`, signing key, `commit.gpgsign`) only after confirmation
- [x] `mlk` alias installation is optional and shell-aware (zsh/bash/fish/PowerShell)
- [x] The full flow is idempotent against a temp home; it ends with `doctor` all-green on the fake system

## Comments

Decision (user): gh only refreshes scopes for the active account, and MoonLink never runs `gh auth switch`. So setup runs `gh auth refresh -h <host> -s …` only when the profile's account is the active gh account for that host; otherwise it prints the exact commands for the user to run (switch, refresh, switch back) and continues.

Implementation notes:

- `moonlink setup [--profile] [--yes]` (internal/cli/setup.go) runs `setup.GH` once, then per profile `setup.Auth` → `setup.SSH` → `setup.Rewrites` → `setup.Signing`, then `setup.MlkAlias`, and ends with `doctor.Run` (exit 1 if it fails). `setup ssh` is unchanged.
- gh install: `brew install gh` (macOS), `winget install --id GitHub.cli --exact --source winget` (Windows), install-docs link on Linux (error).
- Auth: login is interactive `gh auth login -h <host> -p ssh --skip-ssh-key -w -s <scopes>`. Missing scopes and SSO use interactive `gh auth refresh -h <host> [-s …]` only for the active account. Otherwise setup prints `doctor.RefreshCommands` (now exported), skips the rest of that profile, and continues with the next one. SSO prints `https://<host>/orgs/<org>/sso` per org before the refresh.
- Git config file: `~/.gitconfig`, or `$XDG_CONFIG_HOME/git/config` when only that one exists (what `git config --global` writes). Edited as text through `Session.Edit`, so it gets a diff preview, a confirmation, and a backup. A minimal parser (gitconfig.go) reads the existing entries. Includes are not followed.
- Rewrites: `[url "git@<alias>:<owner>/"] insteadOf = git@<host>:<owner>/` for each `Profile.Owners()` (orgs plus the user's own login). When a prefix already has an insteadOf rule, that rule is kept and no duplicate is added.
- Signing is per profile, not global, because two profiles can share a host. `<config dir>/moonlink/git/<profile>.gitconfig` sets `user.signingkey` (absolute .pub path), `gpg.format ssh`, and `commit.gpgsign true`. The global config includes it through `includeIf "hasconfig:remote.*.url:…"` for `git@<alias>:**` and for each owner's `git@<host>:<owner>/**` and `https://<host>/<owner>/**`. This needs git 2.36 or later. Repos of other accounts are unaffected.
- mlk alias: the shell comes from `$SHELL` (zsh → `$ZDOTDIR`/~/.zshrc, bash → ~/.bashrc, fish → config.fish, pwsh → ~/.config/powershell profile). Windows without `$SHELL` uses ~/Documents/PowerShell/Microsoft.PowerShell_profile.ps1. Declining skips the alias without aborting. An existing `mlk` definition is left alone.
- Port: `System.Getenv` was added (fake: `SetEnv`; the environment starts empty).
- Not verified against real tools: the gh login flags combined with `-w`, `gh auth status --json hosts` on a machine with no accounts, whether `gh auth refresh` grants SSO, `hasconfig` includeIf combined with insteadOf on real git, and the PowerShell profile path under OneDrive-redirected Documents.

- Review fix (per the decision above, "and continues"): for an inactive account setup prints the switch/refresh/switch-back commands and continues that profile: key, agent, alias, rewrites, and signing are set up; only the key upload is skipped (saying so) while `admin:public_key` or `admin:ssh_signing_key` is missing. `doctor.RefreshCommands` moved to `gh.RefreshCommands`.
