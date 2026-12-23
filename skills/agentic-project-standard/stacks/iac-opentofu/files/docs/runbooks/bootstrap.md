# Runbook: bootstrap

`bootstrap/` creates what every other root depends on, once per AWS account that holds state:
the state bucket, the KMS key for state and plans, GitHub's OIDC provider, and two roles (plan:
read-only; apply: changes resources, only from approved GitHub environments). It is the one root a
person applies by hand.

## Before you start
- Credentials for the target account with rights to create S3, KMS and IAM resources (an admin SSO
  session; never long-lived access keys).
- Fill in `bootstrap/env.tf`: `account_id`, `region`, `github_repository` (owner/repo). Use the same
  `project`, `account_id` and `region` in `live/<env>/env.tf`, so the state names match.
- `scripts/check.sh` passes.

## First apply (local state, then move it into the bucket)
The backend points at a bucket that doesn't exist yet, so the first run uses local state:
```bash
cd bootstrap
mv versions.tf versions.tf.first-run && sed '/backend "s3"/,/^  }/d' versions.tf.first-run > versions.tf
../.tools/bin/tofu init
../.tools/bin/tofu plan -out=tfplan        # read it: a bucket, a key + alias, an OIDC provider, two roles
../.tools/bin/tofu apply tfplan
mv versions.tf.first-run versions.tf       # put the S3 backend back
../.tools/bin/tofu init -migrate-state     # answer yes: the state moves into the new bucket
rm -f terraform.tfstate terraform.tfstate.backup tfplan
```
Check `git status` shows no change to `versions.tf` afterwards.

## Wire up GitHub
1. From `tofu output`: set repository variables `AWS_PLAN_ROLE_ARN`, `AWS_APPLY_ROLE_ARN` and
   `AWS_REGION` (settings > secrets and variables > actions > variables). They are not secrets.
2. Create environments `dev` and `prod` (settings > environments). Give `prod` required reviewers and
   limit it to the `main` branch. The apply role trusts only jobs running in these environments.
3. Open a pull request: the Plan jobs now run instead of being skipped.

## Changing bootstrap later
Same as any root, but by hand: `tofu plan -out=tfplan`, review it with a second person, `tofu apply
tfplan`. Changing the OIDC trust or the roles' policies can lock CI out; keep an admin session open
until a CI plan succeeds again.

## One account per environment
Apply `bootstrap/` once per account (copy it to `bootstrap/<account>/` with its own `env.tf`), and give
each `live/<env>/env.tf` the matching account and state names.
