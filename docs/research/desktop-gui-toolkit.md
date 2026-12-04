# A native desktop app for MoonLink: GPUI, a Go toolkit, or a hybrid

Research for adding a native desktop app to MoonLink after the owner saw GPUI: (A) port everything to
Rust and build on GPUI, (B) stay in Go with a Go desktop toolkit, or (C) keep the Go core and put a
desktop frontend on it (GPUI over a process boundary, Tauri with a Go sidecar, or Wails).
Gathered 2026-12-04. Sources:

- **MoonLink** at commit `465e845` (`main`). Paths are relative to the repo root. Line counts are
  `wc -l` over `*.go` files.
- **GitHub repositories**, read with `gh api repos/<owner>/<repo>` (stars, last push, open issues,
  license, releases) on 2026-12-04, cited as *repo stats*. Files are cited by URL on their default branch.
- **crates.io** API (`https://crates.io/api/v1/crates/<name>`) and **proxy.golang.org**
  (`/<module>/@latest`), read on 2026-12-04, for published versions and dates.
- **Official sites and docs**: https://www.gpui.rs/, https://gioui.org/, https://docs.fyne.io/,
  https://www.cogentcore.org/core/, the Tauri docs source (https://github.com/tauri-apps/tauri-docs),
  and the Wails docs source in its repository (https://wails.io is behind a browser challenge for
  scripts, so its pages were read from the repo).
- Claims that could not be traced to a source are marked **UNCONFIRMED**. Star counts and dates are
  as of 2026-12-04 and drift.

Short links used below:

- `GPUICARGO` = https://github.com/zed-industries/zed/blob/main/crates/gpui/Cargo.toml
- `GPUIREADME` = https://github.com/zed-industries/zed/blob/main/crates/gpui/README.md
- `KIT` = https://github.com/longbridge/gpui-kit (README)
- `KITCARGO` = https://github.com/longbridge/gpui-kit/blob/main/Cargo.toml
- `WAILS3` = https://github.com/wailsapp/wails/releases/tag/v3.0.0
- `WAILSINT` = https://github.com/wailsapp/wails/blob/master/docs/mpress/content/contributing/runtime-internals.md

## 0. MoonLink as found

### 0.1 Size by package

Non-test Go, test Go, and what each package is (`wc -l`, commit `465e845`):

| Package | Code | Tests | Role |
| --- | ---: | ---: | --- |
| `internal/tui` | 4,285 | 4,153 | **UI**: Bubble Tea TUI (sidebar tree, tabs, list, detail, conversations, mouse, keys) |
| `internal/theme`, `internal/display`, `internal/markdown` | 305 | 60 | **UI**: Lip Gloss colours, terminal widths, glamour Markdown rendering |
| `internal/cli`, `cmd/moonlink` | 2,166 | 5,856 | **CLI**: Cobra commands, tables, `--json` output |
| `internal/github` | 1,208 | 1,051 | **GitHub**: GraphQL queries and mutations through go-gh |
| `internal/board` | 735 | 0 | **Domain**: project snapshot, cache, create, link, Status |
| `internal/today`, `internal/issue`, `internal/project` | 558 | 0 | **Domain**: Today grouping, item and project models |
| `internal/app` | 646 | 0 | **Domain**: shared types, item references, the `System` command runner |
| `internal/config` | 350 | 0 | **Profile**: `config.yaml`, profiles, pinned projects |
| `internal/gh` | 218 | 0 | **Auth**: `gh auth status`, `gh auth token -u`, `AuthFor` (profile per owner) |
| `internal/setup`, `internal/doctor` | 1,604 | 0 | **Machine setup**: SSH keys, aliases, git config, checks |
| `internal/apm`, `internal/skill`, `internal/system` | 336 | 0 | Packages, agent skill, OS process runner |
| `internal/fake` | 1,256 | 66 | Test fakes for GitHub and the system |
| **Total** | **12,411** (excl. fake) | **11,186** | 24,853 lines of Go overall |

About 4,600 lines (37 % of the non-test code) are terminal UI. The rest (CLI, GitHub, domain,
profile/auth, setup) has no UI dependency and is what a desktop app would reuse. The release builds
with `CGO_ENABLED=0` for darwin, linux and windows from one runner (`.goreleaser.yaml`).

