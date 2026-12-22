#!/usr/bin/env bash
# Self-test for the standard: scaffold a throwaway project, prove the architecture tests catch
# each planted violation (and pass when clean), and pipe real payloads through every hook.
#   selftest/run.sh            (needs: git, jq, uv)
set -uo pipefail
here="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
tmp="$(mktemp -d)"; trap 'rm -rf "$tmp"' EXIT
fails=0
ok()   { printf '  ok    %s\n' "$1"; }
bad()  { printf '  FAIL  %s\n' "$1"; fails=$((fails + 1)); }
expect_exit() { # name expected actual
  if [ "$2" = "$3" ]; then ok "$1"; else bad "$1 (expected exit $2, got $3)"; fi
}

p="$tmp/demo"
echo "== scaffold"
"$here/scaffold.sh" "$p" python demo >/dev/null || { bad "scaffold"; exit 1; }
cd "$p" || exit 1
git config user.email selftest@example.invalid; git config user.name selftest
uv lock -q >/dev/null 2>&1 && uv sync -q --locked >/dev/null 2>&1 && ok "uv lock + sync --locked" || bad "uv lock/sync"
rerun=$("$here/scaffold.sh" "$p" python demo | grep -c 'copied:  0 files'); expect_exit "re-scaffold is non-destructive" 1 "$rerun"

echo "== clean repo passes"
uv run -q pytest -q -p no:cacheprovider >/dev/null 2>&1; expect_exit "pytest (all)" 0 $?
uv run -q ruff check -q . >/dev/null 2>&1; expect_exit "ruff check" 0 $?
uv run -q ruff format --check -q . >/dev/null 2>&1; expect_exit "ruff format" 0 $?

echo "== planted violations are caught"
C=components
mkdir -p $C/billing/{domain/model,application/use_cases,application/providers,infrastructure} $C/identity/{application,domain} $C/shipping/application
touch $C/{billing,identity,shipping}/__init__.py
echo 'from components.identity.application.service import S' > $C/billing/application/use_cases/public_ok.py
echo 'from components.billing.infrastructure import repo' > $C/billing/application/providers/wire_ok.py
uv run -q pytest tests/architecture -q -p no:cacheprovider >/dev/null 2>&1; expect_exit "legit modules (public API, provider wiring, no domain/) pass" 0 $?
plant() { # name file content test_file
  echo "$3" > "$2"
  uv run -q pytest "tests/architecture/$4" -q -p no:cacheprovider >/dev/null 2>&1; expect_exit "$1" 1 $?
  rm -f "$2"
}
plant "domain imports a framework"         $C/billing/domain/model/x.py      'import requests'                                                   test_domain_is_framework_free.py
plant "domain relative-imports application" $C/billing/domain/model/x.py     'from ...application import service'                                test_domain_is_framework_free.py
plant "application imports infrastructure" $C/billing/application/use_cases/x.py 'from components.billing.infrastructure import repo'            test_application_is_framework_free.py
plant "private import of another module"   $C/shipping/application/x.py      'from components.identity.domain.user import User'                  test_modules_talk_through_public_api.py
plant "module import cycle"                $C/identity/application/x.py      'from components.billing.application import service'                test_no_module_cycles.py
plant "shared kernel imports a module"     $C/shared_kernel/x.py             'import components.billing'                                         test_shared_kernel_is_innermost.py
mkdir -p $C/billing/tests/unit
plant "unit test uses the DB"              $C/billing/tests/unit/test_x.py   'pytestmark = __import__("pytest").mark.django_db'                  test_unit_tests_are_db_free.py
mkdir -p $C/billing/utils; uv run -q pytest tests/architecture/test_context_layout.py -q -p no:cacheprovider >/dev/null 2>&1; expect_exit "unknown module folder" 1 $?; rmdir $C/billing/utils

echo "== hooks"
H=.claude/hooks
git add -A >/dev/null && git commit -qm init && git checkout -qb feat/x
hook() { printf '%s' "$2" | CLAUDE_PROJECT_DIR="$p" "$H/$1" >/dev/null 2>&1; echo $?; }
push() { hook block_push_to_main.sh "{\"tool_input\":{\"command\":\"$1\"},\"cwd\":\"$p\"}"; }
expect_exit "push origin main blocked"        2 "$(push 'git push origin main')"
expect_exit "push HEAD:main blocked"          2 "$(push 'git push origin HEAD:main')"
expect_exit "force push +master blocked"      2 "$(push 'git push --force origin +master')"
expect_exit "push feature branch allowed"     0 "$(push 'git push -u origin feat/x')"
expect_exit "push feat/maintenance allowed"   0 "$(push 'git push -u origin feat/maintenance')"
expect_exit "non-git command allowed"         0 "$(push 'echo hello')"
git checkout -q main
expect_exit "bare push from main blocked"     2 "$(push 'git push')"
git checkout -q feat/x
write() { hook block_sensitive_writes.sh "{\"tool_input\":{\"file_path\":\"$1\"}}"; }
expect_exit ".env blocked"                    2 "$(write /x/.env)"
expect_exit ".env.production blocked"         2 "$(write /x/.env.production)"
expect_exit ".env.example allowed"            0 "$(write /x/.env.example)"
expect_exit ".git/ blocked"                   2 "$(write /x/.git/config)"
expect_exit "key.pem blocked"                 2 "$(write /x/key.pem)"
expect_exit "source file allowed"             0 "$(write /x/app.py)"
printf 'import os\nx=1\n' > fmt.py
expect_exit "format hook autofixes"           0 "$(hook format_on_edit.sh "{\"tool_input\":{\"file_path\":\"$p/fmt.py\"}}")"
[ "$(cat fmt.py)" = "x = 1" ] && ok "format hook output is clean" || bad "format hook output: $(tr '\n' '|' < fmt.py)"
printf 'def f():\n    try:\n        pass\n    except Exception:\n        pass\n' > fmt.py
expect_exit "format hook reports blind except" 2 "$(hook format_on_edit.sh "{\"tool_input\":{\"file_path\":\"$p/fmt.py\"}}")"
rm fmt.py
echo 'import requests' > $C/billing/domain/model/x.py
expect_exit "stop hook blocks on violation"   2 "$(hook arch_tests_on_stop.sh '{"stop_hook_active":false}')"
expect_exit "stop hook doesn't loop"          0 "$(hook arch_tests_on_stop.sh '{"stop_hook_active":true}')"
touch .claude/.stop-tests-disabled
expect_exit "stop hook kill-switch"           0 "$(hook arch_tests_on_stop.sh '{"stop_hook_active":false}')"
rm .claude/.stop-tests-disabled $C/billing/domain/model/x.py
expect_exit "stop hook passes when clean"     0 "$(hook arch_tests_on_stop.sh '{"stop_hook_active":false}')"

echo
if [ "$fails" -eq 0 ]; then echo "SELFTEST PASSED"; else echo "SELFTEST FAILED: $fails check(s)"; exit 1; fi
