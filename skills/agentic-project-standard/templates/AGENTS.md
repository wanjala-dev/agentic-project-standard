# AGENTS.md — <project name>

Instructions for any coding agent in this repo (Claude Code, Codex, Cursor, Copilot, Gemini…).
Keep it short and specific to this repo: **describe what exists, not what's planned**. Anything that
must never happen belongs in a hook or CI check, not here.

## What this is
<One paragraph: what the system does today, who uses it, and what's live vs. behind flags.>

## Stack
<Language + framework + versions, database, queue, frontend, infra target. Link the stack ADR.>
- Profile: <prototype | service | product>.

## Commands
```bash
scripts/install-tools.sh     # once: pinned tools + git hooks
scripts/check.sh             # THE gate: format, lint, types, architecture, tests + coverage, security
scripts/check.sh format lint # just those steps (scripts/check.sh --list shows all)
scripts/new-module.sh <name> # a new module that already passes the architecture tests
scripts/wt.sh new <name> --paths "path/**"   # a worktree + a claim on the paths you'll touch
<one command to run it locally>
```
A change is not done until `scripts/check.sh` passes.

## Architecture
Modules with hard boundaries: each module owns its data and exposes a small public API; other
modules use only that API. Architecture tests enforce this. Keep them green and never baseline a
real violation. Summary and links: `docs/architecture/README.md`.
- Modules today: <name — one line each>.
- Bounded contexts, glossary and context map: `docs/domain/glossary.md`, `docs/architecture/context-map.md`. <!--ddd-->
- Stack rules load from `.claude/rules/` when you touch matching files; read the one for your language before editing.

## Invariants
What must stay true no matter what changes, each with the test or monitor that would catch a violation.
- <e.g. Once a write is acknowledged it is never lost — tests/integration/test_durability.py>

## Hard-to-undo changes: stop and ask first
Before any of these, present 2–3 options with a recommendation and wait for approval:
- Database schema, key layout, or how data is stored
- Public API or event contracts other systems depend on
- Deleting data, rewriting history, anything without a rollback
- Auth, permissions, secrets, billing
- Infrastructure that costs money or is shared

## Hard rules
- Verify, don't guess: run it before you claim it works.
- The robust fix, solved once; no workaround that hides a cause.
- Reuse before building: search for an existing implementation first.
- Pin every version (lockfile, action SHAs, image tags/digests); never `:latest`.
- Work on a `feat/`/`fix/` branch in a worktree (`scripts/wt.sh`); PR to `main`; never push to `main`.
- Before a PR, get an independent review from a session that didn't write the change (Claude Code: `/review`).
- No secrets in git.
- __AI_ATTRIBUTION__
- Docs go in `docs/`; decisions in `docs/adr/`.

## Gotchas
<Traps that have actually bitten this repo, each with the fix. Add them as they happen.>
