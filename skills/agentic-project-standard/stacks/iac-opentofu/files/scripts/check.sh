#!/usr/bin/env bash
# The single quality gate for this OpenTofu repo: git hooks, agents and CI all run it. Keyless: nothing
# here reads cloud credentials or talks to AWS. See scripts/_check_lib.sh for usage.
#   format    tofu fmt -check, every file
#   validate  tofu init -backend=false + tofu validate in every root and module
#   test      tofu test in every module that has tests (mocked providers)
#   policy    trivy config: its AWS checks + this repo's Rego (policy/), plus account-ID and module-path rules
#   lockfile  every root's .terraform.lock.hcl has the provider hashes for every platform below
#   security  gitleaks + osv-scanner (scripts/security.sh)
. "$(dirname "$0")/_check_lib.sh"

# Platforms the lock files must cover: the CI runners and the laptops that run tofu.
LOCK_PLATFORMS="${LOCK_PLATFORMS:-linux_amd64 linux_arm64 darwin_arm64 darwin_amd64}"
SEVERITY="${TRIVY_SEVERITY:-HIGH,CRITICAL}"
export TF_IN_AUTOMATION=1 TF_INPUT=0
export TF_PLUGIN_CACHE_DIR="$PWD/.tools/tofu-plugin-cache"   # download each provider once, not per directory
export TRIVY_DISABLE_TELEMETRY=true                           # trivy sends anonymous usage data unless told not to
unset OTEL_TRACES_EXPORTER                                    # OpenTofu has no telemetry; its opt-in tracing stays off
mkdir -p "$TF_PLUGIN_CACHE_DIR"

need() { command -v "$1" >/dev/null 2>&1 || { echo "check: '$1' not found. Run scripts/install-tools.sh" >&2; return 1; }; }
roots()   { for d in live/*/ bootstrap/; do [ -d "$d" ] && ls "$d"*.tf >/dev/null 2>&1 && echo "${d%/}"; done; }
modules() { for d in modules/*/; do [ -d "$d" ] && ls "$d"*.tf >/dev/null 2>&1 && echo "${d%/}"; done; }
# The OpenTofu files git sees (tracked + untracked, minus .gitignore'd paths like .terraform/).
tf_files() { git ls-files --cached --others --exclude-standard -- '*.tf' '*.tofu' '*.tfvars' '*.tftest.hcl' | while IFS= read -r f; do [ -f "$f" ] && echo "$f"; done; }

init_dir() { # roots use their committed lock file as is; modules get a throwaway one (gitignored)
  local d="$1" lock=()
  [ -f "$d/.terraform.lock.hcl" ] && case "$d" in modules/*) ;; *) lock=(-lockfile=readonly) ;; esac
  tofu -chdir="$d" init -backend=false -input=false -no-color ${lock[@]+"${lock[@]}"} >"$d/.terraform/init.log" 2>&1 \
    || { cat "$d/.terraform/init.log"; echo "check: tofu init failed in $d" >&2; return 1; }
}

step_format() {
  need tofu || return 1
  tofu fmt -check -recursive -diff -no-color . || { echo "check: run 'tofu fmt -recursive' to fix the formatting above" >&2; return 1; }
}

step_validate() {
  need tofu || return 1
  local d rc=0
  for d in $(roots) $(modules); do
    mkdir -p "$d/.terraform"
    init_dir "$d" || { rc=1; continue; }
    tofu -chdir="$d" validate -no-color >/dev/null || { tofu -chdir="$d" validate -no-color; rc=1; continue; }
    echo "    valid: $d"
  done
  return $rc
}

step_test() {
  need tofu || return 1
  local d rc=0 n=0
  for d in $(modules); do
    [ -d "$d/tests" ] || { echo "    no tests: $d (add tests/*.tftest.hcl with mock_provider)"; continue; }
    mkdir -p "$d/.terraform"
    init_dir "$d" || { rc=1; continue; }
    tofu -chdir="$d" test -no-color || rc=1
    n=$((n + 1))
  done
  [ "$n" -gt 0 ] || echo "    no module tests yet"
  return $rc
}

step_policy() {
  need trivy || return 1
  local rc=0 out
  # trivy's built-in AWS checks (public buckets, missing public access blocks, unencrypted storage,
  # open ingress, IAM wildcards, ...) plus this repo's own Rego in policy/. --skip-check-update: the
  # checks bundled with the pinned trivy, so a result never changes without a version bump.
  # --timeout: trivy 0.77 loops on a module that calls itself. tofu init rejects that first, but with
  # CHECK_KEEP_GOING the policy step still runs, so bound it instead of hanging the gate.
  trivy config --quiet --skip-check-update --timeout 3m --exit-code 1 --severity "$SEVERITY" \
    --config-check policy --check-namespaces user --raw-config-scanners terraform \
    --skip-dirs '**/.terraform' --skip-dirs .tools . || rc=1

  # A literal 12-digit account ID belongs only in an env.tf (live/<env>/env.tf, bootstrap/env.tf).
  out=$(tf_files | grep -vE '^(live/[^/]+|bootstrap)/env\.tf$' | xargs grep -nE '(^|[^0-9])[0-9]{12}([^0-9]|$)' /dev/null 2>/dev/null || true)
  if [ -n "$out" ]; then
    echo "$out" | sed 's/^/    /'
    echo "check: literal AWS account ID outside env.tf; use local.account_id (set in env.tf) or data.aws_caller_identity" >&2; rc=1
  fi
  # A module reads only its own files: no ../ out of modules/<name>/ (file(), templatefile(), sources).
  out=$(tf_files | grep -E '^modules/[^/]+/' | grep -v '\.tftest\.hcl$' | xargs grep -nE '\.\./' /dev/null 2>/dev/null || true)
  if [ -n "$out" ]; then
    echo "$out" | sed 's/^/    /'
    echo "check: a module reaches outside its own directory; pass the value in as a variable instead" >&2; rc=1
  fi
  return $rc
}

