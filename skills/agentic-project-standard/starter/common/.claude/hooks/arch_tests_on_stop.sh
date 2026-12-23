#!/usr/bin/env bash
# Stop: when source files changed, run the architecture tests and feed failures back (exit 2)
# so the agent fixes boundary violations before handing back.
# Command: first line of .claude/arch-tests.cmd if present, else pytest on tests/architecture/.
# Kill-switch for messy WIP: touch .claude/.stop-tests-disabled (rm to re-enable).
set -uo pipefail
HOOK_FAIL_OPEN=1
. "$(dirname "$0")/_lib.sh"
# Don't loop: if we already blocked once this stop, let it through.
[ "$(json_field .stop_hook_active)" = "true" ] && exit 0

root="${CLAUDE_PROJECT_DIR:-$(git rev-parse --show-toplevel 2>/dev/null)}"
[ -n "$root" ] && cd "$root" || exit 0
[ -f .claude/.stop-tests-disabled ] && exit 0

changed=$(git status --porcelain --untracked-files=all 2>/dev/null | grep -E '\.(py|ts|tsx|js|jsx|go|rs|tf|tofu|tfvars|hcl|rego)"?$' || true)
[ -z "$changed" ] && exit 0

if [ -f .claude/arch-tests.cmd ]; then
  cmd=$(head -n1 .claude/arch-tests.cmd)
elif [ -d tests/architecture ]; then
  if [ -f uv.lock ] && command -v uv >/dev/null 2>&1; then cmd="uv run --locked pytest tests/architecture -q -p no:randomly"
  elif [ -x .venv/bin/python ]; then cmd=".venv/bin/python -m pytest tests/architecture -q -p no:randomly"
  else cmd="python3 -m pytest tests/architecture -q -p no:randomly"; fi
else
  exit 0
fi

if ! out=$(bash -c "$cmd" 2>&1); then
  echo "Architecture tests failed after your changes. Fix the violations (never allowlist a new one):" >&2
  echo "$out" | tail -60 >&2
  exit 2
fi
exit 0
