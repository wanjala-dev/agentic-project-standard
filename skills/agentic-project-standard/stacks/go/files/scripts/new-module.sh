#!/usr/bin/env bash
# Create a new module (bounded context) that already passes the architecture tests.
#   scripts/new-module.sh <name> [--domain]     name: lowercase letters, digits, underscores
# --domain also creates a domain layer, for modules with real business rules.
set -euo pipefail
cd "$(dirname "$0")/.."
name="${1:-}"; domain=false; [ "${2:-}" = "--domain" ] && domain=true
[[ "$name" =~ ^[a-z][a-z0-9_]*$ ]] || { echo "usage: scripts/new-module.sh <name> [--domain]   (lowercase, digits, _)" >&2; exit 2; }
[[ "$name" =~ _ ]] && { echo "new-module: Go package names don't use underscores" >&2; exit 2; }
dir="internal/modules/$name"
[ -e "$dir" ] && { echo "new-module: $dir already exists" >&2; exit 1; }
mkdir -p "$dir/application" "$dir/infrastructure"
printf '// Package %s is the public API of the %s module: other modules import only this package.\npackage %s\n' "$name" "$name" "$name" > "$dir/$name.go"
printf '// Package application holds the %s module'"'"'s use cases and the ports (interfaces) they need.\npackage application\n' "$name" > "$dir/application/doc.go"
printf '// Package infrastructure holds adapters that implement the %s module'"'"'s ports.\npackage infrastructure\n' "$name" > "$dir/infrastructure/doc.go"
if $domain; then mkdir -p "$dir/domain"; printf '// Package domain holds the %s module'"'"'s business rules. It imports only the standard library and the shared kernel.\npackage domain\n' "$name" > "$dir/domain/doc.go"; fi
echo "Created $dir. Next: add it to the module list in AGENTS.md, write the first use case, run scripts/check.sh."
