# 13: Project verification skill

**What to build:** Run `create-verification-skill` to generate a project-local skill that builds MoonLink and drives the real binary against real GitHub (a sandbox project): CLI `--json` commands, the TUI via a terminal harness, and a status change round-trip. Its feature map is kept current with `maintain-verification-skill`.

**Blocked by:** 06, 08

**Status:** resolved

- [x] Generated skill lives in the repo and documents prerequisites (gh logged in, sandbox project)
- [x] Verifies `today --json`, `issue list --json`, the TUI launching and rendering, and `issue status` round-trip
- [x] Mutating checks only touch the configured sandbox project

## Comments

- Skill: `.claude/skills/verify-moonlink/`. `SKILL.md` covers prerequisites, launch, doctor, drive, evidence, and cleanup. `features/` maps today, issue list, the TUI, status changes, and doctor. All of it runs through the helper `scripts/moonlink-verify`, which is bash 3.2 compatible.
- The sandbox is configured through `MOONLINK_VERIFY_USER`, `MOONLINK_VERIFY_PROJECT`, `MOONLINK_VERIFY_ITEM`, and `MOONLINK_VERIFY_STATUS` (plus optional `_HOST` and `_ROOT`). Nothing is hardcoded to one user (story 45).
- Isolation: each run gets a disposable HOME, a built binary, and a private tmux socket under `$TMPDIR/moonlink-verify/runs/<id>`. Go ignores XDG on macOS, so the config lives at `home/Library/Application Support/moonlink/config.yaml`. On macOS, `home/Library/Keychains` is symlinked to the real keychain dir, because gh's keyring lookup follows `$HOME`. `GH_CONFIG_DIR` is resolved from the caller's environment and passed through unchanged.
- Safety: the helper refuses `issue status` without `--project <sandbox>`. It refuses assign, comment, and create unless they are listed in `MOONLINK_VERIFY_ALLOW`, and it always refuses `moonlink setup`. It snapshots each item's Status before any change, and `cleanup` restores the snapshots and verifies them through gh, keeping the run dir if a restore fails.
- Proven live against `yersonargotev/2` (run `proof-1`, on 44a5f0d plus the doctor fix). It covered: setup, doctor, `today --json` (mine and all) and the table, `issue list --json` (mine and all) and the table, `pr list --json`, `moonlink doctor` and `doctor --json` (read-only, no files written), and the TUI (launch with auto-selected pin, scope, `j`, `enter`/`esc` detail focus, the Today and PRs tabs, and `q` exit 0). It also covered two round-trips on `dots#484`, Todo → In Progress → Todo: one through the TUI `s` picker and one through `issue status`, with the second confirmed in `today --json`. Every change was confirmed through `gh project item-list`, and the final statuses are #560 In Progress, #504 Todo, and #484 Todo. Evidence: `$TMPDIR/moonlink-verify/evidence/proof-1/`.
- Bug found live and fixed test-first: doctor, and setup's SSO step, checked SSO for the profile's own user login when it was listed under `organizations`, as `config.Example` suggests. The check failed with "organization X not found". `Profile.SSOOrgs()` now excludes the user login. Test: `TestDoctorSkipsSSOForTheProfilesOwnLoginListedAsAnOrganization`.
- Known limits: the sandbox has no PRs and no assigned items. The PR list and the mine scope were therefore only proven empty, and `Done since yesterday` was empty.
