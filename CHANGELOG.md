# Changelog

Projects record the version they were scaffolded from in `.agentic-standard.json`; `aps doctor`
warns when a project is behind. To upgrade a project: read the entries since its version, re-run the
scaffold (it never overwrites, and leaves out the kit files you deleted) and merge the files it lists as
skipped, then update the version stamp.

## 0.21.0
- **Breaking: `scaffold.sh` and `doctor.sh` are removed. `aps` is the only entry point.** Use `aps new`
  and `aps doctor`; the options are the same (the directory can come before or after them). Gone with
  them: the launcher (`aps-launch.sh`) that downloaded or built `aps` for the scripts, the hidden
  `aps __scaffold` and `aps __doctor` commands they ran, and the legacy `<dir> python|common [name]`
  form. Why: [ADR 0003](docs/adr/0003-aps-is-the-only-entry-point.md).
- **Install `aps` yourself,** once: `go install github.com/wanjala-dev/agentic-project-standard/cli/cmd/aps@latest`
  with Go 1.27+, or the release archive for your platform, checked against its checksum and
  build-provenance attestation (README.md and SKILL.md give the commands). The kit is embedded in the
  binary, so nothing else is needed. The skill tells the agent to compare `aps version` with its own
  version first.
- **`aps new --help` prints the full option reference:** what each choice brings, and its default. It was
  reachable only through `scaffold.sh --help` before.
- `aps doctor`'s fix for a repo that was never scaffolded is now an `aps new` command.
- The self-test and the evals scaffold with `aps`: `$APS_BIN` when set, otherwise a build from the
  checkout, always with the checkout's kit.

## 0.20.0
- **New: `--framework react`, a frontend with the same architecture.** `scaffold.sh --framework react ./web`
  gives a single-page app (React 19, Vite, Vitest with Testing Library) laid out like every backend the
  kit scaffolds, with one substitution: the components are the driving adapter (architecture.md §9).
  - **Modules** in `src/modules/<module>/{domain, application, infrastructure, presentation}` with a
    public `index.ts`. `presentation/` (components and hooks) imports only its module's `application/`;
    use cases return results and run in a unit test without a browser; `infrastructure/` holds the HTTP
    and in-memory adapters that implement the ports; a shell (`src/app`, `src/main.tsx`) composes the
    modules through their `index.ts`.
  - **Enforced.** The TypeScript architecture tests now know the `presentation` layer and treat it as a
    driving adapter, and keep React out of `domain/` and `application/`. `tests/architecture/shell.test.ts`
    keeps the shell honest. ESLint refuses `fetch`, `XMLHttpRequest`, `WebSocket`, `EventSource`,
    `localStorage`, `sessionStorage`, `indexedDB` and `document.cookie` outside `infrastructure/` and
    `shared_platform/`, and Node built-ins anywhere in `src/`. dependency-cruiser checks the same graph.
  - **A sample module, `notes`,** through all four layers, with tests at each: the rule, the use cases on
    a fake port, the HTTP adapter on a fake transport, and the screen driven by role and label. It runs
    out of the box on its in-memory adapter and says so on screen; give it an API and it calls
    `GET /notes` and `POST /notes`, the contract the Encore and Rails starters serve.
  - **Runtime configuration, not build-time.** The app reads `/config.json` at startup. The container
    writes it from `API_BASE_URL`; in development Vite serves `public/config.json` and proxies `/api`.
    One build runs in every environment.
  - **The image is nginx** (the official image on the stable branch, run as its non-root user on a
    read-only root filesystem) and keeps the runtime contract: `/healthz` and `/readyz`, JSON request
    logs with a request ID and the route, a clean stop, and a `migrate` command that does nothing and
    exits 0, so one deploy pipeline fits a frontend. It adds security headers with a Content-Security-Policy,
    caches hashed assets for good and never the page, and serves the app to a browser asking for a
    page (client-side routes survive a reload) while anything else that isn't a file gets a 404.
  - `--deploy k8s` and every CI option work as for any TypeScript project. `scripts/new-module.sh`
    creates a `presentation/` folder when the project is a frontend.
  - Not included, yours to add when you need them: a router, a styling system, a global store,
    browser end-to-end tests.
- `architecture.md` gains §9, "Frontends"; the architecture summary copied into each project names
  `presentation` among the driving adapters.

