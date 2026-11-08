# 08: Change an item's project status

**What to build:** In Issues, PRs, or Today, `s` opens a picker with the project's Status options; choosing one updates the item in the GitHub Project and the list reflects it (moving groups in Today). `moonlink issue status <ref> <status>` does the same from the CLI.

**Blocked by:** 04

**Status:** ready-for-agent

- [ ] Picker lists the project's actual Status options
- [ ] The update calls the `GitHub` port's mutation with the right project, item, field, and option
- [ ] The UI updates optimistically and reverts with an error message on failure
- [ ] CLI accepts a status by name (case-insensitive) and errors clearly on an unknown name
