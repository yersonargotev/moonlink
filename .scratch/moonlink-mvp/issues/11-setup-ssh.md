# 11: `setup` SSH per profile

**What to build:** `moonlink setup ssh [--profile]` generates a passphrase-protected ed25519 key per profile (named per profile), adds it to the agent/keychain for the OS, uploads it via gh as both an authentication and a signing key, and writes a `Host <host>-<profile>` alias block to the SSH config. If an alias already points to the same host with an existing key, it is reused instead of duplicated. Every file change is previewed as a diff and confirmed, files are backed up first, and re-running makes no changes.

**Blocked by:** 02

**Status:** ready-for-agent

- [ ] Key generation, agent add, and gh upload go through the `System` command runner (asserted in tests)
- [ ] An existing matching alias is detected and reused; no duplicate block is written
- [ ] A diff preview and confirmation precede every write; `--yes` skips confirmation for automation
- [ ] Backups are created before modifying SSH config
- [ ] A second run against the same temp home produces no changes
- [ ] macOS keychain, Linux ssh-agent, and Windows OpenSSH agent paths are covered by per-OS branches
