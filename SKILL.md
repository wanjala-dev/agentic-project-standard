---
name: agentic-project-standard
description: The engineering standard for EVERY new project and for bringing an existing repo up to standard. Covers sizing the project (prototype/service/product), what to set up on day one (AGENTS.md + CLAUDE.md, rules, tests, lint, CI, hooks, ADRs, secrets, lockfiles + update bot), the architecture to follow (modular monolith of DDD bounded contexts with public APIs; Explicit Architecture inside each module to the depth it needs; aggregates, domain events, outbox; all enforced by architecture tests), how to work (worktrees, trunk-based, small PRs, verify-don't-guess, no shortcuts, reuse before build), and the definition-of-done checklist. Use when starting a new project or service, scaffolding a repo, writing a repo's AGENTS.md/CLAUDE.md, adding a new module/bounded context, or reviewing whether a repo meets the standard. Triggers on "new project", "new repo", "scaffold", "bootstrap", "start a service", "set up the repo", "project standard", "is this up to standard".
---

# Agentic Project Standard

This is the house standard. Every new project starts here, and every existing project is
measured against it. It is stack-neutral; where a default is named (Python/Django/Celery,
React/TypeScript, Kubernetes), use it **unless the repo or its owner has already chosen
otherwise**. A repo's own `AGENTS.md`/`CLAUDE.md` and `.claude/rules/` override this skill where they conflict.

Supporting files (read when you reach that step):
- `architecture.md`: modular monolith + DDD (strategic and tactical) + Explicit Architecture:
  module rules, choosing a module's internal style, layout, aggregates/events/outbox, testing
  shape, security, and further reading.
- `architecture-tests.md`: how to write the architecture tests (principles, full catalogue,
  Python + TypeScript implementations, allowlists, strict xfail, CI/hook wiring).
- `templates/AGENTS.md` + `templates/CLAUDE.md`: agent instructions. AGENTS.md is the
  tool-neutral source (read by Codex, Cursor, Copilot, Claude Code…); CLAUDE.md imports it with
  `@AGENTS.md` and adds Claude-only notes.
- `templates/adr.md`: the ADR template.
- `templates/rules/`: starter rule files to copy into `<repo>/.claude/rules/`.
- `scaffold.sh` + `starter/`: the starter kit. **Copy files from it instead of writing them from
  scratch**, so every project starts identical (see Part 0).

---

## Part 0: Size the project first, then scaffold

Before anything else, pick the profile **with the owner** (ask if it isn't obvious) and record it
in `CLAUDE.md`. Building a product-grade setup for a throwaway is a shortcut in reverse. It
wastes time, and the agent then follows ceremony nobody needs.

| | **Prototype** | **Service** (default) | **Product** |
|---|---|---|---|
| What it is | Spike, demo, script, weekend tool; expected to be thrown away or rewritten | A real codebase that will be maintained | Ships to customers, handles money/PII/security, several people or agents work on it |
| Part 1 working rules | All | All | All |
| Repo, secrets, `.gitignore`, pinned versions | Yes | Yes | Yes |
| Lint + format + some tests | Yes | Yes | Yes |
| Hooks (push guard, secret guard, format) | Yes | Yes | Yes |
| AGENTS.md (+ CLAUDE.md import) + rules | Short | Full | Full |
| Modules with public APIs (`architecture.md` §1) | No: one package, but keep IO out of the core logic | Yes, even with one module | Yes |
| Inside a module (`architecture.md` §2) | Simple functions | Style by complexity: full layers only for the core | Same; tactical DDD (aggregates, events, outbox) in core modules |
| Strategic DDD docs | No | Glossary + context map | Glossary + context map + a canvas per context; EventStorming for the core |
| Architecture tests | No | Core set (starter kit) | Core set + invariants + security (catalogue E/F) |
| ADRs | No | Stack + contested decisions | Every binding decision |
| CI | Lint + tests | Full pipeline | Full pipeline + dependency/image scanning |
| Worktrees + PR-only `main` | Optional | Yes | Yes |
| Feature flags, audit log, migrate job, health checks | No | As needed | Yes |
| Lockfile + update bot (Dependabot/Renovate) | Lockfile | Both | Both |
| Security baseline (Part 2) | Secrets only | Yes | Yes + threat model ADR |

Rules for profiles:
- A prototype that turns out to matter gets **promoted**: re-run `scaffold.sh` (it never
  overwrites) and work through the Service column. Don't let a prototype become a product by drift.
- When unsure between two profiles, pick the higher one. Removing ceremony is easier than
  retrofitting architecture.

### Scaffold
```bash
~/.claude/skills/agentic-project-standard/scaffold.sh <repo-dir> python <project-name>   # Python service/product
~/.claude/skills/agentic-project-standard/scaffold.sh <repo-dir> common <project-name>   # any other stack
```
It copies the starter kit, **never overwrites existing files** (it lists them as SKIPPED to merge
by hand), and initializes git on `main` if needed. Safe on existing repos.

| Starter file | Purpose |
|---|---|
| `.claude/settings.json` + `.claude/hooks/*.sh` | Push-to-main guard, secret-write guard, format/lint on edit, architecture tests on Stop |
| `.gitignore`, `.dockerignore`, `.env.example` | Secrets and artifacts out of git and images |
| `docs/adr/0001-…`, `docs/adr/template.md`, `docs/*/` | Decision records + docs layout |
| `AGENTS.md`, `CLAUDE.md`, `.claude/rules/*.md` | From `templates/`; fill in AGENTS.md with facts |
| `docs/architecture/architecture.md`, `context-map.md`, `docs/domain/glossary.md`, `docs/domain/contexts/_canvas-template.md` | The architecture reference + strategic DDD starters |
| *python:* `pyproject.toml` | Dev-tool ranges (pytest, pytest-socket, ruff); exact pins come from `uv lock`. Lint rules (incl. no blind `except`), test markers, `xfail_strict` |
| *python:* `.github/dependabot.yml` | Weekly grouped bumps for `uv.lock` and action SHAs, 7-day cooldown |
| *python:* `tests/conftest.py`, `tests/test_suite_is_keyless.py` | Scrubs live credentials; unit tests can't open network sockets; proof tests |
| *python:* `tests/architecture/` | Shared import scanner + core architecture tests (layout, layer purity, modules talk only through public APIs, no module cycles, shared kernel innermost, DB-free unit tests, shrink-only allowlist) |
| *python:* `.github/workflows/pr-checks.yml` | `uv sync --locked` → lint → format → architecture → unit → integration, plus a zizmor workflow audit. Least-privilege permissions, actions pinned by SHA, no persisted checkout credentials |
| *python:* `components/shared_kernel/` | Where bounded contexts live (`CONTEXTS_PACKAGE` in `tests/architecture/_imports.py`) |

After scaffolding: fill in AGENTS.md, write ADR 0002 (stack), start the glossary and context
map, run `uv lock && uv sync` and commit `uv.lock`, run the tests (they pass on an empty repo),
verify each hook by piping it a payload (example in each hook's header), and turn on secret
scanning + push protection, Dependabot alerts and branch protection on the remote. For a
Prototype, delete `tests/architecture/` and the Stop hook.

For non-Python stacks, `common` gives the stack-neutral half. Build the stack-specific half
(lint config, CI, dependency-cruiser rules from `architecture-tests.md` §4) and, **once it has
worked in a real project, add it to `starter/<stack>/`** so the next project gets it for free.

---

## Part 1: How to work (applies from the first minute)

These are hard rules, not preferences.

1. **No shortcuts. Solve it once.** Always pick the robust, correct solution even when it takes
   longer. No band-aid "stage A" that stage B throws away, no hiding a symptom while the cause
   stays, no bypassing the intended design because the correct path is hard to get working.
   "It works" is not "it's correct". Change one variable at a time so you know what fixed it.
   If you can't tell whether an option is shallow or deep, say so and ask.
2. **Verify, don't guess.** Before acting on an assumption, check it against the real code,
   the running system and current docs, not memory, comments or stale plan docs. When torn
   between two designs, or unsure a pattern is current, **research first** (official docs, the
   web, connected MCPs) and say what the research changed. Never claim something works without
   having run it.
3. **Reuse before you build (DRY).** Grep for an existing model, service, adapter or component
   before writing a new one. Extend an existing seam instead of forking a parallel path. Shared
   multi-step logic lives in one place; callers pass in the differences. One canonical thing per
   concern. If you build new anyway, say what you checked and why it didn't fit.
4. **Improve, don't replicate.** Don't copy an existing pattern just because it's there. When
   adding the second instance of something, re-examine the first and standardize on the better
   shape. Fix small, in-scope problems as you see them; name larger ones instead of silently
   leaving them. Never gold-plate: every improvement must fix a problem you can state.
5. **Pin every version, and keep the pins fresh.** Applications commit a lockfile and CI
   installs from it strictly (`uv sync --locked`, `npm ci`); manifests carry ranges. CI actions
   are pinned by commit SHA, and images by tag + digest for anything that executes untrusted
   work. Never `:latest`. An update bot (Dependabot/Renovate) proposes bumps as reviewable PRs,
   because pins without updates rot into known CVEs.
6. **Fail loud.** Never catch a broad exception just to log and continue. Never report
   success, or "nothing found", from output you couldn't validate. Errors carry context.
7. **Write it down where it lives.** Decisions go in ADRs, how-to goes in `docs/`, and
   constraints agents must obey go in `.claude/rules/`. A rule described as enforced must
   actually be enforced (by a test, hook or CI step), or must say plainly that it isn't.

## Part 2: Day-one setup checklist

Do all of this before the first feature. Each item is small; skipping it is what's expensive.

**Repo & workflow**
- [ ] Git repo with a `.gitignore` that covers secrets (`.env*` except `.env.example`), build
      output, caches, test artifacts and editor files.
- [ ] **Trunk-based** by default: `main` is the trunk; short-lived `feat/*` and `fix/*` branches; every
      change lands by PR, even docs. Never push or force-push to `main`. (Use an
      integration branch only if the repo states one.)
- [ ] **Worktrees for all work**: one fresh worktree per concern, branched from
      up-to-date `origin/main` and kept outside the primary clone. The primary clone stays parked on `main`.
      Never reuse a worktree for an unrelated task.
- [ ] Small, single-concern PRs. The PR body explains **why + how**, plus impact on other
      services. Follow the owner's AI-attribution policy for commits (this standard's default: none).
- [ ] Branch protection on `main`: required CI checks, no direct pushes.

**Secrets**
- [ ] Secrets come only from env vars or a secret manager. `.env.example` lists every key with
      empty or fake values. Never commit secrets, and never use a "allow this secret" bypass;
      fix the history instead.
- [ ] Secret scanning + push protection are on for the remote. Dependabot alerts are on.
- [ ] A hook blocks agent writes to `.env*`, key files and `.git/` (see Part 5).

**Layout & docs**
- [ ] Root holds only: `README.md`, `AGENTS.md`, `CLAUDE.md`, tool config, dependency
      manifests, `Dockerfile`, entrypoint. **All other docs go in `docs/`**:
      `docs/adr/`, `docs/architecture/`, `docs/plans/`, `docs/runbooks/`, `docs/reference/`.
- [ ] No stray `TODO.md`/`NOTES.md`/reports, and no docs inside source folders. Test and browser artifacts
      (screenshots, traces, coverage) go to gitignored dirs or a scratch dir, never the repo.
- [ ] `docs/adr/0001-record-architecture-decisions.md` plus an ADR for the stack choice
      (template: `templates/adr.md`).
- [ ] `AGENTS.md` from `templates/AGENTS.md`, filled in **with facts, not ambitions**:
      describe what exists, and label roadmap items as roadmap. Keep it under ~150 lines of
      universal rules. Anything that must *never* happen goes in a hook or CI check, not prose.
      `CLAUDE.md` starts with `@AGENTS.md` (an import, not "go read AGENTS.md").
- [ ] `.claude/rules/` seeded from `templates/rules/`.

**Architecture**
- [ ] Follow `architecture.md`: a modular monolith whose modules are bounded contexts, each
      owning its data and exposing a small public API. Inside, Explicit Architecture layers to
      the depth the module needs (full for core, lighter for supporting/generic).
- [ ] Strategic design written down (Service+): `docs/domain/glossary.md` and
      `docs/architecture/context-map.md` with each context's type (core/supporting/generic).
- [ ] Architecture tests exist from the first commit, even when there's only one module
      (`architecture-tests.md`: at least the structure, layer, boundary and test-hygiene sets).
- [ ] Feature flags exist from day one, so unfinished capabilities ship dark.

**Quality gates**
- [ ] Formatter and linter configured and pinned (Python: `ruff` lint + format; TS: `eslint` +
      `prettier` or `biome`). Strict typing (`mypy`/`pyright`, `tsc --strict`).
- [ ] Test runner with markers/folders for **unit** (no DB, network or framework),
      **integration** (real DB) and **architecture** (boundary fitness functions).
      E2E (Playwright) once there is a UI.
- [ ] The test suite **cannot reach paid or live external services**: fake credentials pinned in
      test settings, and network clients that refuse live calls. Prove it with a test.
- [ ] CI on every PR: locked install → lint + format check → architecture tests → unit →
      integration → build. CI runs keyless, with least-privilege `permissions:`, and audits its
      own workflows (zizmor).
- [ ] Dependency update bot configured (Dependabot or Renovate) for packages and CI actions.
- [ ] Pre-commit or agent hooks run format/lint on edited files.

**Runtime & ops**
- [ ] One documented command to run it locally, with prod-like topology (containers; k3d/kind if
      the target is Kubernetes. Don't validate network policy on a cluster that doesn't
      enforce it).
- [ ] `/health` endpoint plus dependency health checks.
- [ ] Structured logging: a module-level logger, never `print`, with context IDs on every line,
      `logger.exception` for errors, and **no PII or secrets in logs**. A correlation ID
      propagates across requests and background jobs.
- [ ] Schema migrations and seed data run in a dedicated migrate step or job, never as a side effect
      of the web process starting. One canonical seed command.
- [ ] Background work goes through a queue with workers. HTTP handlers stay fast.
- [ ] Containers run non-root with pinned base images and resource limits.

**Security baseline**
- [ ] Authn/authz decided in an ADR. Permission checks live in the capability/use case, not only
      in the UI or a single door.
- [ ] Append-only audit log for security-relevant actions.
- [ ] Rate limiting on auth and public endpoints. Sensitive parameters are scrubbed from error reports.
- [ ] Dependency and image scanning in CI.

## Part 3: Building features

1. **Language first.** Name the concept with the glossary's terms. Add new terms to
   `docs/domain/glossary.md` in the same PR.
2. **Find the module.** Create a new one only when the concept belongs to a different language
   or consistency boundary. Then update the context map and write its canvas.
3. **Pick the module's style** (`architecture.md` §2). For core logic, design the aggregate:
   which invariants must hold *immediately* (inside one aggregate), which can be eventual
   (domain events). Keep aggregates small; reference others by ID; one aggregate per transaction.
4. **Build inward-out:** domain model → use case (application service + output ports + unit of
   work) → adapters (repository, HTTP, consumers). Driving adapters stay thin.
5. **Test through the use case** with fakes for the ports (red → green), plus integration tests
   for each adapter against the real thing.
6. Repositories own query efficiency: eager-load what callers read, never N+1, use indexes
   that match the filter + sort, and iterate large sets in chunks. Reads that only render data
   can skip the domain and query straight into DTOs (CQRS-lite).
7. **Cross-module needs** go through the other module's public API (sync) or its integration
   events (async, via the transactional outbox, idempotent consumers), never its internals.
   Side effects that must not be lost (emails, calls to other systems, jobs) go through the outbox,
   not inline in the business transaction.
8. A significant or contested decision gets an ADR **before** the code.
9. Gate unfinished work behind a feature flag. A flag is not a permission.

## Part 4: Definition of done (check before calling anything finished)

- [ ] It was run and observed working end to end on the **intended** path, not a side door.
- [ ] Tests added/updated; architecture + unit + integration all green locally.
- [ ] Lint, format and type checks are clean.
- [ ] No new boundary violations, and no baselining of a real violation to make a test pass.
- [ ] No unpinned versions, secrets, PII-in-logs, broad excepts or stray files introduced.
- [ ] Docs/ADR/AGENTS.md updated if behaviour, architecture or setup changed; glossary and
      context map updated if language or boundaries changed.
- [ ] Single-concern PR with why + how. CI green before merge.
- [ ] The report to the user states what was verified and what wasn't.

## Part 5: Agent tooling for the repo (Claude Code)

Set these up in `<repo>/.claude/` (committed), per the `where` skill's tiers:
- **Rules** (`.claude/rules/*.md`): the Part 1 rules plus stack conventions. Seed from
  `templates/rules/`.
- **Hooks** (`settings.json`): copied by `scaffold.sh` from `starter/common/.claude/`. Verify each
  by piping it a real payload, not by reading its name:
  - PreToolUse(Bash): block `git push` to `main`/`master` (explicit refspec, force push, or a
    bare push from a checkout on main).
  - PreToolUse(Write|Edit): block writes to `.env*` (except `.env.example`), keys and `.git/`.
  - PostToolUse(Write|Edit): lint-fix + format the edited file; feed unfixable issues back.
  - Stop: run the architecture tests when source files changed and feed failures back.
    Custom command: `.claude/arch-tests.cmd`. Kill-switch: `.claude/.stop-tests-disabled`.
- **Keep the standard alive:** when a project teaches a lesson (a new trap, a better hook, a
  missing check), fix it **in this skill's repo** and commit, rather than only in the project.
  Starter files get changed here, then re-copied, never edited per project and forgotten.
- **Skills** for repo-specific knowledge (architecture, deploy, local cluster), written as the
  repo grows. Generic skills stay global; never copy a skill into a repo.
