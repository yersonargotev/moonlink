# 03: Discover and pin Projects (v2); sidebar grouped by org

**What to build:** `moonlink project list --json` discovers the Projects (v2) the user can access in each profile's organizations and user account. `moonlink project pin|unpin <owner>/<number>` updates config. The TUI sidebar shows pinned projects grouped by organization; `tab` moves focus between sidebar and list; selecting a project makes it the current context.

**Blocked by:** 02

**Status:** resolved

- [x] Discovery covers organization-owned and user-owned projects across all profiles and hosts
- [x] Pin/unpin persists to config and is idempotent
- [x] Sidebar groups pinned projects by owner; `j/k` and `enter` select; `tab` switches focus (teatest)
- [x] `project list --json` has a stable schema (owner, number, title, profile, host, url)

## Comments

Implementation notes:

- Ports: `GitHub.Projects(ctx, auth, owner) ([]app.Project, error)` uses `repositoryOwner(login:) { ... on ProjectV2Owner { projectsV2 } }`, so one call covers orgs and users (validated live; an unknown login returns `null`, not an error). `app.Project` carries the node `ID` (PVT_) for later mutations. `System.WriteFile(name, data, perm)` was added: atomic temp+rename in production; the fake refuses paths outside its home.
- The fake System's seeding helper was renamed from `WriteFile(t, …)` to `Seed(t, …)` because the port now owns `WriteFile`. Fake GitHub: `SetProjects(host, token, owner, ...)` and `FailProjects(host, token, owner, err)`.
- `internal/project`: `Discover` (profiles in config order; owners = `Profile.Owners()` = organizations then user, deduped; open projects only, by number), `Pin`, `Unpin`, `ParseRef`, and `Auth(ctx, a, profile)` (gh token to `app.Auth`). Reuse `project.Auth` and `config.ProfileFor(owner)` to pick the token for a project.
- Config: `pinned: [{owner, number, title}]`. Title is captured at pin time so the sidebar renders without network. `config.AddPin`/`RemovePin` edit the YAML node tree so comments and layout survive; future config writes should reuse `config.edit`.
- `project list` exits 1 with `Warning:` lines on stderr when an owner fails (token, SSO), still printing the rest.
- TUI: `Model.pins` (grouped by owner), `cursor`, `current` (index or -1) and `focus` (sidebar/list). Ticket 04 should load items for `pins[current]` and route j/k/enter to the list when `focus == focusList`. The focused pane has a thick border; the list heading shows `Issues · owner/n Title`. Config is read synchronously in `tui.New`.
