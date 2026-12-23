#!/usr/bin/env bash
# Create a new module (bounded context) that already passes the architecture tests.
#   scripts/new-module.sh <name> [--domain]     name: lowercase letters, digits, underscores
# --domain also creates a domain layer, for modules with real business rules.
set -euo pipefail
cd "$(dirname "$0")/.."
name="${1:-}"; domain=false; [ "${2:-}" = "--domain" ] && domain=true
[[ "$name" =~ ^[a-z][a-z0-9_]*$ ]] || { echo "usage: scripts/new-module.sh <name> [--domain]   (lowercase, digits, _)" >&2; exit 2; }
case "$name" in shared_kernel|shared_platform) echo "new-module: $name is reserved" >&2; exit 2 ;; esac
dir="app/modules/$name"
[ -e "$dir" ] || [ -e "$dir.rb" ] && { echo "new-module: $dir already exists" >&2; exit 1; }
mod=$(printf '%s' "$name" | awk -F_ '{ for (i = 1; i <= NF; i++) printf "%s%s", toupper(substr($i, 1, 1)), substr($i, 2) }')
mkdir -p "$dir/application" "$dir/infrastructure/repositories" "test/modules/$name/unit" "test/modules/$name/integration"
cat > "$dir.rb" <<RUBY
# frozen_string_literal: true

# Public API of the $name module. Other modules name only what this file defines.
module $mod
end
RUBY
cat > "$dir/application/service.rb" <<RUBY
# frozen_string_literal: true

module $mod
  module Application
    # The $name module's use cases. Adapters (HTTP, jobs) call these; they never touch storage.
    class Service
    end
  end
end
RUBY
touch "$dir/infrastructure/repositories/.keep" "test/modules/$name/unit/.keep" "test/modules/$name/integration/.keep"
if $domain; then mkdir -p "$dir/domain/model"; touch "$dir/domain/model/.keep"; fi   # business rules: no Rails, no Active Record
echo "Created $dir. Next: add it to the module list in AGENTS.md, write the first use case, run scripts/check.sh."
