---
description: Build a feature spec-first - plan in docs/plans/, human approval, then test-first
argument-hint: "<the feature, in a sentence>"
---

Build this feature, plan first: $ARGUMENTS

Plan (no production code until the plan is approved):
1. **Name it** in the domain's own terms, the same in code, UI and docs. If `docs/domain/glossary.md`
   exists, add or correct its entries now.
2. **Find the module.** Read the module list in `AGENTS.md` and grep for code that already handles
   the concept. Make a new module only if the concept belongs to a different language or consistency
   boundary: use `/new-module` if `scripts/new-module.sh` exists, and update
   `docs/architecture/context-map.md` if it exists.
3. **Pick the module's style** (`docs/architecture/README.md`, "Inside a module"): a use case over a
   repository for simple data, a domain model for real rules. For an aggregate, say which invariants
   must hold immediately and which can be eventual.
4. **Contested or hard to undo?** If the feature needs a decision that is contested or on the
   hard-to-undo list in `AGENTS.md`, run `/adr` first.
5. **Write the plan** in `docs/plans/<feature-slug>.md`, short:
   - Goal: one or two sentences.
   - Acceptance criteria: observable, testable bullets.
   - Modules and public API: what is added or changed in each module's public API, events included.
   - Tests to write first: for each criterion, the use-case test (fakes for the ports) and any adapter
     integration test.
   - Feature flag: needed or not, and its name.
   - Hard-to-undo parts: schema, contracts, data deletion, auth, shared infrastructure; the ADR if any.
6. **Stop.** Show the plan and wait for the human to approve or change it.

Build (after approval):
7. Write the planned tests first and watch them fail for the right reason.
8. Build inward-out: domain model, then use case (application service and ports), then adapters
   (repository, HTTP, consumers). Edges parse input into one typed command or query. Other modules
   are reached only through their public API or events.
9. Put unfinished behaviour behind the flag from the plan.
10. Run `scripts/check.sh` until it passes. If what you built differs from the plan, update the plan.
11. Suggest `/review`, then `/pr`.

Don't:
- write production code before the plan is approved.
- import another module's internals, or add to an architecture-test allowlist to get green.
- write the tests after the code, to match what it does.
- coin a new term for something the glossary already names.
- use a feature flag as a permission check.
