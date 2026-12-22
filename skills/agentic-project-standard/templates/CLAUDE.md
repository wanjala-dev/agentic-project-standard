@AGENTS.md

## Claude Code specifics

- Hooks (`.claude/settings.json`) block pushes to `main`, block writes to secrets, lint/format
  edited files, and run the architecture tests when you stop. Verify a hook by piping it a
  payload; never assume it works from its name.
- Kill-switch for the Stop hook on a messy WIP branch: `touch .claude/.stop-tests-disabled`.
- Personal, uncommitted preferences go in `CLAUDE.local.md` (gitignored).
