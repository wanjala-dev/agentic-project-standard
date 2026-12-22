#!/usr/bin/env bash
# PreToolUse(Write|Edit|MultiEdit): refuse agent writes to secrets, keys and .git/ internals.
#   echo '{"tool_input":{"file_path":"/x/.env"}}' | .claude/hooks/block_sensitive_writes.sh
set -uo pipefail
input=$(cat)
file_path=$(printf '%s' "$input" | jq -r '.tool_input.file_path // empty')
[ -z "$file_path" ] && exit 0
base=$(basename "$file_path")

block() {
  echo "BLOCKED: $1" >&2
  echo "If this is intentional, edit the file yourself or adjust .claude/hooks/block_sensitive_writes.sh." >&2
  exit 2
}

case "$file_path" in
  */.git/*|.git/*) block "writes into .git/ are not allowed ($file_path)." ;;
esac
case "$base" in
  .env.example|.env.sample|.env.template) exit 0 ;;
  .env|.env.*|*.pem|*.key|*.p12|*.pfx|id_rsa*|id_ed25519*|credentials.json|*.keystore|.npmrc|.pypirc)
    block "$base looks like a secret or credential file." ;;
esac
exit 0