## 0.19.0
- **Django ships with Flower, the Celery monitoring UI.** It is a dependency of the Django starter and the
  image's fifth command: `python -m config.main flower` (locally `uv run python -m config.main flower`,
  then http://localhost:5555). Flower shows task arguments and results and can control workers, so it
  never starts open to a network:
  - with `FLOWER_BASIC_AUTH=user:password` (or Flower's OAuth options) it listens on `HOST`;
  - without credentials it starts only under local settings, and then on 127.0.0.1 whatever `HOST` says;
    under any other settings module the command logs why and exits 2;
  - it is read-only (no revoke, no worker shutdown) unless `FLOWER_READ_ONLY=false`.
  `/healthcheck` and `/metrics` answer without credentials (that is Flower's behaviour): keep the port off
  the internet.
- **`--deploy k8s`: Flower runs in the local cluster,** as the component `deploy/k8s/components/flower-local`
  (Deployment, Service, NetworkPolicy, and credentials in a Secret only its pod reads). Reach it with the
  new `scripts/k8s.sh flower [port]`. It is not in the prod overlay: running it there is a decision about
  who may see task data, and the component's header says how.
- To get it in an existing Django project: `uv add 'flower>=2.2,<3'`, copy the `flower` command and
  `flower_argv` from the kit's `config/main.py`, and re-run the scaffold for the Kubernetes component (add
  it to `overlays/local/kustomization.yaml`, and `flower` to `app_tier` in `scripts/k8s.sh`).

## 0.18.1
- **Fixed: the Python import scanner missed a layer imported by name.** `from components.billing import
  infrastructure` was recorded as an import of `components.billing`, so the rules that read the layer from
  the dotted path let it through: application code could import its infrastructure, and a module could
  import another module's `domain`, without a failing test. The scanner now records the most specific
  module an import reaches: the submodule when `from package import name` names one (re-exported classes
  and functions still count as the package), the same for relative imports, attribute access through an
  imported package (`import components.identity`, then `components.identity.domain.model.User`), and
  `importlib.import_module("…")` / `__import__("…")` with a literal name.
- **Fixed: the Rust scanner missed grouped and relative paths.** `use crate::{infrastructure::db}` was read
  as `infrastructure::db`, and `super::super::infrastructure::db` as itself; neither matched a rule about
  `crate::infrastructure`. The scanner now writes out every leaf of a `use` tree, including `self` and
  aliased leaves, and makes `self::` and `super::` paths absolute from the file's place in the crate.
  The Go, TypeScript and Ruby scanners were checked for the same mistake and didn't have it.
- **New architecture test in every stack: driving adapters stay thin.** `api`, `workers` (and `cli`,
  `mappers` where the layout has them) may import, from their own module, only the application layer, and
  no ORM, database driver or API client. Python: `test_driving_adapters_are_thin.py` (the application's
  public API only: `service`, `commands`, `queries`, `events`; with a `KNOWN_VIOLATIONS` list that can
  only shrink). TypeScript, Go and Rust: a test beside the other boundary tests. Ruby:
  `test/architecture/driving_adapters_test.rb`. `architecture.md` already said this; nothing checked it.
- **The architecture summary copied into each project (`docs/architecture/README.md`) describes the
  driving/driven split,** as `architecture.md` §2 does. It said "domain ← application ← adapters (api,
  infrastructure)", which put the two kinds of adapter on the same side.
- The self-test plants each of these (a failure must name the reason, not just fail), and each scanner's
  guard tests cover the new forms.
- To get the fixes in an existing project: copy `tests/architecture/_imports.py` and
  `test_scanner_finds_imports.py` (Python) or `crates/architecture/` (Rust) from the kit, and re-run the
  scaffold for the new test files. Expect new failures where code relied on the gap: fix the import,
  don't allowlist it.

## 0.18.0
- **Three agent commands in every scaffolded project,** beside `/review` and `/new-module`, each a short
  numbered procedure with a stop condition and "don't" lines:
  - `/feature`: SKILL.md Part 3 as steps. Name the concept (and update `docs/domain/glossary.md` if the
    project has one), find or create the module, pick its style, write a plan in
    `docs/plans/<slug>.md` (goal, acceptance criteria, public API changes, tests to write first, flag,
    hard-to-undo parts), **stop for approval**, then build inward-out and test-first until
    `scripts/check.sh` passes, and suggest `/review` then `/pr`. Contested decisions go to `/adr` first.
    Left out of `--iac` repos, which have no modules.
  - `/adr`: the next numbered ADR in `docs/adr/` from `docs/adr/template.md`, filled in from the
    conversation, linked to related ADRs, left as `Proposed` for the human to accept, with an honest
    "Enforced by" line (a named test, hook or CI step, or "review only").
  - `/pr`: refuses to run on `main`, suggests a split when the diff mixes concerns, stops if
    `scripts/check.sh` fails, reads the AI-attribution line in `AGENTS.md` instead of assuming, and opens
    a **draft** PR (`gh pr create --draft` on GitHub; elsewhere it prints the title and body) whose body
    says why, how, impact on other services, what was verified and what wasn't.
- **The ADR template has an "Enforced by" line** under "Relates to", so how a decision is enforced is
  stated in one place (rule 7 in SKILL.md Part 1).
- **The reviewer subagent tries to disprove each finding before reporting it:** it re-reads the cited
  code and its callers and keeps only findings with a concrete failure scenario (input or state, wrong
  result). Its tools stay read-only.
- To get these in an existing project, re-run the scaffold: the new files are written and nothing is
  overwritten. `docs/adr/template.md` and `.claude/agents/reviewer.md` already exist there, so merge
  those by hand if you want the changes.

## 0.17.1
- The `aps` banner (bare `aps`, `aps --help`, `aps version` on a terminal) now has the project's mascot, an
  owl, beside the wordmark. Still plain ASCII, and never shown with `--json`, in pipes, in CI or with `NO_COLOR`.

## 0.17.0
- **Every request is named, costed and traceable.** Each starter's server keeps a valid incoming
  `X-Request-ID` (or makes one), returns it, puts `request_id` on every line logged while serving the
  request, and logs one `request` line with method, route, status and `duration_ms` when it ends (health
  probes at debug). The route is the matched pattern, never the raw path. The runtime contract
  (`docs/runbooks/runtime.md`) gains a "Requests" row.
  - Django and Flask: `config/telemetry.py` wraps the WSGI app; each framework names the route. gunicorn's
    access log is off (it logged the raw path), and the JSON formatter now adds `extra=` fields with plain
    values. Django's Celery tasks run under the ID of the request that queued them.
  - Go: `withTelemetry` and a `slog` handler that adds `request_id` to lines logged with the request's
    context. Plain Python, TypeScript and Rust: the same in their small servers.
  - Encore and Rails already had their own (Encore traces each request; Rails tags lines with the request
    ID); the contract says so.
