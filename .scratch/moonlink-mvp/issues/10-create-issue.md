# 10: Create an issue in a project

**What to build:** `n` opens a form (repository from the project's repos, title, body, optional initial status). Submitting creates the issue, adds it to the current project, sets the status, assigns the user, and selects it in the list. `moonlink issue create --project <owner>/<n> --repo <r> --title <t> [--body] [--status] --json` does the same.

**Blocked by:** 04

**Status:** ready-for-agent

- [ ] Repository choices come from repos already present in the project
- [ ] Created issue is added to the project and gets the chosen status
- [ ] A partial failure (created but not added to the project) is reported with the issue URL
- [ ] CLI prints the created issue (key, URL) and supports `--json`
