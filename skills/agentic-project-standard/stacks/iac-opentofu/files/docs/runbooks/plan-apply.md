# Runbook: plan and apply

Infrastructure changes reach AWS only through CI. Credentials are short-lived, from GitHub's OIDC
token; no access keys exist anywhere.

| When | Workflow | Role | What happens |
|---|---|---|---|
| Pull request | `pr-checks.yml` | none | `scripts/check.sh`: format, validate, tests, policy, lock files, secrets |
| Pull request | `pr-checks.yml` (Plan) | plan (read-only) | `tofu plan` for each environment, in the job summary |
| Merge to main | `apply.yml` | plan, then apply | gate → saved plan (dev) → apply (environment `dev`) → saved plan (prod) → approval → apply (environment `prod`) |
| Daily | `drift.yml` | plan | `plan -detailed-exitcode`; fails on drift (runbook: drift.md) |

The Plan, Apply and Drift jobs are skipped (not failed) until `AWS_PLAN_ROLE_ARN` / `AWS_APPLY_ROLE_ARN`
are set (docs/runbooks/bootstrap.md).

## Making a change
1. Branch in a worktree, edit, run `scripts/check.sh`.
2. Open a PR. Read the Plan job summary for each environment: every `destroy` or `must be replaced`
   needs a reason in the PR description.
3. Merge. `apply.yml` applies dev, then plans prod and waits for a `prod` reviewer.
4. The reviewer reads the prod plan in the "Plan (live/prod)" job summary, then approves. The apply job
   applies exactly that saved plan; if the state changed in between, it fails and you re-run the workflow.

## Saved plans
The plan is an artifact for 7 days. OpenTofu encrypts it with the state key (`encryption { plan { … } }`),
so the artifact is unreadable without KMS access.

## When an apply fails
- Read the error; most are permissions (widen the apply role in `bootstrap/` through a PR) or a
  conflict with something changed outside OpenTofu (see drift.md).
- A stuck lock (a cancelled run): find the `.tflock` object next to the state in the bucket, confirm no
  run is in progress, then `tofu -chdir=live/<env> force-unlock <id>` from an admin session.
- Never fix forward by hand in the console; change the code and let CI apply it.
