#!/usr/bin/env bash
# PostToolUse(Write|Edit|MultiEdit): format + lint the file just written. Lint errors that the
# autofixer can't fix are fed back to the agent (exit 2). Missing tools are skipped silently.
set -uo pipefail
HOOK_FAIL_OPEN=1
. "$(dirname "$0")/_lib.sh"
f=$(hook_get file)
[ -n "$f" ] && [ -f "$f" ] || exit 0
root="${CLAUDE_PROJECT_DIR:-$(git -C "$(dirname "$f")" rev-parse --show-toplevel 2>/dev/null || pwd)}"

case "$f" in
  *.py)
    # Prefer the project's pinned ruff (.venv) over whatever is on PATH.
    if [ -x "$root/.venv/bin/ruff" ]; then ruff="$root/.venv/bin/ruff"
    elif command -v ruff >/dev/null 2>&1; then ruff=ruff
    else exit 0; fi
    # Fix first, then format, so removed lines don't leave formatting debris.
    out=$("$ruff" check --fix --quiet "$f" 2>&1); rc=$?
    "$ruff" format --quiet "$f" >/dev/null 2>&1
    if [ $rc -ne 0 ]; then
      echo "ruff found issues it could not auto-fix in $f:" >&2
      echo "$out" | tail -40 >&2
      exit 2
    fi
    ;;
  *.go)
    command -v gofmt >/dev/null 2>&1 && gofmt -w "$f" 2>/dev/null
    ;;
  *.rs)
    command -v rustfmt >/dev/null 2>&1 && rustfmt --edition 2024 "$f" 2>/dev/null
    ;;
  *.tf|*.tofu|*.tfvars|*.tftest.hcl)
    if [ -x "$root/.tools/bin/tofu" ]; then "$root/.tools/bin/tofu" fmt "$f" >/dev/null 2>&1
    elif command -v tofu >/dev/null 2>&1; then tofu fmt "$f" >/dev/null 2>&1; fi
    ;;
  *.ts|*.tsx|*.js|*.jsx|*.mjs|*.cjs|*.json|*.css|*.scss|*.md|*.yml|*.yaml)
    if [ -x "$root/node_modules/.bin/prettier" ]; then
      "$root/node_modules/.bin/prettier" --write --log-level warn "$f" >/dev/null 2>&1 || true
    fi
    case "$f" in
      *.ts|*.tsx|*.js|*.jsx)
        if [ -x "$root/node_modules/.bin/eslint" ]; then
          if ! out=$("$root/node_modules/.bin/eslint" --fix "$f" 2>&1); then
            echo "eslint issues in $f:" >&2; echo "$out" | tail -40 >&2; exit 2
          fi
        fi ;;
    esac
    ;;
esac
exit 0
