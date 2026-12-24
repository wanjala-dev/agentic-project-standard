# Architecture (summary)

This repo follows the [agentic-project-standard](https://github.com/wanjala-dev/agentic-project-standard)
(version __STANDARD_VERSION__). This page is the short version; the links go to the full text.

## The rules that are enforced
1. **Modules own their data and expose a small public API.** Other modules import only that API
   (__PUBLIC_API__), never a module's internals.
2. **No cycles between modules.** If two modules need each other, one reacts to the other's events.
3. **Dependencies point inward, and there are two kinds of adapter:**
   - **Driving adapters** call into the module: HTTP handlers (`api`), commands (`cli`), scheduled and
     queue entry points and message consumers (`workers`), and in a frontend the components and hooks
     (`presentation`). They depend on the application layer and stay thin: parse the input, call the
     application, map the result. They never reach the domain's internals, infrastructure, the ORM or
     a network client.
   - **Driven adapters** are called by the module: repositories, external clients, the outbox
     (`infrastructure`). They implement the application's ports, and may import those ports, the
     domain and the framework or ORM.

   The domain imports no framework, ORM or IO library. The application imports the domain and its
   own ports, never an adapter. Wiring lives in `application/providers`.
4. **The shared kernel is innermost:** it imports no module.
5. **Typed edges:** untrusted input is parsed once at the boundary into a typed command or query.

Architecture tests (__ARCH_TESTS__) check 1–4 on every commit and in CI. Each failure names the
file, the line and the fix. Fix the code; don't allowlist a new violation.

## Inside a module
Use only as much structure as the module needs: a use case that calls a repository is fine for
simple CRUD; add a domain model (entities, value objects, invariants) when rules get complex.
`scripts/new-module.sh <name>` creates a module that already passes the architecture tests.

## Read more (full standard)
- [Architecture](https://github.com/wanjala-dev/agentic-project-standard/blob/v__STANDARD_VERSION__/skills/agentic-project-standard/architecture.md):
  module rules, choosing a module's style, DDD (aggregates, domain events, outbox), testing shape.
- [Operations](https://github.com/wanjala-dev/agentic-project-standard/blob/v__STANDARD_VERSION__/skills/agentic-project-standard/operations.md):
  invariants, hard-to-undo changes, telemetry, resilience, rollout.
- [Architecture tests](https://github.com/wanjala-dev/agentic-project-standard/blob/v__STANDARD_VERSION__/skills/agentic-project-standard/architecture-tests.md):
  how they work and how to add one.
