# Architecture (summary)

This repo follows the [agentic-project-standard](https://github.com/wanjala-dev/agentic-project-standard)
(version __STANDARD_VERSION__) for infrastructure as code: OpenTofu on AWS. This page is the short version.

## Layout
```
live/<env>/          one root module per environment: its own state, backend and settings (env.tf)
modules/<capability> reusable modules: variables.tf, main.tf, outputs.tf, versions.tf, README.md, tests/
bootstrap/           applied once by hand: state bucket, KMS key, GitHub OIDC provider, plan/apply roles
policy/              this repo's Rego checks, run by trivy in scripts/check.sh policy
docs/runbooks/       bootstrap, plan and apply, drift
```
Sources: [AWS Prescriptive Guidance: Terraform AWS provider best practices](https://docs.aws.amazon.com/prescriptive-guidance/latest/terraform-aws-provider-best-practices/structure.html)
and [OpenTofu: standard module structure](https://opentofu.org/docs/language/modules/develop/structure/).

## The rules that are enforced
1. **Roots configure providers; modules never do** (policy/module_boundaries.rego).
2. **A module reads only its own files** and roots call a module by its top-level directory
   (policy/module_boundaries.rego, and the `../` check in `scripts/check.sh policy`).
3. **Account IDs live only in `env.tf`**, and every provider refuses other accounts (`allowed_account_ids`).
4. **Every provider sets the required `default_tags`** (policy/required_tags.rego).
5. **Secure defaults:** no public buckets or missing public access blocks, no unencrypted storage
   (trivy's built-in AWS checks); no SSH or RDP open to `0.0.0.0/0` (trivy, and policy/admin_ports.rego);
   no IAM policy that allows every action (policy/iam_wildcards.rego).
6. **Reproducible:** committed lock files with hashes for every platform; pinned OpenTofu and providers.

`scripts/check.sh` runs all of it with no cloud credentials. Each failure names the file and the fix.
Fix the code; don't add an ignore rule for a new finding.

## State
Each root has its own S3 state object, locked with S3's conditional writes (`use_lockfile`) and encrypted
twice: by OpenTofu before upload (`encryption` block, `aws_kms`, enforced) and by S3 at rest (SSE-KMS).
Saved plans are encrypted the same way, so a plan artifact in CI is not readable without the key.

## Read more (full standard)
- [Operations](https://github.com/wanjala-dev/agentic-project-standard/blob/v__STANDARD_VERSION__/skills/agentic-project-standard/operations.md):
  invariants, hard-to-undo changes, rollout.
- [Architecture tests](https://github.com/wanjala-dev/agentic-project-standard/blob/v__STANDARD_VERSION__/skills/agentic-project-standard/architecture-tests.md):
  how the policy checks fit the standard's architecture tests.
