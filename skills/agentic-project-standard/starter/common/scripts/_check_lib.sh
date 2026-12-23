# Sourced by scripts/check.sh. Runs named steps in order and reports which failed.
#   scripts/check.sh                 all steps (what CI and pre-push run)
#   scripts/check.sh format lint     only those steps
#   scripts/check.sh --list          list step names
#   CHECK_SKIP="image" scripts/check.sh   all steps except those (the pre-push hook skips the slow image build)
set -uo pipefail
cd "$(dirname "${BASH_SOURCE[1]}")/.."
export PATH="$PWD/.tools/bin:$PATH"
# CI containers often run as a different user than the checkout owner; git then refuses to read the repo.
[ -n "${CI:-}" ] && git config --global --add safe.directory "$PWD" 2>/dev/null || true

run_steps() { # run_steps <all steps...> -- <requested steps...>
  local all=() want=() seen_sep=false failed=()
  for a in "$@"; do
    if [ "$a" = "--" ]; then seen_sep=true; elif $seen_sep; then want+=("$a"); else all+=("$a"); fi
  done
  if [ "${want[0]:-}" = "--list" ]; then printf '%s\n' "${all[@]}"; exit 0; fi
  [ "${#want[@]}" -eq 0 ] && want=("${all[@]}")
  for s in "${want[@]}"; do
    if ! declare -F "step_$s" >/dev/null; then echo "check: unknown step '$s' (steps: ${all[*]})" >&2; exit 2; fi
    case " ${CHECK_SKIP:-} " in *" $s "*) echo "==> $s (skipped: CHECK_SKIP)"; continue ;; esac
    echo "==> $s"
    if ! "step_$s"; then failed+=("$s"); [ "${CHECK_KEEP_GOING:-0}" = 1 ] || break; fi
  done
  if [ "${#failed[@]}" -gt 0 ]; then echo "CHECK FAILED: ${failed[*]}" >&2; exit 1; fi
  echo "CHECK PASSED: ${want[*]}"
}
