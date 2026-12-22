# agentic-project-standard

[![Self-test](https://github.com/wanjala-dev/agentic-project-standard/actions/workflows/selftest.yml/badge.svg)](https://github.com/wanjala-dev/agentic-project-standard/actions/workflows/selftest.yml)

An engineering standard for starting software projects with AI coding agents, packaged as an
agent skill plus a tested starter kit.

An agent loads the skill when you start a project. It sizes the project with you
(prototype / service / product), scaffolds the repo from real, tested files, and then follows
the same rules, architecture and definition of done every time.

## What you get

Run one command, answer a few questions, and get a repo where the rules are **enforced, not just written down**:

- **One gate, `scripts/check.sh`,** that git hooks, agents and CI all run: format, lint, types,
  architecture tests, tests with a coverage floor, and security scans.
- **Architecture tests** that fail with the file, the line and the fix when a module boundary is crossed.
- **Security by default, with free open-source tools:** gitleaks (secrets), osv-scanner (vulnerable
  dependencies), govulncheck, cargo-deny, all installed pinned and checksum-verified. See [TOOLS.md](TOOLS.md).
- **Agent guardrails:** hooks that block pushes to `main` and writes to secrets, and fail closed.
- **Your CI:** GitHub Actions, GitLab CI or Buildkite, each a few lines that call the gate.

| Path | What |
|---|---|
| `SKILL.md` | The standard: size profiles, working rules, day-one checklist, definition of done |
| `architecture.md`, `operations.md`, `architecture-tests.md` | The reasoning: module rules and DDD, running it in production, how the tests work |
| `stacks/` | Tested starters for **python** (+ **django**, **celery**, **postgres** add-ons), **typescript**, **go**, **rust** |
| `starter/`, `templates/`, `ci/` | Stack-neutral files: hooks, scripts, `AGENTS.md`, rules, CI for each provider |
| `scaffold.sh` | Interactive (or flag-driven) project scaffold; never overwrites |
| `selftest/run.sh` | Proves the gate passes when clean and that every planted problem is caught |

## Use it

```bash
git clone https://github.com/wanjala-dev/agentic-project-standard.git ~/.claude/skills/agentic-project-standard

~/.claude/skills/agentic-project-standard/scaffold.sh            # interactive
~/.claude/skills/agentic-project-standard/scaffold.sh --lang python --addons django,celery,postgres ./my-service
~/.claude/skills/agentic-project-standard/scaffold.sh --lang typescript --ci gitlab ./my-api
~/.claude/skills/agentic-project-standard/scaffold.sh --lang go --module github.com/me/svc --ci buildkite ./svc
~/.claude/skills/agentic-project-standard/scaffold.sh --lang rust ./engine
```
Then, in the new repo: `scripts/install-tools.sh && scripts/check.sh`.

Module boundaries and architecture tests are on by default. The fuller DDD material (glossary,
context map) is opt-in with `--ddd`, or automatic for `--profile product`. House preferences
(`--python`, `--line-length`, `--ai-attribution`) have defaults you can change.

## Changing the standard

Change it here, then run `selftest/run.sh [core|security|python|typescript|go|rust]` (each section needs
its toolchain; missing ones are skipped locally). CI runs every section with its toolchain, plus
a zizmor audit of every workflow. Lessons from real projects land here, not only in the project.

## Credits

Built on the work of Herberto Graça (Explicit Architecture), Eric Evans and Vaughn Vernon (DDD),
Harry Percival and Bob Gregory (*Architecture Patterns with Python*), and the DDD Crew. See
`architecture.md` → Further reading.

## License

[MIT](LICENSE)
