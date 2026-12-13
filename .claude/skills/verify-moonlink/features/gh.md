# moonlink gh

`moonlink gh <gh arguments>` runs the real `gh` as the profile that owns the repository, whichever gh account is active: it sets `GH_HOST` and `GH_TOKEN` (`GH_ENTERPRISE_TOKEN` off `github.com`) for that one gh process to the token of the first profile on the host whose owners (organizations, user, or `collaborator_owners`) include the owner of `-R`/`--repo` or `GH_REPO`, or else of the `origin` remote of the current directory, resolving an SSH host alias with `ssh -G`; for an owner no profile includes, the profile saved with the repository's pin (`repo pin --profile`). A leading `--profile <name>` (or `--profile=<name>`) is MoonLink's: it names the profile to run as when no repository resolves (`gh api`, `gh search`, or `gh repo view <owner>/<repo>` outside a clone) or the resolved owner is in no profile, ahead of a pin's profile, and is refused when a profile includes that owner. Every other argument, the output, and the exit status are gh's. The active account never changes.

## Sub-features

- `gh-origin` runs as the profile that owns the `origin` remote (HTTPS, SSH, or an SSH alias).
- `gh-repo-flag` runs as the profile that owns `-R`/`--repo` or `GH_REPO`, without reading `origin`.
- `gh-token-replaced` replaces an exported `GH_TOKEN`, warning when it held another token.
- `gh-profile` a leading `--profile <name>` or `--profile=<name>` runs gh as that profile outside a clone and for an owner in no profile, never reaches gh, and a later `--profile` is gh's; it is refused, naming the right profile, for an owner a profile includes, even when it names that profile, and an unknown name fails listing the profiles, both before gh runs.
- `gh-pinned` a repository whose owner no profile includes runs as the profile saved with its pin, with no `--profile`; a leading `--profile` still chooses, and an unpinned repository of that owner still fails.
- `gh-collaborator` an owner in a profile's `collaborator_owners` runs as that profile with no `--profile` and no pin, and `--profile` naming another profile is refused; `doctor` runs no per-org check on it and `project list` asks for no projects of it.
- `gh-errors` refuses an owner in no profile and a directory without `origin`, without running gh; the no-origin error points to `-R` for commands that take it and to `--profile`.
- `gh-exit` exits with gh's status and adds nothing to its output.
- `gh-guide` the agent guide tells agents to use `moonlink gh` instead of `gh` and never to switch accounts.

## How to get to it (user POV)

