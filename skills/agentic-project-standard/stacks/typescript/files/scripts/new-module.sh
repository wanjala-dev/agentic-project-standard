#!/usr/bin/env bash
# Create a new module (bounded context) that already passes the architecture tests.
#   scripts/new-module.sh <name> [--domain]     name: lowercase letters, digits, underscores
# --domain also creates a domain layer, for modules with real business rules.
set -euo pipefail
cd "$(dirname "$0")/.."
name="${1:-}"; domain=false; [ "${2:-}" = "--domain" ] && domain=true
[[ "$name" =~ ^[a-z][a-z0-9_]*$ ]] || { echo "usage: scripts/new-module.sh <name> [--domain]   (lowercase, digits, _)" >&2; exit 2; }
dir="src/modules/$name"
[ -e "$dir" ] && { echo "new-module: $dir already exists" >&2; exit 1; }
pascal=$(printf '%s' "$name" | awk -F_ '{ for (i = 1; i <= NF; i++) printf "%s%s", toupper(substr($i, 1, 1)), substr($i, 2) }')
mkdir -p "$dir/application" "$dir/infrastructure"
cat > "$dir/index.ts" <<TS
/**
 * Public API of the $name module. Other modules import only from this file.
 */
export type * from './application/service.js';
TS
cat > "$dir/application/service.ts" <<TS
import type { Brand } from '../../shared_kernel/index.js';

/** Identifier for a $name record. A branded type, so it can't be swapped with another module's IDs. */
export type ${pascal}Id = Brand<string, '${pascal}Id'>;
TS
touch "$dir/infrastructure/.gitkeep"   # adapters that implement this module's ports go here
if $domain; then mkdir -p "$dir/domain"; touch "$dir/domain/.gitkeep"; fi   # business rules: no framework or IO imports
if [ -f index.html ]; then mkdir -p "$dir/presentation"; touch "$dir/presentation/.gitkeep"; fi   # a frontend: components and hooks, which call application/ only
echo "Created $dir. Next: add it to the module list in AGENTS.md, write the first use case, run scripts/check.sh."
