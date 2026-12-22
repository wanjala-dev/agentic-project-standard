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

# hook_get command|file|cwd|tool: read a field in whichever shape the calling agent uses.
#   Claude Code, Codex, Cursor, Gemini: .tool_input.{command,file_path}, .cwd, .tool_name
#   Copilot (camelCase events):         .toolArgs (object or JSON string), .cwd, .toolName
#   Cursor beforeShellExecution:        .command, .cwd
hook_get() {
  local jq_args='(.toolArgs | if type == "string" then (fromjson? // {}) elif type == "object" then . else {} end) as $a | '
  local expr
  case "$1" in
    command) expr='.tool_input.command // $a.command // .command // empty' ;;
    file)    expr='.tool_input.file_path // .tool_input.notebook_path // .tool_input.path // $a.file_path // $a.path // .file_path // empty' ;;
    cwd)     expr='.cwd // (.workspace_roots // [])[0] // empty' ;;
    tool)    expr='.tool_name // .toolName // empty' ;;
    *) return 1 ;;
  esac
  if [ "$_parser" = jq ]; then
    printf '%s' "$hook_input" | jq -r "$jq_args($expr) | if type == \"string\" then . else empty end" 2>/dev/null
  elif [ "$_parser" = python3 ]; then
    printf '%s' "$hook_input" | python3 -c '
import json, sys
d = json.load(sys.stdin)
a = d.get("toolArgs")
if isinstance(a, str):
    try: a = json.loads(a)
    except ValueError: a = {}
if not isinstance(a, dict): a = {}
ti = d.get("tool_input") if isinstance(d.get("tool_input"), dict) else {}
roots = d.get("workspace_roots") or []
want = {
  "command": [ti.get("command"), a.get("command"), d.get("command")],
  "file": [ti.get("file_path"), ti.get("notebook_path"), ti.get("path"), a.get("file_path"), a.get("path"), d.get("file_path")],
  "cwd": [d.get("cwd"), roots[0] if roots else None],
  "tool": [d.get("tool_name"), d.get("toolName")],
}[sys.argv[1]]
print(next((v for v in want if isinstance(v, str) and v), ""))
' "$1" 2>/dev/null
  fi
}
