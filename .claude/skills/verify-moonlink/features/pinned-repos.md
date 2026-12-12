# Pinned repositories

`moonlink repo pin <owner>/<repo>`, `repo unpin`, and `repo list` manage the repositories the user pins to the sidebar, kept in the `pinned_repos` list of the config. A pinned repository is read as the profile whose organizations or user include its owner; for a repository no profile covers, `repo pin` fails and asks for `--profile <name>`, and the config keeps that profile for it. The commands only edit the config: they make no GitHub request, and the file keeps its comments and other keys.

## Sub-features

- `repos.pin`: `repo pin` adds `{owner, name}` to `pinned_repos` and prints `Pinned <owner>/<repo> (profile <name>)`; pinning it again (in any letter case) prints `<owner>/<repo> is already pinned` and leaves the file unchanged.
- `repos.profile`: a repository no profile covers fails with `no profile includes "<owner>"` naming `--profile`; with `--profile <name>` it pins and saves `profile: <name>`. A `--profile` that names no profile, or another profile than the one that covers the owner, fails and changes nothing.
- `repos.unpin`: `repo unpin` removes it and prints `Unpinned <owner>/<repo>`; one that is not pinned prints `<owner>/<repo> is not pinned`.
- `repos.list`: `repo list` prints `REPOSITORY` and `PROFILE` columns, or `No pinned repositories; pin one with \`moonlink repo pin <owner>/<repo>\``; `--json` prints an array of `repo`, `owner`, `name`, `profile`, `host`, and `url` (`[]` when none).
- `repos.config`: a config with `pinned_repos` loads (`doctor` and every other command still run); an entry without `name`, with an unknown key, or with a `profile` that names no profile fails to load.
- `repos.comments`: the writes keep the config's comments, as `project pin` does.

## How to get to it (user POV)

- Run `moonlink repo pin <owner>/<repo>` (and `--profile <name>`), `moonlink repo unpin <owner>/<repo>`, or `moonlink repo list [--json]` in a terminal.
- `moonlink repo --help` lists the three; `moonlink skill show` describes them under Reads and Writes.
- Edit `pinned_repos` in `config.yaml` by hand.

## Driving it with moonlink-verify

Preconditions:

- Baseline preconditions hold. Pick `<repo>`, a repository of the sandbox project's owner (for example `yersonargotev/dots`), and `<outside>`, a public repository whose owner is in no profile of the run (for example `golang/go`).

- **Empty.** `scripts/moonlink-verify cli repos-empty -- repo list` prints `No pinned repositories; pin one with \`moonlink repo pin <owner>/<repo>\``; `cli repos-empty-json -- repo list --json` prints `[]`.
- **Pin** (`repos.pin`, `repos.comments`). `cli repos-pin -- repo pin <repo>` prints `Pinned <repo> (profile sandbox)` and `repos-pin.gh` is empty (no GitHub request). `config show repos-config-pinned`: the first line is still `# moonlink-verify run <id> (disposable)`, `profiles` and `pinned` are as before, and the file ends with `pinned_repos:` and the `owner`/`name` of `<repo>`, with no `profile`.
- **Again.** `cli repos-pin-again -- repo pin <REPO in upper case>` prints `<repo> is already pinned`; `config show repos-config-again` is identical to `repos-config-pinned.yaml` (`cmp`).
- **Outside a profile** (`repos.profile`). `cli repos-outside -- repo pin <outside>` exits `1` with `no profile includes "<owner>"` and `--profile` on stderr. `cli repos-outside-bad -- repo pin <outside> --profile nobody` exits `1` with `no profile named "nobody"`. `cli repos-covered-other -- repo pin <repo> --profile nobody` exits `1` too. Then `cli repos-outside-pin -- repo pin <outside> --profile sandbox` prints `Pinned <outside> (profile sandbox)`, and `config show repos-config-outside` has `profile: sandbox` under `<outside>` only.
- **List** (`repos.list`). `cli repos-list -- repo list` prints both under `REPOSITORY  PROFILE`, each with `sandbox`. `cli repos-list-json -- repo list --json` has `<repo>` and `<outside>` with `"profile": "sandbox"`, `"host": "github.com"`, and `"url": "https://github.com/<owner>/<name>"`.
- **Still loads** (`repos.config`). With both pinned, `cli repos-doctor -- doctor --json` prints the same checks as without them (exit code `1` in the disposable HOME, see [doctor.md](./doctor.md)), and `cli repos-projects -- project list` exits `0`.
- **Unpin** (`repos.unpin`). `cli repos-unpin -- repo unpin <repo>` prints `Unpinned <repo>`; `cli repos-unpin-again -- repo unpin <repo>` prints `<repo> is not pinned`; `cli repos-unpin-outside -- repo unpin <outside>` prints `Unpinned <outside>`, and `config show repos-config-unpinned` keeps the comment and `pinned`, with `pinned_repos: []`.

## Gotchas

- `config noscope` appends project pins to the end of the file, assuming `pinned:` is last; after a `repo pin` they would land in `pinned_repos` and the config would not load. Run it before these recipes, or in another run.
- The writes touch only the run's config, so nothing on GitHub needs restoring; `repos-pin.gh` proves no request was made.
- `repo pin` does not check that the repository exists on GitHub.
