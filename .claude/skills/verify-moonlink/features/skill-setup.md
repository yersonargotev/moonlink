# Skill setup

`moonlink skill setup`, `status`, and `remove` manage MoonLink's own skill, `moonlink-cli`, in coding agents. The skill is a stub `SKILL.md` that tells the agent to run `moonlink skill show` for the [agent guide](./agent-guide.md). It goes to Claude Code (`$CLAUDE_CONFIG_DIR/skills/moonlink-cli`, else `~/.claude/skills/moonlink-cli`) and to `~/.agents/skills/moonlink-cli`, which Codex and compatible agents read. None of the three commands asks anything.

## Sub-features

- `skill-install` writes the stub to both destinations, and a second `setup` changes nothing.
- `skill-status` reports each destination as `installed`, `outdated`, `missing`, or `conflict`, as a table or with `--json`.
- `skill-update` replaces a stub from another MoonLink version.
- `skill-conflict` leaves alone a `moonlink-cli` directory MoonLink did not install: `setup` reports it on stderr and exits `1`, `remove` skips it.
- `skill-remove` deletes MoonLink's stub and its directory.
- `skill-claude-dir` honors `CLAUDE_CONFIG_DIR`.

## How to get to it (user POV)

- Run `moonlink skill setup`, `moonlink skill status [--json]`, or `moonlink skill remove` in a terminal, or have a coding agent run them.
- `moonlink skill --help` lists them.

## Driving it with moonlink-verify

Preconditions:

- Baseline preconditions hold.
- `HOME_DIR` below is the run's disposable HOME, `${TMPDIR%/}/moonlink-verify/runs/$MOONLINK_VERIFY_RUN_ID/home` (adjust it if you set `MOONLINK_VERIFY_ROOT`).
- Before the first recipe, note that none of `~/.claude/skills/moonlink-cli`, `~/.agents/skills/moonlink-cli`, and `$CLAUDE_CONFIG_DIR/skills/moonlink-cli` changed since the run started; check them again after the last one.

- **Missing.** Run `scripts/moonlink-verify cli skill-status-missing -- skill status`. Two lines, `claude  missing` and `agents  missing`, each ending in a path under `HOME_DIR`.
- **Install.** Run `scripts/moonlink-verify cli skill-setup -- skill setup`. Exit code `0` and two `Installed <path>` lines. `HOME_DIR/.claude/skills/moonlink-cli/SKILL.md` and `HOME_DIR/.agents/skills/moonlink-cli/SKILL.md` are identical (`cmp`), with `name: moonlink-cli`, a `moonlink-stub:` line, and ``Run `moonlink skill show` ``.
- **Status JSON.** Run `scripts/moonlink-verify cli skill-status-json -- skill status --json`. JSON with `destinations`, two entries with `agent` (`claude`, `agents`), `path`, and `state: "installed"`.
- **Again.** Run `scripts/moonlink-verify cli skill-setup-again -- skill setup`. Exit code `0` and two `Already installed <path>` lines.
- **Follow the stub.** Run `scripts/moonlink-verify cli skill-stub-show -- skill show`, the command the stub names. Exit code `0`, and stdout starts with `# MoonLink agent guide`.
- **Update.** Change `moonlink-stub: "1"` to `"0"` in `HOME_DIR/.claude/skills/moonlink-cli/SKILL.md`. `skill status` shows `claude  outdated`. `skill setup` prints `Updated <path>` for it and `Already installed` for the other, and the file has `"1"` again.
- **Conflict.** Overwrite `HOME_DIR/.agents/skills/moonlink-cli/SKILL.md` with a skill that has no `moonlink-stub:` line. Run `scripts/moonlink-verify cli skill-setup-conflict -- skill setup`. Exit code `1`, stderr has `Conflict <path>: MoonLink did not install what is there`, and the file is unchanged. `skill status` shows `agents  conflict`.
- **Remove.** Run `scripts/moonlink-verify cli skill-remove -- skill remove`. Exit code `0`, `Removed <path>` for Claude Code and `Left <path>: MoonLink did not install what is there` for the conflict. `HOME_DIR/.claude/skills/moonlink-cli` is gone and the foreign file is unchanged. Delete the foreign directory before the next recipe.
- **Claude config dir.** Export `MOONLINK_VERIFY_CLAUDE_CONFIG_DIR=.claude-custom` and run `scripts/moonlink-verify cli skill-setup-custom -- skill setup`. The Claude Code line names `HOME_DIR/.claude-custom/skills/moonlink-cli`, and `HOME_DIR/.claude/skills/moonlink-cli` does not exist. Run `skill remove` (two `Removed` lines), then `skill remove` again (two `Not installed` lines), and unset the variable.

## Gotchas

- These commands write under HOME and `CLAUDE_CONFIG_DIR`. The helper sets HOME to the disposable one and drops the caller's `CLAUDE_CONFIG_DIR`; `MOONLINK_VERIFY_CLAUDE_CONFIG_DIR` only takes a path relative to the disposable HOME. Never run the bare binary for these recipes: it would install into your real agents.
- **Update** and **Conflict** edit files inside the disposable HOME by hand. That is the only way to reach those states; do not edit a real skill directory to produce them.
- A `moonlink-cli` directory without a `SKILL.md` is also a conflict, so an empty leftover directory blocks `setup` until it is deleted.
