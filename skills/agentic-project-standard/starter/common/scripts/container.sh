#!/usr/bin/env bash
# Container image: build it, scan it, and scan the infrastructure config around it.
# Tools: docker, plus trivy (Apache-2.0) and kubectl (for `kubectl kustomize`) from
# scripts/install-tools.sh trivy kubectl.
#
#   scripts/container.sh build    build the image from ./Dockerfile (tag: $IMAGE, default __K8S_NAME__:dev)
#   scripts/container.sh scan     build, then fail on HIGH/CRITICAL vulnerabilities that have a fix
#   scripts/container.sh lint     misconfiguration scan of the Dockerfile and every rendered Kustomize
#                                 overlay under deploy/k8s/overlays (offline after the first run)
#
# Without a Dockerfile, build and scan have nothing to do and say so. Without docker, `scan` fails in
# CI and is skipped (loudly) on a laptop: CI is the place it must run.
# Exceptions: .trivyignore (one ID per line, with a comment giving the reason and an expiry date).
set -euo pipefail
cd "$(dirname "$0")/.."
export PATH="$PWD/.tools/bin:$PATH"
IMAGE="${IMAGE:-__K8S_NAME__:dev}"
SEVERITY="${TRIVY_SEVERITY:-HIGH,CRITICAL}"
need() { command -v "$1" >/dev/null 2>&1 || { echo "container: '$1' not found. Run scripts/install-tools.sh ${2:-$1}" >&2; exit 2; }; }

docker_ready() {
  if command -v docker >/dev/null 2>&1 && docker info >/dev/null 2>&1; then return 0; fi
  if [ -n "${CI:-}" ]; then echo "container: docker is required in CI and is not available" >&2; exit 2; fi
  echo "    SKIPPED: docker is not running here. CI runs this step; run it locally with docker up." >&2
  return 1
}

build() {
  [ -f Dockerfile ] || { echo "    no Dockerfile: nothing to build"; return 0; }
  docker_ready || return 0
  docker build --pull -t "$IMAGE" .
}

scan() {
  [ -f Dockerfile ] || { echo "    no Dockerfile: no image to scan"; return 0; }
  docker_ready || return 0
  need trivy
  docker build --pull -q -t "$IMAGE" . >/dev/null
  trivy image --quiet --exit-code 1 --severity "$SEVERITY" --ignore-unfixed "$IMAGE"
}

lint() {
  local targets=()
  [ -f Dockerfile ] && targets+=(Dockerfile)
  RENDERED=$(mktemp -d); trap 'rm -rf "$RENDERED"' EXIT
  local tmp="$RENDERED"
  if [ -d deploy/k8s/overlays ]; then
    need kubectl
    for o in deploy/k8s/overlays/*/; do
      o=$(basename "$o")
      kubectl kustomize "deploy/k8s/overlays/$o" > "$tmp/$o.yaml" || { echo "container: deploy/k8s/overlays/$o does not render" >&2; return 1; }
      echo "    rendered overlay: $o"
    done
    targets+=("$tmp")
  fi
  [ "${#targets[@]}" -gt 0 ] || { echo "    no Dockerfile or Kubernetes overlays to check"; return 0; }
  need trivy
  local t rc=0
  for t in "${targets[@]}"; do
    trivy config --quiet --exit-code 1 --severity "$SEVERITY" "$t" || rc=1
  done
  return "$rc"
}

case "${1:-}" in
  build) build ;;
  scan) scan ;;
  lint) lint ;;
  *) sed -n '2,13p' "$0"; exit 2 ;;
esac
