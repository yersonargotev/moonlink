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

**Status:** ready-for-agent

- [ ] Missing scopes trigger `gh auth refresh -s …` instead of a full re-login
- [ ] `insteadOf` rules route `git@<host>:<org>/` to the profile alias; existing rules are preserved
- [ ] Commit signing is configured (`gpg.format ssh`, signing key, `commit.gpgsign`) only after confirmation
- [ ] `mlk` alias installation is optional and shell-aware (zsh/bash/fish/PowerShell)
- [ ] The full flow is idempotent against a temp home; it ends with `doctor` all-green on the fake system

## Comments

Decision (user): gh only refreshes scopes for the active account, and MoonLink never runs `gh auth switch`. So setup runs `gh auth refresh -h <host> -s …` only when the profile's account is the active gh account for that host; otherwise it prints the exact commands for the user to run (switch, refresh, switch back) and continues.
