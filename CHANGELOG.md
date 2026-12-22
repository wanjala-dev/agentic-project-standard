# Changelog

Projects record the version they were scaffolded from in `.agentic-standard.json`; `doctor.sh`
warns when a project is behind. To upgrade a project: read the entries since its version, re-run the
scaffold (it never overwrites) and merge the files it lists as skipped, then update the version stamp.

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