# The registry publishes each provider package's h1: hash per platform; every lock must hold the ones
# for LOCK_PLATFORMS, or `tofu init` on that platform rewrites the lock (or fails with -lockfile=readonly).
# To fix: tofu -chdir=<root> providers lock $(printf -- '-platform=%s ' $LOCK_PLATFORMS)
step_lockfile() {
  local d lock rc=0 addr ver host ns typ json plat h
  for d in $(roots); do
    lock="$d/.terraform.lock.hcl"
    [ -f "$lock" ] || { echo "check: $lock is missing (run: tofu -chdir=$d init, then commit it)" >&2; rc=1; continue; }
    git ls-files --error-unmatch "$lock" >/dev/null 2>&1 || { echo "check: $lock is not committed" >&2; rc=1; }
    while read -r addr ver; do
      host=${addr%%/*}; ns=$(echo "$addr" | cut -d/ -f2); typ=$(echo "$addr" | cut -d/ -f3)
      json=$(curl -fsSL --retry 3 "https://$host/v1/providers/$ns/$typ/$ver/download/linux/amd64") \
        || { echo "check: can't reach $host to read the hashes of $addr $ver" >&2; rc=1; continue; }
      for plat in $LOCK_PLATFORMS; do
        h=$(printf '%s' "$json" | python3 -c 'import json,sys; p=json.load(sys.stdin).get("packages",{}).get(sys.argv[1],{}); print(next((x for x in p.get("hashes",[]) if x.startswith("h1:")),""))' "$plat")
        if [ -z "$h" ]; then echo "check: $host publishes no $plat package for $addr $ver" >&2; rc=1
        elif ! grep -qF "\"$h\"" "$lock"; then echo "check: $lock has no hash for $addr $ver on $plat" >&2; rc=1; fi
      done
    done < <(awk '/^provider "/ { gsub(/"/, "", $2); a = $2 } /^[[:space:]]*version[[:space:]]*=/ && a { gsub(/"/, "", $3); print a, $3; a = "" }' "$lock")
    [ $rc -eq 0 ] && echo "    $lock covers: $LOCK_PLATFORMS"
  done
  local stray; stray=$(git ls-files 'modules/**/.terraform.lock.hcl' 'modules/*/.terraform.lock.hcl' | head -3)
  [ -z "$stray" ] || { echo "check: modules don't commit lock files (the root's lock decides): $stray" >&2; rc=1; }
  if [ $rc -ne 0 ]; then echo "    fix: tofu -chdir=<root> providers lock $(printf -- '-platform=%s ' $LOCK_PLATFORMS)" >&2; fi
  return $rc
}

step_security() { scripts/security.sh; }

run_steps format validate test policy lockfile security -- "$@"