- Run `moonlink gh <gh arguments>` inside a clone, or with `-R <owner>/<repo>` anywhere.
- Run `moonlink gh --profile <name> <gh arguments>` anywhere, for `gh api`, `gh search`, or `gh repo view <owner>/<repo>`.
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
- **Errors.** `$V cli gh-noprofile -- gh repo view -R nobody-moonlink-verify/x`: exit `1`, `Error: no profile includes "nobody-moonlink-verify" on github.com`, and `gh-noprofile.gh` has no `repo view` line. In an empty `git init` directory, `$V cli gh-noorigin -- gh pr list`: exit `1` and `Error: no origin remote here (…); run it in a clone, pass -R <owner>/<repo> to a command that takes it, or put --profile <name> first`.
- **Profile.** From an empty `git init` directory `N` (no origin), `(cd "$N" && $V cli gh-profile -- gh --profile other api user --jq .login)`: exit `0`, stdout is `MOONLINK_VERIFY_OTHER_USER`, and `gh-profile.gh` has `api user --jq .login` with no `--profile`. `(cd "$N" && $V cli gh-profile-eq -- gh --profile=other repo view "$MOONLINK_VERIFY_OTHER_REPO" --json nameWithOwner --jq .nameWithOwner)` prints `MOONLINK_VERIFY_OTHER_REPO`, which plain gh cannot read (Control). `(cd "$N" && $V cli gh-profile-search -- gh --profile other search issues --owner "${MOONLINK_VERIFY_OTHER_REPO%/*}" --limit 1 --json number)` prints a JSON array.
- **Profile for a third-party owner.** `$V cli gh-profile-thirdparty -- gh --profile other issue list -R cli/cli --limit 1 --json number`: exit `0`, a JSON array, and `gh-profile-thirdparty.gh` reads the token with `auth token -u <other>`.
- **Profile refused.** `GH_REPO="$MOONLINK_VERIFY_OTHER_REPO" $V cli gh-profile-owned -- gh --profile sandbox issue list --limit 1`: exit `1`, `Error: the owner "<owner>" is in profile other, which acts on its repositories; drop --profile`, and `gh-profile-owned.gh` has no `issue list` line. With `--profile other`, the owning profile itself (label `gh-profile-same`), the same error and no `issue list` line. `$V cli gh-profile-unknown -- gh --profile nope api user`: exit `1`, `Error: no profile named "nope"; the profiles are sandbox, other`, and no `api user` line.
- **Later --profile.** `(cd "$O" && $V cli gh-profile-later -- gh api user --profile other)`: gh itself fails with `unknown flag: --profile`, and `gh-profile-later.gh` has `api user --profile other`.
- **Pinned repository** (`gh-pinned`; needs `MOONLINK_VERIFY_COLLAB_REPO`, and `config other` without that repository's owner). Let `C=$MOONLINK_VERIFY_COLLAB_REPO`. Control: `$V cli gh-pin-before -- gh pr list -R "$C" --limit 1 --json number` exits `1` with `no profile includes "${C%/*}" on github.com`, naming `collaborator_owners` and `--profile`, and runs no `pr list`. `$V cli gh-pin -- repo pin "$C" --profile other` prints `Pinned $C (profile other)`. `$V cli gh-pinned -- gh pr list -R "$C" --limit 1 --json number`: exit `0`, a JSON array, and `gh-pinned.gh` reads the token with `auth token -u <other>`. `$V cli gh-pinned-profile -- gh --profile sandbox pr list -R "$C" --limit 1 --json number` runs as the sandbox user (`auth token -u <sandbox user>` in its `.gh`), whom gh refuses with `Could not resolve to a Repository`. `$V cli gh-pinned-other -- gh pr list -R "${C%/*}/moonlink-verify-none" --limit 1` exits `1` with `no profile includes` and runs no `pr list`. Then `$V cli gh-unpin -- repo unpin "$C"`.
- **Collaborator owner** (`gh-collaborator`; after **Pinned repository**). `$V config collaborator "${C%/*}"` lists it under the other profile. `$V cli gh-collab -- gh pr list -R "$C" --limit 1 --json number`: exit `0`, a JSON array, `auth token -u <other>` in `gh-collab.gh`, with no pin (`repo list` prints none). `$V cli gh-collab-refused -- gh --profile sandbox pr list -R "$C"`: exit `1`, `the owner "${C%/*}" is in profile other, which acts on its repositories; drop --profile`, no `pr list` line. `$V cli gh-collab-doctor -- doctor --json`: `jq '[.profiles[] | select(.name=="other") | .checks[] | select(.org=="${C%/*}")] | length'` is `0`. `$V cli gh-collab-projects -- project list`: stderr does not name `${C%/*}`, and `gh-collab-projects.gh` has no request for its projects.
- **Exit.** `(cd "$O" && $V cli gh-exit -- gh pr view 999999)`: exit `1`, gh's own `no pull requests found` on stderr and no `Error:` line from MoonLink.
- **Active account.** `gh auth status --active` shows the same active account before and after.
- **Guide.** `$V cli gh-guide -- skill show` has `## gh in a repository`, `Never run \`gh auth switch\``, and `moonlink gh --profile <name> repo view <owner>/<repo>`, and no longer says `so pass \`-R\` there`.

## Gotchas

- `ssh -G` reads your real `~/.ssh/config`, not the disposable HOME's: ssh finds the home directory from the password database, not `HOME`. The alias recipe therefore uses an alias you already have.
- `gh search issues --repo <owner>/<repo>` names the repository with `--repo`, so MoonLink reads its owner like `-R`, and a leading `--profile` is refused when a profile includes it. The search recipe uses `--owner` instead.
- The helper refuses every `moonlink gh` that is not a read (it skips a leading `--profile` and allows `search`); drive writes (`pr create`) only in tests with fakes, and say so.
- `gh repo view` with no argument outside a clone fails in gh itself (`not a git repository`) even with `GH_REPO`; that is gh's rule, so the `GH_REPO` recipe uses `issue list`.
- An organization the other login reaches only as a collaborator is not in `moonlink init`'s profiles; `config other` lists it by hand, as the user would. A real collaborator-only owner (`MOONLINK_VERIFY_COLLAB_REPO`) goes in `collaborator_owners` through `config collaborator` instead; it must not be in `config other`'s organizations, or **Pinned repository** has no owner outside every profile.
- `project list` does not go through gh, so `gh-collab-projects.gh` shows only the token lookups; the absence of a warning naming the collaborator owner is the proof that its projects were not requested.