- The day-one checklist's labels say what is now shipped; tasks and queries are still yours to cost.

## 0.16.2
- **The day-one checklist now says which items the starters don't ship.** It listed feature flags,
  rate limiting, an audit log, request telemetry and correlation IDs alongside things the scaffold
  does, so it read as if every starter had them; none does (Rails tags log lines with the request ID,
  and nothing else). Those items are now marked *(not in the starters)*, as are branch protection,
  the authn/authz ADR, the keyless-test proof on Go, Rust and Ruby, and the outbox. The scaffold's
  next steps list them, so the agent that runs it knows what is still missing.

## 0.16.1
- **Fix: re-running the scaffold brought back files the project had deleted on purpose.** It never
  overwrote anything, but it wrote every kit file that was missing, so a deleted ADR, workflow or agent
  config reappeared on every re-run, including the upgrade the changelog recommends. The stamp
  (`.agentic-standard.json`, schema 3) now lists every path the kit has a file for, and a re-run leaves
  out a listed file that's missing, under **LEFT OUT** in the report and `"deleted"` in `--json`. Files
  the kit added since are still written, so upgrades and promotions (`--profile product`, a new add-on)
  work as before. `--restore` writes the deleted files again.
- A project stamped before this release has no list yet: its first re-run uses git history instead (a
  file deleted or moved away after the stamp was committed stays deleted), then records the list. A file
  deleted before the project's first commit can't be seen there and is written once more.
- `--json` also reports `"warnings"`, e.g. when a hand-edited stamp can't be updated safely (it is then
  left untouched).

## 0.16.0
- **Flask, Rails and Encore: an OpenAPI 3 contract and Swagger UI out of the box,** as Django has. Each
  starter commits its contract as `openapi.json` (`config/` for Flask and Rails, `services/api/` for
  Encore), titled after the project, and enforces it:
  - **every request** is checked against it before a route runs: a path it doesn't list is a 404, a body
    it doesn't allow a 400, as JSON (`{"error": ..., "message": ...}`). Flask uses openapi-core, Rails
    committee, Encore express-openapi-validator;
  - **every response in the tests** is checked too, so a response that drifts from the contract fails the
    gate (Flask `create_app(..., validate_responses=True)`, Encore `createApp({ validateResponses: true })`,
    Rails committee's response validation in the test environment);
  - Flask and Rails also test that every route is in the contract and every operation has a route.
  The app serves the contract at `/api/schema` and Swagger UI at `/api/docs/`, with no CDN and no inline
  script (the page sends a Content-Security-Policy that allows only its own files; on Encore, helmet's).
  Swagger UI's files are `swagger-ui-dist` 5.36.0. Encore installs it from npm and keeps it out of the
  bundle (`build.bundle.external`), so it is in the image; its install analytics (`@scarf/scarf`) are
  turned off. Flask and Rails fetch it with `scripts/swagger_ui.{py,rb}` (standard library only): the
  version and the npm registry's SHA-512 integrity are pinned in the script, a mismatch writes nothing,
  and the image fetches it in a build stage so the runtime image has the files and not the fetching. The
  copy is gitignored; `scripts/check.sh install` fetches it. Why contract-first, and the alternatives
  ruled out, are in TOOLS.md.
- **Upgrading a Flask, Rails or Encore project:** re-run the scaffold and take the new files (the
  contract, the docs, the fetch script), then merge the skipped ones: Flask `config/app.py`,
  `pyproject.toml`, `scripts/check.sh`, `Dockerfile`, `tests/test_flask.py`; Rails `config/routes.rb`,
  `Gemfile`, `scripts/check.sh`, `Dockerfile`, `.dockerignore`; Encore `services/api/app.ts`,
  `app.test.ts`, `package.json`, `encore.service.json`, `encore.check.txt`. Then describe your own routes in
  the contract: requests to routes it doesn't list are refused.
- Self-test `flask`, `ruby`, `encore`: the built image serves Swagger UI with its own JavaScript for the
  contract at `/api/schema`; a response changed so it no longer matches the contract fails the tests; on
  Flask and Rails, a tampered integrity pin is refused; on Encore, the image refuses a body the contract
  doesn't allow.

## 0.15.1
- **Fix (`--deploy k8s`): `scripts/k8s.sh deploy` could wait forever on an image k3d never imported.**
  `k3d image import` can fail inside a node (a race with its tools node) and still print "Successfully
  imported"; the pod then can't pull its image. Seen once in this repo's CI. The deploy now checks that every
  cluster node has every image (`crictl images`) and retries the import up to three times before failing
  with the images that are missing.

## 0.15.0
- **aps is the implementation; scaffold.sh and doctor.sh launch it** (step 4 of
  `docs/adr/0002-scaffolding-engine-in-go-with-manifests.md`). `aps new` and `aps doctor` run the Go engine
  and doctor with the kit embedded in the binary (the `--engine` preview flags are gone). scaffold.sh and
  doctor.sh take the same arguments and give the same output as before, and now get aps for the kit's
  VERSION:
  1. `$APS_BIN`, if set;
  2. a release, downloaded once, checked against the release's `checksums.txt`, and, with `gh` installed
     and logged in, its build-provenance attestation (otherwise checksum only, with a warning;
     `APS_REQUIRE_ATTESTATION=1` makes it an error);
  3. a build from the checkout the skill is, with Go 1.27+;
  4. otherwise an error that says how to get it. A failed check never falls back.
  **Until the first release is published, scaffold.sh and doctor.sh need Go 1.27+.**
- **Releases:** a GoReleaser (OSS) config and a release workflow that runs only on a `v<VERSION>` tag the
  owner pushes: binaries for linux, macOS and Windows (amd64, arm64), `checksums.txt`, an SBOM per archive,
  and build-provenance attestations for every file. No release has been published yet.
- **Add-ons are the manifests that exist:** no list of add-ons anywhere; every
  `stacks/python/addons/<name>.toml` is one, and `--addons` errors list them (now sorted: ai, celery,
  django, postgres).
- `aps version` reports the embedded kit; `--kit` / `$APS_KIT_DIR` still select a kit directory, and the
  binary no longer looks for a kit beside itself.
- Removed: the bash implementations of scaffolding and doctor, the frameworks' `omit` files (the manifests
  carry them), and the parity tests that compared the two implementations (their job is done; every
  self-test section now scaffolds through scaffold.sh, and so through aps).
- Self-test `cli`: the launcher's paths (a build in a checkout gives the same tree as `aps new`; a release
  downloaded, verified, cached and run without Go; a tampered release refused with no fallback; the message
  with neither Go nor a release). CI installs Go for every section.
