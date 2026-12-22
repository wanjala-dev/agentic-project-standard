#!/usr/bin/env bash
# The single quality gate: git hooks, agents and CI all run this. See scripts/_check_lib.sh for usage.
. "$(dirname "$0")/_check_lib.sh"

step_install()  { npm ci --ignore-scripts --no-audit --no-fund --loglevel=error; }
step_format()   { npm run -s format; }
step_lint()     { npm run -s lint; }
step_types()    { npm run -s typecheck; }
step_arch()     { [ -d tests/architecture ] || return 0; npm run -s test:arch && npm run -s depcruise; }
step_deadcode() { npm run -s knip; }
step_test()     { npm run -s test:coverage; }   # floor: coverage.thresholds in vitest.config.ts
step_security() { scripts/security.sh; }
step_iac()      { scripts/container.sh lint; }   # Dockerfile, compose and Kubernetes misconfigurations (trivy)
step_image()    { scripts/container.sh scan; }   # build the image; fail on fixable HIGH/CRITICAL CVEs (trivy)

run_steps install format lint types arch deadcode test security iac image -- "$@"
