#!/usr/bin/env bash
# The single quality gate: git hooks, agents and CI all run this. See scripts/_check_lib.sh for usage.
. "$(dirname "$0")/_check_lib.sh"
COVERAGE_FLOOR="${COVERAGE_FLOOR:-80}"

step_install()  { go mod download; }
step_format()   { local out; out=$(gofmt -l .); [ -z "$out" ] || { echo "gofmt needed:"; echo "$out"; return 1; }; }
step_lint()     { go mod tidy -diff && go vet ./... && golangci-lint run ./...; }
step_arch()     { [ -d internal/architecture ] || return 0; go test ./internal/architecture/...; }
step_test() {
  # Race detector on; coverage is measured over the bounded contexts (internal/modules), not main or tooling.
  go test -race -coverprofile=cover.out -coverpkg=./internal/modules/... ./... || return 1
  if [ "$(wc -l < cover.out)" -le 1 ]; then echo "    no module code yet: coverage floor not applied"; return 0; fi
  local total; total=$(go tool cover -func=cover.out | awk '/^total:/ {gsub("%","",$3); print $3}')
  echo "    coverage (internal/modules): ${total}% (floor ${COVERAGE_FLOOR}%)"
  awk -v t="$total" -v f="$COVERAGE_FLOOR" 'BEGIN { exit (t + 0 >= f + 0) ? 0 : 1 }' || { echo "coverage below floor"; return 1; }
}
step_vulns()    { govulncheck ./...; }          # Go's official scanner: reports only vulnerabilities your code can reach
step_security() { scripts/security.sh; }
step_iac()      { scripts/container.sh lint; }   # Dockerfile, compose and Kubernetes misconfigurations (trivy)
step_image()    { scripts/container.sh scan; }   # build the image; fail on fixable HIGH/CRITICAL CVEs (trivy)

run_steps install format lint arch test vulns security iac image -- "$@"
