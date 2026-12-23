#!/usr/bin/env bash
# The single quality gate: git hooks, agents and CI all run this. See scripts/_check_lib.sh for usage.
. "$(dirname "$0")/_check_lib.sh"

step_install()  { uv sync --locked --quiet; }
step_format()   { uv run --locked ruff format --check .; }
step_lint()     { uv run --locked ruff check .; }
step_types()    { uv run --locked mypy; }
step_arch()     { [ -d tests/architecture ] || return 0; uv run --locked pytest tests/architecture -q -p no:randomly; }
step_requirements() { scripts/requirements.sh --check; }   # requirements/*.txt generated from uv.lock
step_test()     { uv run --locked pytest -q --cov --cov-report=term-missing:skip-covered; }   # floor: [tool.coverage.report] fail_under
# A model change without its migration fails here, not at deploy (django RULES.md §11).
step_migrations() { DJANGO_SETTINGS_MODULE=config.settings.local uv run --locked python manage.py makemigrations --check --dry-run; }
# Django's own production checklist (HTTPS, HSTS, cookies, secret strength) against production settings,
# with throwaway values for the settings that must come from the environment.
step_deploycheck() {
  DJANGO_SETTINGS_MODULE=config.settings.prod DJANGO_ALLOWED_HOSTS=check.invalid \
    DATABASE_URL=postgresql://check@check.invalid/check \
    DJANGO_SECRET_KEY="$(uv run --locked python -c 'import secrets; print(secrets.token_urlsafe(50))')" \
    uv run --locked python manage.py check --deploy --fail-level WARNING
}
step_security() { scripts/security.sh; }
step_iac()      { scripts/container.sh lint; }   # Dockerfile, compose and Kubernetes misconfigurations (trivy)
step_image()    { scripts/container.sh scan; }   # build the image; fail on fixable HIGH/CRITICAL CVEs (trivy)

run_steps install requirements format lint types arch test migrations deploycheck security iac image -- "$@"
