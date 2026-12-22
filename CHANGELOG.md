# Changelog

Projects record the version they were scaffolded from in `.agentic-standard.json`; `doctor.sh`
warns when a project is behind. To upgrade a project: read the entries since its version, re-run the
scaffold (it never overwrites) and merge the files it lists as skipped, then update the version stamp.

## 0.4.0
- **Evaluation harness:** `evals/run.sh` runs the same tasks with and without the standard and grades
  both identically. First results (Sonnet 5.5, 18 sessions): 9/9 with, 8/9 without, which is no
  measurable difference on these tasks. See the README.
- **Fix (Python):** one module's tests can now run on their own (`pythonpath` in the pytest config).
- **Plugin:** installable as a Claude Code plugin from this repo's marketplace. The kit moved to
  `skills/agentic-project-standard/`; `scaffold.sh` and `doctor.sh` at the root are wrappers.
- **`doctor.sh`:** conformance check with `--json`, for scaffolded and existing repos; reports version drift.
- **Other agents:** guard hooks wired for Codex, Cursor, Copilot and Gemini (`--agents`); the hook
  scripts read each agent's payload shape.
- **Agent workflow:** reviewer subagent, `/review` and `/new-module` commands,
  `scripts/new-module.sh`, and `scripts/wt.sh` (worktrees + path claims).

## 0.3.0
- **Guardrails hardened:** hooks fail closed; the push guard catches quoted refs, `--all`, `--mirror`,
  `git -c … push` and `gh api` ref writes; the secret guard covers shell writes. Permission rules added.
- **One gate:** `scripts/check.sh` per stack, run by git hooks (lefthook), agents and CI.
- **Security:** pinned, checksum-verified gitleaks and osv-scanner; govulncheck (Go), cargo-deny (Rust).
- **Quality:** mypy strict and ruff security rules (Python), knip (TypeScript), coverage floors (all).
- **CI:** `--ci github|gitlab|buildkite|none`; Renovate config for non-GitHub hosts.
- **Scaffold:** DDD docs opt-in (`--ddd`), short architecture summary instead of copied docs,
  path-scoped stack rules, preference options, `--json`, `--dry-run`, version stamp.

## 0.2.0
- Stacks for TypeScript, Go and Rust; Django, Celery and Postgres add-ons; interactive scaffold;
  operations guide.

## 0.1.0
- Initial standard, Python starter, architecture tests, Claude Code hooks, self-test.
