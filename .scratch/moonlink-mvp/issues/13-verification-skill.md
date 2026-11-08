# 13: Project verification skill

**What to build:** Run `create-verification-skill` to generate a project-local skill that builds MoonLink and drives the real binary against real GitHub (a sandbox project): CLI `--json` commands, the TUI via a terminal harness, and a status change round-trip. Its feature map is kept current with `maintain-verification-skill`.

**Blocked by:** 06, 08

**Status:** ready-for-agent

- [ ] Generated skill lives in the repo and documents prerequisites (gh logged in, sandbox project)
- [ ] Verifies `today --json`, `issue list --json`, the TUI launching and rendering, and `issue status` round-trip
- [ ] Mutating checks only touch the configured sandbox project
