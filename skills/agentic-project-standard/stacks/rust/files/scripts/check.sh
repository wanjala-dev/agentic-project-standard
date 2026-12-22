#!/usr/bin/env bash
# The single quality gate: git hooks, agents and CI all run this. See scripts/_check_lib.sh for usage.
. "$(dirname "$0")/_check_lib.sh"
COVERAGE_FLOOR="${COVERAGE_FLOOR:-80}"

step_format()   { cargo fmt --all --check; }
step_lint()     { cargo clippy --workspace --all-targets --locked -- -D warnings; }
step_arch()     { [ -d crates/architecture ] || return 0; cargo test -q -p architecture --locked; }
step_test() {
  # The coverage floor applies to module crates (everything except app, architecture, shared_kernel), and
  # needs cargo-llvm-cov (scripts/install-tools.sh cargo-llvm-cov). Otherwise tests run without a floor.
  local modules=() c
  for c in crates/*/; do
    c=$(basename "$c")
    case "$c" in app|architecture|shared_kernel|shared_platform) continue ;; esac
    # A crate with no functions yet has nothing to measure (and llvm-cov errors on it).
    grep -rqE '^[[:space:]]*(pub(\([a-z]+\))? )?(const )?(async )?fn ' "crates/$c/src" 2>/dev/null && modules+=(-p "$c")
  done
  if [ "${#modules[@]}" -gt 0 ] && cargo llvm-cov --version >/dev/null 2>&1; then
    cargo test --workspace --locked -q || return 1
    cargo llvm-cov --locked "${modules[@]}" --fail-under-lines "$COVERAGE_FLOOR" --ignore-filename-regex '(^|/)(tests|benches)/'
  else
    cargo test --workspace --locked || return 1
    [ "${#modules[@]}" -eq 0 ] && echo "    no module code yet: coverage floor not applied" \
      || echo "    cargo-llvm-cov not installed: coverage floor not applied"
  fi
}
step_deny()     { cargo deny check; }           # advisories (RustSec), licenses, bans, sources: see deny.toml
step_security() { scripts/security.sh; }
step_iac()      { scripts/container.sh lint; }   # Dockerfile, compose and Kubernetes misconfigurations (trivy)
step_image()    { scripts/container.sh scan; }   # build the image; fail on fixable HIGH/CRITICAL CVEs (trivy)

run_steps format lint arch test deny security iac image -- "$@"
