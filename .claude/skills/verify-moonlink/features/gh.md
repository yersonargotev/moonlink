# moonlink gh

`moonlink gh <gh arguments>` runs the real `gh` as the profile that owns the repository, whichever gh account is active: it sets `GH_HOST` and `GH_TOKEN` (`GH_ENTERPRISE_TOKEN` off `github.com`) for that one gh process to the token of the first profile on the host whose owners include the owner of `-R`/`--repo` or `GH_REPO`, or else of the `origin` remote of the current directory, resolving an SSH host alias with `ssh -G`. Arguments, output, and the exit status are gh's. The active account never changes.

## Sub-features

- `gh-origin` runs as the profile that owns the `origin` remote (HTTPS, SSH, or an SSH alias).
- `gh-repo-flag` runs as the profile that owns `-R`/`--repo` or `GH_REPO`, without reading `origin`.
- `gh-token-replaced` replaces an exported `GH_TOKEN`, warning when it held another token.
- `gh-errors` refuses an owner in no profile and a directory without `origin`, without running gh.
- `gh-exit` exits with gh's status and adds nothing to its output.
- `gh-guide` the agent guide tells agents to use `moonlink gh` instead of `gh` and never to switch accounts.

## How to get to it (user POV)

- Run `moonlink gh <gh arguments>` inside a clone, or with `-R <owner>/<repo>` anywhere.
- `moonlink skill show` has the `gh in a repository` section.

## Driving it with moonlink-verify

Preconditions:

- Baseline preconditions hold, and `MOONLINK_VERIFY_OTHER_USER` and `MOONLINK_VERIFY_OTHER_REPO` are exported. The active gh account (`gh auth status`) is neither of them; never switch accounts to arrange that.
- `scripts/moonlink-verify config other "$MOONLINK_VERIFY_OTHER_USER" "${MOONLINK_VERIFY_OTHER_REPO%/*}"` ran.
- Two disposable clones without network, under `$TMPDIR`: `O` with `git init -q "$O" && git -C "$O" remote add origin "git@${MOONLINK_VERIFY_OTHER_ALIAS:-github.com}:$MOONLINK_VERIFY_OTHER_REPO.git"`, and `S` with origin `https://github.com/<sandbox project owner>/x.git`. `V` is the absolute path of this skill's `scripts/moonlink-verify`.

- **Control.** `gh repo view "$MOONLINK_VERIFY_OTHER_REPO" --json nameWithOwner` (plain gh, the active account) fails with `Could not resolve to a Repository`.
- **Origin.** `(cd "$O" && $V cli gh-origin -- gh api user --jq .login)`: exit `0`, stdout is `MOONLINK_VERIFY_OTHER_USER`, stderr empty. `(cd "$O" && $V cli gh-origin-repo -- gh repo view --json nameWithOwner --jq .nameWithOwner)` prints `MOONLINK_VERIFY_OTHER_REPO`. With an alias, `gh-origin.gh` shows only gh's own calls (`auth token -u <other> …` and `api user …`). `(cd "$S" && $V cli gh-sandbox -- gh api user --jq .login)` prints `MOONLINK_VERIFY_USER`.
- **Repo flag.** `$V cli gh-R -- gh pr list -R "$MOONLINK_VERIFY_OTHER_REPO" --limit 1 --json number`: exit `0` and a JSON array, from the run's own directory (no origin of the other owner). `GH_REPO="$MOONLINK_VERIFY_OTHER_REPO" $V cli gh-ghrepo -- gh issue list --limit 1 --json number` prints a JSON array too.
- **Token replaced.** `(cd "$O" && GH_TOKEN="$(gh auth token -u "$MOONLINK_VERIFY_USER")" $V cli gh-token -- gh api user --jq .login)`: stdout is `MOONLINK_VERIFY_OTHER_USER`, stderr is `Warning: GH_TOKEN is replaced by the token of profile other (<other>) for <owner>`. No evidence file holds a token: `grep -rlE 'gh[opsu]_[A-Za-z0-9]{20,}'` over the evidence dir prints nothing.
- **Errors.** `$V cli gh-noprofile -- gh repo view -R nobody-moonlink-verify/x`: exit `1`, `Error: no profile includes "nobody-moonlink-verify" on github.com`, and `gh-noprofile.gh` has no `repo view` line. In an empty `git init` directory, `$V cli gh-noorigin -- gh pr list`: exit `1` and `Error: no origin remote here`.
- **Exit.** `(cd "$O" && $V cli gh-exit -- gh pr view 999999)`: exit `1`, gh's own `no pull requests found` on stderr and no `Error:` line from MoonLink.
- **Active account.** `gh auth status --active` shows the same active account before and after.
- **Guide.** `$V cli gh-guide -- skill show` has `## gh in a repository` and `Never run \`gh auth switch\``.

## Gotchas

- `ssh -G` reads your real `~/.ssh/config`, not the disposable HOME's: ssh finds the home directory from the password database, not `HOME`. The alias recipe therefore uses an alias you already have.
- The helper refuses every `moonlink gh` that is not a read; drive writes (`pr create`) only in tests with fakes, and say so.
- `gh repo view` with no argument outside a clone fails in gh itself (`not a git repository`) even with `GH_REPO`; that is gh's rule, so the `GH_REPO` recipe uses `issue list`.
- An organization the other login reaches only as a collaborator is not in `moonlink init`'s profiles; `config other` lists it by hand, as the user would.
