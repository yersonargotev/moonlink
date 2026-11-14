---
status: accepted
---

# Delegate package installs to APM

Teams need to install agent skills from private organization repositories into a repository, and
MoonLink already knows which GitHub account reaches each organization. `moonlink packages install`
runs the external `apm` binary ([microsoft/apm](https://github.com/microsoft/apm)) in the current
directory, and MoonLink's only contribution is the environment: one `GITHUB_APM_PAT_<OWNER>` per
owner of each profile, set for that child process alone. MoonLink does not read `apm.yml` or the
lockfile, keeps no package list or state of its own, never installs at global scope, and forwards
any other argument to `apm` untouched. We accept a runtime dependency on a Python tool at `0.x` to
avoid owning a package manager.

The research behind this is in [`docs/research/apm-packages.md`](../research/apm-packages.md).

## Considered Options

- **Document plain `apm install` and add nothing.** Rejected: with two accounts on `github.com`,
  APM asks `gh` for the active account's token only, so the install fails against the
  organization's private repositories whenever the personal account is active.
- **Install packages in MoonLink itself.** Rejected: it means reimplementing dependency
  resolution, lockfiles, and per-agent deployment targets that APM already maintains.
- **Packy.** Rejected: it has no private catalog.
- **A step of `moonlink setup`.** Rejected: setup prepares the machine once per profile and
  `doctor` verifies it; a package install belongs to one repository and is repeated whenever its
  manifest changes.
- **One token, chosen from the repository's `origin`.** Rejected: APM picks the token by the owner
  of each dependency, so per-owner variables need no reading of the remote and let one manifest
  mix private packages of two profiles.

## Consequences

- MoonLink depends on three behaviors of a tool that ships about weekly and states no CLI
  compatibility policy: `GITHUB_APM_PAT_<ORG>` outranks every other token source, `apm install`
  reads `apm.yml` from the working directory only, and its exit codes. The live check in
  `verify-moonlink` against a private package is what catches a change.
- Every run hands `apm` the tokens of all profiles, including a personal account's token inside
  an organization's repository.
- `apm` is optional. `moonlink setup` offers to install it, `moonlink doctor` reports its absence
  as a warning, and `moonlink packages install` fails without it rather than installing it.
- There is no `packages status` and no `--json`: APM's install has no machine-readable output, and
  reporting state would mean interpreting its lockfile.
