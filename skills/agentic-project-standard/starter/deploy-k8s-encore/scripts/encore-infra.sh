#!/usr/bin/env bash
# Encore infra configs for self-hosting: deploy/k8s/overlays/<env>/encore-infra.json, one per environment.
# Each is what Encore derives from the code (services, gateways, routes, service auth) merged with what the
# environment decides, in deploy/encore/<env>.json (database host, user and password env var, the hosts
# the gateway answers on, and the CORS policy).
# Committed so a PR shows exactly which routes it makes public; the gate fails when one is stale.
#
#   scripts/encore-infra.sh           regenerate (after changing gateways, routes, databases or an env file)
#   scripts/encore-infra.sh --check   fail if a committed config doesn't match the code (part of `image`)
#
# Needs the build metadata from `scripts/container.sh build` (.encore/build/meta); builds it when missing.
set -euo pipefail
cd "$(dirname "$0")/.."
export PATH="$PWD/.tools/bin:$PATH" DISABLE_ENCORE_TELEMETRY=1
check=false; [ "${1:-}" = "--check" ] && check=true
meta=.encore/build/meta
[ -f "$meta/build_info" ] || scripts/container.sh build >/dev/null
tmp=$(mktemp -d); trap 'rm -rf "$tmp"' EXIT
rc=0
for env_file in deploy/encore/*.json; do
  env=$(basename "$env_file" .json)
  out="deploy/k8s/overlays/$env/encore-infra.json"
  [ -d "$(dirname "$out")" ] || { echo "encore-infra: no overlay for $env_file" >&2; exit 1; }
  encore build infracfg "$meta" --env-type production --env "$env" -o "$tmp/$env.base.json" >"$tmp/log" 2>&1 \
    || { cat "$tmp/log" >&2; exit 1; }
  # Deep merge (objects recursively; arrays, such as origins and sql_servers, replaced by the env file).
  jq -S -s '.[0] * .[1]' "$tmp/$env.base.json" "$env_file" > "$tmp/$env.json"
  # A gateway's origins are the hosts it answers on: the first is its URL; "*" after it makes it the
  # catch-all, so probes and port-forwards reach it by any Host. Without one, other hosts get 421.
  if jq -e '[.gateways[]? | (.origins // []) | (length == 0 or .[0] == "*")] | any' "$tmp/$env.json" >/dev/null; then
    echo "encore-infra: each gateway in $env needs origins, its own URL first (\"*\" only after it); see $env_file" >&2; rc=1
  fi
  # CORS is its own policy. Encore allows any origin without credentials unless told otherwise: list them.
  if ! jq -e '.cors | (.allow_origins_with_credentials | type == "array") and (.allow_origins_without_credentials | type == "array")' "$tmp/$env.json" >/dev/null 2>&1; then
    echo "encore-infra: $env has no explicit CORS policy; set cors.allow_origins_with(out)_credentials in $env_file" >&2; rc=1
  elif jq -e '[.cors.allow_origins_with_credentials[], .cors.allow_origins_without_credentials[]] | any(. == "*")' "$tmp/$env.json" >/dev/null; then
    echo "encore-infra: $env allows any origin (\"*\") in its CORS policy; list your frontends in $env_file" >&2; rc=1
  fi
  if $check; then
    cmp -s "$tmp/$env.json" "$out" || { echo "encore-infra: $out is out of date; run scripts/encore-infra.sh" >&2; rc=1; }
  else
    cp "$tmp/$env.json" "$out"; echo "wrote $out"
  fi
done
exit "$rc"
