# First run and init

`moonlink init` writes the config from the accounts gh is logged in to: one profile per account on every host, named after the login, with the organizations that account belongs to. It previews the file, asks before writing it (`--yes` skips the question), never overwrites an existing config, and ends with next steps. Without a config, every other command and the TUI point to it.

## Sub-features

- `init-write` writes one profile per gh account, prints the YAML and the next steps, and exits `0`.
- `init-refuse` exits `1` without touching an existing config.
- `init-decline` exits `1` and writes nothing when the question is not answered yes (stdin at end of input counts as no).
- `init-hint` makes the `no config file` error name `moonlink init`.
- `init-tui` shows `No config file.` / `moonlink init` in the TUI sidebar without a config, and `No pinned projects.` / `moonlink project pin` under `Projects`, below `› My work` (which the TUI opens on), once a config has no pins. Without a config there is no refresh; with a config and no pins the startup refresh still runs, so the status line reads `Updated hh:mm` and the cache (`snapshot.json`) is written.

## How to get to it (user POV)

- Run `moonlink init [--yes]` in a terminal.
- Run any command, or `moonlink`, before a config exists.

## Driving it with moonlink-verify

Preconditions:

- Baseline preconditions hold. The run's config exists (setup writes it), so start with the refusal.

- **Refuse.** Run `scripts/moonlink-verify cli init-refuses-existing -- init --yes`. Exit code `1`, and stderr ends with `config.yaml already exists; edit it instead`.
- **Clear.** Run `scripts/moonlink-verify config clear`. It moves the run's config into the run dir.
- **Hint.** Run `scripts/moonlink-verify cli no-config-hint -- today`. Exit code `1`, and stderr contains ``Run `moonlink init` ``.
- **TUI without config.** Run `tui start`, `tui wait 'moonlink init' 15`, and capture `tui-no-config`. The sidebar shows `No config file.`, `Create it with:`, and `moonlink init`. Quit with `tui keys q`, then `tui stop`.
- **Decline.** Run `scripts/moonlink-verify cli init-declined -- init`. Exit code `1`, stdout ends with `Aborted; nothing was written.`, and no config exists afterwards.
- **Write.** Run `scripts/moonlink-verify cli init-first-run -- init --yes`. Exit code `0`. stdout shows the YAML with one `- name: <login>` block per account in `gh auth status`, each with `host`, `user`, and `organizations: [...]`, then `Wrote ...` and the five next steps.
- **TUI without pins.** Run `tui start`, `tui wait 'Pin one with' 15`, `tui wait 'Updated [0-9]{2}:[0-9]{2}' 15`, and capture `tui-no-pins`. The sidebar shows `› My work` (selected; the list reads `Issues · My work`), then `Projects` with `No pinned projects.`, `Pin one with:`, and `moonlink project pin`, and the status line `Updated hh:mm` (the refresh runs without pins). Quit and stop.
- **Today without pins.** Run `scripts/moonlink-verify cli today-no-pins -- today`. Exit code `0`, and stdout is the three groups holding the My work of every profile `init` wrote, each row with `-` for its project (see **My work** in [today.md](./today.md)); a group is `(0)` only when no profile has such an item.
- **Pin.** Run `scripts/moonlink-verify cli first-run-pin -- project pin "$MOONLINK_VERIFY_PROJECT"`, then `scripts/moonlink-verify cli first-run-list -- project list`. The pin prints `Pinned <project> (<title>)`, and the list includes the sandbox under the sandbox user's profile.

## Gotchas

- After **Write**, the config holds every gh account of the person running the skill, not the single `sandbox` profile setup wrote. Recipes that need the `sandbox` profile name must run before this feature, or in a fresh run.
- A warning `cannot read its gh token` means the keychain link is missing; rerun `doctor`. A warning `cannot list organizations` means that account lacks `read:org` or SSO; the profile is still written with `organizations: []`.
- `init` reads accounts with `gh auth status`, which the helper never changes. Do not log in or switch accounts to shape its output.
