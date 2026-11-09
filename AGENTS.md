# MoonLink

Terminal UI and CLI for viewing and managing GitHub Projects (v2), issues, and pull requests across organizations, built on `gh` authentication. Go, Bubble Tea, Bubbles, Lip Gloss, Cobra, go-gh.

## Agent skills

### Issue tracker

Issues and specs live as GitHub issues in `yersonargotev/moonlink` (via `gh`). See `docs/agents/issue-tracker.md`.

### Triage labels

Default five-role vocabulary (`needs-triage`, `needs-info`, `ready-for-agent`, `ready-for-human`, `wontfix`). See `docs/agents/triage-labels.md`.

### Verification

- After implementing a change to the CLI or TUI, prove it live with the `verify-moonlink` skill before calling it done or opening a PR, and put its evidence in the PR. Green `go test` is not enough; the tests use fakes.
- In the same branch, keep `verify-moonlink` current: when a change adds, changes, or removes user-facing behavior, follow `.claude/skills/maintain-verification-skill/SKILL.md` for the affected features (feature files, recipes, helper commands) and re-drive them live. That skill is manual-only, so read its file rather than invoking it.

### Domain docs

Single-context: `GLOSSARY.md` and `docs/adr/` at the repo root. See `docs/agents/domain.md`.
