# Version

`moonlink version` and `moonlink --version` print the same line, `moonlink <version>`: the version a release build stamps in, or `dev` for a build from source. Neither needs a config, a login, or the network.

## Sub-features

- `version-cmd` prints `moonlink <version>` on stdout, with nothing on stderr and exit code `0`.
- `version-flag` prints exactly what `version-cmd` prints, with exit code `0`.
- `version-help` lists the `version` command and the `--version` flag in `moonlink --help`.

## How to get to it (user POV)

- Run `moonlink version` or `moonlink --version` in a terminal, or have a coding agent run it.
- `moonlink --help` lists both.

## Driving it with moonlink-verify

Preconditions:

- Baseline preconditions hold.

- **Command.** Run `scripts/moonlink-verify cli version-cmd -- version`. Exit code `0`, `version-cmd.stderr` is empty, and stdout is `moonlink dev` (the helper builds from source without a stamped version).
- **Flag.** Run `scripts/moonlink-verify cli version-flag -- --version`. Exit code `0`, `version-flag.stderr` is empty, and `cmp` reports `version-flag.stdout` identical to `version-cmd.stdout`.
- **Help.** Run `scripts/moonlink-verify cli version-help -- --help`. stdout lists `version     Print the MoonLink version` under the commands and `--version   Print the MoonLink version` under `Flags:`.
- **No config.** Run `scripts/moonlink-verify config clear`, then `scripts/moonlink-verify cli version-no-config -- --version`. Exit code `0`, and stdout matches `version-cmd.stdout`.

## Gotchas

- The helper's build is not stamped, so both forms print `moonlink dev`. A stamped version (`-ldflags "-X github.com/yersonargotev/moonlink/internal/app.Version=v1.2.3"`) is covered by `cmd/moonlink`'s test, which builds the binary and checks both forms.
- `--version` has no `-v` shorthand; `moonlink -v` fails with `unknown shorthand flag: 'v' in -v`.
- **No config** removes the run's config, like [init](./init.md). Run it last in a run, or in its own run.
