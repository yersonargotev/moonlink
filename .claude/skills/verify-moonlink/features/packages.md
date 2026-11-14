# Packages

`moonlink packages install` runs `apm install` in the current directory, which holds the `apm.yml` that declares the packages. MoonLink gives `apm` one `GITHUB_APM_PAT_<OWNER>` variable per owner of each profile, holding that profile's gh token, so a private package installs whichever gh account is active. It shows `apm`'s own output and exits with `apm`'s status. `moonlink doctor` reports `apm` under `Optional`.

## Sub-features

- `packages-install` installs a private package into the repository with the token of the profile that reaches its owner.
- `packages-forward` passes everything after `--` to `apm` unchanged and exits with `apm`'s status.
- `packages-refuse` refuses arguments before `--` and a global install (`-g`, `--global`) without running anything.
- `packages-no-apm` fails with a pointer to `moonlink setup` when `apm` is not on `PATH`.
- `doctor-apm` reports `apm` as an optional check that passes or warns and never fails the run.

## How to get to it (user POV)

- Run `moonlink packages install [-- <apm install flags>]` in the directory that holds the `apm.yml`.
- Run `moonlink doctor [--json]` to see whether `apm` is installed.
- `moonlink packages --help` and `moonlink packages install --help` describe it.

## Driving it with moonlink-verify

Preconditions:

- Baseline preconditions hold.
- `apm` is on `PATH` (`apm --version`).
- `MOONLINK_VERIFY_PACKAGE` names a private package (`<owner>/<repo>`, with `skills/<name>/SKILL.md`) whose owner is `MOONLINK_VERIFY_USER` or the sandbox project's owner. The stock one is `yersonargotev/moonlink-verify-package`, with the skill `moonlink-verify-probe`.
- `scripts/moonlink-verify packages init` ran. It prints the run's packages repository, `PKG_DIR` below, and copies its `apm.yml` to the evidence dir.

- **Control.** Only when the active gh account (`gh auth status`) is not the package's owner: run `scripts/moonlink-verify packages apm packages-control -- install`. Exit code `1`, with `Authentication failed` and `source: gh-auth-token`: `apm` alone uses the active account. When the active account does reach the package, report this recipe as unreachable instead of switching accounts.
- **Install.** Run `scripts/moonlink-verify packages cli packages-install -- packages install`. Exit code `0`, a `[+] <package>` line, and `Installed 1 APM dependency`. `PKG_DIR/.claude/skills/<skill>/SKILL.md` and `PKG_DIR/apm.lock.yaml` exist. No evidence file holds a token: `grep -rlE 'gh[opsu]_[A-Za-z0-9]{20,}'` over the evidence dir prints nothing.
- **Forward.** Run `scripts/moonlink-verify packages cli packages-frozen -- packages install -- --frozen`. Exit code `0` and `Lockfile presence verified`. Then run `scripts/moonlink-verify packages cli packages-badflag -- packages install -- --no-such-flag`. Exit code `2`, `apm`'s own status, and stderr is `apm`'s `No such option` with no `Error:` line from MoonLink after it.
- **Refuse.** Run `scripts/moonlink-verify packages cli packages-global -- packages install -- -g`: exit code `1` and `Error: moonlink installs packages into the current repository only`. Run `scripts/moonlink-verify packages cli packages-nodash -- packages install acme/kit`: exit code `1` and `Error: pass apm's flags after "--"`.
- **No apm.** Make a directory that holds only a link to gh (`mkdir -p "$B" && ln -sf "$(command -v gh)" "$B/gh"`) and run `PATH="$B:/usr/bin:/bin" scripts/moonlink-verify packages cli packages-noapm -- packages install`. Exit code `1` and `Error: apm is not installed; run moonlink setup to install it`.
- **Doctor.** Run `scripts/moonlink-verify cli doctor-apm -- doctor`: after the profiles, an `Optional` heading and `✓ apm installed: Agent Package Manager (APM) CLI version <n>`. Run `PATH="$B:/usr/bin:/bin" scripts/moonlink-verify cli doctor-noapm -- doctor`: `! apm installed: apm not found on PATH` with an install line (`run: brew install apm` on macOS). Run the same with `doctor --json`: `optional` is `[{"id": "apm_installed", "status": "warn", ...}]`, and `ok` does not depend on it.

## Gotchas

- `packages install` writes into the current directory. The helper refuses it through plain `cli`; `packages cli` is the only way in, and it runs inside the run's packages repository.
- **Control** proves the feature only when the active gh account cannot read the package. Never run `gh auth switch` to arrange that.
- `moonlink setup` offers to install `apm`, and the helper refuses `setup`, so that step is covered by the tests with fakes only. Say so in the report.
- `apm` exits `2` when `apm.yml` names no target and the directory has no agent folder; `packages init` pins `targets: [claude]` for that reason.
- `--verbose` prints `apm`'s phases but not which token variable it used; the proof of the token is **Control** failing and **Install** passing in the same directory.
- `cleanup` deletes the packages repository with the run. `apm` also keeps a cache under the disposable HOME, which goes with it.
