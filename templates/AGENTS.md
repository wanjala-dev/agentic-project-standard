# AGENTS.md — <project name>

Instructions for any coding agent working in this repo (Codex, Cursor, Copilot, Claude Code, …).
Keep it under ~150 lines: universal rules only. Put enforcement in hooks/CI, not prose. **Describe what exists, not what's planned.** Label
roadmap items as roadmap. A stale claim here gets repeated back as fact.

## What this is
<One paragraph: what the system does today, who uses it, and what's live vs. behind flags.>

## Stack
<Language + framework + versions, database, queue, frontend, infra target. Link the stack ADR.>

## Architecture
Modular monolith; modules are DDD bounded contexts with a small public API
(`<ctx>/application/{service,commands,queries,events}`); inside, Explicit Architecture to the
depth each module needs.
- Full rules: `docs/architecture/architecture.md`. Context map: `docs/architecture/context-map.md`.
  Glossary (ubiquitous language): `docs/domain/glossary.md`.
- Profile: <prototype | service | product>.
- Modules today: <name — core/supporting/generic — one line each>.
- Architecture tests: `tests/architecture/`. Keep them green; never baseline a real violation.

## Running locally
```bash
<one command to bring it up>
<health check>
```

## Testing
```bash
<lint + format check>
<architecture tests>
<unit tests>
<integration tests>
```
The suite cannot reach live paid services (fake creds + refusing clients).

## Hard rules
Read `.claude/rules/` (short, always-on rules) and `docs/architecture/architecture.md` before structural changes. In short:
- No shortcuts: the robust fix, solved once.
- Verify, don't guess. Research before choosing.
- Reuse before building; improve, don't replicate.
- Pin every version: committed lockfile, action SHAs, image digests; never `:latest`.
- Work in a worktree on a `feat/`/`fix/` branch; PR to `main`; never push to `main`.
- No secrets in git. No AI attribution in commits.
- Docs go in `docs/`; ADRs in `docs/adr/`.

## Directory layout
<Top-level folders and what lives in each.>

## Gotchas
<Traps that have actually bitten this repo, each with the fix. Add them as they happen.>
