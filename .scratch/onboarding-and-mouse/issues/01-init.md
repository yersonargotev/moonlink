# 01: `moonlink init` writes a starting config from gh accounts

**What to build:** `moonlink init` and the `no config file` hint. See spec: `.scratch/onboarding-and-mouse/spec.md`.

**Blocked by:** None (can start immediately)

**Status:** resolved

- [x] `GitHub.Organizations(auth)` lists the account's organization logins (`GET /user/orgs`, all pages); fake supports it
- [x] One profile per `gh auth status` account, every host, named after the login, `organizations` without the own login, no `pinned`
- [x] Preview the YAML and confirm; `-y/--yes` skips the prompt
- [x] Refuses when the config exists (exit 1, file untouched)
- [x] Organizations unreadable → `organizations: []` and a warning with the refresh command
- [x] Shared organization → kept on the first account, warning
- [x] No accounts → exit 1, nothing written, tells to run `gh auth login`
- [x] Ends with next steps (`setup`, `doctor`, `project list`, `project pin`)
- [x] `no config file` error names `moonlink init`
