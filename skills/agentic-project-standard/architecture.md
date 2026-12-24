# Architecture: Modular Monolith + DDD + Explicit Architecture

The default shape for a new system is a **modular monolith**. Modules are **bounded contexts**
(DDD) with hard boundaries and a small public API. Inside each module, use **Explicit
Architecture** (Herberto Graça: DDD + hexagonal + onion + clean + CQRS) **to the depth that
module's complexity earns**.

Two levels, two different questions:
- **Between modules (macro):** how is the system divided, and how do the parts talk? This is
  **non-negotiable** and enforced by tests from day one.
- **Inside a module (micro):** how is the code organized? This **scales with complexity**: full
  layers for the core domain, something lighter for simple supporting modules.

> Why this and not "full layers everywhere": applying hexagonal/clean "by the book" to every
> module produces interfaces with one implementation, mapping code for its own sake and slower
> change, with no extra safety. The boundary between modules is what protects the
> system; layers inside a module are a tool for complexity, not a ritual. (See Further reading.)

---

## 0. Strategic design: before code, and whenever a new module appears

| Artifact | Where | What |
|---|---|---|
| **Ubiquitous language** | `docs/domain/glossary.md` | The domain's terms, one definition each, used identically in code, UI, docs and conversation. A term means one thing *inside one context*; the same word in two contexts gets two entries. |
| **Context map** | `docs/architecture/context-map.md` | Every bounded context and how they relate (upstream/downstream, customer/supplier, conformist, anti-corruption layer, shared kernel, open host / published language). A diagram + one line per relationship. |
| **Subdomain type** | in the context map | Each context is **core** (your differentiator; invest here), **supporting** (necessary, specific to you) or **generic** (solved problem; buy, use a library, or keep it thin). |
| **Bounded Context Canvas** | `docs/domain/contexts/<ctx>.md` | Per context: purpose, strategic classification, domain roles, inbound/outbound communication, ubiquitous language, business decisions, assumptions, open questions. |
| **EventStorming** (optional) | `docs/domain/` | Use it for discovery on a non-trivial domain: list domain events on a timeline, then find commands, aggregates, policies and boundaries. |

Rules:
- Name things from the glossary. A class, table or endpoint whose name isn't in the glossary is a
  smell: either the glossary is missing a term or the code invented one.
- Draw boundaries around **language and consistency**, not around tables or UI screens.
- When integrating with an external system or a legacy model, put an **anti-corruption layer**
  (an adapter that translates) at the boundary, so their model never leaks into yours.

## 1. Module (bounded context) rules: all modules, always

1. **A module owns its data.** Only the module's own code reads or writes its tables. Other
   modules ask through its public API or react to its events. No cross-module joins or
   foreign-key reach-ins in application code.
2. **A module has a small public API.** Everything else is private:
   - `<ctx>/application/service.py`: the façade other modules (and its own adapters) call
   - `<ctx>/application/commands.py`, `queries.py`: the DTOs that API accepts and returns
   - `<ctx>/application/events.py`: **integration events** it publishes for other modules
   - `<ctx>/application/__init__.py` may re-export these
3. **Cross-module communication**, in order of preference:
   1. **Integration events** (async, via the outbox, see §4): for side effects and keeping local copies in sync.
   2. **Calling the other module's public API** (sync): for queries and commands that need an answer now.
   3. **Shared kernel**: only for genuinely shared, stable value types and event contracts.
   Forbidden: importing another module's domain, infrastructure, adapters, mappers or models.
4. **No cycles** between modules. If A and B need each other, one of them should react to the
   other's events, or a boundary is wrong.
5. **Modules are extraction-ready.** If a module had to become a service tomorrow, only its
   adapters and the transport for its public API/events should change.

## 2. Inside a module: pick the style by complexity

| Module type | Style | Layout |
|---|---|---|
| **Core** (complex rules, invariants, your differentiator) | **Full Explicit Architecture**: rich domain model, aggregates, domain events, ports for IO, use cases | §3 full layout |
| **Supporting** (moderate logic) | **Use cases + thin domain**: vertical slices (one file per use case) in `application/`, a small `domain/` only for real rules | §3, `domain/` optional |
| **Generic / CRUD** (little logic) | **Transaction script / vertical slice**: the use case talks to a repository directly | `application/` + `infrastructure/` only |

Upgrade a module's style when its complexity grows (rules multiply, invariants span entities,
bugs cluster). Downgrading is rare; don't start at the top "just in case".

### Layers and dependency rules (when a module uses them)

```
   driving adapters (api, cli, workers, consumers)  →  application  →  domain
   driven adapters  (infrastructure)                →  application ports, domain
   shared kernel                                    ←  everyone (depends on nothing)
```

