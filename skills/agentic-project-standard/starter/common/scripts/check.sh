#!/usr/bin/env bash
# The single quality gate: git hooks, agents and CI all run this. See scripts/_check_lib.sh for usage.
# No language stack was scaffolded, so only the shared steps exist. Add yours as step_<name> functions
# (format, lint, types, arch, test) and list them in run_steps.
. "$(dirname "$0")/_check_lib.sh"

step_format()   { return 0; }
step_lint()     { return 0; }
step_security() { scripts/security.sh; }
step_iac()      { scripts/container.sh lint; }   # Dockerfile, compose and Kubernetes misconfigurations (trivy)
step_image()    { scripts/container.sh scan; }   # build the image; fail on fixable HIGH/CRITICAL CVEs (trivy)

run_steps format lint security iac image -- "$@"
