#!/usr/bin/env bash
# The single quality gate: git hooks, agents and CI all run this. See scripts/_check_lib.sh for usage.
# Encore: the root package holds the tooling; each service under services/ is its own package.
. "$(dirname "$0")/_check_lib.sh"
export DISABLE_ENCORE_TELEMETRY=1   # Encore's CLI reports usage by default; the standard opts out
COVERAGE_FLOOR="${COVERAGE_FLOOR:-80}"
services() { for d in services/*/; do [ -f "$d/encore.service.json" ] && echo "${d%/}"; done; }

step_install() {
  npm ci --ignore-scripts --no-audit --no-fund --loglevel=error || return 1
  local s; for s in $(services); do (cd "$s" && npm ci --no-audit --no-fund --loglevel=error) || return 1; done
}
step_format()   { npm run -s format; }
step_lint()     { npm run -s lint; }
step_types()    { npm run -s typecheck; }
step_arch() {
  [ -d tests/architecture ] || return 0
  local s; for s in $(services); do
    echo "    $s"; ARCH_MODULES_DIR="$s/src/modules" npx vitest run tests/architecture --silent || return 1
  done
}
step_test() {
  # Each service's tests run against fresh, isolated local infrastructure (Postgres included). Encore
  # runs Postgres natively, which refuses to start as root: run the gate as a normal user.
  local out=.encore/test-report
  rm -rf "$out"; encore test --coverage --report-dir "$out" || return 1
  [ -s "$out/coverage.lcov" ] || { echo "    no coverage report: floor not applied"; return 0; }
  awk -F: -v floor="$COVERAGE_FLOOR" '
    /^SF:/ { skip = ($2 ~ /node_modules|\.test\.ts$|__tests__/) }
    /^LF:/ && !skip { lf += $2 } /^LH:/ && !skip { lh += $2 }
    END { pct = lf ? 100 * lh / lf : 100; printf "    coverage: %.1f%% of %d lines (floor %d%%)\n", pct, lf, floor; exit !(pct >= floor) }
  ' "$out/coverage.lcov"
}
step_smoke()    { encore check < encore.check.txt; }   # boots the app and calls it through the public gateway
step_security() { scripts/security.sh; }
step_iac()      { scripts/container.sh lint; }   # Dockerfiles and Kubernetes misconfigurations (trivy)
step_image()    { scripts/container.sh scan; }   # build the images; fail on fixable HIGH/CRITICAL CVEs (trivy)

run_steps install format lint types arch test smoke security iac image -- "$@"
