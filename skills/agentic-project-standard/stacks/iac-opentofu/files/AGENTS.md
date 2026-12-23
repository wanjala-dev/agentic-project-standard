# AGENTS.md — <project name>

Instructions for any coding agent in this repo (Claude Code, Codex, Cursor, Copilot, Gemini…).
Keep it short and specific to this repo: **describe what exists, not what's planned**. Anything that
must never happen belongs in a hook, a policy check or CI, not here.

## What this is
<One paragraph: what infrastructure this repo manages, for which systems and teams, and in which AWS accounts.>

## Stack
<Language + framework + versions, database, queue, frontend, infra target. Link the stack ADR.>
- Profile: <prototype | service | product>.

## Commands
```bash
scripts/install-tools.sh            # once: pinned tofu, trivy, gitleaks, osv-scanner + git hooks
scripts/check.sh                    # THE gate: format, validate, test, policy, lockfile, security (no AWS credentials)
scripts/check.sh format policy      # just those steps (scripts/check.sh --list shows all)
.tools/bin/tofu -chdir=modules/<m> test   # one module's tests (mocked provider)
scripts/wt.sh new <name> --paths "path/**"   # a worktree + a claim on the paths you'll touch
```
A change is not done until `scripts/check.sh` passes. Plans and applies run in CI, never from a laptop
(docs/runbooks/plan-apply.md).

## Layout
- `live/<env>/`: one root per environment; settings in `env.tf` (the only place for account IDs).
- `modules/<capability>/`: reusable modules with tests; no provider blocks. Modules today: <name — one line each>.
- `bootstrap/`: state bucket, KMS key, GitHub OIDC provider, plan and apply roles (applied by hand, once).
- `policy/`: this repo's Rego checks for trivy (`scripts/check.sh policy`).
- Rules load from `.claude/rules/opentofu.md` when you touch `.tf` files; read it before editing.

## Invariants
What must stay true no matter what changes, each with the check that would catch a violation.
- No public S3 bucket; every bucket has a public access block — `scripts/check.sh policy` (trivy).
- State and plans are encrypted with KMS, and each environment has its own state — `live/*/versions.tf`, reviewed.
- <e.g. Production data stores have deletion protection — policy/<check>.rego>

## Hard-to-undo changes: stop and ask first
Before any of these, present 2–3 options with a recommendation and wait for approval:
- Anything that destroys or replaces a stateful resource (a database, a bucket with data, a KMS key)
- State: backend settings, state keys, `moved`/`removed` blocks, imports
- IAM, OIDC trust policies, KMS key policies, network boundaries
- Anything in `bootstrap/`
- New resources that cost money or are shared with other teams

## Hard rules
- Verify, don't guess: run the gate, and read the plan before you claim a change is safe.
- Never run `tofu apply` or `destroy` yourself, and never use real credentials in a test.
- The robust fix, solved once; never an ignore rule that hides a policy finding.
- Reuse before building: extend an existing module before writing a new one.
- Pin every version (`required_version`, providers, lock files, action SHAs); never `:latest`.
- Work on a `feat/`/`fix/` branch in a worktree (`scripts/wt.sh`); PR to `main`; never push to `main`.
- Before a PR, get an independent review from a session that didn't write the change (Claude Code: `/review`).
- No secrets in git, tfvars or outputs.
- __AI_ATTRIBUTION__
- Docs go in `docs/`; decisions in `docs/adr/`; runbooks in `docs/runbooks/`.

## Gotchas
<Traps that have actually bitten this repo, each with the fix. Add them as they happen.>
