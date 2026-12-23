#!/usr/bin/env bash
# Create a new module (bounded context) that already passes the architecture tests.
#   scripts/new-module.sh <name> [--domain] [--persistence]     name: lowercase letters, digits, underscores
# --domain       also creates a domain layer, for modules with real business rules.
# --persistence  (Django) also creates the module's ORM app, infrastructure/persistence/<name>/
#                (models.py, migrations/), which settings install automatically.
set -euo pipefail
cd "$(dirname "$0")/.."
name="${1:-}"; domain=false; persistence=false
for a in "${@:2}"; do case "$a" in --domain) domain=true ;; --persistence) persistence=true ;; *) echo "new-module: unknown option $a" >&2; exit 2 ;; esac; done
[[ "$name" =~ ^[a-z][a-z0-9_]*$ ]] || { echo "usage: scripts/new-module.sh <name> [--domain] [--persistence]   (lowercase, digits, _)" >&2; exit 2; }
if $persistence; then
  [ -f manage.py ] && [ -d infrastructure/persistence ] || { echo "new-module: --persistence needs a Django project (--framework django)" >&2; exit 2; }
  [ -e "infrastructure/persistence/$name" ] && { echo "new-module: infrastructure/persistence/$name already exists" >&2; exit 1; }
fi
dir="components/$name"
[ -e "$dir" ] && { echo "new-module: $dir already exists" >&2; exit 1; }
mkdir -p "$dir/application/use_cases" "$dir/application/ports" "$dir/application/providers" "$dir/infrastructure" "$dir/tests/unit"
doc() { printf '"""%s"""\n' "$2" > "$1"; }
doc "$dir/__init__.py" "The $name module. Other modules may import only $name.application (service, commands, queries, events)."
doc "$dir/application/__init__.py" "Public API of the $name module."
doc "$dir/application/service.py" "The $name module's front door: other modules and adapters call functions defined here."
doc "$dir/application/commands.py" "Input types for operations that change state."
doc "$dir/application/queries.py" "Input and result types for reads."
doc "$dir/application/events.py" "Integration events this module publishes for other modules."
doc "$dir/application/use_cases/__init__.py" "One file per use case."
doc "$dir/application/ports/__init__.py" "Interfaces this module needs from the outside world (repositories, gateways)."
doc "$dir/application/providers/__init__.py" "Composition root: the only place in application/ that may import infrastructure."
doc "$dir/infrastructure/__init__.py" "Adapters that implement the ports (database, external services)."
if $domain; then mkdir -p "$dir/domain"; doc "$dir/domain/__init__.py" "Business rules: entities, value objects, policies. No framework, ORM or IO imports."; fi
cat > "$dir/tests/unit/test_${name}_module.py" <<PY
"""Unit tests for the $name module: test through the use cases, with fakes for the ports."""

from components.$name.application import service


def test_public_api_is_importable() -> None:
    assert service.__doc__
PY
if $persistence; then
  app="infrastructure/persistence/$name"; cls="$(printf '%s' "$name" | awk -F_ '{for (i = 1; i <= NF; i++) printf "%s", toupper(substr($i, 1, 1)) substr($i, 2)}')Config"
  mkdir -p "$app/migrations"
  doc "$app/__init__.py" "The $name module's ORM models (Django app label $name). Only components/$name/infrastructure/ imports them."
  : > "$app/migrations/__init__.py"
  cat > "$app/apps.py" <<PY
from django.apps import AppConfig


class $cls(AppConfig):
    default_auto_field = "django.db.models.BigAutoField"
    name = "infrastructure.persistence.$name"
    label = "$name"
PY
  cat > "$app/models.py" <<PY
"""The $name module's tables. Map rows to domain entities in components/$name/infrastructure/; reference
other modules' models by string ("<module>.<Model>"), never by import. Then: python manage.py makemigrations $name"""
PY
  echo "Created $app (installed automatically). Add models, then: uv run python manage.py makemigrations $name"
fi
echo "Created $dir. Next: add it to the module list in AGENTS.md, write the first use case, run scripts/check.sh."
