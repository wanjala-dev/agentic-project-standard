# Tools the standard uses, and their licenses

Everything here is open source and free to use commercially, including inside a company. None needs
a paid plan, a license key or an account. Checked against each project's repository on 2026-12-22.
Versions are pinned in `starter/common/scripts/install-tools.sh` (with SHA-256 checksums) and in
each stack's manifest.

## Security scanners
| Tool | What it does | License |
|---|---|---|
| [gitleaks](https://github.com/gitleaks/gitleaks) (CLI) | Finds secrets in the working tree, staged changes and git history | MIT |
| [osv-scanner](https://github.com/google/osv-scanner) | Finds dependencies with known vulnerabilities, from any lockfile | Apache-2.0 |
| [trivy](https://github.com/aquasecurity/trivy) (CLI) | Scans the built image for vulnerable OS and language packages, and the Dockerfile and rendered Kubernetes manifests for misconfigurations | Apache-2.0 |
| [govulncheck](https://github.com/golang/vuln) | Go: reports vulnerabilities your code can actually reach | BSD-3-Clause |
| [cargo-deny](https://github.com/EmbarkStudios/cargo-deny) | Rust: advisories, licenses, banned crates, allowed sources | MIT OR Apache-2.0 |
| [zizmor](https://github.com/zizmorcore/zizmor) | Audits GitHub Actions workflows | MIT |
| ruff `S` rules | Python: the bandit security checks, built into the linter | MIT |
| gosec (via golangci-lint) | Go: security checks | Apache-2.0 |

**Deliberately not used:** the official `gitleaks-action` for GitHub. Since v2 it is under a commercial
license and needs a license key for organization accounts. The standard runs the MIT-licensed gitleaks
CLI directly instead, which has no such requirement. Semgrep's maintained rule packs are under a
license that restricts some commercial uses, so they are not bundled either.

## Quality tools
| Tool | Used for | License |
|---|---|---|
| [lefthook](https://github.com/evilmartians/lefthook) | Git hooks for every language | MIT |
| ruff, uv | Python lint/format, packaging | MIT OR Apache-2.0 |
| mypy | Python type checking | MIT |
| pytest, pytest-cov, pytest-socket | Python tests, coverage, network blocking | MIT |
| TypeScript, typescript-eslint, ESLint, Prettier, Vitest | TypeScript checks | Apache-2.0 / MIT |
| knip | TypeScript dead code | ISC |
| dependency-cruiser | TypeScript dependency graph rules | MIT |
| golangci-lint | Go linters | GPL-3.0 (see note) |
| clippy, rustfmt | Rust lint/format | MIT OR Apache-2.0 |
| cargo-llvm-cov | Rust coverage | MIT OR Apache-2.0 |

## Containers and Kubernetes
| Tool | Used for | License |
|---|---|---|
| A Docker-compatible engine | Building and running images; k3d runs on it | see note |
| [kubectl](https://github.com/kubernetes/kubectl) (includes Kustomize) | Rendering overlays, applying manifests | Apache-2.0 |
| [k3d](https://github.com/k3d-io/k3d) | Local Kubernetes (k3s in Docker) | MIT |
| [k3s](https://github.com/k3s-io/k3s) | The Kubernetes distribution k3d runs; enforces NetworkPolicy | Apache-2.0 |
| Base images: distroless, python, node, golang, rust, postgres, busybox (tests) | Build and runtime images | Apache-2.0 / PSF / MIT / PostgreSQL / GPL-2.0 (busybox, test-only) |
| [signal-hook](https://github.com/vorner/signal-hook) | Rust starter: SIGTERM handling | MIT OR Apache-2.0 |

**Note on Docker.** Docker Engine and the docker CLI are open source (Apache-2.0) and free, and they are
what CI runners use. **Docker Desktop is not free for every company:** its license requires a paid
subscription for organizations above a size or revenue threshold. Nothing in the standard needs Docker
Desktop. On a Mac or Windows laptop, use a free engine such as [Colima](https://github.com/abiosoft/colima)
(MIT) or [Rancher Desktop](https://github.com/rancher-sandbox/rancher-desktop) (Apache-2.0); on Linux,
Docker Engine itself. Check your company's policy if you already have Docker Desktop installed.

Trivy runs as the pinned, checksum-verified CLI (`install-tools.sh`), not as a third-party CI action,
for the same reason every other tool does: a pinned binary can't change under you.

## The aps command-line tool (`cli/`)
Compiled into the `aps` binary; pinned in `go.mod` and `go.sum` (at the repository root, so the binary
can embed the kit). Lint and vulnerability checks use golangci-lint and govulncheck at the versions above.

| Module | Used for | License |
|---|---|---|
| [cobra](https://github.com/spf13/cobra) v1.10.2 | Commands, flags, help and shell completion (the library `gh` and `kubectl` use) | Apache-2.0 |
| [pflag](https://github.com/spf13/pflag) v1.0.9 | POSIX/GNU-style flags (cobra dependency) | BSD-3-Clause |
| [mousetrap](https://github.com/inconshreveable/mousetrap) v1.1.0 | Windows-only: detects a double-clicked binary (cobra dependency) | Apache-2.0 |
| [go-toml](https://github.com/pelletier/go-toml) v2.4.3 | Reads the kit's manifests (kit.toml and the layer manifests), rejecting unknown keys | MIT (GitHub's license detector shows "other" because the file starts with a title line; the text is MIT) |

## Releasing aps
Used only by `.github/workflows/release.yml`, on a version tag. Pinned there by version and commit SHA.

| Tool | Used for | License |
|---|---|---|
| [GoReleaser](https://github.com/goreleaser/goreleaser) v2.20.5 (OSS) | Builds aps for each platform, archives, `checksums.txt`; no Pro feature is used | MIT |
| [goreleaser-action](https://github.com/goreleaser/goreleaser-action) v7.3.0 | Runs GoReleaser in the workflow | MIT |
| [Syft](https://github.com/anchore/syft) v1.57.2, via [sbom-action](https://github.com/anchore/sbom-action) v0.24.4 | An SPDX SBOM for each archive | Apache-2.0 |
| [actions/attest](https://github.com/actions/attest) v4.2.2 | Build-provenance attestations for every released file (verify: `gh attestation verify`) | MIT |

## Frameworks (Python)
| Tool | Used for | License |
|---|---|---|
| Django, djangorestframework, drf-spectacular | Web framework, REST API, OpenAPI 3 schema | BSD-3-Clause |
| drf-spectacular-sidecar | Swagger UI and ReDoc assets, served by the app (no CDN) | BSD-3-Clause (Swagger UI Apache-2.0, ReDoc MIT) |
| WhiteNoise | Serves static files from gunicorn | MIT |
| django-cors-headers, django-storages | CORS, S3 file storage | MIT / BSD-3-Clause |
| Flask, Werkzeug | Web framework | BSD-3-Clause |
| [openapi-core](https://github.com/python-openapi/openapi-core) | Flask: checks requests (and, in tests, responses) against `config/openapi.json` | BSD-3-Clause (its validators: openapi-schema-validator BSD-3-Clause, openapi-spec-validator and jsonschema-path Apache-2.0, jsonschema MIT, pydantic MIT) |
| [swagger-ui-dist](https://github.com/swagger-api/swagger-ui) | Flask and Rails: Swagger UI's files, fetched by `scripts/swagger_ui.{py,rb}` at a pinned version, checked against the npm registry's SHA-512 integrity, served by the app | Apache-2.0 (its LICENSE and NOTICE ship with the files) |
| gunicorn | WSGI server | MIT |
| Celery, kombu, redis-py | Background tasks, broker client | BSD-3-Clause / MIT |
| [Flower](https://github.com/mher/flower) | Django: the Celery monitoring UI (`python -m config.main flower`) | BSD-3-Clause |
| psycopg | Postgres driver | LGPL-3.0 (used unmodified as a library: no conditions on your code) |
| boto3 | S3 client | Apache-2.0 |
| django-stubs, djangorestframework-stubs, pytest-django | Types and tests | MIT / BSD |
| [Valkey](https://github.com/valkey-io/valkey) | Cache and Celery broker (Redis-compatible) | BSD-3-Clause |
| [pgvector](https://github.com/pgvector/pgvector) image | Postgres 18 with the vector extension (local and CI) | PostgreSQL License |

**Why Valkey, not Redis.** Redis 7.4 and later is no longer under an open-source license (RSALv2/SSPL,
and AGPL as an option since 8.0). Valkey is the Linux Foundation fork of the last BSD-licensed Redis and
speaks the same protocol, so redis-py, Celery and Django's Redis cache work unchanged. In production any
Redis-compatible service works (a managed Valkey or Redis).

| LangGraph, langgraph-checkpoint-postgres, langchain-core | ai add-on: the answer workflow, its saved state, model interfaces | MIT |
| pgvector (Python) and the pgvector extension | ai add-on: vector columns, HNSW index, distance queries | MIT / PostgreSQL License |
| psycopg-pool | ai add-on: the checkpointer's connection pool | LGPL-3.0 (unmodified library) |

**LangSmith is never on by default.** langchain-core depends on the langsmith client, which sends traces
only when `LANGSMITH_TRACING` is set; the test suite scrubs `LANGSMITH_*` and `LANGCHAIN_*`. Model
providers (OpenAI, Anthropic, …) are not installed: you choose one, add its package, and pay for it yourself.

**drf-spectacular, not drf-yasg.** drf-yasg generates Swagger/OpenAPI 2.0 only, and its own README
points to drf-spectacular for OpenAPI 3.0.

**The API contract: committed, enforced, served (Flask, Rails, Encore).** Each starter commits an OpenAPI
3 document (`openapi.json`) and treats it as the contract: requests that don't match it are refused before
a route runs, the tests check every response against it, and the app serves it at `/api/schema` with
Swagger UI at `/api/docs/`. Contract first rather than generated (as Django's drf-spectacular does) because
these frameworks have no generator that is current, free of a CDN and fits the kit: flask-smorest builds
the document from marshmallow schemas and loads Swagger UI from a CDN URL you configure; the Python
`swagger-ui-bundle` package ships Swagger UI 4.15.5 (2022); rswag-ui bundles its own copy (5.20.6 in its
3.0.0.pre) and rswag-specs needs RSpec, while the kit uses Minitest. The same approach in all three keeps
one rule to learn. Swagger UI comes from the `swagger-ui-dist` package: from npm for Encore (the lockfile
pins it, the update bot bumps it); for Flask and Rails a small script downloads the tarball at the version
pinned in it, checks it against the registry's SHA-512 integrity, and keeps `package.json` so trivy sees
the package in the image. `swagger-ui-dist` depends on `@scarf/scarf`, an install-analytics package
(Apache-2.0); Encore's `package.json` turns it off (`"scarfSettings": {"enabled": false}`), and npm doesn't
run its install script unless allowed. Bumping the Flask or Rails pin is by hand (the script says how):
an update bot can change a version string but not the hash that must come with it.

## Frameworks (Ruby)
| Tool | Used for | License |
|---|---|---|
| Ruby | Language | Ruby License / BSD-2-Clause |
| Rails (railties, Active Record, Action Pack, Active Job) | Web framework | MIT |
| Puma | HTTP server | BSD-3-Clause |
| pg | Postgres driver | BSD-2-Clause |
| bootsnap | Boot cache | MIT |
| [committee](https://github.com/interagent/committee) (with openapi_parser, json_schema) | Checks requests (and, in tests, responses) against `config/openapi.json` | MIT |
| RuboCop, rubocop-rails, rubocop-minitest, rubocop-performance | Lint and format | MIT |
| Minitest, SimpleCov | Tests and coverage | MIT |
| Prism | Ruby's parser, used by the architecture tests | MIT |
| [ruby/setup-ruby](https://github.com/ruby/setup-ruby) | Ruby in GitHub Actions | MIT |

**Not included: Brakeman.** Its license (Brakeman Public Use License) requires a paid license for
commercial use, so the standard doesn't ship it. RuboCop's Security cops run in the gate; osv-scanner
checks Gemfile.lock for known-vulnerable gems.

## Frameworks (TypeScript)
| Tool | Used for | License |
|---|---|---|
| [Encore](https://github.com/encoredev/encore) CLI and `@encore.dev/sdk` | Infrastructure from code, local runs, tests, image builds | MPL-2.0 (file-level copyleft: applies to Encore's own files if you modify them, not to your code) |
| Express, helmet | Web framework, security headers | MIT |
| [express-openapi-validator](https://github.com/cdimascio/express-openapi-validator) | Checks requests (and, in tests, responses) against `services/api/openapi.json` | MIT |
| [swagger-ui-dist](https://github.com/swagger-api/swagger-ui) | Swagger UI's files, served by the app (installed beside the bundle, not bundled) | Apache-2.0 |
| [golang-migrate](https://github.com/golang-migrate/migrate) | Applies Encore's SQL migrations when self-hosted (built from source with only the Postgres driver) | MIT |
| distroless Node 26 (`gcr.io/distroless/nodejs26-debian13`) | Runtime base image for Encore services | Apache-2.0 |
| React, React DOM | React: the user interface | MIT |
| [Vite](https://github.com/vitejs/vite), `@vitejs/plugin-react` | React: development server and production build | MIT |
| Testing Library (`react`, `dom`, `user-event`), jsdom | React: component tests, driven by role and label | MIT |
| eslint-plugin-react-hooks | React: the rules of hooks | MIT |
| [nginx](https://nginx.org) (official image, stable branch, Alpine) | React: serves the built files, as a non-root user | BSD-2-Clause |

**Encore without Encore Cloud.** The CLI and SDK are open source and run with no account. This standard
never uses Encore Cloud or the Encore Platform (both paid services): images are built with
`encore build docker` and deployed by you. The CLI collects usage telemetry by default; every script here
sets `DISABLE_ENCORE_TELEMETRY=1`, as Encore's docs describe.

## Infrastructure as code (`--iac opentofu`)
| Tool | Used for | License |
|---|---|---|
| [OpenTofu](https://github.com/opentofu/opentofu) | `fmt`, `validate`, `test` (mocked providers), plan and apply in CI | MPL-2.0 |
| [AWS provider](https://github.com/hashicorp/terraform-provider-aws) (`hashicorp/aws`, from registry.opentofu.org) | Managing AWS resources | MPL-2.0 |
| trivy (above) | Misconfiguration checks on the OpenTofu code: its built-in AWS checks plus the repo's own Rego in `policy/` | Apache-2.0 |
| [aws-actions/configure-aws-credentials](https://github.com/aws-actions/configure-aws-credentials) | GitHub OIDC to short-lived AWS credentials in the plan, apply and drift jobs | MIT |
| actions/upload-artifact, actions/download-artifact | Carry the saved (encrypted) plan from the plan job to the approved apply job | MIT |

**OpenTofu, not Terraform.** Terraform moved to the Business Source License (BUSL 1.1) in version 1.6,
which is not an open-source license and restricts some commercial uses. OpenTofu is the Linux Foundation
fork of the last MPL-2.0 Terraform. The kit pins it in `install-tools.sh` and checks the SHA-256 from the
release's `SHA256SUMS`; that file is also signed with cosign (the command is in the script's comments).
**Telemetry:** OpenTofu sends none (no version-check "checkpoint" call; its OpenTelemetry tracing is opt-in
and only exports when `OTEL_TRACES_EXPORTER` is set, which `check.sh` unsets). trivy does send anonymous
usage data by default; every script sets `TRIVY_DISABLE_TELEMETRY=true`.

**Deliberately not used:**
- **tflint.** Its own code is MPL-2.0, but its release binaries bundle BUSL-licensed Terraform code, so
  the kit leaves it out. `tofu validate` catches invalid references and arguments, and trivy plus the
  Rego in `policy/` covers the rules a linter would add.
- **checkov** (Apache-2.0). It overlaps trivy's AWS checks almost entirely for what the kit enforces
  (public buckets, encryption, open ingress, IAM wildcards), and would add a Python runtime and a second
  policy language to the gate. The kit's own rules are Rego, which trivy runs; add checkov if you need one
  of its frameworks (for example CIS benchmark mappings) that trivy lacks.
- **LocalStack.** Its free plan's terms don't allow commercial use. The self-test never applies anything:
  module tests use OpenTofu's `mock_provider`, and plans against AWS run only in your CI with your OIDC roles.

## Update bots
| Tool | Where | License |
|---|---|---|
| Dependabot | GitHub (built in, free) | MIT |
| [Renovate](https://github.com/renovatebot/renovate) | GitLab, Buildkite and anywhere else | AGPL-3.0 (see note) |

**Note on GPL/AGPL tools.** golangci-lint and Renovate are programs you *run*; they are not linked
into or shipped with your software, so their licenses place no conditions on your code. The AGPL
matters only if you modify Renovate itself and offer the modified version to others as a service.
If your company bans these licenses outright, drop golangci-lint for `go vet` + `staticcheck`
(BSD-style/MIT), and use your git host's own update bot.

This is a summary, not legal advice; your company's open-source policy decides.
