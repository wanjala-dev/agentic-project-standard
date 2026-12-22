#!/usr/bin/env bash
# PreToolUse(Write|Edit|MultiEdit|NotebookEdit|Bash): refuse agent writes to secrets, keys and .git/,
# including shell writes (>, >>, tee, cp, mv, sed -i, dd of=, install, truncate, ln).
# Fails closed if the input can't be parsed. Verify:
#   echo '{"tool_input":{"file_path":"/x/.env"}}' | .claude/hooks/block_sensitive_writes.sh
#   echo '{"tool_input":{"command":"echo K=v >> .env"}}' | .claude/hooks/block_sensitive_writes.sh
set -uo pipefail
. "$(dirname "$0")/_lib.sh"

why="If this is intentional, do it yourself, or adjust .claude/hooks/block_sensitive_writes.sh."
secret_re='(^|/)(\.env(\.[A-Za-z0-9_.-]+)?|[^/[:space:]]+\.(pem|key|p12|pfx|keystore)|id_(rsa|ed25519|ecdsa)[^/[:space:]]*|credentials\.json|\.npmrc|\.pypirc)$'
example_re='(^|/)\.env\.(example|sample|template)$'

is_secret_path() {
  local p="$1"
  printf '%s' "$p" | grep -Eq "$example_re" && return 1
  printf '%s' "$p" | grep -Eq '(^|/)\.git/' && return 0
  printf '%s' "$p" | grep -Eq "$secret_re"
}

file_path=$(hook_get file)
if [ -n "$file_path" ]; then
  is_secret_path "$file_path" && block "$(basename "$file_path") is a secret, key or VCS-internal file." "$why"
  exit 0
fi

cmd=$(hook_get command)
[ -z "$cmd" ] && exit 0

# Codex sends file edits as a patch in the command field: check every file the patch touches.
if [ "$(hook_get tool)" = "apply_patch" ] || printf '%s' "$cmd" | grep -q '^\*\*\* Begin Patch'; then
  while IFS= read -r path; do
    is_secret_path "$path" && block "this patch writes to $(basename "$path") (a secret, key or VCS-internal file)." "$why"
  done < <(printf '%s\n' "$cmd" | sed -nE 's/^\*\*\* (Add File|Update File|Delete File|Move to): (.*)$/\2/p')
  exit 0
fi

norm=$(printf '%s' "$cmd" | tr -d "\"'")
# Only commands that write: redirections or write-type programs.
printf '%s' "$norm" | grep -Eq '(>|(^|[[:space:];&|])(tee|cp|mv|install|truncate|ln|dd)([[:space:]]|$)|sed[[:space:]]+(-[a-zA-Z]*i|--in-place)|of=)' || exit 0
for tok in $(printf '%s' "$norm" | tr '<>|;&=' '      '); do
  is_secret_path "$tok" && block "this shell command writes to $(basename "$tok") (a secret, key or VCS-internal file)." "$why"
done
exit 0