- Scaffolded projects get the same files as in 0.14.0.

## 0.14.0
- **doctor in Go** (step 3 of `docs/adr/0002-scaffolding-engine-in-go-with-manifests.md`): the same checks,
  details, fixes, `--json` and exit codes as `doctor.sh`, comparing hook scripts with the kit embedded in
  `aps`. Preview: `aps doctor --engine go`; `aps doctor` still runs doctor.sh until step 4.
- **Parity with doctor.sh** in the `cli` self-test: 35 repositories (clean scaffolds of every stack, each
  check's mistake planted, schema 1 and 2 stamps, repositories never scaffolded) audited as text, as
  `--json` and from inside, byte for byte with the same exit code, plus usage errors.
- **Fix (doctor.sh): four bugs the parity test found**, fixed in doctor.sh as in the Go doctor:
  - an unscaffolded OpenTofu repo was detected only with a provider lock file in both the root and a
    `live/<env>` root; either now suffices;
  - the `:latest` check flagged commented-out lines (`# FROM x:latest`): its comment filter never matched;
  - on macOS, a Dockerfile without named stages passed "pinned by digest" whatever its base images (an
    empty alternative in `grep -vxE` is an error to BSD grep);
  - `--help` printed a line of the script's code.
- Lists in doctor's details are in byte order (hook scripts, actions, base images, the files with
  `:latest`), the same on every machine and locale.

## 0.13.0
- **The Go engine describes and scaffolds every stack** (step 2 of `docs/adr/0002-scaffolding-engine-in-go-with-manifests.md`).
  Manifests now cover TypeScript and Encore, Go, Rust, Ruby and Rails, `--iac opentofu`, the Encore and Rails
  deploy layers and every CI variant, so `aps new --engine go` takes any option scaffold.sh takes. `aps new`
  still runs scaffold.sh until step 4.
- **The Go starter's `go.mod` is `go.mod.tmpl` in the kit** (go:embed skips a directory holding a go.mod);
  scaffold.sh and the engine both write it as `go.mod`.
- **Fix (scaffold.sh): six bugs the parity test found**, now fixed in scaffold.sh as in the engine:
  - a file two layers provide that already exists was listed twice in SKIPPED;
  - a choice rejected late (project name, add-on, agent) left an empty target directory behind: every
    choice is now checked before anything is written;
  - an add-on or agent listed twice was copied, stamped and reported twice;
  - `chmod +x scripts/*.sh .claude/hooks/*.sh` changed the project's own scripts even when it skipped them;
    only the scripts this run wrote are made executable;
  - add-on names were checked against a directory, so `--addons ../addons` was accepted and the run failed
    half-way through copying;
  - files were listed in the filesystem's readdir order: they are now listed in byte order, and single files
    (rules, templates) most specific first like the trees, so `--json`'s `copied` is the same on every machine.
