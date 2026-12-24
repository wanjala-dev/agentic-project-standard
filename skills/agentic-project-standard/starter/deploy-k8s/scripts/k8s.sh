#!/usr/bin/env bash
# Local Kubernetes on k3d (k3s in Docker). Tools: docker, plus k3d and kubectl from
# scripts/install-tools.sh k3d kubectl. Runbook: docs/runbooks/kubernetes.md
#
#   scripts/k8s.sh up              create the cluster from deploy/k3d/cluster.yaml (no-op if it exists)
#   scripts/k8s.sh deploy          build the image, import it into the cluster, apply the local overlay in
#                                  phases (dependencies and policies -> migrate Job -> app), wait for each
#   scripts/k8s.sh forward [port]  port-forward the web Service to localhost (default 8080)
#   scripts/k8s.sh flower [port]   port-forward Flower, the Celery monitoring UI (Django; default 5555)
#   scripts/k8s.sh status          pods, jobs and recent events in the app's namespace
#   scripts/k8s.sh render [env]    print the rendered overlay (default local)
#   scripts/k8s.sh down            delete the cluster and its data
#
# Safety: every kubectl call names the cluster's own context (k3d-<cluster>). Nothing here reads or
# changes your current kubectl context, so it can't touch another cluster by accident.
set -euo pipefail
cd "$(dirname "$0")/.."
export PATH="$PWD/.tools/bin:$PATH"
CLUSTER="${K3D_CLUSTER:-__K8S_NAME__}"
NAMESPACE="${K8S_NAMESPACE:-__K8S_NAME__}"
APP="__K8S_NAME__"
CTX="k3d-$CLUSTER"
OVERLAY=deploy/k8s/overlays/local
need() { command -v "$1" >/dev/null 2>&1 || { echo "k8s: '$1' not found. Run scripts/install-tools.sh k3d kubectl" >&2; exit 2; }; }
kc() { kubectl --context "$CTX" -n "$NAMESPACE" "$@"; }
exists() { k3d cluster list -o json | grep -q "\"name\": *\"$CLUSTER\""; }

up() {
  need k3d; need docker
  if exists; then echo "cluster $CLUSTER already exists"; else k3d cluster create "$CLUSTER" --config deploy/k3d/cluster.yaml; fi
  kubectl --context "$CTX" wait --for=condition=Ready node --all --timeout=120s >/dev/null
  echo "cluster $CLUSTER ready (context $CTX; your current context is unchanged)"
}

wait_job() { # wait_job <name> <timeout seconds>: succeed on Complete, fail fast on Failed
  local i state
  for ((i = 0; i < $2; i += 2)); do
    state=$(kc get job "$1" -o jsonpath='{range .status.conditions[?(@.status=="True")]}{.type}{" "}{end}' 2>/dev/null || true)
    case "$state" in *Complete*) return 0 ;; *Failed*) break ;; esac
    sleep 2
  done
  echo "k8s: job $1 did not complete; its logs:" >&2
  kc logs "job/$1" --tail=50 >&2 || true
  return 1
}

# k3d image import can fail inside a node and still report success (a known race with its tools node), and a
# pod then waits forever on an image it can't pull. Import, check every node really has every image, retry.
import_images() {
  local attempt node ref name missing
  for attempt in 1 2 3; do
    k3d image import "$@" -c "$CLUSTER" || true
    missing=""
    for node in $(docker ps --filter "label=k3d.cluster=$CLUSTER" --filter "label=k3d.role=server" --format '{{.Names}}') \
                $(docker ps --filter "label=k3d.cluster=$CLUSTER" --filter "label=k3d.role=agent" --format '{{.Names}}'); do
      for ref in "$@"; do
        name="${ref%:*}"
        docker exec "$node" crictl images 2>/dev/null | awk -v n="$name" -v t="${ref##*:}" '$1 ~ ("(^|/)" n "$") && $2 == t {f=1} END {exit !f}' \
          || missing="$missing $ref@$node"
      done
    done
    [ -z "$missing" ] && return 0
    echo "k8s: image import attempt $attempt left images missing:$missing" >&2
  done
  echo "k8s: images still missing after 3 imports; see k3d's output above" >&2
  return 1
}

deploy() {
  need k3d; need kubectl; need docker
  exists || { echo "k8s: cluster $CLUSTER not found; run scripts/k8s.sh up" >&2; exit 1; }
  local tag rendered
  tag="local-$(git rev-parse --short HEAD 2>/dev/null || echo nogit)-$(date +%s)"
  if [ -x scripts/encore-infra.sh ]; then   # Encore: the infra config must match the code being deployed
    IMAGE="$APP:$tag" scripts/container.sh build && scripts/encore-infra.sh --check || exit 1
    import_images "$APP:$tag" "$APP-migrate:$tag" || exit 1
  else
    IMAGE="$APP:$tag" scripts/container.sh build
    import_images "$APP:$tag" || exit 1
  fi
  rendered=$(kubectl kustomize "$OVERLAY" | sed -e "s#image: $APP:dev\$#image: $APP:$tag#" -e "s#image: $APP-migrate:dev\$#image: $APP-migrate:$tag#")
  grep -q "image: $APP:$tag" <<<"$rendered" || { echo "k8s: image tag substitution failed" >&2; exit 1; }
  apply() { printf '%s\n' "$rendered" | kubectl --context "$CTX" apply -f - "$@"; }

  local app_tier='web,worker,beat,flower' r
  echo "==> 1/3 namespace, config, policies, dependencies"
  apply -l "app.kubernetes.io/component notin ($app_tier,migrate)"
  for r in $(kc get deployment,statefulset -o name -l "app.kubernetes.io/component notin ($app_tier)"); do
    kc rollout status "$r" --timeout=180s
  done

  echo "==> 2/3 migrate"
  kc delete job "$APP-migrate" --ignore-not-found --wait=true >/dev/null
  apply -l 'app.kubernetes.io/component=migrate'
  wait_job "$APP-migrate" 300

  echo "==> 3/3 app (web, and worker + beat + flower when present)"
  apply -l "app.kubernetes.io/component in ($app_tier)"
  for r in $(kc get deployment -o name -l "app.kubernetes.io/component in ($app_tier)"); do
    kc rollout status "$r" --timeout=300s
  done
  echo "deployed $APP:$tag to $CTX (namespace $NAMESPACE). Reach it: scripts/k8s.sh forward"
}

case "${1:-}" in
  up) up ;;
  deploy) deploy ;;
  forward) need kubectl; echo "http://localhost:${2:-8080}/healthz"; kc port-forward "svc/$APP" "${2:-8080}:80" ;;
  flower)
    need kubectl
    kc get service "$APP-flower" >/dev/null 2>&1 || { echo "k8s: no Flower in this cluster (it comes with --framework django; deploy first)" >&2; exit 1; }
    echo "http://localhost:${2:-5555}/   (user: local, password: local-only; deploy/k8s/components/flower-local)"
    kc port-forward "svc/$APP-flower" "${2:-5555}:5555" ;;
  status) need kubectl; kc get pods,jobs,svc -o wide; kc get events --sort-by=.lastTimestamp | tail -15 ;;
  render) need kubectl; kubectl kustomize "deploy/k8s/overlays/${2:-local}" ;;
  down) need k3d; k3d cluster delete "$CLUSTER" ;;
  *) sed -n '2,16p' "$0"; exit 2 ;;
esac
