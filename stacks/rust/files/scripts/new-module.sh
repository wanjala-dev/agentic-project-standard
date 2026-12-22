#!/usr/bin/env bash
# Create a new module (bounded context) that already passes the architecture tests.
#   scripts/new-module.sh <name> [--domain]     name: lowercase letters, digits, underscores
# --domain also creates a domain layer, for modules with real business rules.
set -euo pipefail
cd "$(dirname "$0")/.."
name="${1:-}"; domain=false; [ "${2:-}" = "--domain" ] && domain=true
[[ "$name" =~ ^[a-z][a-z0-9_]*$ ]] || { echo "usage: scripts/new-module.sh <name> [--domain]   (lowercase, digits, _)" >&2; exit 2; }
dir="crates/$name"
[ -e "$dir" ] && { echo "new-module: $dir already exists" >&2; exit 1; }
mkdir -p "$dir/src/application" "$dir/src/infrastructure"
cat > "$dir/Cargo.toml" <<TOML
[package]
name = "$name"
description = "The $name module."
version.workspace = true
edition.workspace = true
rust-version.workspace = true
publish.workspace = true

[dependencies]
shared_kernel = { path = "../shared_kernel" }

[lints]
workspace = true
TOML
{
  printf '//! The %s module. Its public API is the `application` module; everything else is private.\n\npub mod application;\n' "$name"
  $domain && printf 'pub(crate) mod domain;\n'
  printf 'pub(crate) mod infrastructure;\n'
} > "$dir/src/lib.rs"
printf '//! Use cases and the ports (traits) they need. This is what other crates may use.\n' > "$dir/src/application/mod.rs"
printf '//! Adapters that implement the ports.\n' > "$dir/src/infrastructure/mod.rs"
if $domain; then mkdir -p "$dir/src/domain"; printf '//! Business rules. Uses only std and the shared kernel.\n' > "$dir/src/domain/mod.rs"; fi
command -v cargo >/dev/null 2>&1 && cargo update --workspace --quiet 2>/dev/null || true   # add the crate to Cargo.lock
echo "Created $dir. Next: add it to the module list in AGENTS.md, write the first use case, run scripts/check.sh."
