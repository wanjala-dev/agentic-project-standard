---
name: agentic-project-standard
description: The engineering standard for EVERY new project and for bringing an existing repo up to standard. Ships tested starters for Python (Django and Flask frameworks; Celery and Postgres add-ons), TypeScript (Encore for services, React for frontends), Go, Rust and Ruby (Rails) and OpenTofu (--iac) via an interactive scaffold. Covers sizing the project (prototype/service/product), what to set up on day one (AGENTS.md + CLAUDE.md, rules, tests, lint, CI, hooks, ADRs, secrets, lockfiles + update bot), the architecture to follow (modular monolith of DDD bounded contexts with public APIs; Explicit Architecture inside each module to the depth it needs; aggregates, domain events, outbox; all enforced by architecture tests), how to work (worktrees, trunk-based, small PRs, verify-don't-guess, no shortcuts, reuse before build), and the definition-of-done checklist. Use when starting a new project or service, scaffolding a repo, writing a repo's AGENTS.md/CLAUDE.md, adding a new module/bounded context, or reviewing whether a repo meets the standard. Triggers on "new project", "new repo", "new service in python/typescript/go/rust/ruby", "django", "celery", "rails", "encore", "react", "frontend", "single-page app", "opentofu", "scaffold", "bootstrap", "start a service", "set up the repo", "project standard", "is this up to standard".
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
- `operations.md`: invariants, the hard-to-undo list, telemetry, resilience defaults, the
  chaos loop, rollout, rewrites, and the agent review workflow.
- `architecture-tests.md`: how to write the architecture tests (principles, full catalogue,
  Python / TypeScript / Go / Rust implementations, allowlists, strict xfail, CI/hook wiring).
- `templates/AGENTS.md` + `templates/CLAUDE.md`: agent instructions. AGENTS.md is the
  tool-neutral source (read by Codex, Cursor, Copilot, Claude Code…); CLAUDE.md imports it with
  `@AGENTS.md` and adds Claude-only notes.
- `templates/adr.md`, `templates/rules/`: ADR template and the always-on rule files.
- `stacks/<language>/RULES.md` (+ `stacks/python/addons/<addon>/RULES.md`): per-language and
  per-framework rules (Python, TypeScript, Go, Rust; Django, Celery, Postgres).
- `TOOLS.md`: every tool the kit uses and its license.
- `starter/` + `stacks/` + `ci/`: the starter kit, which `aps new` scaffolds from. **Scaffold from it
  instead of writing files from scratch**, so every project starts identical (see Part 0).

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
| Module boundaries + architecture tests (`architecture.md` §1) | No: one package, but keep IO out of the core logic | Yes, even with one module | Yes |
| Inside a module (`architecture.md` §2) | Simple functions | As simple as the module allows: a use case calling a repository is fine | Style by complexity; tactical DDD (aggregates, events, outbox) where rules are complex |
| Strategic DDD docs (`--ddd`) | No | Opt in when the domain is complex | Glossary + context map + a canvas per context |
| Architecture tests | No | Core set (starter kit) | Core set + invariants + security (catalogue E/F) |
| ADRs | No | Stack + contested decisions | Every binding decision |
| CI | Lint + tests | Full pipeline | Full pipeline + dependency/image scanning |
| Worktrees + PR-only `main` | Optional | Yes | Yes |
| Feature flags, audit log, migrate job, health checks | No | As needed | Yes |
| Lockfile + update bot (Dependabot/Renovate) | Lockfile | Both | Both |
| Security baseline (Part 2) | Secrets only | Yes | Yes + threat model ADR |

Rules for profiles:
- A prototype that turns out to matter gets **promoted**: re-run `aps new` on it (it never
  overwrites) and work through the Service column. Don't let a prototype become a product by drift.
- When unsure between two profiles, pick the higher one. Removing ceremony is easier than
  retrofitting architecture.

### Scaffold
```bash
aps new                                       # interactive: language, add-ons, profile, CI, name
aps new ./svc --lang python --addons django,celery,postgres --profile service
aps new ./web-api --lang typescript --ci gitlab
aps new ./svc --lang go --module github.com/acme/svc --ci buildkite
aps new ./engine --lang rust --profile product
aps new ./svc --lang go --addons postgres --deploy k8s      # + Kustomize manifests and a local k3d cluster
aps new ./svc --framework django --deploy k8s               # Django + DRF + Celery + Valkey + Postgres
aps new ./api --framework flask --addons postgres
aps new ./svc --framework encore --deploy k8s               # Encore v2 (TypeScript), self-hosted
aps new ./web --framework react                             # a frontend: React + Vite, same architecture, nginx image
aps new ./anything --lang none                              # common kit only
aps new ./infra --iac opentofu                              # an infrastructure repo: OpenTofu on AWS, keyless gate, OIDC plan/apply
aps new ./svc --lang go --json --dry-run                    # machine-readable plan, nothing written
aps new --help                                              # every option, what it brings, its default
```
`aps` is the kit's command-line tool and its only entry point; the kit is embedded in the binary. Check
it first: `aps version` should print this skill's version (the `VERSION` file beside this one). If `aps`
is missing or older, install it:
```bash
go install github.com/wanjala-dev/agentic-project-standard/cli/cmd/aps@latest   # with Go 1.27+
```
Without Go, download the release for your platform and check it before you run it (needs `gh`):
```bash
os=$(uname -s | tr '[:upper:]' '[:lower:]'); arch=$(uname -m | sed 's/x86_64/amd64/; s/aarch64/arm64/')
gh release download --repo wanjala-dev/agentic-project-standard --pattern "aps_*_${os}_${arch}.tar.gz" --pattern checksums.txt
shasum -a 256 --check --ignore-missing checksums.txt     # Linux: sha256sum --check --ignore-missing checksums.txt
gh attestation verify aps_*_"${os}_${arch}".tar.gz --repo wanjala-dev/agentic-project-standard
tar -xzf aps_*_"${os}_${arch}".tar.gz aps && mkdir -p ~/.local/bin && mv aps ~/.local/bin/   # or anywhere on PATH
```

An agent asks the owner for language, add-ons, profile,
CI system and deploy target (or uses what they already said), then runs the flag form; `--json` gives it the list of
copied and skipped files and the next steps. The scaffold **never overwrites existing files** (they
are listed as skipped, to merge by hand) and **never brings back a file the project deleted** (listed as
left out; `--restore` writes it again). It records the choices in `AGENTS.md` and
`.agentic-standard.json` (with the standard's version and every file it wrote), and initializes git on
`main` if needed.

| Option | Choices (default first) |
|---|---|
| `--lang` | python, typescript, go, rust, ruby (Rails), none |
| `--framework` | none, django, flask (python); encore, react (typescript); rails (ruby): a runnable app on the framework. django brings postgres + celery; encore and rails bring postgres; react is a frontend |
| `--iac` | opentofu: an infrastructure repo instead of an app (its own project type; not combinable with `--lang`, `--framework`, `--addons`, `--deploy`). `live/<env>` roots with S3 state + KMS state/plan encryption, `modules/` with mocked tests, `bootstrap/` (state bucket, KMS key, GitHub OIDC roles), `policy/` Rego. GitHub CI only (for now): keyless gate, OIDC plan on PRs, apply on main behind a `prod` environment, daily drift check. No Dockerfile, runtime contract or DDD docs |
| `--addons` | celery, ai (python); postgres (any). `django` is kept as an alias for `--framework django`. Django gets ai by default; `--no-ai` leaves it out |
| `--profile` | service, prototype, product |
| `--ci` | github, gitlab, buildkite, none |
| `--deploy` | none, k8s: Kustomize base + `local`/`prod` overlays, k3d cluster config, `scripts/k8s.sh` (no Terraform or cloud setup) |
| `--ddd` / `--no-ddd` | glossary, context map and context canvas; on by default only for `product` |
| `--ai-attribution`, `--python`, `--line-length` | house preferences: `none`, `3.14`, per-language default |

**One gate everywhere: `scripts/check.sh`.** Git hooks (lefthook), agents and every CI system run
the same script: locked install → format → lint → types → architecture tests → tests with a coverage
floor (80%) → security → iac (trivy config: Dockerfile and rendered Kubernetes overlays) → image (build the
image, fail on fixable HIGH/CRITICAL CVEs). `scripts/check.sh format lint` runs chosen steps; the pre-push
hook skips only the slow `image` step (`CHECK_SKIP=image`), which CI runs. CI files are a few lines
that call it, so changing CI provider changes one small file.

| Stack | Gate steps beyond the common ones | Architecture tests |
|---|---|---|
| **python** | ruff (incl. security rules), mypy strict, pytest + coverage, tests can't reach the network | `tests/architecture/` |
| **typescript** | Prettier, ESLint strict-type-checked, `tsc` strict, knip (dead code), Vitest + coverage, dependency-cruiser | `tests/architecture/` |
| **go** | gofmt, `go vet`, golangci-lint, race detector + coverage, **govulncheck** | `internal/architecture/` |
| **rust** | rustfmt, clippy pedantic (no unwrap/panic, `unsafe` forbidden), coverage, **cargo-deny** | `crates/architecture/` + compiler-enforced crate visibility |
| **ruby** (Rails) | RuboCop (+ Rails, Minitest, Performance; Security cops on), `zeitwerk:check`, Minitest + SimpleCov on real Postgres, `db/schema.rb` matches the migrations | `test/architecture/` (Prism-based constant resolution) |
| **iac opentofu** (`--iac`) | Its own gate, no credentials needed: `tofu fmt -check`, `tofu validate` in every root and module, `tofu test` (mock_provider), trivy with `policy/*.rego`, lock files carry every platform's hashes, then security | `policy/` (Rego for trivy) + account-ID and module-path rules in `check.sh policy` |

**Security, on every stack:** `scripts/security.sh` runs **gitleaks** (secrets in the working tree,
staged changes and history) and **osv-scanner** (known-vulnerable dependencies in any lockfile).
`scripts/install-tools.sh` installs them pinned and SHA-256-verified into `.tools/bin`. All are open
source and free for commercial use (see `TOOLS.md`). Exceptions need a reason and an expiry
(`.gitleaksignore`, `osv-scanner.toml`, `.trivyignore`).

**A container from day one, on every stack.** The composition root is a tiny standard-library server
that keeps the **runtime contract** (`docs/runbooks/runtime.md`): config from env, `HOST`/`PORT`,
`/healthz` (alive) and `/readyz` (can take traffic), JSON logs on stdout, drain and exit 0 on SIGTERM,
and a `migrate` command run as its own step. The Dockerfile is multi-stage, pins base images by tag and
digest, runs as a numeric non-root user and ships no package manager. `scripts/container.sh
build|scan|lint`. Replace the server with your framework when you need one; keep the contract.

**Kubernetes (`--deploy k8s`).** `deploy/k8s/base` (Deployment, Service, PDB, migrate Job, default-deny
NetworkPolicy) plus `overlays/local` and `overlays/prod`, in a namespace that enforces Pod Security
`restricted`. Locally it runs on k3d, which enforces NetworkPolicy (Docker Desktop's Kubernetes doesn't):
`scripts/k8s.sh up`, `deploy` (build, import, then apply in phases: dependencies → migrate Job → web),
`forward`, `down`. Every kubectl call names the k3d context, so it can't touch another cluster.
Production gets a starting overlay and a runbook (`docs/runbooks/kubernetes.md`), not infrastructure:
the cluster, registry and secret manager are the owner's choice.

| Framework | Gives you |
|---|---|
| **django** | A runnable service laid out per architecture.md §3: modules in `components/`, ORM models in `infrastructure/persistence/<module>/` (installed automatically), settings per environment (`config/settings/{base,local,dev,test,prod}.py`), custom user model with a domain entity + repository, DRF (deny by default) with an OpenAPI 3 schema and Swagger UI + ReDoc served by the app (no CDN), Celery worker + beat on Valkey with Flower (the monitoring UI, behind credentials outside local), Django cache, S3-or-disk storage, Postgres full-text search, gunicorn, health checks that survive Kubernetes probes, `requirements/` generated from `uv.lock`; gate adds `makemigrations --check`, `check --deploy` and migration-safety tests; tests run on real Postgres (compose.yml) |
| **flask** | App factory, env settings, health + readiness checks (Postgres with the add-on), gunicorn, `requirements/`, a committed OpenAPI 3 contract (`config/openapi.json`) that every request is checked against (openapi-core) and every response in the tests, served at `/api/schema` with Swagger UI at `/api/docs/` from files fetched pinned and SHA-512-verified (no CDN) |
| **rails** | A Rails API (only the Rails frameworks it loads) laid out per architecture.md §3: modules in `app/modules/<module>/` with a public `app/modules/<module>.rb`, Active Record classes beside the repository that maps them to domain values (`Data.define`), tests in `test/modules/<m>/{unit,integration}`, Puma with JSON logs and a drained SIGTERM, production config that fails at boot without its secrets, a committed OpenAPI 3 contract (`config/openapi.json`) that committee checks every request against (and every response in the tests), served at `/api/schema` with Swagger UI at `/api/docs` from files fetched pinned and SHA-512-verified (no CDN); gate adds `zeitwerk:check` and a schema-drift check. Brakeman is not included (its license needs a paid license for commercial use) |
| **encore** | Encore v2, **self-hosted only** (never Encore Cloud; telemetry off): an `api` service (Express) with a §3 module over Encore's Postgres, a public gateway that exposes only listed routes, a committed OpenAPI 3 contract (`services/api/openapi.json`) that every request is checked against (express-openapi-validator) and every response in the tests, served at `/api/schema` with Swagger UI at `/api/docs/` from `swagger-ui-dist` (no CDN), `encore test` with coverage and `encore check` in the gate, a distroless Node 26 image and a golang-migrate migrations image (0 findings), infra configs generated from the code and committed so route changes are reviewed |
| **react** | A frontend: a single-page app (React, Vite, Vitest + Testing Library) with the same architecture as the backends (architecture.md §9). Modules in `src/modules/<module>/{domain, application, infrastructure, presentation}` with a public `index.ts`; components and hooks are the driving adapter and import only their module's `application/`; use cases return results and run without a browser; one HTTP client with timeouts and an `X-Request-ID`; a shell (`src/app`, `src/main.tsx`) that composes the modules. Architecture tests check the imports, ESLint refuses `fetch` and browser storage outside `infrastructure/`. Runtime configuration from `/config.json`, written by the container from its environment (one build for every environment). The image is nginx (official, stable; non-root, read-only root) that keeps the runtime contract: health endpoints, JSON request logs with a request ID and the route, security headers with a CSP, hashed assets cached for good, client-side routes that survive a reload. Runs out of the box on an in-memory adapter until it is given an API |

| Add-on | Gives you |
|---|---|
| **ai** (django; on by default) | pgvector on the app's Postgres, an embeddings port, a LangGraph answer workflow with its state in Postgres, and a `knowledge` module (documents → passages, hybrid vector + full-text search, cited answers, per-user threads). Runs and tests with no API key; real models plug in through LangChain (`AI_EMBEDDINGS`, `AI_CHAT_MODEL`) |
| **celery** (python) | Celery rules + canonical config + tests for task names, routes and time limits |
| **postgres** (any) | Postgres rules: pooling, N+1 + query-count tests, indexes, constraints, migration locks |

Agent guardrails (Claude Code): `settings.json` denies reading `.env` files and force pushes; hooks
block pushes to `main` (including `--all`, `--mirror`, quoted refs, `gh api` ref writes), block writes
to secrets and `.git/` (file tools and shell), format edited files, and run the architecture tests
when the agent stops. Guard hooks **fail closed** if they can't parse their input.

After scaffolding: fill in AGENTS.md (facts, **invariants**, the **hard-to-undo** list), write ADR
0002 (stack), commit the lockfile, run `scripts/install-tools.sh` and `scripts/check.sh` (it passes
on an empty repo), and protect `main` on the git host (require the check; turn on secret scanning and
update-bot alerts where the host has them).

A new language or framework becomes a stack/add-on here once it has worked in a real project,
with its own self-test section (`selftest/run.sh`), so the next project gets it for free.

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

The scaffold does most of it, and the gate or a hook checks what it does. Items marked *(not in the
starters)* are not shipped: they are yours to build or switch on, and nothing checks them until you do.
The scaffold's next steps list them too.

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
- [ ] Branch protection on `main`: required CI checks, no direct pushes. *(Not in the starters: a
      setting on the git host. The agent hooks only block pushes from the agent.)*

**Secrets**
- [ ] Secrets come only from env vars or a secret manager. `.env.example` lists every key with
      empty or fake values. Never commit secrets, and never use a "allow this secret" bypass;
      fix the history instead.
- [ ] Secrets are scanned locally and in CI (gitleaks). Where the host offers it, also turn on its
      own secret scanning, push protection and vulnerability alerts.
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
- [ ] `.claude/rules/` seeded from `templates/rules/` plus the stack's and add-ons' `RULES.md`.
- [ ] **Invariants** and the **hard-to-undo** list written in AGENTS.md (`operations.md` §1–2).

**Architecture**
- [ ] Follow `architecture.md`: a modular monolith whose modules are bounded contexts, each
      owning its data and exposing a small public API. Inside, Explicit Architecture layers to
      the depth the module needs (full for core, lighter for supporting/generic).
- [ ] If the domain is complex (always for Product; `--ddd`): strategic design written down in
      `docs/domain/glossary.md` and `docs/architecture/context-map.md`. A CRUD service doesn't need it.
- [ ] Architecture tests exist from the first commit, even when there's only one module
      (`architecture-tests.md`: at least the structure, layer, boundary and test-hygiene sets).
- [ ] Feature flags exist from day one, so unfinished capabilities ship dark. *(Not in the starters: you build it.)*

**Quality gates**
- [ ] Formatter and linter configured and pinned (Python: `ruff` lint + format; TS: `eslint` +
      `prettier` or `biome`). Strict typing (`mypy`/`pyright`, `tsc --strict`).
- [ ] Test runner with markers/folders for **unit** (no DB, network or framework),
      **integration** (real DB) and **architecture** (boundary fitness functions).
      E2E (Playwright) once there is a UI.
- [ ] The test suite **cannot reach paid or live external services**: fake credentials pinned in
      test settings, and network clients that refuse live calls. Prove it with a test. *(The Python and
      TypeScript starters ship that test; on Go, Rust and Ruby you write it.)*
- [ ] **One gate, `scripts/check.sh`,** run by git hooks, agents and CI: locked install → format →
      lint → types → architecture tests → tests with a coverage floor → security (secrets +
      vulnerable dependencies). CI runs keyless with least privilege; GitHub workflows are audited
      by zizmor.
- [ ] Dependency update bot configured (Dependabot or Renovate) for packages and CI actions.
- [ ] Git hooks (lefthook) run the fast checks + a staged-secret scan before commit and the full gate
      before push; agent hooks format edited files.

**Runtime & ops**
- [ ] One documented command to run it locally, with prod-like topology (containers; k3d/kind if
      the target is Kubernetes. Don't validate network policy on a cluster that doesn't
      enforce it).
- [ ] `/healthz` (liveness) and `/readyz` (readiness, with dependency checks) per the runtime contract.
- [ ] Every request, task and query is **named and costed** in telemetry (`operations.md` §3);
      timeouts and bounds on all IO, pools and queues (`operations.md` §4). *(Requests: shipped, per the
      runtime contract's "Requests" row. Tasks and queries: not in the starters.)*
- [ ] Structured logging: a module-level logger, never `print`, with context IDs on every line,
      `logger.exception` for errors, and **no PII or secrets in logs**. A correlation ID
      propagates across requests and background jobs. *(Shipped for requests: `X-Request-ID` is kept or
      made and every line logged while serving the request carries it; Encore uses its trace ID. Jobs:
      Django's Celery tasks carry the ID of the request that queued them; other queues are yours.)*
- [ ] Schema migrations and seed data run in a dedicated migrate step or job, never as a side effect
      of the web process starting. One canonical seed command.
- [ ] Background work goes through a queue with workers. HTTP handlers stay fast. *(Shipped only by
      the `celery` add-on.)*
- [ ] Containers run as a numeric non-root user, read-only root filesystem, base images pinned by digest,
      no package manager at runtime, resource limits set; the image is scanned in the gate.

**Security baseline**
- [ ] Authn/authz decided in an ADR. Permission checks live in the capability/use case, not only
      in the UI or a single door. *(Not in the starters: you build it.)*
- [ ] Append-only audit log for security-relevant actions. *(Not in the starters: you build it.)*
- [ ] Rate limiting on auth and public endpoints. Sensitive parameters are scrubbed from error reports.
      *(Not in the starters, except Rails' parameter filter.)*
- [ ] Dependency scanning in the gate (osv-scanner; plus govulncheck / cargo-deny) and image +
      configuration scanning (trivy).

## Part 3: Building features

In a scaffolded repo, Claude Code's `/feature` walks these steps, with a plan in `docs/plans/` that a
human approves before any code.

1. **Language first.** Name the concept in the domain's own terms, used the same way in code, UI and
   docs. If the project keeps a glossary (`--ddd`), add new terms to it in the same PR.
2. **Find the module.** Create a new one only when the concept belongs to a different language
   or consistency boundary. Then update the context map and write its canvas.
3. **Pick the module's style** (`architecture.md` §2). For core logic, design the aggregate:
   which invariants must hold *immediately* (inside one aggregate), which can be eventual
   (domain events). Keep aggregates small; reference others by ID; one aggregate per transaction.
4. **Build inward-out:** domain model → use case (application service + output ports + unit of
   work) → adapters (repository, HTTP, consumers). Driving adapters stay thin and **parse input
   into one typed command/query** at the edge (parse, don't validate).
5. **Test through the use case** with fakes for the ports (red → green), plus integration tests
   for each adapter against the real thing.
6. Repositories own query efficiency: eager-load what callers read, never N+1, use indexes
   that match the filter + sort, and iterate large sets in chunks. Reads that only render data
   can skip the domain and query straight into DTOs (CQRS-lite).
7. **Cross-module needs** go through the other module's public API (sync) or its integration
   events (async, via the transactional outbox, idempotent consumers), never its internals.
   Side effects that must not be lost (emails, calls to other systems, jobs) go through the outbox,
   not inline in the business transaction. (The starters have no outbox yet: build it to the shape in
   `architecture.md` §4 when the first such side effect appears.)
8. A significant or contested decision gets an ADR **before** the code.
9. Gate unfinished work behind a feature flag. A flag is not a permission.

## Part 4: Definition of done (check before calling anything finished)

- [ ] It was run and observed working end to end on the **intended** path, not a side door.
- [ ] Tests added/updated, and **`scripts/check.sh` passes** locally (format, lint, types,
      architecture, tests + coverage, security).
- [ ] No new boundary violations, and no baselining of a real violation to make a test pass.
- [ ] No unpinned versions, secrets, PII-in-logs, broad excepts or stray files introduced.
- [ ] Docs/ADR/AGENTS.md updated if behaviour, architecture or setup changed; glossary and
      context map updated if language or boundaries changed.
- [ ] Single-concern PR with why + how. CI green, then an **independent review** (a separate
      session or person) before merge. Hard-to-undo changes were approved by a human first.
- [ ] The report to the user states what was verified and what wasn't.

## Part 5: Agent tooling in every scaffolded repo

Everything below is written by the scaffold and works without this plugin installed.

| What | Where | Notes |
|---|---|---|
| Instructions | `AGENTS.md` (+ `CLAUDE.md` importing it; Gemini reads it via `.gemini/settings.json`) | Short, repo-specific facts. Stack rules in `.claude/rules/` load only for matching files |
| Guard hooks | `.claude/hooks/` | Block pushes to `main` and writes to secrets; fail closed. One set of scripts, wired for **Claude Code** (`.claude/settings.json`), **Codex** (`.codex/hooks.json`), **Cursor** (`.cursor/hooks.json`), **Copilot** (`.github/hooks/`) and **Gemini** (`.gemini/settings.json`). `--agents` picks which |
| Permission rules | `.claude/settings.json` | Deny reading `.env` files and force pushes; ask before destructive git commands |
| The gate | `scripts/check.sh` | What "done" means, for any agent |
| New module | `scripts/new-module.sh <name>` (Claude Code: `/new-module`) | A module that already passes the architecture tests |
| Parallel work | `scripts/wt.sh new <name> --paths "…"` | A worktree on `feat/<name>` plus a claim on the paths you'll touch; overlapping claims are refused. Same machine only |
| Independent review | `.claude/agents/reviewer.md` (Claude Code: `/review`) | A fresh-context reviewer that runs the gate, checks the diff against `AGENTS.md`, and tries to disprove each finding before reporting it |
| Feature workflow | `.claude/commands/feature.md` (Claude Code: `/feature`) | Part 3 as steps: name it, find the module, plan in `docs/plans/<slug>.md`, stop for approval, then build test-first and run the gate. Not in `--iac` repos |
| Decision record | `.claude/commands/adr.md` (Claude Code: `/adr`) | The next numbered ADR in `docs/adr/` from `docs/adr/template.md`, with an honest "Enforced by" line; before the code for contested or hard-to-undo decisions |
| Pull request | `.claude/commands/pr.md` (Claude Code: `/pr`) | Refuses `main`, runs the gate, follows the AI-attribution line in `AGENTS.md`, opens a draft PR whose body says why, how, impact, verified and not verified |
| Conformance | `aps doctor [dir] [--json]` (plugin: `/agentic-project-standard:doctor`) | Pass/fail/warn per rule with a fix for each; also audits repos that were never scaffolded, and warns when a project is behind the standard's version (`.agentic-standard.json`) |

Verify a hook by piping it a payload (examples in each script's header), never by its name. The
other agents' configs wrap the same scripts. The self-test runs each config's command exactly as
written, with that tool's payload shape and environment; the configs have not been exercised inside
Codex, Cursor, Copilot or Gemini themselves.

**Keep the standard alive:** when a project teaches a lesson (a new trap, a better hook, a missing
check), fix it in the standard's repo, with a self-test, rather than only in the project.
