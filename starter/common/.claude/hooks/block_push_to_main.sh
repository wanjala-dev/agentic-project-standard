#!/usr/bin/env bash
# PreToolUse(Bash): refuse anything that would update main/master on a remote:
#   explicit refspecs (main, 'main', HEAD:main, +main, refs/heads/main, :main), --all, --mirror,
#   a bare push from a checkout on main/master, `git -c k=v push`, and `gh api` writes to refs/heads/main.
# Fails closed if the input can't be parsed. Verify by piping a payload:
#   echo '{"tool_input":{"command":"git push origin main"},"cwd":"."}' | .claude/hooks/block_push_to_main.sh
set -uo pipefail
. "$(dirname "$0")/_lib.sh"

cmd=$(json_field .tool_input.command)
cwd=$(json_field .cwd)
[ -z "$cmd" ] && exit 0

# Normalise: drop quotes and backslashes so 'main' / "main" / ma\in look like main.
norm=$(printf '%s' "$cmd" | tr -d "\"'\\\\")
why="Land changes on main through a pull request from a feature branch."

# gh api writes to the default branch ref.
if printf '%s' "$norm" | grep -Eq '(^|[;&|[:space:](])gh[[:space:]]+api[[:space:]].*refs/heads/(main|master)' \
   && printf '%s' "$norm" | grep -Eq '(-X|--method)[[:space:]=]*(PATCH|PUT|POST|DELETE)'; then
  block "this gh api call writes to main/master." "$why"
fi

# Any git invocation that reaches `push`, allowing global options in between (-C dir, -c k=v, --git-dir=…).
push_re='(^|[;&|[:space:](])git([[:space:]]+(-[Cc][[:space:]]+[^[:space:]]+|--[a-z-]+(=[^[:space:]]+)?|-[a-zA-Z]+))*[[:space:]]+push([[:space:]]|$)'
printf '%s' "$norm" | grep -Eq "$push_re" || exit 0

# Look only at the text after `push` in each push command.
args=$(printf '%s' "$norm" | grep -Eo 'push([[:space:]][^;&|]*)?' | sed 's/^push//')

if printf '%s' "$args" | grep -Eq '(^|[[:space:]])--(all|mirror)([[:space:]]|$)'; then
  block "git push --all / --mirror would update main/master too." "$why"
fi
if printf '%s' "$args" | grep -Eq '(^|[[:space:]:+/])(main|master)([[:space:]]|$)'; then
  block "this git push targets main/master." "$why"
fi

# No explicit branch: check what branch a bare push would run from.
dir="${cwd:-.}"
c_dir=$(printf '%s' "$norm" | sed -nE 's/.*git[[:space:]]+-C[[:space:]]+([^[:space:]]+).*push.*/\1/p')
[ -n "$c_dir" ] && dir="$c_dir"
has_ref=$(printf '%s' "$args" | awk '{n=0; for (i=1;i<=NF;i++) if ($i !~ /^-/) n++; print (n>=2)}')
if [ "$has_ref" != 1 ]; then
  branch=$(git -C "$dir" rev-parse --abbrev-ref HEAD 2>/dev/null || true)
  case "$branch" in
    main|master) block "this checkout is on '$branch'; a bare push would update it." "$why" ;;
  esac
fi
exit 0
