# MoonLink

A terminal UI and CLI for working GitHub Projects (v2), issues, and pull requests across several GitHub accounts and organizations.

## Language

**Profile**:
A GitHub account on one host, together with the organizations whose projects are reached through that account.
_Avoid_: Account, identity, login (when meaning the whole binding)

**Pinned project**:
A project the user chose to show in the TUI sidebar.
_Avoid_: Favorite, saved project, bookmark

**Scope**:
What lists and Today show: `mine` (issues assigned to the profile's user and pull requests they authored) or `all` (the whole project).
_Avoid_: Filter, view, mode