| Layer | Contains | May import |
|---|---|---|
| **Domain** | Aggregates, entities, value objects, domain services, policies, **domain events**, errors | stdlib + shared kernel only. **No framework, ORM, HTTP or SDK.** |
| **Application** | Use cases, the service façade, **output ports**, commands/queries, event handlers, unit-of-work port, composition root (`providers/`) | domain, shared kernel |
| **Driving adapters** | HTTP controllers, CLI, scheduled entry points, message consumers | application public API. **Thin**: parse → call use case → map result. |
| **Driven adapters** | Repositories, external clients, outbox relay, storage, implementing ports | application ports, domain, framework/ORM |

Rules:
1. **Output ports only, and only at real IO boundaries** (DB, external services, clock, ID
   generation, messaging). Don't create *input* port interfaces: the application service **is**
   the input port. An interface with one implementation and no IO behind it is ceremony.
2. **Domain is pure and immutable where practical.** Value objects are immutable. Entities
   protect their invariants through methods, not public setters. No ORM models in the domain:
   map at the repository.
3. **ORM models live in infrastructure.** Only repositories and mappers touch them.
4. **CQRS-lite:** commands go through aggregates and repositories. Queries may bypass the domain
   and read straight into DTOs (a read model or a plain query) for speed. Don't load aggregates
   just to render a list.
5. **Composition root:** `application/providers/` wires concrete adapters to ports. It's the
   only place in `application/` allowed to import infrastructure.
6. **Typed edges: parse, don't validate.** Driving adapters turn untrusted input into typed
   commands/queries **once**. Inner layers never see raw dicts/JSON. Each use case declares **one
   input type** and receives nothing else. Where data passes through stages (unresolved →
   resolved, draft → submitted), give each stage its own type, so skipping a stage fails to compile
   or type-check.

## 3. Module layout (full; drop what a lighter style doesn't need)

```
<pkg>/<context>/
    application/
        service.py        # PUBLIC: façade
        commands.py       # PUBLIC: input DTOs
        queries.py        # PUBLIC: read DTOs / query objects
        events.py         # PUBLIC: integration events this module publishes
        use_cases/        # one file per use case (a vertical slice)
        ports/            # output ports (repositories, gateways, unit of work)
        handlers/         # reactions to own domain events + other modules' integration events
        providers/        # composition root
    domain/               # core/supporting only
        model/            # aggregates, entities, value objects
        events.py         # domain events (internal, past tense)
        services.py
        policies.py
        errors.py
    infrastructure/
        repositories/
        adapters/         # external services, anti-corruption layers
        outbox/           # (if this module publishes events)
    api/                  # HTTP: one controller module + one routes module
    mappers/              # (optional) API serializers: DTO <-> wire format, no queries
    cli/
    workers/              # scheduled/queue entry points: thin
    tests/
        unit/             # domain + use cases with fakes: no DB, no network
        integration/      # repositories, endpoints, outbox against real infrastructure
```
Cross-cutting, outside modules: `shared_kernel/` (innermost; imports no module),
`shared_platform/` (flags, tenancy, observability, outbox relay plumbing),
`infrastructure/persistence/` if the framework requires models in one place.

## 4. Tactical DDD rules (for modules with a domain model)

