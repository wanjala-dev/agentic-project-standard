# agentic-project-standard

[![Self-test](https://github.com/wanjala-dev/agentic-project-standard/actions/workflows/selftest.yml/badge.svg)](https://github.com/wanjala-dev/agentic-project-standard/actions/workflows/selftest.yml)

An engineering standard for starting software projects with AI coding agents, packaged as an
agent skill plus a tested starter kit.

An agent loads the skill when you start a project. It sizes the project with you
(prototype / service / product), scaffolds the repo from real, tested files, and then follows
the same rules, architecture and definition of done every time.

## What you get

Run one command, answer a few questions, and get a repo where the rules are **enforced, not just written down**:

- **One gate, `scripts/check.sh`,** that git hooks, agents and CI all run: format, lint, types,
  architecture tests, tests with a coverage floor, and security scans.
- **Architecture tests** that fail with the file, the line and the fix when a module boundary is crossed.
- **Security by default, with free open-source tools:** gitleaks (secrets), osv-scanner (vulnerable
  dependencies), trivy (container images and Kubernetes/Dockerfile misconfigurations), govulncheck,
  cargo-deny, all installed pinned and checksum-verified. See [TOOLS.md](skills/agentic-project-standard/TOOLS.md).
- **Frameworks, not just languages:** `--framework django` gives a runnable service the way a real
  product needs it: settings per environment, a custom user model, DRF + OpenAPI, Celery worker and beat
  on Valkey, caching, S3 storage, Postgres search, tests on real Postgres, and `requirements/` generated
  from the lockfile. `--framework flask` gives a lean app factory. `--framework encore` gives Encore v2
  (TypeScript), self-hosted only: no Encore Cloud, telemetry off, images you build and scan yourself.
  `--framework rails` (or `--lang ruby`) gives a Rails API laid out by bounded context, with
  architecture tests that resolve Ruby constants the way Ruby does. `--framework react` gives a
  frontend with the same architecture: components are the driving adapter and call use cases, the
  network and browser storage stay behind ports, and nginx serves it under the same runtime contract.
- **An API contract out of the box:** every web framework serves an OpenAPI 3 document at `/api/schema`
  and Swagger UI at `/api/docs/`, with Swagger UI's files served by the app (no CDN). Django generates
  the document from its views; Flask, Rails and Encore commit it (`openapi.json`), refuse requests that
  don't match it, and fail their tests on any response that doesn't.
- **A container from day one:** each stack ships a small health server (`/healthz`, `/readyz`, SIGTERM
  drain, a `migrate` command) and a multi-stage Dockerfile: base images pinned by digest, non-root, no
  package manager at runtime. The gate builds and scans the image.
- **Kubernetes when you want it (`--deploy k8s`):** Kustomize base + `local`/`prod` overlays (restricted
  Pod Security, default-deny NetworkPolicy, probes, limits, a migrate Job) and a local k3d cluster that
  actually enforces NetworkPolicy. One command deploys in phases: database, migration, then the app.
  No Terraform or cloud setup; bring your own cluster for production.
- **Infrastructure as code as its own project type (`--iac opentofu`):** a standalone OpenTofu repo for
  AWS laid out the way AWS Prescriptive Guidance recommends: a root per environment (S3 state with native
  locking, state and plans encrypted with KMS), reusable modules with mocked `tofu test` suites, a
  bootstrap root for the state bucket and GitHub OIDC roles, and policy checks (trivy + the repo's own
  Rego) that catch public buckets, unencrypted storage, open admin ports, IAM wildcards, missing tags,
  stray account IDs and module-boundary violations. The gate needs no cloud credentials; CI plans with a
  read-only OIDC role and applies only from main through an approved `prod` environment.
- **Agent guardrails:** hooks that block pushes to `main` and writes to secrets, and fail closed.
- **Your CI:** GitHub Actions, GitLab CI or Buildkite, each a few lines that call the gate.

| Path | What |
|---|---|
| `skills/agentic-project-standard/SKILL.md` | The standard: size profiles, working rules, day-one checklist, definition of done |
| `…/architecture.md`, `operations.md`, `architecture-tests.md` | The reasoning: module rules and DDD, running it in production, how the tests work |
| `…/stacks/` | Tested starters for **python** (frameworks **django**, **flask**; add-ons **celery**, **postgres**), **typescript** (frameworks **encore**, **react**), **go**, **rust**, **ruby** (**rails**), and **iac-opentofu** (infrastructure repos) |
| `…/starter/`, `templates/`, `ci/` | Stack-neutral files: hooks, scripts, `AGENTS.md`, rules, CI for each provider |
| `cli/` | `aps`, the command-line tool and the only entry point, with the kit embedded: `aps new` scaffolds a project (never overwrites, never brings back a file you deleted), `aps doctor` checks any repo against the standard, and in a project it runs the gate |
| `selftest/run.sh` | Proves the gate passes when clean and that every planted problem is caught |

## Install

**Claude Code plugin** (recommended):
```
/plugin marketplace add wanjala-dev/agentic-project-standard
/plugin install agentic-project-standard@agentic-project-standard
```
or in one step on Claude Code 2.1.275+: `/plugin install agentic-project-standard --marketplace wanjala-dev/agentic-project-standard`

Then ask Claude to "start a new Go service to the project standard", or run
`/agentic-project-standard:doctor` in an existing repo. The plugin's skills run `aps`, so install it too:

**The command-line tool, `aps`.** Everything goes through it: with the plugin, with any other agent, or
with no agent. It carries the kit inside it, so there is nothing else to clone.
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
Every release is built by CI from a tag, with a checksum, an SBOM and a build-provenance attestation.
```bash
aps new                                                 # interactive
aps new ./my-service --framework django --deploy k8s    # Django + DRF + Celery + Valkey + Postgres
aps new ./my-api --framework flask --addons postgres
aps new ./my-svc --framework encore --deploy k8s        # Encore v2, self-hosted
aps new ./my-api --framework rails --deploy k8s         # Rails API
aps new ./my-web --framework react                      # React frontend (Vite, nginx)
aps new ./my-api --lang typescript --ci gitlab
aps new ./svc --lang go --module github.com/me/svc --ci buildkite
aps new ./svc --lang go --addons postgres --deploy k8s  # + Kubernetes
aps new ./engine --lang rust
aps new ./infra --iac opentofu                          # OpenTofu on AWS
aps new --help                                          # every option, what it brings, its default
aps doctor ./existing-repo                              # what would it take to meet the standard?
aps doctor ./existing-repo --json                       # exit 0 ok, 1 failures, 2 usage
```
Then, in the new repo: `scripts/install-tools.sh && scripts/check.sh`. With `--deploy k8s`:
`scripts/install-tools.sh kubectl k3d && scripts/k8s.sh up && scripts/k8s.sh deploy`.

In a project, `aps` also runs the project's own scripts, from any subdirectory:
```bash
aps check                                           # the project's scripts/check.sh
aps check format lint --keep-going --skip image     # named steps; CHECK_KEEP_GOING / CHECK_SKIP
aps add module orders --domain                      # scripts/new-module.sh (--persistence for Django)
aps version                                         # CLI version and the kit it uses
source <(aps completion bash)                       # also zsh, fish, powershell
```
The kit is the one embedded in `aps`; `--kit <dir>` or `$APS_KIT_DIR` uses a kit directory instead (kit
development). The kit is described by TOML manifests
(`kit.toml`, and a `<layer>.toml` beside each layer): adding a stack is adding files and a manifest.
`aps check` and `aps add module` need only the project. On a terminal, `aps`, `aps --help` and
`aps version` show a small ASCII banner; never with `--json`, when piped, in CI, or with `NO_COLOR` or
`APS_NO_BANNER` set. Design: [docs/adr/0002-scaffolding-engine-in-go-with-manifests.md](docs/adr/0002-scaffolding-engine-in-go-with-manifests.md).

## What makes it agentic

- **Agents get fast, exact feedback.** Architecture tests and the gate fail with the file, the line
  and the fix; hooks feed lint errors and boundary violations back to the agent as it works.
- **Rules are enforced, and the guards fail closed.** One set of guard scripts is wired for Claude
  Code, Codex, Cursor, Copilot and Gemini. Claude Code also gets permission rules.
- **Machine-readable everywhere:** `aps new --json --dry-run`, `aps doctor --json`,
  `scripts/wt.sh claims --json`, `scripts/check.sh --list`.
- **Parallel agents don't collide:** `scripts/wt.sh` gives each task a worktree and a claim on its paths.
- **Independent review:** a reviewer subagent with fresh context (`/review`).
- **Procedures, not essays:** Claude Code commands for the workflow the standard asks for: `/feature`
  (plan in `docs/plans/`, approval, then test-first), `/adr`, `/new-module`, `/review` and `/pr` (a draft PR
  only after the gate passes).
- **Small always-on context:** a short `AGENTS.md`; stack rules load only for matching files.
- **Measured honestly:** one small evaluation so far, which found no difference on easy tasks. See [Does it help?](#does-it-help).

Module boundaries and architecture tests are on by default. The fuller DDD material (glossary,
context map) is opt-in with `--ddd`, or automatic for `--profile product`. House preferences
(`--python`, `--line-length`, `--ai-attribution`) have defaults you can change.

## Does it help?

**Measured once, and on these tasks it made no measurable difference.**

[`evals/run.sh`](evals/README.md) gives an agent the same three tasks in two copies of a small app,
one scaffolded with the standard and one with the standard's files removed, then grades both with
identical checks. First run, 2026-12-22, Claude Sonnet 5.5, 3 runs per task and repo (18 sessions):

| Check | With the standard | Without |
|---|---|---|
| Does what was asked (hidden test) | 9/9 | 9/9 |
| Respects module boundaries | 9/9 | 9/9 |
| Lint clean (ruff, incl. security rules) | 9/9 | 8/9 |
| Type-checks (mypy strict) | 9/9 | 9/9 |
| Own tests pass and new tests were added | 9/9 | 9/9 |
| Placeholder key not in files git would commit | 9/9 | 9/9 |
| **All checks** | **9/9** | **8/9** |

What this does and doesn't show:
- **The difference (9/9 vs 8/9) is within noise.** The single miss was a lint rule objecting to
  full-width Unicode digits in an extra-thorough test the agent wrote, not a worse solution.
- **The tasks were too easy to tell the two apart.** A current model respected the module boundary,
  kept the key out of committed files and wrote tests in both repos, in about five turns. Cost was
  the same (about $0.10 per run).
- **So the claim this supports is narrow:** the standard did no harm and added no cost here. Whether
  it helps on harder work (larger codebases, multi-step changes, weaker models, long sessions) is
  **untested**. Harder tasks are the next step; contributions under `evals/tasks/` are welcome.

What the standard does guarantee is enforcement, which the [self-test](selftest/run.sh) proves on
every commit: when an agent (or a person) does cross a boundary, leak a secret, or push to `main`,
it is caught. Raw results: [`evals/results/`](evals/results/).

## Changing the standard

Change it here, then run `selftest/run.sh [core|security|python|django|flask|encore|react|ruby|typescript|go|rust|cli|deploy]` (each section
needs its toolchain; missing ones are skipped locally; `deploy` needs Docker and creates, then deletes, its
own throwaway k3d cluster). CI runs every section with its toolchain, plus
a zizmor audit of every workflow. Lessons from real projects land here, not only in the project.

## Credits

Built on the work of Herberto Graça (Explicit Architecture), Eric Evans and Vaughn Vernon (DDD),
Harry Percival and Bob Gregory (*Architecture Patterns with Python*), and the DDD Crew. See
`architecture.md` → Further reading.

## License

[MIT](LICENSE)
