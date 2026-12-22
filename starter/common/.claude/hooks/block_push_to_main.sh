#!/usr/bin/env bash
# PreToolUse(Bash): refuse any `git push` that targets main/master, force-pushes them, or runs
# from a checkout that is on main/master. Exit 2 = block (stderr is shown to the agent).
# Verify it by piping a payload:
#   echo '{"tool_input":{"command":"git push origin main"},"cwd":"."}' | .claude/hooks/block_push_to_main.sh
set -uo pipefail
input=$(cat)
cmd=$(printf '%s' "$input" | jq -r '.tool_input.command // empty')
cwd=$(printf '%s' "$input" | jq -r '.cwd // empty')
[ -z "$cmd" ] && exit 0

# Only care about commands that contain a git push (optionally `git -C <dir> push`).
printf '%s' "$cmd" | grep -Eq '(^|[;&|[:space:](])git([[:space:]]+-C[[:space:]]+[^[:space:]]+)?[[:space:]]+push([[:space:]]|$)' || exit 0

block() { echo "BLOCKED: $1" >&2; echo "Land changes on main through a PR from a feature branch." >&2; exit 2; }

# Explicit refspec naming main/master (origin main, HEAD:main, :main, +main, refs/heads/main).
if printf '%s' "$cmd" | grep -Eq 'push([^;&|]*)[[:space:]:+/](main|master)([[:space:];&|]|$)'; then
  block "this git push targets main/master."
fi

# No explicit branch: check what branch the push would run from.
dir="${cwd:-.}"
c_dir=$(printf '%s' "$cmd" | sed -nE 's/.*git[[:space:]]+-C[[:space:]]+([^[:space:]]+)[[:space:]]+push.*/\1/p')
[ -n "$c_dir" ] && dir="$c_dir"
branch=$(git -C "$dir" rev-parse --abbrev-ref HEAD 2>/dev/null || true)
case "$branch" in
  main|master) block "this checkout is on '$branch'; a bare push would update it." ;;
esac
exit 0