- **Parity, exact:** the engine and scaffold.sh are compared with no normalization but the temporary paths:
  94 option sets covering every pair of choices across all stacks, 81 fixed cases (all 27 combinations of
  the core leftover scan, the cli section's option sets, interactive runs for each stack, every rejection),
  and re-scaffolding.
- Scaffolded projects get the same files as in 0.12.0; `copied` lists them in the new order.

## 0.12.0
- **A scaffolding engine in Go, with the kit described by manifests and embedded in `aps` (preview).**
  The first step of replacing `scaffold.sh` and `doctor.sh` with Go (`docs/adr/0002-scaffolding-engine-in-go-with-manifests.md`,
  which supersedes 0001 for `aps new` and `aps doctor`):
  - Each layer of the kit (stack, framework, add-on, deploy target, CI variant, agent, common starter) has a
    TOML manifest beside it (`<layer dir>.toml`): its files, modes, placeholders, the lines to keep or drop for
    which choices, implied add-ons and checks. `kit.toml` holds the options, rules, prompts, layer order and
    next steps. Schema 1, decoded strictly and validated (conditions, references, globs, regular expressions).
  - The engine (`cli/internal/modules/scaffolding`) covers the common layers, the whole Python stack (Django,
    Flask, every add-on, `--deploy k8s`, every CI) and `--lang none`, and checks `--iac` as scaffold.sh does.
    Try it with `aps new --engine go`; `aps new` still runs scaffold.sh. Other stacks and the OpenTofu layer
    say they aren't ported yet.
  - The kit is embedded in the binary: `go.mod` moved to the repository root so `go:embed` can reach
    `skills/`. Build with `go build ./cli/cmd/aps` from the root (or `go build ./cmd/aps` in `cli/`, as
    before). `--kit` and `$APS_KIT_DIR` still pick a kit directory.
  - Engine-written stamps are schema 2: schema 1's keys first (`iac` included), then `answers` and `template` (the kit version,
    embedded or a directory, and the build's revision), for a future `aps upgrade`.
  - Parity with scaffold.sh is tested: a seeded covering array of 57 option sets (every pair of supported
    values over 11 dimensions), 43 fixed cases and re-scaffolding, comparing trees (paths, bytes, modes, empty
    directories), skipped lists, reports and errors. It found six scaffold.sh bugs, fixed in the engine and
    listed in the ADR; scaffold.sh gets the same fixes in the next step.
- **An `aps` banner** above `aps`, `aps --help` and `aps version`: plain ASCII, on a terminal only. Never with
  `--json`, when piped or redirected, in CI (`CI` set), or with `NO_COLOR` or `APS_NO_BANNER` set.
- `starter/common/scripts/_check_lib.sh` is executable in the kit, as every project already got it.
- Self-test `cli`: runs the parity test and scaffolds from a binary copied away from any checkout.
- Scaffolded projects get the same files as in 0.11.0; only the version stamp moves to 0.12.0.
## 0.11.0
- **`--iac opentofu`: infrastructure as code as its own project type** (phase 1: AWS, GitHub CI). It
  scaffolds a standalone OpenTofu repo, not infrastructure for the kit's apps, and can't be combined with
  `--lang`, `--framework`, `--addons`, `--deploy` or `--ddd` (each refused with a clear error). Interactive
  mode offers it; the stamp and `--json` record `"iac"` (`"none"` for an app).
  - **Layout** after AWS Prescriptive Guidance and OpenTofu's module structure: `live/dev` and `live/prod`
    roots, each with its own S3 backend (`use_lockfile = true`) and an `encryption` block that encrypts
    state and saved plans with `aws_kms` (enforced); `modules/s3-bucket`, a private, SSE-KMS, versioned,
    TLS-only bucket with input validation and `tofu test` suites on `mock_provider`; `bootstrap/` for the
    state bucket, KMS key, GitHub OIDC provider and the plan (read-only) and apply roles; `policy/`. Account
    IDs live only in each root's `env.tf`, and every provider sets `allowed_account_ids` and `default_tags`.
    Providers: `~>` in roots, `>=` in modules; committed lock files hold every platform's hashes.
  - **The gate** (`scripts/check.sh`, keyless): format (`tofu fmt -check`), validate (every root and
    module), test (`tofu test`, mocked), policy (trivy's AWS checks plus the repo's Rego), lockfile (each
    root's lock has the registry's hashes for linux and macOS, amd64 and arm64), security.
  - **Policy checks**, each proven by a planted mistake in the self-test: public bucket / missing public
    access block, unencrypted storage, `0.0.0.0/0` on 22 or 3389, IAM `*`/`*:*`, a missing required tag,
    a literal account ID outside `env.tf`, a provider block in a module, a module reaching into another
    module, an unformatted file, a lock file missing a platform, a hard-coded secret.
  - **GitHub CI:** the keyless gate and zizmor on every PR; a read-only OIDC plan per environment on PRs
    (skipped while `AWS_PLAN_ROLE_ARN` is unset, and for forks); on main, a saved, encrypted plan per
    environment, applied by the apply role inside the `dev` and then the `prod` GitHub environment
    (required reviewers); a daily drift check (`plan -detailed-exitcode`); Dependabot `opentofu` updates.
  - **No Dockerfile, runtime contract or DDD docs;** the common layer (AGENTS.md, hooks, security.sh,
    lefthook, ADRs, update bot) still applies. The Stop hook runs `scripts/check.sh policy`. An
    OpenTofu `RULES.md` and runbooks for bootstrap, plan/apply and drift.
  - **Tools:** OpenTofu 1.13.13 pinned and SHA-256-verified in `install-tools.sh` (installed automatically
    in an OpenTofu repo); its SHA256SUMS is cosign-signed (how to verify is in the script). OpenTofu has no
    telemetry. Not used: Terraform (BUSL), tflint (its binaries include BUSL code), checkov (overlaps
    trivy), LocalStack (no commercial use on the free plan). See TOOLS.md.
- **doctor** recognises OpenTofu repos (scaffolded or not): policy checks count as the architecture tests,
  the lock file check is every root's `.terraform.lock.hcl`, and there is no Dockerfile warning.
- **trivy telemetry off everywhere:** `scripts/container.sh` now sets `TRIVY_DISABLE_TELEMETRY=true` too
  (trivy sends anonymous usage data by default).
- The format hook runs `tofu fmt` on `.tf`/`.tfvars`/`.tftest.hcl` files, and the Stop hook also fires on
  OpenTofu and Rego changes. `.gitignore` covers `.terraform/`, local state and saved plans.
- `aps new --iac opentofu` (the CLI's flag list follows scaffold.sh).
- **Self-test:** an `iac` section (in CI): scaffold, the gate on a clean scaffold, every planted mistake
  caught with its finding ID, the Stop hook, doctor, and the option errors; `--iac opentofu` joins the
  leftover-placeholder scan and the core stamp/`--json` checks.

## 0.10.0
- **`aps`, a command-line tool for the kit (preview, `cli/`).** Go and cobra, built from a checkout
  (`cd cli && go build ./cmd/aps`). Each command runs an existing script and returns its exit code
  unchanged; the bash scripts stay the source of truth:
  - `aps new [dir]` runs `scaffold.sh` with every scaffold flag (`--json`, `--dry-run`, `--interactive`
    included), passing only the flags you set. A test fails if the flag list and scaffold.sh's parser drift.
  - `aps doctor [dir] [--json]` runs `doctor.sh` (exit 0, 1 or 2).
  - `aps check [steps...]` runs the nearest project's `scripts/check.sh` from any subdirectory, with
    `--list`, `--keep-going` (`CHECK_KEEP_GOING=1`) and `--skip` (added to `CHECK_SKIP`).
  - `aps add module <name> [--domain] [--persistence]` runs `scripts/new-module.sh`; `--persistence` is
    refused, not silently ignored, when the project's script doesn't offer it.
  - `aps version [--json]`, `aps completion bash|zsh|fish|powershell`, and completion of scaffold values
    and the project's check steps.
  - The kit is found from `--kit`, then `$APS_KIT_DIR`, then the directories above the binary; an explicit
    location that isn't a kit is an error, never a fallback. Usage errors exit 2; with `--json`, they are
    also a JSON document on stdout. See `docs/adr/0001-aps-cli-wraps-the-kit-scripts.md`.
  - The CLI follows the Go stack's own layout and rules: `cmd/aps` composition root, modules `kit` and
    `workspace` with application/infrastructure/api layers, and the stack's architecture tests.
- **Self-test: a `cli` section** (in CI): go vet, golangci-lint and govulncheck at the versions
  install-tools.sh pins, unit tests with `-race` and an 80% coverage floor, and the built binary against
  the real scripts: `aps new` writes the same files, modes and report as `scaffold.sh` for four option
  sets, `aps doctor` passes doctor.sh's exit codes and JSON through, and `aps check` and
  `aps add module` work in scaffolded Go, Django and plain projects.
- Scaffolded projects get the same files as in 0.9.0; only the version stamp moves to 0.10.0.

## 0.9.0
- **The ai add-on, on by default for `--framework django`** (`--no-ai` leaves it out; `--addons ai`
  names it). It runs and tests with **no API key**:
  - **pgvector** on the Postgres the app already runs (the extension is enabled by a migration).
  - **An embeddings port** with a deterministic hashing embedder by default, and a LangChain adapter for
    any provider (`AI_EMBEDDINGS=package.module:factory`). A model whose vectors don't fit the column fails
    loudly in the adapter.
  - **A LangGraph answer workflow** (retrieve → generate) in `application/use_cases`, with each thread's
    state saved by the Postgres checkpointer. Its tables are created by a reversible migration, never at
    startup. The generator is extractive by default (quotes the best passage), or any LangChain chat model
    (`AI_CHAT_MODEL`).
  - **`components/knowledge`**, a sample module laid out per architecture.md §3: documents split into
    overlapping passages, **hybrid search** (HNSW cosine + Postgres full-text with a GIN index, fused by
    reciprocal rank), and an API at `/api/knowledge/{documents,search,ask}`, authenticated, with threads
    scoped to the user, listed in the OpenAPI schema and Swagger UI.
  - **Architecture tests** now ban model-provider SDKs and storage drivers (openai, anthropic, LangChain
    provider packages, pgvector, psycopg) from the application layer; the domain bans LangChain and
    LangGraph too. LangGraph itself is allowed in application, for orchestration.
  - **Keyless tests:** the suite also scrubs `LANGSMITH_*`, `LANGCHAIN_*`, `AI_EMBEDDINGS` and `AI_CHAT_MODEL`.
- **Module routes are discovered:** every `components/<module>/api/urls.py` is mounted at `/api/<module>/`.
- **Fix (Django tests): a WhiteNoise warning about a missing `staticfiles/`**; tests serve static files
  from the apps' folders.
- **Fix (Django pyproject): a comment from the v0.8.0 change had landed on the wrong line.**

## 0.8.0
- **`--framework rails` (or `--lang ruby`): a Rails API on Postgres.** Ruby 4.0, Rails 8.1 with only the
  frameworks the app loads (no Action Text, Cable, Mailbox or Storage). Laid out per architecture.md §3:
  modules in `app/modules/<module>/` with a public `app/modules/<module>.rb`; Active Record classes in the
  module's `infrastructure/repositories/`, beside the repository that maps them to domain values; tests in
  `test/modules/<module>/{unit,integration}`. A `notes` module shows every layer.
- **Ruby architecture tests** (`test/architecture/`): Prism resolves every constant a file names, lexically
  as Ruby does, and the tests fail on a domain that names Active Record or Rails, an application layer
  that names its own infrastructure, a reference into another module's internals, a cycle between
  modules, or a layer or file name §3 doesn't list. Guard tests check the resolver itself.
- **Gate:** RuboCop (Rails, Minitest, Performance; Security cops on), `zeitwerk:check`, the architecture
  tests, Minitest + SimpleCov (80% floor) on real Postgres, a check that `db/schema.rb` matches the
  migrations, then security, iac and image. Brakeman is left out: its license requires a paid license for
  commercial use.
- **Image:** Ruby slim, non-root, read-only root, bootsnap precompiled; `web` (Puma, JSON logs, drained
  SIGTERM) and `migrate` (waits for the database, then `db:migrate`). Production fails at boot without
  `DATABASE_URL`, `SECRET_KEY_BASE` or `ALLOWED_HOSTS`; health checks skip the host check and HTTPS
  redirect so probes work by pod IP.
- **`--deploy k8s` for Rails:** a local-only component with `SECRET_KEY_BASE` and `ALLOWED_HOSTS`.
- **Django: Swagger UI and ReDoc out of the box** at `/api/docs/` and `/api/redoc/`, for the OpenAPI 3
  schema at `/api/schema/`. Their assets ship with the app (drf-spectacular-sidecar) and WhiteNoise serves
  them from gunicorn; `collectstatic` runs when the image is built.
- **Fix (Django): the API schema was titled "demo API"** in every project. It now uses the project name,
  and a core self-test scaffolds every stack, framework and CI under one name and fails on any leftover
  template placeholder or sample name.
- **Fix (Django and Rails CI): no database in the generated pipelines.** Django's tests need Postgres, but
  its GitHub, GitLab and Buildkite pipelines had none, so a new Django project's CI failed. Framework CI
  variants (`ci/<ci>/python-django/`, `ci/<ci>/ruby/`) run the gate beside a pinned Postgres service
  (Buildkite: `.buildkite/compose.ci.yml`).
- **Fix (doctor): a multi-stage `FROM <stage>` was reported as an unpinned base image.** The stage-name
  extraction had a corrupted replacement; it now ignores stage names as intended.
- **doctor** recognizes Ruby projects (Gemfile, `test/architecture/`, Gemfile.lock).

## 0.7.0
- **`--framework encore` (TypeScript): Encore v2, self-hosted only.** No Encore Cloud or Encore
  Platform; every script runs the CLI with telemetry off. The starter is an `api` service (Express) with
  a `notes` module laid out per architecture.md §3 over Encore's Postgres, and a public gateway that
  exposes only the routes it lists (`/api/*`, `/healthz`, `/readyz`).
- **Gate:** format, lint, types, architecture tests per service (plus: no service imports another),
  `encore test` with an 80% coverage floor, `encore check` (boots the app and calls it through the
  gateway), security, iac, and image.
- **Images:** the service image on distroless Node 26 (`encore build docker --native`), and a
  migrations image with golang-migrate built from source with only the Postgres driver. Both have no
  fixable HIGH/CRITICAL findings; the official golang-migrate and Encore default images had about 40 each.
- **Self-hosting config:** `scripts/encore-infra.sh` generates each environment's infra config from the
  code plus `deploy/encore/<env>.json`, and the committed result is checked by the gate, so every newly
  public route shows up in review. It requires an explicit CORS policy without `"*"`, and gateway origins
  (the hosts a gateway answers on) with its own URL first. `"*"` after it makes the gateway the catch-all,
  which Kubernetes probes need: they call the pod by IP, and Encore answers an unknown host with 421.
- **`--deploy k8s`** for Encore: a ConfigMap with the infra config, a migrate Job on the migrations image,
  and more memory for Encore's supervisor (measured).
- **The migrations image waits for the database** (`tools/migrate-wait`, up to 60s with backoff) before it
  runs golang-migrate. golang-migrate connects within milliseconds and doesn't retry, so in a cluster it
  failed on a database still starting or on a NetworkPolicy that hadn't caught up with the new pod yet.
- **GitLab and Buildkite pipelines for Encore** (a framework variant: `ci/<ci>/typescript-encore/`, copied
  before the language's): the gate on Node 26 / Debian 13 (glibc 2.39+) as a non-root user, which Encore's
  local Postgres needs, and the image job with Debian's Docker CLI, buildx and jq. GitHub needed no change.
- **Encore CLI** pinned and checksum-verified in `install-tools.sh` (installed automatically in an Encore
  app). Its Linux build needs glibc 2.39+ (Debian 13, Ubuntu 24.04); its local Postgres won't run as root.
- **Fix (TypeScript + `--deploy k8s`):** Prettier no longer reformats the Kubernetes manifests, which made
  the format step fail.
- **TypeScript stack:** the architecture tests can target another modules directory
  (`ARCH_MODULES_DIR`); `node:test` calls are known-safe for `no-floating-promises`.
- **Local Postgres** URL gains `?sslmode=disable` for drivers that default to TLS.
- **Fix (all stacks): the local Postgres health check passed before Postgres accepted connections.** On first
  boot the image initializes behind a temporary server that listens only on the Unix socket; `pg_isready`
  over the socket reported ready, so a migrate Job could start and get "connection refused". The k8s probe,
  compose health checks and self-test now check over TCP.

## 0.6.2
- **Fix (Django): ORM models now live where architecture.md §3 says,** in one Django app per module at
  `infrastructure/persistence/<module>/` (as a modular monolith with Django needs), instead of inside the
  module. Every folder there with an `apps.py` is installed automatically. The `identity` starter shows
  the whole pattern: entity in `domain/model/`, port in `application/ports/`, repository in
  `infrastructure/repositories/` mapping rows to entities, unit tests with a fake and integration tests
  against Postgres. `scripts/new-module.sh <name> --persistence` adds a module's ORM app.
- **New architecture tests (Django):** only a module's own infrastructure imports its models; domain,
  application and api code never do; no module imports another's models; persistence apps import no
  module code; each app's label is its folder name.
- **The layout test now enforces architecture.md §3 one level deeper** (what may sit inside
  `application/`, `domain/`, `infrastructure/`, `tests/`). Celery task modules belong in `workers/`.
  `architecture.md` §3 gains `mappers/` (API serializers), which the rules already used.
- **So it can't drift again:** `selftest/layout_matches_architecture.py` parses §3 from
  architecture.md and fails when any stack's layout test disagrees with it, or when a scaffolded starter
  (python, django, flask, and `new-module` output) puts a file where §3 has no place for it. It flags the
  v0.6.1 Django scaffold.

## 0.6.1
- **Fix: the scaffold no longer runs `git init` inside an existing repository.** It used to check for a
  `.git` directory, but a worktree's `.git` is a file, so re-scaffolding a worktree ran `git init` there,
  which re-initializes the shared repository and rewrites core settings (such as `core.filemode`) in the
  main repo's `.git/config`. Scaffolding into a subdirectory of a repo also created a nested repo. The
  scaffold now asks git (`rev-parse --is-inside-work-tree`) and skips `git init` when the target is
  already inside any work tree, and reports which it did (`git:` line; `"git"` in `--json`).

## 0.6.0
- **`--framework django|flask` (Python).** A framework is a layer above the language stack: it brings a
  runnable app that keeps the runtime contract, so the Dockerfile, `--deploy k8s` and the gate work as
  before. `--addons django` still works and now means `--framework django`.
- **Django** is a complete service base:
  - settings per environment (`config/settings/{base,local,dev,test,prod}.py`; prod refuses to start
    without its required settings) and a custom user model from the first migration;
  - DRF with an OpenAPI schema and deny-by-default permissions, CORS, Postgres full-text search;
  - Celery worker and beat on Valkey (the BSD-licensed Redis fork) with a liveness probe that doesn't
    depend on the broker, and the Django cache on Valkey;
  - file storage on local disk or S3; gunicorn; health checks that pass Kubernetes probes despite
    ALLOWED_HOSTS and the HTTPS redirect;
  - `requirements/{base,development}.txt` generated from `uv.lock` (hashed), checked by the gate;
  - gate steps for `makemigrations --check` and `check --deploy`; tests on real Postgres;
  - with `--deploy k8s`: worker and beat Deployments in every environment, Valkey and Postgres locally.
- **Flask:** app factory, settings from the environment, readiness with Postgres (with the add-on).
- **Python images** run as a named non-root user (uid 65532).
- **Postgres image** for compose and the local cluster is now pgvector on Postgres 18.7 (it was
  Postgres 18.1, six patch releases behind).
- **Self-test:** new `django` and `flask` sections; `deploy` also deploys Django + Celery to the
  throwaway cluster. Containers and clusters a run starts are always cleaned up.

## 0.5.0
- **Containers on every stack.** Each starter's composition root is now a small standard-library server
  that keeps a runtime contract (`docs/runbooks/runtime.md`): `HOST`/`PORT`, `/healthz` and `/readyz`,
  JSON logs on stdout, drain and exit 0 on SIGTERM, and a `migrate` command. Each stack has a multi-stage
  Dockerfile: base images pinned by tag and digest, numeric non-root user, no package manager at runtime
  (pip and npm are removed; their bundled dependencies were the only scan findings).
- **New gate steps:** `iac` (trivy config on the Dockerfile and every rendered Kustomize overlay) and
  `image` (build, then fail on fixable HIGH/CRITICAL CVEs). The pre-push hook skips `image`
  (`CHECK_SKIP=image`); CI runs it. GitLab and Buildkite templates run it in a separate Docker job.
- **`--deploy k8s`:** Kustomize base + `local`/`prod` overlays (Pod Security `restricted`, default-deny
  NetworkPolicy, probes, limits, PDB, migrate Job), an in-cluster Postgres for local with the postgres
  add-on, a k3d cluster config, and `scripts/k8s.sh` (up, deploy in phases, forward, status, down). No
  Terraform or cloud resources. `compose.yml` for local Postgres comes with the postgres add-on.
- **Tools:** trivy (default), kubectl and k3d (on request; kubectl is installed automatically when
  `deploy/k8s` exists), all pinned by SHA-256. TOOLS.md notes that Docker Desktop needs a paid plan in
  larger companies and lists free engines.
- **`doctor.sh`:** checks that Dockerfile base images are pinned by digest, the image runs as a numeric
  non-root user, and Kubernetes manifests start from default-deny.
- **Self-test:** a runtime-contract check on every stack's built image (read-only root, no
  capabilities), and a `deploy` section that runs a throwaway k3d cluster: phased deploy, NetworkPolicy
  enforcement against controls, Pod Security, and a failing migration that must stop the deploy.
- **Fix:** re-running the scaffold when every file already exists no longer fails on macOS bash 3.2.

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
