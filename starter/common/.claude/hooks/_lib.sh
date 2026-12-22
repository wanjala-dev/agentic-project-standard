# Shared helpers for the hooks. Sourced, not executed.
# Guard hooks fail CLOSED: if the input can't be parsed, they block (exit 2) rather than allow.
# Convenience hooks (format, stop) set HOOK_FAIL_OPEN=1 before sourcing: they just do nothing.

# Guard hooks also fail closed if a tool they depend on is missing (a missing grep must not mean "allow").
if [ "${HOOK_FAIL_OPEN:-0}" != 1 ]; then
  for _tool in grep sed tr awk git basename dirname; do
    command -v "$_tool" >/dev/null 2>&1 || { echo "BLOCKED: hook needs '$_tool', which isn't installed. Failing closed." >&2; exit 2; }
  done
fi

hook_input=$(cat)

# Validate the input once, here in the main shell: an `exit` inside $(json_field …) would only
# leave the subshell, so a parse failure there could otherwise turn into "allow".
if command -v jq >/dev/null 2>&1; then
  _parser=jq
  printf '%s' "$hook_input" | jq -e . >/dev/null 2>&1 || _parser=""
elif command -v python3 >/dev/null 2>&1; then
  _parser=python3
  printf '%s' "$hook_input" | python3 -c 'import json,sys; json.load(sys.stdin)' >/dev/null 2>&1 || _parser=""
else
  _parser=""
fi
if [ -z "$_parser" ] && [ "${HOOK_FAIL_OPEN:-0}" != 1 ]; then
  echo "BLOCKED: hook input isn't valid JSON or no parser (jq/python3) is installed. Failing closed." >&2
  exit 2
fi

# json_field <jq-path>: read a string field from the hook input with jq, or python3 as a fallback.
json_field() {
  local path="$1"
  if command -v jq >/dev/null 2>&1; then
    printf '%s' "$hook_input" | jq -r "$path // empty" 2>/dev/null && return 0
  fi
  if command -v python3 >/dev/null 2>&1; then
    printf '%s' "$hook_input" | python3 -c '
import json, sys
data = json.load(sys.stdin)
for key in sys.argv[1].lstrip(".").split("."):
    data = data.get(key) if isinstance(data, dict) else None
print("" if data is None else data if isinstance(data, str) else json.dumps(data))
' "$path" 2>/dev/null && return 0
  fi
  [ "${HOOK_FAIL_OPEN:-0}" = 1 ] && { echo ""; return 0; }
  echo "BLOCKED: hook can't parse its input (install jq or python3). Failing closed." >&2
  exit 2
}

block() {
  echo "BLOCKED: $1" >&2
  [ -n "${2:-}" ] && echo "$2" >&2
  exit 2
}
