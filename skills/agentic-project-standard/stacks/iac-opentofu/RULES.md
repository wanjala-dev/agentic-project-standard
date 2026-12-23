---
paths:
  - "**/*.tf"
  - "**/*.tofu"
  - "**/*.tfvars"
  - "**/*.tftest.hcl"
  - "**/.terraform.lock.hcl"
  - "policy/**"
---

# OpenTofu Rules

Stack defaults: OpenTofu (MPL-2.0, pinned in `scripts/install-tools.sh` and `required_version`), the
AWS provider (MPL-2.0), trivy for policy (Apache-2.0). Never Terraform: since 1.6 it is under the BUSL.
Layout, after AWS Prescriptive Guidance and OpenTofu's module structure:
`live/<env>/` (one root per environment), `modules/<capability>/` (reusable, no provider config),
`bootstrap/` (state bucket, KMS key, GitHub OIDC roles), `policy/` (this repo's Rego checks).

1. **One root per environment, one state per root.** Each `live/<env>/` has its own S3 backend key with
   `use_lockfile = true` (S3-native locking, no DynamoDB) and an `encryption` block that encrypts state
   and plan files with `aws_kms`, `enforced = true`. Never share a state between environments, and never
   use workspaces to tell environments apart: a directory per environment makes the target obvious.
2. **Environment settings live in `env.tf`.** Account ID, region, project, owner and state names are
   locals in `live/<env>/env.tf` (and `bootstrap/env.tf`). A literal 12-digit account ID anywhere else
   fails the gate. Every provider sets `allowed_account_ids = [local.account_id]`, so a wrong profile
   fails before it changes anything.
3. **Providers are configured only in roots.** A module declares `required_providers` and nothing else;
   the caller passes providers in (`providers = { aws = aws.replica }` for an alias). Pins: `~>` in roots,
   `>=` (the oldest version that works) in modules.
4. **Lock files are committed for roots, with every platform.** `.terraform.lock.hcl` must hold the
   provider hashes for linux_amd64, linux_arm64, darwin_arm64 and darwin_amd64 (the gate checks them
   against the registry). Modules don't commit one. Update with
   `tofu -chdir=<root> providers lock -platform=linux_amd64 -platform=linux_arm64 -platform=darwin_arm64 -platform=darwin_amd64`.
5. **Tags come from `default_tags`.** Every AWS provider sets Project, Environment, Owner and ManagedBy
   (policy/required_tags.rego), with values from `env.tf` locals. Resource-level `tags` only add to them.
6. **A module is a capability, not a wrapper.** It fixes the secure settings (encryption, public access
   block, TLS-only policy) instead of exposing them as variables, validates its inputs (`validation`
   blocks), and ships `variables.tf`, `outputs.tf`, `versions.tf`, `README.md` and
   `tests/*.tftest.hcl` that run with `mock_provider` (no credentials). A module reads only its own files
   and never calls a sibling by relative path: roots compose modules.
7. **Secure by default:** no public buckets, every bucket has a public access block; storage is
   encrypted with a customer managed KMS key that rotates; no `0.0.0.0/0` ingress on 22 or 3389 (use SSM
   Session Manager); no IAM `*` actions or resources; no long-lived access keys (`aws_iam_access_key`) for
   CI, which uses GitHub OIDC. The policy step catches these; fix the code, don't add an ignore.
8. **Secrets never go in code, tfvars or state on purpose.** Read them at apply time from Secrets
   Manager or SSM Parameter Store with a data source, mark outputs `sensitive = true`, and remember that
   state encryption protects what does end up in state.
9. **Plan before apply, apply only from CI.** Pull requests get a read-only plan; merges to main apply a
   saved plan through a GitHub environment with required reviewers. Run `tofu apply` by hand only for
   `bootstrap/` (docs/runbooks/bootstrap.md) or in an incident, and say so in the PR.
10. **Refactor with `moved` and `import` blocks,** never `tofu state mv` or `rm` by hand: the block is
    reviewed in the PR and applies the same way in every environment. Removing a resource from code
    without destroying it uses a `removed` block.
11. **Prefer explicit over clever:** `for_each` with stable keys over `count` for anything that has an
    identity; no `depends_on` unless a hidden dependency needs it (say which in a comment); no
    provisioners (`local-exec`, `remote-exec`) without an ADR.
12. **The gate is `scripts/check.sh`:** `tofu fmt -check`, `validate` in every root and module,
    `tofu test`, trivy with `policy/`, the lock file check and secret scanning. It needs no cloud
    credentials and must pass before a PR.
