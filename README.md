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
| `architecture.md` | Modular monolith of DDD bounded contexts with public APIs; Explicit Architecture inside each module to the depth it needs; typed edges; aggregates, domain events, outbox; testing shape; security |
| `operations.md` | Invariants, hard-to-undo changes, telemetry, resilience defaults, chaos loops, rollout, rewrites, agent review workflow |
| `architecture-tests.md` | Turning the architecture into executable checks, in Python, TypeScript, Go and Rust |
| `stacks/` | Tested starters for **python** (+ **django**, **celery**, **postgres** add-ons), **typescript**, **go**, **rust**, each with its own `RULES.md` |
| `starter/common/` + `templates/` | Stack-neutral files: hooks, ignores, `AGENTS.md` + `CLAUDE.md`, rules, ADRs, DDD doc starters |
| `scaffold.sh` | Interactive (or flag-driven) project scaffold; never overwrites |
| `selftest/run.sh` | Scaffolds every stack and proves the checks and hooks catch what they claim to |

## Use it

```bash
# Claude Code: install as a personal skill
git clone https://github.com/wanjala-dev/agentic-project-standard.git ~/.claude/skills/agentic-project-standard

# Interactive: asks language, add-ons, profile, name
~/.claude/skills/agentic-project-standard/scaffold.sh

# Or with flags
~/.claude/skills/agentic-project-standard/scaffold.sh --lang python --addons django,celery,postgres ./my-service
~/.claude/skills/agentic-project-standard/scaffold.sh --lang typescript ./my-api
~/.claude/skills/agentic-project-standard/scaffold.sh --lang go --module github.com/me/svc ./svc
~/.claude/skills/agentic-project-standard/scaffold.sh --lang rust ./engine
```
Other agents (Codex, Cursor, Copilot…): run `scaffold.sh`; the generated repo's `AGENTS.md` and
`.claude/rules/` carry the rules, and `SKILL.md` is the full standard.

## Changing the standard

Change it here, then run `selftest/run.sh [core|python|typescript|go|rust]` (each section needs
its toolchain; missing ones are skipped locally). CI runs every section with its toolchain, plus
a zizmor audit of every workflow. Lessons from real projects land here, not only in the project.

## Credits

Built on the work of Herberto Graça (Explicit Architecture), Eric Evans and Vaughn Vernon (DDD),
Harry Percival and Bob Gregory (*Architecture Patterns with Python*), and the DDD Crew. See
`architecture.md` → Further reading.

## License

[MIT](LICENSE)
