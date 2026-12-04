---
status: accepted
---

# Build the desktop app on Wails v3 in the Go module

MoonLink needs a desktop app that shows conversations with full formatting, works with the mouse,
and serves people who do not live in a terminal, alongside the CLI and TUI, which stay. We build it
with Wails v3 (Go backend, React + TypeScript web frontend in the system WebView) as a third
adapter over the `*app.App` composition root in the same Go module: `cmd/moonlink-desktop`,
`internal/desktop`, and `desktop/frontend`. The core keeps its multi-account rules, GitHub
queries, and tests; only the renderer is new. It ships for macOS first, signed with a Developer ID
and notarized, as a `.dmg` and a Homebrew cask.

The research behind this is in [`docs/research/desktop-gui-toolkit.md`](../research/desktop-gui-toolkit.md).

## Considered Options

- **Port everything to Rust and build on GPUI.** Rejected: about 63 % of the Go code and nearly all
  tests are core logic that would be rewritten only to change the renderer, and GPUI (crate 0.2.2,
  "tied to Zed") is not yet a dependable dependency outside Zed.
- **A GPUI frontend over a Go `moonlink serve --stdio` process.** Deferred, not rejected: worth
  revisiting if GPUI ships standalone releases and the native GPU look becomes a requirement.
- **A native Go toolkit (Gio, Fyne, Cogent Core, GTK).** Rejected: none matches GPUI, and each falls
  short on widgets, macOS look, accessibility, or maintenance.

## Consequences

- The desktop binary needs cgo and its own release job; the CLI keeps its `CGO_ENABLED=0` build.
- The repo gains a JavaScript toolchain for `desktop/frontend`.
- An app opened from Finder gets a minimal `PATH`, so the desktop app resolves `gh` itself at startup.
- `verify-moonlink` gains a desktop recipe.
- The app shares the CLI's version and `v*` tag, built by its own macOS release job, under the bundle ID
  `io.github.yersonargotev.moonlink`, which cannot change once published.
