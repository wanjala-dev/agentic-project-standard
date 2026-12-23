#!/usr/bin/env bash
# The single quality gate: git hooks, agents and CI all run this. See scripts/_check_lib.sh for usage.
. "$(dirname "$0")/_check_lib.sh"

step_install()  { uv sync --locked --quiet && uv run --locked python scripts/swagger_ui.py; }   # + Swagger UI's files, verified
step_format()   { uv run --locked ruff format --check .; }
step_lint()     { uv run --locked ruff check .; }
step_types()    { uv run --locked mypy; }
step_arch()     { [ -d tests/architecture ] || return 0; uv run --locked pytest tests/architecture -q -p no:randomly; }
step_requirements() { scripts/requirements.sh --check; }   # requirements/*.txt generated from uv.lock
step_test()     { uv run --locked pytest -q --cov --cov-report=term-missing:skip-covered; }   # floor: [tool.coverage.report] fail_under
step_security() { scripts/security.sh; }
step_iac()      { scripts/container.sh lint; }   # Dockerfile, compose and Kubernetes misconfigurations (trivy)
step_image()    { scripts/container.sh scan; }   # build the image; fail on fixable HIGH/CRITICAL CVEs (trivy)

run_steps install requirements format lint types arch test security iac image -- "$@"
