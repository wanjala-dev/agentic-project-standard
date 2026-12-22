#!/usr/bin/env bash
# Create a new module (bounded context) that already passes the architecture tests.
#   scripts/new-module.sh <name> [--domain]     name: lowercase letters, digits, underscores
# --domain also creates a domain layer, for modules with real business rules.
set -euo pipefail
cd "$(dirname "$0")/.."
name="${1:-}"; domain=false; [ "${2:-}" = "--domain" ] && domain=true
[[ "$name" =~ ^[a-z][a-z0-9_]*$ ]] || { echo "usage: scripts/new-module.sh <name> [--domain]   (lowercase, digits, _)" >&2; exit 2; }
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
echo "Created $dir. Next: add it to the module list in AGENTS.md, write the first use case, run scripts/check.sh."
