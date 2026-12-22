# agentic-project-standard

[![Self-test](https://github.com/wanjala-dev/agentic-project-standard/actions/workflows/selftest.yml/badge.svg)](https://github.com/wanjala-dev/agentic-project-standard/actions/workflows/selftest.yml)

An engineering standard for starting software projects with AI coding agents, packaged as an
agent skill plus a tested starter kit.

An agent loads the skill when you start a project. It sizes the project with you
(prototype / service / product), scaffolds the repo from real, tested files, and then follows
the same rules, architecture and definition of done every time.

## What's in it

| Path | What |
|---|---|
| `SKILL.md` | The standard: size profiles, working rules, day-one checklist, how to build features, definition of done |
| `architecture.md` | Modular monolith of DDD bounded contexts with public APIs; Explicit Architecture inside each module to the depth it needs; aggregates, domain events, transactional outbox; testing shape; security |
| `architecture-tests.md` | Turning the architecture into executable checks: principles, catalogue, Python + TypeScript implementations |
| `templates/` | `AGENTS.md` (tool-neutral) + `CLAUDE.md` (imports it), ADR template, rule files |
| `starter/` + `scaffold.sh` | Files copied into a new repo. `common` = any stack; `python` = Python services (uv, ruff, pytest, architecture tests, CI, Dependabot) |
| `selftest/run.sh` | Scaffolds a throwaway project and proves the tests and hooks catch what they claim to |

## Use it

```bash
# Claude Code: install as a personal skill
git clone https://github.com/wanjala-dev/agentic-project-standard.git ~/.claude/skills/agentic-project-standard

# Scaffold a project (never overwrites existing files)
~/.claude/skills/agentic-project-standard/scaffold.sh ./my-service python my-service
```
Other agents (Codex, Cursor, Copilot…): run `scaffold.sh` and point the agent at `SKILL.md`; the
generated repo's `AGENTS.md` carries the rules.

## Changing the standard

Change it here, then run `selftest/run.sh` (needs git, jq, uv). CI runs the same self-test and a
zizmor audit of every workflow. Lessons from real projects land here, not only in the project.

## Credits

Built on the work of Herberto Graça (Explicit Architecture), Eric Evans and Vaughn Vernon (DDD),
Harry Percival and Bob Gregory (*Architecture Patterns with Python*), and the DDD Crew. See
`architecture.md` → Further reading.

## License

[MIT](LICENSE)
