# 01: Skeleton: runnable TUI shell and CLI root

**What to build:** `moonlink version` prints the version. `moonlink` with no arguments opens a TUI with the tab bar (Issues, PRs, Today), an empty sidebar and list, a `?` help overlay listing the keymap, and `q` to quit. The app is built through a composition root that accepts the `GitHub`, `System`, and `Clock` ports (fakes in tests), so every later ticket plugs into the same seam. See spec: `.scratch/moonlink-mvp/spec.md`.

**Blocked by:** None (can start immediately)

**Status:** ready-for-agent

- [ ] Go module `github.com/moonlink-cli/moonlink` with Bubble Tea, Bubbles, Lip Gloss, Cobra
- [ ] `moonlink version` prints a version string (CLI test via the Cobra root)
- [ ] `moonlink` opens the TUI; `1/2/3` switch tabs; `?` toggles help; `q` quits (teatest golden test)
- [ ] Keymap defined once with `bubbles/key` and rendered by `bubbles/help`
- [ ] Composition root accepts injected `GitHub`, `System`, `Clock`; tests use fakes
- [ ] `go test ./...` and `go vet ./...` pass