### 0.2 What already crosses a process boundary

The CLI already prints JSON for most reads and every write: `today`, `issue|pr list`,
`issue|pr view <ref>` (the conversation; `internal/cli/view.go`), `project list`, `project repos`,
and `--json` on `issue create|parent|status|assign|comment` and `pr assign|comment|status`
(README, "CLI"). The README also says that before `1.0` "any release ... may change commands,
flags, `--json` output, or the config file". So a frontend could be prototyped against `--json`
today, but nothing about that output is a stable contract yet.

Each CLI call is a new process that loads the config, reads each profile's token with
`gh auth token -u <user> --hostname <host>` (`internal/gh/gh.go`), and queries GitHub. A GUI that
refreshes, filters and opens details interactively would pay that on every action; a frontend in
another language would want a long-lived process instead (§4.1).

## A. Facts

### 1. GPUI

#### 1.1 What it is and who owns it

- GPUI is "a hybrid immediate and retained mode, GPU accelerated, UI framework for Rust", "still in
  active development as we work on the Zed code editor, and is still pre-1.0. There will often be
  breaking changes between versions" (`GPUIREADME`). It renders with Metal on macOS, uses Wayland
  and/or X11 on Linux and FreeBSD, and Win32 with DirectWrite on Windows (`GPUIREADME`).
- The official site says: "For the near future, GPUI is tied to Zed, so contributions will need to
  be made there and kept in sync with it" (https://www.gpui.rs/). The site's documentation is the
  README, the crate root, a few docs pages and examples, and "more docs & examples can be found
  throughout Zed's crates" (https://www.gpui.rs/). The README itself says "the best way to learn about
  these APIs is to read the Zed source code or drop a question in the Zed Discord" (`GPUIREADME`).
