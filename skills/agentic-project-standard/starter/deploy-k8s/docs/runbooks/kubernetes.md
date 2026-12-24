# Kubernetes

The app ships as one image and one set of Kustomize manifests: `deploy/k8s/base` plus an overlay per
environment (`local`, `prod`). Locally it runs on k3d (k3s in Docker), which enforces NetworkPolicy the
same way k3s does in production. Docker Desktop's built-in Kubernetes accepts NetworkPolicy objects and
enforces nothing, so don't use it to test policies.

## Local

```bash
scripts/install-tools.sh kubectl k3d   # pinned, checksum-verified
scripts/k8s.sh up                      # create the cluster (deploy/k3d/cluster.yaml)
scripts/k8s.sh deploy                  # build, import, apply in phases, wait
scripts/k8s.sh forward                 # http://localhost:8080/healthz
scripts/k8s.sh status
scripts/k8s.sh down                    # delete the cluster and its data
```

Every `kubectl` call in `scripts/k8s.sh` names the cluster's context (`k3d-<name>`) explicitly, and
creating the cluster doesn't switch your current context. If your shell points at a production cluster,
these commands still only touch the local one.

The image isn't pushed anywhere: `deploy` builds it with a unique tag and imports it straight into the
cluster's node (`k3d image import`).

## Deploy phases

A deploy applies the rendered overlay in three phases, selected by the `app.kubernetes.io/component`
label:

1. Everything that is not the app or `migrate`: namespace, config, network policies, and dependencies
   such as the local database and Valkey. Waits for each to be ready.
2. `migrate`: deletes the previous migrate Job (Jobs are immutable), applies the new one, and waits for it
   to complete. A failed migration stops the deploy and prints the Job's logs; the old web pods keep
   serving.
3. The app: `web` (Deployment and Service), plus `worker`, `beat` and (local overlay only) `flower` for
   Django + Celery. Waits for each rollout. Beat runs exactly one replica with the `Recreate` strategy, so
   two never overlap.

Your production pipeline should follow the same three phases.

## What the manifests enforce

- Namespace with Pod Security Admission `restricted`: pods that run as root, escalate privileges, keep
  capabilities or skip seccomp are rejected by the API server.
- Non-root, read-only root filesystem, all capabilities dropped, no service-account token.
- Requests and limits on every container; readiness and liveness probes; a 5 s pre-stop pause so
  endpoints drop a pod before it drains.
- NetworkPolicy: default deny, then DNS for the app's pods, HTTP into the web pods from the namespace only,
  and (with the Postgres add-on) the app to the database on 5432 and nothing else.
- PodDisruptionBudget: at most one web pod down during voluntary disruptions.
- `scripts/check.sh iac` renders every overlay and scans it with trivy.

## Keeping image pins fresh

Every image is pinned by tag and digest. Renovate (`renovate.json`, for GitLab and Buildkite) proposes
bumps for the Dockerfile and for the images in `deploy/k8s/`. Dependabot (GitHub) bumps the Dockerfile
only: update the Postgres image in `deploy/k8s/components/` and the k3s image in `deploy/k3d/cluster.yaml`
by hand, keeping k3s on the same minor version as production.

## Production

`deploy/k8s/overlays/prod` is a starting point, not a finished environment. Before the first deploy:

- Set the image to your registry and let CD pin it by digest (`kustomize edit set image`).
- Create Secret `<name>-secrets` from your secret manager. Nothing in this repo generates prod secrets.
  The app's `/readyz` should fail when a required setting is missing, so a bad secret stops the rollout.
- Add an egress NetworkPolicy to your managed database's subnet (example in the overlay).
- Allow ingress from your ingress controller or gateway's namespace in `networkpolicy.yaml`.
