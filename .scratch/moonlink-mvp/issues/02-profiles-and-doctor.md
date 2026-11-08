# 02: Profiles, per-profile tokens, and read-only doctor

**What to build:** The user defines profiles in `moonlink/config.yaml` (host + gh account + organizations). MoonLink obtains each profile's token with `gh auth token -u <user>` (never `gh auth switch`). `moonlink doctor` reports, per profile, whether gh is installed, logged in, has the required scopes, and has SSO authorized for each organization, without changing anything.

**Blocked by:** 01

**Status:** ready-for-agent

- [ ] Config file is loaded from the user config dir; a missing file yields a helpful message, not a crash
- [ ] Two profiles on the same host resolve to different tokens
- [ ] `moonlink doctor` prints a pass/fail checklist per profile; `--json` emits the same as structured data
- [ ] Missing scopes and missing gh are reported with the fix command to run
- [ ] `doctor` makes no writes and runs no mutating commands (asserted via the recording command runner)
