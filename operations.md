# Operations: invariants, telemetry, resilience, rollout

How a system built with agents stays correct under load and through change. Applies to the
**Service** and **Product** profiles. Prototypes need only §1.

## 1. Write the invariants down first

Before an agent (or a person) changes a system, the things that must stay true are written in
`AGENTS.md` under **Invariants**, as testable statements:

- "Once the server acknowledges a write, it is never lost."
- "A document opens in < 300 ms at p95, regardless of history length."
- "A payment is captured at most once per order."

Each invariant has a test, a load scenario or a monitor that would catch its violation. An
invariant nobody can check is a wish. Long agent sessions drift from their goal. Invariants written
in the agent's instructions are what keep them on target.

## 2. Hard-to-undo changes need a human

`AGENTS.md` lists the **hard-to-undo** change classes. Before making one, the agent stops and
presents **2–3 options with a recommendation**, then waits. The default list:

- database schema, key layout, or how data is stored/materialized
- public API or event contracts other systems depend on
- deleting data, rewriting history, or anything without a rollback
- authentication, authorization, secrets and billing paths
- infrastructure that costs money or is shared

Easy-to-undo changes (behind a flag, revertible by redeploy) go ahead without asking, and are
reported afterwards.

## 3. Make the system legible (telemetry before tuning)

You can only fix what you can see, and an agent can only see what you emit.
- **Every operation is named and costed:** each request, task and query emits its name, duration
  and outcome. Each database query also reports **rows scanned vs rows returned**. A large gap
  means a missing index.
- Traces carry a correlation ID across HTTP, queues and tasks.
- When a diagnosis is a guess, **add the missing signal first**, then decide. Drop a fix that the
  next measurement doesn't support.
- Give agents read access to telemetry (via an MCP server or CLI) so they work from data.
- Minimize dependencies on hot paths, so the numbers trace to code you own and can read.

## 4. Resilience defaults

- **Timeouts on every outbound call**, and server-side read/write/idle timeouts.
- **Bounded everything:** connection pools, worker concurrency, queues, request bodies, caches.
  Unbounded is a memory incident waiting for traffic.
- **Admission control / load shedding:** a fixed number of in-flight slots plus a short queue.
  When full, return 503 fast instead of slowing everyone down. Cap per-tenant usage so one
  tenant can't starve the rest.
- **Retries** only for retryable *and* idempotent operations, with exponential backoff + jitter and
  a retry budget. Watch for amplification across layers.
- **Circuit breakers** for dependencies that go down. Run a new breaker in **shadow mode** (log what
  it would have done) before it gates real traffic.
- **Idempotency keys** on every write that can be retried (client retries, queue redelivery,
  webhooks).
- **Autoscale on saturation, not just CPU:** include queue depth / in-flight work, and count
  refused requests as demand.

## 5. Prove it before production: the chaos loop

For anything with real traffic, run a **fault-injection loop against a production-like staging
environment** before launch, and again before big changes:

1. Write the scenario list: 10× expected traffic, a burst of reconnects, one hot record, an
   instance killed mid-request, the database stalling, a deploy in the middle of a spike, a
   dependency returning 503s.
2. Loop: apply load/fault → read telemetry → find the cause (add telemetry if unclear) → propose
   options → fix (hard-to-undo fixes go to a human, §2) → review in a **separate session** →
   deploy to staging → rerun.
3. Ship fixes **behind runtime flags**, so production response is "flip a flag", not "hotfix".
4. Track token/compute spend per iteration. Long loops are expensive, so stop when the scenario
   list passes.

## 6. Rollout

- **Kill switch first:** before routing traffic to anything new, prove you can turn it off.
- **Shadow / mirror** real traffic to the new path and compare responses before serving them.
- **Canary**, then widen: by tenant, then by share of traffic. Rollback must be safe at each step,
  and rehearse a rollback deliberately.
- Keep a user's session on one version during a migration (sticky routing) to avoid mixed state.

## 7. Rewrites and migrations between systems

- Capture behaviour as **language-neutral specs** (Given–When–Then data: starting state, request,
  expected response and side effects), with provenance back to where each came from (an old
  test, a production diff, a bug).
- Grow specs by **differential testing**: run old and new on the same inputs and turn every
  difference into a spec (keep it only if the old system passes it).
- Mark known failures with a strict expected-failure flag that **fails when the spec starts
  passing**, so the mark is removed in the same change as the fix.
- Specs also assert **IO round-trip counts**, so performance regressions fail like correctness ones.

## 8. Agent workflow

- One change → one PR → full checks in CI → **independent review** (a separate agent session or a
  person that didn't write it) → merge.
- Encode repeated review comments as **deterministic checks** (lint rules, architecture tests). Use a
  model as a classifier only for judgement calls a rule can't express, such as "this reimplements an
  existing shared utility".
- When several agents work in parallel, each claims its task and the paths it will touch, so work
  doesn't collide. Use worktrees.
