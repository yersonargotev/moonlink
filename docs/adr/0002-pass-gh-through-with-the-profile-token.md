---
status: accepted
---

# Pass gh through with the profile's token

Coding agents work inside repositories that belong to different gh accounts on the same host, often
at the same time, and they need to create, list, and read pull requests and issues as the account
that owns the repository. gh chooses its token by host only, never by directory or repository
owner, and `gh auth switch` rewrites the global `hosts.yml` without a lock, so parallel agents can
act as each other's account. `moonlink gh <gh arguments>` runs the real `gh` with `GH_HOST` and `GH_TOKEN`
(`GH_ENTERPRISE_TOKEN` on GitHub Enterprise Server) set, for that child process alone, to the token of the profile that owns the repository: the owner of
`-R`/`--repo` or `GH_REPO` when given, otherwise of the `origin` remote of the working directory, with an SSH
alias resolved to its host. An owner in no profile fails rather than falling back to the active
account, and the profile's token replaces any `GH_TOKEN` already exported. Every other argument,
standard input, output, and the exit code pass through untouched.

The research behind this is in [`docs/research/agents-multi-account.md`](../research/agents-multi-account.md).

## Considered Options

- **direnv exporting `GH_TOKEN` per directory.** Rejected: its zsh hook does not run in the
  non-interactive shells agents use, the token reaches every child process, and Copilot CLI reads
  the same variable as its own login.
- **Per-agent settings.** Rejected: Claude Code, Codex, and Copilot each need their own mechanism,
  and the ones that take only literal values mean pasting tokens into plain-text files.
- **MoonLink commands for each pull request flow (`pr create`, checks, diff, …).** Rejected: it
  means reimplementing gh's flows, including push and branch handling, that agents already know.
- **`GH_REPO` as the only way to choose a profile without a repository.** Rejected: commands that
  name no repository (`gh api`, `gh search`) or name it only positionally (`gh repo view
  <owner>/<repo>`) take no `-R`, and an environment variable is undocumented and easy to miss. A
  leading `moonlink gh --profile <name>` chooses the profile instead, with the `--profile` rule of
  `assign` and `comment`: it decides when no repository resolves or no profile includes the
  owner, and is refused when a profile includes it, even when it names that profile. Like them,
  `moonlink gh` without `--profile` falls back to the profile saved with a pinned repository;
  unlike them, not to the one whose My work has an item, since a gh command names no item.
  (Until #106 it did not fall back to the pin either; that made every call on a repository of an
  owner the account only collaborates on need `--profile`, which scripts then had to hardcode.)

## Consequences

- An organization two profiles list is run as the first one on that host that lists it, as other MoonLink
  commands use the first profile that lists it: a guest account that reaches another organization's project is a supported setup.
- An owner the account reaches only as an outside collaborator, not a member, is not found by
  `moonlink init`. It goes in the profile's `collaborator_owners` by hand, which routes every
  repository of that owner to the profile without the per-organization checks (SSO) or project
  discovery of `organizations`; pinning a repository with `repo pin --profile` routes that one
  repository instead.
- The agent guide tells agents to use `moonlink gh` instead of `gh` inside a repository.
- A leading `--profile <name>` (or `--profile=<name>`) is MoonLink's and is never passed to `gh`; every
  other argument, including a `--profile` in any other position, still passes through untouched.
