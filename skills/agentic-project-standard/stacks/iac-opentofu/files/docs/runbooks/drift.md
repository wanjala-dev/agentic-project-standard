# Runbook: drift

`drift.yml` plans every environment each day with the read-only role. Exit code 2 means the real
infrastructure differs from `main`; the job fails and its summary shows the difference.

## When the drift job fails
1. Read the summary: which resources, which attributes.
2. Find out who changed it and why (CloudTrail: the resource's ARN and the time window).
3. Decide, with the resource's owner (the `Owner` tag):
   - **The change was wrong:** re-run `apply.yml` (workflow_dispatch) on main; the apply puts it back.
   - **The change was right:** put it in code in a PR; when it merges, the plan is empty again.
   - **The resource is now managed elsewhere:** remove it from code with a `removed` block
     (`lifecycle { destroy = false }`) in a PR.
4. If someone changed production by hand during an incident, add the change to code in the follow-up.

## Keep it quiet
A drift job that fails every day gets ignored. Fix the cause: resources that change on their own
(autoscaling counts, timestamps) get `lifecycle { ignore_changes = [...] }` with a comment saying why.