- License: Apache-2.0 (`GPUICARGO`, `license = "Apache-2.0"`; https://crates.io/crates/gpui).
  Zed the repository is a mix (GitHub reports `NOASSERTION`; *repo stats*), but the `gpui` crate
  directory ships `LICENSE-APACHE`.
- Zed is very active: 96,383 stars, pushed 2026-12-04, weekly stable releases (v1.31.0 on
  2026-12-02) (*repo stats*; https://github.com/zed-industries/zed/releases). An issue search for
  open issues labelled `area:gpui` in Zed returned 84
  (https://github.com/zed-industries/zed/issues?q=is%3Aissue+is%3Aopen+label%3Aarea%3Agpui).

#### 1.2 Versioning: crates.io lags, the ecosystem runs on third-party snapshots

- The official crate `gpui` is at **0.2.2, published 2025-10-22**, more than a year ago
  (https://crates.io/crates/gpui). Zed's `main` still declares `version = "0.2.2"`, `publish = true`
  (`GPUICARGO`).
- The README on `main` tells users to add `gpui` and `gpui_platform` with `version = "*"`
  (`GPUIREADME`), but **no crate named `gpui_platform` or `gpui-platform` exists on crates.io**
  (crates.io API, 404). The documented setup therefore does not work from crates.io as of today;
  it describes `main`.
- `zed-industries/gpui` exists as a separate repository whose README reads only "See you in a few
  weeks." with links to the site and crate (https://github.com/zed-industries/gpui). A standalone
  GPUI looks planned, but nothing states when or under what stability policy (**UNCONFIRMED**
  beyond that README).
- The largest component library pins **`gpui-pre`** `=0.3.15` and `gpui-pre-platform` `=0.3.15`,
  with the comment "GPUI comes from the `gpui-pre-*` snapshots of Zed's crates, and any snapshot may
  change GPUI's API" (`KITCARGO`). `gpui-pre` is described as "Zed's GPU-accelerated UI framework
  (gpui-pre snapshot of zed@a36d485)", published weekly (0.3.12 to 0.3.15, 2026-11-09 to 2026-11-30),
  and its only crates.io owner is `huacnlee` (Jason Lee), not Zed Industries
  (https://crates.io/crates/gpui-pre, `/owners`). Longbridge also publishes `gpui-fast`, "GPUI with
  gpui-fast rendering and layout optimizations" (https://crates.io/crates/gpui-fast).
- In practice, building a GPUI app outside Zed today means depending either on a 13-month-old
  official crate or on weekly snapshots of Zed's `main` cut by a third party, pinned exactly.

#### 1.3 Widget ecosystem

- Core GPUI gives `div` with a Tailwind-style styling API, elements, entities, actions (keymaps),
  an async executor tied to the event loop, and a test context (`GPUIREADME`). Its examples include
  `input.rs`, `uniform_list.rs`, `list_example.rs`, `data_table.rs`, `tree.rs`, `scrollable.rs`,
  `popover.rs` (https://github.com/zed-industries/zed/tree/main/crates/gpui/examples): the building
  blocks exist, but as examples, not as a published widget set. Zed's own `ui` crate is not published
  on crates.io (**UNCONFIRMED**: not found under that name; Zed's workspace crates are generally
  `publish = false`).
- **GPUI Kit** (repository renamed from `longbridge/gpui-component` to `longbridge/gpui-kit`;
  21,955 stars, pushed 2026-12-04, weekly releases, v0.12.0 on 2026-11-30; *repo stats*) claims "75+
  documented components", data tables with "virtual scrolling ... across hundreds of thousands of
  rows", virtual lists with variable item sizes, a code editor, dock layout, "Native Markdown and
  HTML rendering, syntax highlighting", AccessKit accessibility, headless UI tests, WebAssembly, and
  macOS/Windows/Linux (`KIT`). It is "used to build Longbridge Pro from day one" (`KIT`). License
  Apache-2.0 (`KIT`, "License"; https://crates.io/crates/gpui-kit). The crates `gpui-component` and
  `gpui-kit` are both published at 0.12.0 (crates.io). Everything MoonLink needs (text input, lists,
  virtual lists, tables, a tree, Markdown) is claimed here, not in GPUI itself.
- Apps outside Zed: the curated list https://github.com/zed-industries/awesome-gpui lists dozens,
  mostly developer tools and database clients (for example DBDelve, DBFlux, Arbor, Eleven), plus
  Longbridge Pro (`KIT`) and Delta, "built by the creators of Zed" (awesome-gpui).

#### 1.4 Accessibility

GPUI gained AccessKit support on 2026-05-27
(https://github.com/zed-industries/zed/commit/1d029c5ff5654fb1b1e8caf4462993c8ee13a133). Nodes are
exposed only when an element has an `id` and a `role`
(https://github.com/zed-industries/zed/blob/main/crates/gpui/src/_accessibility.rs). This postdates
the official `gpui` 0.2.2 crate, so it is only reachable through `main` or a snapshot (§1.2).

### 2. What a Rust port means

#### 2.1 Equivalents for what MoonLink uses

| MoonLink today (Go) | Rust equivalent | Health (2026-12-04) |
| --- | --- | --- |
| go-gh `api.NewGraphQLClient` with raw query strings (`internal/github`) | `graphql_client` (typed queries from `.graphql` files) or `cynic`; or `octocrab`'s `graphql` method with raw JSON | graphql_client 0.16.1, 2026-12-01, MIT/Apache (https://crates.io/crates/graphql_client); cynic 3.14.0, MPL-2.0 (https://crates.io/crates/cynic); octocrab 0.55.0, 2026-12-02, MIT/Apache (https://crates.io/crates/octocrab, https://docs.rs/octocrab/latest/octocrab/struct.Octocrab.html) |
| `gh auth token -u` per profile (`internal/gh`) | Same: spawn `gh` with `std::process::Command`. No crate needed. `keyring` only if reading the store directly | keyring 4.2.0, MIT/Apache (https://crates.io/crates/keyring) |
| Profiles, `AuthFor`, config YAML (`internal/config`, `internal/gh`) | Hand port, `serde` + a YAML crate | Domain code, no library choice |
| Cobra (`internal/cli`) | `clap` 4 | clap 4.6.10, 2026-11-24, MIT/Apache (https://crates.io/crates/clap) |
| Bubble Tea, Bubbles, Lip Gloss (`internal/tui`) | `ratatui` | ratatui 0.30.2, 2026-06-19, MIT (https://crates.io/crates/ratatui) |
| glamour Markdown in the terminal (`internal/markdown`) | No glamour equivalent of the same maturity in ratatui's core; needs a third-party crate (**UNCONFIRMED** which) | — |
| teatest golden snapshots (`internal/tui/testdata`) | ratatui's `TestBackend` plus a snapshot crate | Rewritten, not translated |

Every piece has a healthy Rust library; none of them is the problem. The problem is volume and the
loss of what has already been verified live.

#### 2.2 Scope

- Porting all of MoonLink means rewriting about **12,400 lines of code and 11,200 lines of tests**
  (§0.1), regenerating every TUI golden file, the `internal/fake` fakes, the GoReleaser pipeline,
  and the `verify-moonlink` skill's recipes, then re-verifying every CLI and TUI behaviour live
  (AGENTS.md, "Verification").
- Porting everything except the TUI (GitHub, domain, profile, setup and CLI) is still ~7,800 lines
  plus their tests; the core without the CLI is ~5,700, and then the Go CLI would keep shipping the
  same behaviour twice.
- The GraphQL layer is the riskiest to translate: `internal/github/conversation.go` encodes
  GitHub-specific limits (connection sizes, the 10-second timeout, minimized-reason quirks) that
  `docs/research/github-conversations.md` established by live probing.
- None of this buys a capability the Go code lacks; it only makes GPUI reachable in-process.

### 3. Go desktop toolkits

#### 3.1 Gio (gioui.org)

- Immediate-mode GUI (https://gioui.org/doc/architecture). Its renderer is "based on the Pathfinder
  project implemented on OpenGL ES and Direct3D 11" and is "migrating towards an even more efficient
  compute-shader-based renderer built atop piet-gpu" (https://gioui.org/). This is the closest Go
  match to GPUI's rendering model (GPU, immediate mode, draws its own widgets).
- Platforms: Linux, macOS, Windows, Android, iOS, FreeBSD, OpenBSD, WebAssembly (https://gioui.org/).
- Version: v0.10.3, 2026-09-28 (https://proxy.golang.org/gioui.org/@latest). "Pre-1.0 tags are
  provided for reference only ... breaking API or behavior changes will increment the minor version"
  (https://github.com/gioui/gio, README). Development is on SourceHut with a GitHub mirror
  (2,316 stars, last commit 2026-11-30; *repo stats*).
- Widgets are low level (`widget`, `widget/material`); extras live in `gioui.org/x` (v0.10.3), which
  has `markdown`, `richtext`, `styledtext`, `component`, `outlay`, `explorer`
  (https://github.com/gioui/gio-x). No first-party table or tree widget was found (**UNCONFIRMED**).
- Accessibility: an `io/semantic` package exists "to facilitate ... screen readers"
  (https://github.com/gioui/gio/blob/main/io/semantic/semantic.go), but a code search of the mirror
  for "accessibility" hits only Android files (`app/os_android.go`, `app/GioView.java`). Desktop
  screen-reader support is **UNCONFIRMED**.
- License: `Unlicense OR MIT` (https://github.com/gioui/gio/blob/main/LICENSE).

#### 3.2 Fyne

- Retained-mode toolkit "inspired by Material Design", desktop and mobile from one codebase
  (https://github.com/fyne-io/fyne). Draws its own widgets through an OpenGL painter
  (https://github.com/fyne-io/fyne/tree/develop/internal/painter/gl). Needs a C compiler
  (README, "Prerequisites").
- Most complete Go widget set: `List`, `Table`, `Tree`, `GridWrap`, `Entry` (multi-line),
  `RichText` and `NewRichTextFromMarkdown`, `Accordion`, `Card`, toolbars, menus, dialogs
  (https://pkg.go.dev/fyne.io/fyne/v2/widget; https://docs.fyne.io/widget/).
- Health: 28,881 stars, v2.8.3 on 2026-11-27, 750 open issues, BSD-3-Clause (*repo stats*).
- Accessibility: screen-reader support was merged for v2.8.0 "but disabled by default", behind
  `-tags accessibility`; a reviewer reported only the root window in the Windows accessibility tree,
  and the maintainer "didn't manage to get AccessKit integrated, so took another path"
  (https://github.com/fyne-io/fyne/issues/1093).
- Look: its own Material-derived theme, not platform-native and not GPUI-like.

#### 3.3 Wails (v2, v3)

- Go backend plus a web frontend in "each platform's native WebView instead of a bundled browser"
  (`WAILS3`): WKWebView on macOS, GTK + WebKitGTK on Linux, WebView2 on Windows (`WAILSINT`).
- **v3.0.0 went stable on 2026-10-26**, "nearly four years since the first v3 alpha in January 2023"
  (`WAILS3`); v3.1.0 followed on 2026-11-01 as a "Weekly Release" (https://github.com/wailsapp/wails/releases/tag/v3.1.0).
  v2 remains maintained (v2.17.1, 2026-11-01) (*repo stats*). Android and iOS stay experimental
  (https://github.com/wailsapp/wails/blob/master/v3/README.md).
- v3 model: multiple windows, "Services. Your backend is ordinary Go: register services with the
  application and their exported methods become callable from the frontend", bindings generated by
  static analysis into TypeScript, typed events, streams, tray, native menus and dialogs, global
  shortcuts (`WAILS3`). Requires Go 1.26 or newer (`WAILS3`); MoonLink is on Go 1.27.3 (`go.mod`).
- Build: "Linux is heavily Cgo by necessity" (`WAILSINT`). v3.1.0 added "experimental CGO-free
  macOS and Linux backends" (v3.1.0 release notes). MoonLink's current single-runner
  `CGO_ENABLED=0` cross-build would not carry over unchanged.
- Widgets: whatever the web offers (any component library, virtual lists, tables, and Markdown or
  GitHub's own `bodyHTML`, which the GraphQL API returns for every comment kind;
  `docs/research/github-conversations.md` §1.2). Accessibility comes from the platform WebView.
- Health: 37,271 stars, 439 open issues, MIT (*repo stats*).

#### 3.4 Cogent Core

- Go framework for "2D and 3D apps that run on macOS, Windows, Linux, iOS, Android, and web"
  (https://github.com/cogentcore/core). Renders through WebGPU (its `gpu` package "manages all the
  details of WebGPU"; on desktop it uses a GLFW fork to initialise the GPU)
  (https://github.com/cogentcore/core/blob/main/gpu/README.md).
- Widget list includes List, Keyed list, Table, Tree, Tree table, Text editor, Text field, Tabs,
  Splits, HTML and Content (https://www.cogentcore.org/core/widgets).
- Health: v0.5.0 on 2026-10-24, previous release v0.3.0 in 2024-07; 2,357 stars; BSD-3-Clause
  (*repo stats*). Pre-1.0, small team.

#### 3.5 gotk4 (GTK 4)

- Auto-generated GTK 4 bindings (https://github.com/diamondburned/gotk4). The generated `pkg` is
  MPL-2.0 (https://github.com/diamondburned/gotk4/blob/4/pkg/LICENSE); the repository's generator is
  AGPL-3.0 (*repo stats*). v0.4.1 on 2026-08-09; 714 stars.
- Native GTK widgets (which are complete), but GTK looks foreign on macOS and Windows and requires
  shipping GTK there; cgo throughout. A Linux-first choice.

#### 3.6 Other Go options found

- **Unison** (https://github.com/richardwilkes/unison): desktop-only (macOS, Windows, Linux), "pure
  Go from the window system up ... no C toolchain", builds with `CGO_ENABLED=0`. Lists, tables with
  sorting and in-place editing, docking, Markdown rendering, OS credential store, headless UI tests,
  and screen-reader support through NSAccessibility, UI Automation and AT-SPI2 (README). Linux needs
  X11 (Wayland via XWayland). Its README describes rendering "kernels" with SIMD and makes no GPU
  claim, so it reads as CPU rasterised (**UNCONFIRMED**). MPL-2.0, v0.126.0 on 2026-11-29, 355
  stars, essentially one maintainer (*repo stats*).
- **gogpu/ui** (https://github.com/gogpu/ui): new (created 2025-12), "zero CGO", WebGPU via
  Vulkan/DX12/Metal/GLES, virtualised list/grid/tree/data table, text field, a11y roles (README).
  v0.1.55; 552 stars; MIT. No Markdown widget listed. Too young to bet on.

#### 3.7 Does any Go toolkit match GPUI?

Not as a whole. Gio matches the rendering model but not the widget depth; Fyne and Cogent Core have
the widgets but neither GPUI's speed-focused design nor its look; Unison is the most complete pure-Go
desktop toolkit but is a one-maintainer project with its own look. None has a component library
comparable to GPUI Kit's claimed 75+ components (`KIT`). Wails sidesteps the question by using the
web for the UI.

### 4. Hybrid seams

#### 4.1 GPUI frontend + Go core over a process boundary

- Today's `--json` commands (§0.2) cover enough to render pinned projects, lists, Today and a
  conversation, and to write Status, assignees, comments and issues. A prototype can shell out to
  them.
- For a real app, one process per click is slow and loses the in-memory snapshot and cache
  (`internal/board/cache.go`). The natural seam is a long-lived `moonlink serve --stdio` speaking
  line-delimited JSON (for example JSON-RPC 2.0) whose methods mirror the CLI. That is a new public
  contract and would need its own ADR and versioning, given the README's pre-1.0 caveat.
- Cost: two languages, two toolchains, two release pipelines and two binaries to sign and ship;
  every model type defined twice (Go structs and Rust serde types) unless generated from a schema.
- The GPUI side would still carry §1.2's snapshot churn.

#### 4.2 Tauri + Go sidecar

- Tauri is a Rust shell with a web frontend (113,535 stars; tauri 2.13.0 on 2026-11-28, Apache-2.0
  OR MIT; *repo stats*, https://crates.io/crates/tauri). An external binary is bundled with
  `bundle.externalBin`, one file per target with a `-$TARGET_TRIPLE` suffix, and started from Rust
  through the shell plugin's `sidecar()`
  (https://github.com/tauri-apps/tauri-docs/blob/v2/src/content/docs/develop/sidecar.mdx).
- For MoonLink that means three languages (Rust shell, TypeScript UI, Go sidecar) and the same
  process seam as §4.1, to get the same WebView rendering that Wails gives in-process.

#### 4.3 Wails (Go core + web UI)

- A desktop entry point in the same module (for example `cmd/moonlink-desktop`) can import
  `internal/board`, `internal/github`, `internal/gh` and `internal/config` directly (Go's
  `internal` rule allows it inside the module). The "seam" is Wails' generated bindings over a Go
  service struct (`WAILS3`), in-process, with no wire protocol to version.
- Costs: a frontend toolchain (npm and a bundler) enters a pure-Go repository; cgo or the
  experimental cgo-free backends (§3.3); WebKitGTK on Linux renders differently from WKWebView and
  WebView2.

## B. Options

### 5. Comparison

| | (A) Rust + GPUI (port) | (B1) Go + Gio | (B2) Go + Fyne | (B3) Go + Unison | (C1) GPUI UI + Go `serve` | (C2) Tauri + Go sidecar | (C3) Wails v3 (Go + web) |
| --- | --- | --- | --- | --- | --- | --- | --- |
| Rendering | GPU (Metal/DX/Vulkan-class), own widgets | GPU, immediate mode | OpenGL, retained | Own widgets, CPU (**UNCONFIRMED**) | GPU | System WebView | System WebView |
| Look and feel | Zed-like, very polished with GPUI Kit | Material-ish, plain | Material | Own, consistent | Zed-like | Web, any | Web, any |
| Widgets MoonLink needs (tree, virtual list, table, text input, Markdown) | All, via GPUI Kit, not GPUI | Partial (x/markdown, no table/tree) | All, incl. Markdown | All, incl. Markdown | All, via GPUI Kit | All (web) | All (web), or GitHub `bodyHTML` |
| Accessibility | AccessKit, only on `main`/snapshots | Android only found | Opt-in build tag, partial | Screen readers on 3 OSes | AccessKit (snapshots) | WebView | WebView |
| Platforms | macOS, Linux, Windows | All + mobile | All + mobile | macOS, Linux (X11), Windows | macOS, Linux, Windows | All | macOS, Linux, Windows (mobile experimental) |
| Stability | Pre-1.0; official crate 13 months old; third-party snapshots | Pre-1.0 | 2.x stable | 0.x, one maintainer | Pre-1.0 + new wire contract | 2.x stable | 3.x stable since 2026-10-26 |
| Licence | Apache-2.0 | Unlicense/MIT | BSD-3 | MPL-2.0 | Apache-2.0 + MoonLink's | Apache/MIT | MIT |
| Reuse of the Go core | None: ~23,600 lines rewritten | Full, in-process | Full, in-process | Full, in-process | Full, via a new protocol | Full, via a new protocol | Full, in-process |
| Languages in repo | Rust | Go | Go | Go | Go + Rust | Go + Rust + TS | Go + TS |
| Effort to first useful window | Very high | Medium | Low-medium | Low-medium | Medium | Medium-high | Low |
| Main risk | Rewrite, churn, re-verifying everything | Building widgets ourselves | Look, a11y | Bus factor | Two stacks, churn, protocol | Three stacks | Young v3, cgo, web toolchain |

### 6. Recommendation

**Option C3: keep Go, keep the CLI and TUI, and add a Wails v3 desktop app in the same module that
calls the existing core in-process. Do not port to Rust.**

1. **The value is in the Go core, not the UI.** About 63 % of the code and nearly all of the tests
   are GitHub, domain, profile and CLI logic that has been verified live; the multi-account rules in
   ADR 0002 and the GraphQL limits in `docs/research/github-conversations.md` live there. A port
   throws that away to change the renderer. Every Rust library MoonLink would need is healthy (§2.1),
   so the port is feasible, just poor value.
2. **GPUI is not yet a dependable dependency outside Zed.** The official crate is 13 months old, the
   documented `gpui_platform` is not on crates.io, the component ecosystem rides on weekly snapshots
   published by a third party with exact pins, and the site says GPUI is "tied to Zed" for the near
   future (§1.2). The standalone `zed-industries/gpui` repository suggests this may change soon,
   which argues for waiting, not porting now.
3. **No Go toolkit matches GPUI, and Wails avoids having to find one.** MoonLink's UI is lists, a
   tree, tabs and rendered conversations: exactly what a WebView does well, and GitHub already serves
   `bodyHTML` for every comment. Wails v3 is stable, MIT, keeps the core in-process with no protocol
   to version, and lets the desktop app share `internal/` packages with the TUI.

If the owner specifically wants GPUI's look and speed, the route is **C1** (a GPUI Kit frontend over
a `moonlink serve --stdio` protocol), not A, and best started once GPUI ships from its standalone
repository with a published release. Building the C3 service layer first produces most of what C1
would need on the Go side.

**Risks**

- **Wails v3 is young as stable** (five weeks) and ships weekly (§3.3). Pin a version and upgrade on
  purpose.
- **Release pipeline**: the desktop binary needs cgo (WebKitGTK on Linux; **UNCONFIRMED** whether
  Windows/macOS builds need it in v3) or the experimental cgo-free backends, so GoReleaser's single
  `CGO_ENABLED=0` cross-build becomes per-OS builds for that binary. The CLI build is unaffected.
- **Look**: a WebView app does not feel like Zed. If that is the point of the request, C3 does not
  deliver it, and the spike should show the owner early.
- **A JavaScript toolchain** enters the repository, with its own dependency updates.
- **Verification**: `verify-moonlink` drives the CLI and the TUI in tmux; a desktop app needs its own
  recipe (for example driving the frontend through the dev server in a browser; **UNCONFIRMED** that
  Wails v3's dev mode exposes one), per AGENTS.md "Verification".
- **Scope creep in the core**: the TUI and CLI call `internal/` packages in their own ways; a desktop
  app will want one service API over them. Keep it thin and owned by the desktop entry point until a
  second consumer (C1) exists.

Record the outcome as ADR 0003 after the spike.

### 7. First step: a two-day spike

Timebox two days, in a throwaway branch, macOS first:

1. `cmd/moonlink-desktop` with Wails v3 (pinned), one window: pinned-project sidebar, Issues list
   with `mine`/`all`, and a detail pane showing the conversation from `bodyHTML`, all read through
   the existing `internal/config`, `internal/gh`, `internal/board` and `internal/github` packages as
   the configured profiles (no account switch, as ADR 0002 requires).
2. One write: change an item's Status, round-tripped against the `verify-moonlink` sandbox project.
3. Measure and record: what had to change in `internal/` (target: nothing beyond a thin service
   type), cold start, memory, binary size, scrolling a 500-item list, and a Linux build with WebKitGTK
   in CI.
4. Show it to the owner next to Zed.

**Decision rule.** If the core is reused untouched and the owner accepts the look, write ADR 0003 for
C3. If the look is the deal-breaker, spend one more day on a GPUI Kit window that shells out to
`moonlink issue list --json` and `moonlink issue view --json` (§0.2) to judge C1, and do not start
any Rust port of the core.