**Aggregates** (Vaughn Vernon's rules):
1. Model **true invariants** inside one aggregate boundary: what must be consistent *immediately*.
2. Design **small aggregates**. A root plus the minimum it needs to enforce its invariants.
3. Reference other aggregates **by identity**, never by object reference.
4. **Modify one aggregate per transaction.** Changes to other aggregates happen
   **eventually**, triggered by domain events.

**Domain events:**
- Aggregates **record** events (append to a list) when something meaningful happens; they never
  publish directly. Names are past tense in the ubiquitous language (`InvoiceIssued`).
- The **Unit of Work** collects recorded events when it commits and dispatches them to handlers.
- **Domain events** are internal to a module and can change freely. **Integration events** are
  the module's published contract to others (in `application/events.py`), versioned and kept
  backward compatible. A handler translates one into the other.

**Transactional outbox** (for integration events and any side effect that must not be lost):
- Write the state change **and** the outgoing event row **in the same DB transaction**. A relay
  (polling, or log tailing) publishes from the outbox afterwards.
- This guarantees "sent if and only if committed" without distributed transactions. Delivery is
  **at-least-once**, so **every consumer is idempotent** (dedupe on event ID).
- Never call an external system or enqueue a job directly inside the business transaction and
  hope both succeed.

**Unit of Work + repositories:**
- One UoW per use case invocation: `with uow: ...; uow.commit()`. It owns the transaction and
  event collection.
- Repositories are per aggregate (`get`, `add`, and the queries the domain needs), and exist only
  for aggregate roots.

## 5. Testing strategy (shape follows the architecture)

- **Unit tests enter through the use case** (the application service), with **fakes** for
  output ports: an in-memory repository and a fake unit of work. They test behaviour, not
  internal classes. No DB, no network, no framework. Most tests live here.
- **Domain tests** for aggregates with rich invariants.
- **Integration tests** for each adapter against the real thing (repository ↔ DB, outbox relay,
  external client against a sandbox or contract), plus a few end-to-end tests per critical flow.
- **Query-count assertions** on list endpoints and hot paths ("this page takes ≤ 4 queries"), so
  an N+1 regression fails the build. Reads inside one request go through a batching layer
  (DataLoader-style), so independent lookups are coalesced.
- **Architecture tests** enforce §1 and §2 (see `architecture-tests.md`).
- **Contract tests** for integration events and public APIs other modules or services depend on.

## 6. Hub-and-spoke for "many sources → one truth"

When many inputs produce the same kind of record (scanners → findings, banks → transactions,
providers → events):
- **One canonical record** owned by one module, with a normalized schema (use a public standard
  when one exists), dedup fingerprint and lifecycle. No per-source tables.
- **One port, one adapter per source** (each adapter is an anti-corruption layer) + a registry
  entry. Adding a source changes nothing downstream. Test that when the second source arrives.
- Consumers react to the hub's integration events.

## 7. Security architecture

- **Gate the capability, not the door.** Authorization lives in the use case that owns a
  dangerous capability, so every caller (HTTP, task, event handler, agent tool) inherits it.
  **Fail closed** when principal, tenant or mode can't be resolved.
- **Tenant scope is set by the system** (request context/runtime), never by payloads or model
  output.
- **Risk tiers:** read / reversible write / irreversible. Irreversible actions need explicit
  human approval, and automation never raises that ceiling.
- Append-only audit trail; soft-delete with tombstones where recovery matters.

## 8. If the project includes AI agents

- Agent tools are driving adapters: they call **use cases**, never repositories or ORM.
- Every tool declares its risk tier and tenancy scope. The tenant ID is injected by the runtime,
  never a tool argument.
- Trace every run (prompts, tool calls, cost, latency). Keep an eval set and re-run it on
  every prompt or model change.
- Timeouts, retries with backoff, and budgets on every model call.

## 9. Frontends

A browser app follows the same architecture, with one substitution: **what drives the application is
a person looking at a screen, so the driving adapter is the user interface.**

| Backend | Frontend |
|---|---|
| `api/`, `cli/`, `workers/` (driving adapters) | `presentation/`: components and hooks. Thin: render state, pass what the person did to the application service. No rule, no HTTP call, no storage access |
| `application/` | The same: use cases and ports, with no UI library. A use case runs in a unit test without a browser |
| `domain/` | The same: types and rules, in the plain language |
| `infrastructure/` (driven adapters) | HTTP clients for the module's endpoints, browser storage, in-memory versions: they implement the ports |
| `application/providers/` + the process entry point | The same, plus a shell (`src/app`, `src/main`) that decides which adapter implements which port and lays out the screens |

Everything in §1 holds: a module (what frontend code often calls a feature) owns its state and exposes a
small public API (`index.ts`); other modules and the shell import only that; no cycles. Two rules are
specific to a browser:
- **The network and storage are IO.** `fetch`, `localStorage` and the like appear only in driven
  adapters and the shared platform. A component that calls `fetch` is a controller that queries the
  database.
- **Configuration is read at run time,** from a file the server writes from its environment, never baked
  into the build: one build runs in every environment.

`--framework react` ships this, enforced by architecture tests and lint rules.

## Further reading

- Herberto Graça, *Explicit Architecture*: https://herbertograca.com/2017/11/16/explicit-architecture-01-ddd-hexagonal-onion-clean-cqrs-how-i-put-it-all-together/
- Victor Rentea, *Overengineering in Onion/Hexagonal Architectures*: https://victorrentea.ro/blog/overengineering-in-onion-hexagonal-architectures/
- Milan Jovanović, *Where Vertical Slices Fit Inside the Modular Monolith Architecture*: https://www.milanjovanovic.tech/blog/where-vertical-slices-fit-inside-the-modular-monolith-architecture
- Percival & Gregory, *Architecture Patterns with Python* (Cosmic Python: repository, UoW, message bus, testing with fakes): https://www.cosmicpython.com/
- Vaughn Vernon, *Implementing Domain-Driven Design* (aggregate rules, ch. 10)
- microservices.io, *Transactional outbox*: https://microservices.io/patterns/data/transactional-outbox.html
- Microsoft, *Domain events: design and implementation*: https://learn.microsoft.com/en-us/dotnet/architecture/microservices/microservice-ddd-cqrs-patterns/domain-events-design-implementation
- Logan Martel, *Shopify's 90-day Storefront Renderer rewrite in Rust* (typed stages, batched IO, behaviour specs, differential testing): https://shopify.engineering/rust
- Vivek Nair, *Using a "chaos loop" to harden the Claude Docs launch* (invariants, legibility, fault-injection loops): https://claude.dev/blog/chaos-loop-claude-docs-launch/
- DDD Crew, *Bounded Context Canvas* + *Context Mapping*: https://github.com/ddd-crew/bounded-context-canvas · https://github.com/ddd-crew/context-mapping
