#!/usr/bin/env bash
# Self-test for the standard. Scaffolds throwaway projects and proves that each claim holds:
# the gate passes on a clean scaffold, planted problems are caught, and the hooks block what they say.
#
#   selftest/run.sh [all|core|security|python|typescript|go|rust]    (default: all)
#
# core     = scaffold options + agent hooks (needs git, jq)
# security = pinned installer, secret scan, vulnerable-dependency scan, git commit hook (needs network)
# Each language section needs its toolchain (uv / node+npm / go >= 1.21 / cargo) and network.
# Missing toolchains are reported as SKIPPED, never as passed; CI runs every section.
set -uo pipefail
here="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
tmp="$(mktemp -d)"; trap 'rm -rf "$tmp"' EXIT
fails=0; skips=0
ok()   { printf '  ok    %s\n' "$1"; }
bad()  { printf '  FAIL  %s\n' "$1"; fails=$((fails + 1)); }
skip() { printf '  SKIP  %s\n' "$1"; skips=$((skips + 1)); }
info() { printf '  info  %s\n' "$1"; }
expect_exit() { if [ "$2" = "$3" ]; then ok "$1"; else bad "$1 (expected exit $2, got $3)"; fi; }
quiet() { "$@" >"$tmp/last.log" 2>&1; }
show_log() { sed 's/^/        /' "$tmp/last.log" | tail -25; }
scaffold() { "$here/scaffold.sh" "$@" >"$tmp/scaffold.log" 2>&1 || { bad "scaffold $*"; cat "$tmp/scaffold.log"; return 1; }; }
gitinit() { git config user.email selftest@example.invalid; git config user.name selftest; }
commit_all() { git add -A >/dev/null && git commit -qm "${1:-init}" --no-verify; }
# A fake but realistically shaped AWS key pair, assembled at runtime so no scanner flags this file.
fake_secret() { printf 'aws_access_key_id = AKIA%s\naws_secret_access_key = wJalrXUtnFEMI/K7MDENG/bPxRfiCY%s\n' "Z7QK2M4N9P1X8R5T" "ZQ8mN2pL4v"; }

# plant <description> <file> <content> <check command...>: write file, expect the check to FAIL, remove file
plant() {
  local desc="$1" file="$2" content="$3"; shift 3
  mkdir -p "$(dirname "$file")"; printf '%s\n' "$content" > "$file"
  if quiet "$@"; then bad "$desc (not caught)"; else ok "$desc"; fi
  rm -f "$file"
}
gate_clean() { # run the full gate on a clean scaffold
  if CHECK_KEEP_GOING=1 quiet scripts/check.sh; then ok "scripts/check.sh passes on a clean scaffold ($(grep -o 'CHECK PASSED.*' "$tmp/last.log"))"
  else bad "scripts/check.sh on a clean scaffold"; show_log; fi
}

# ------------------------------------------------------------------------------------------
section_core() {
  echo "== core: scaffold options"
  local p="$tmp/core"
  scaffold "$p/legacy" python legacy && [ -f "$p/legacy/pyproject.toml" ] && ok "legacy form (<dir> python <name>)"
  scaffold --lang none --name plain "$p/plain" && [ ! -f "$p/plain/pyproject.toml" ] && [ -x "$p/plain/scripts/check.sh" ] && ok "--lang none gives the common kit with a check script"
  scaffold --lang python --profile prototype "$p/proto" && [ ! -d "$p/proto/tests/architecture" ] \
    && [ "$(jq '.hooks | has("Stop")' "$p/proto/.claude/settings.json")" = false ] \
    && ok "prototype profile drops architecture tests and the Stop hook"
  grep -q "Profile: prototype" "$p/proto/AGENTS.md" && ok "profile recorded in AGENTS.md" || bad "profile not recorded in AGENTS.md"
  scaffold --lang python --addons django,celery,postgres "$p/addons"
  for f in .claude/rules/django.md .claude/rules/celery.md .claude/rules/postgres.md .claude/rules/python.md \
           components/shared_platform/celery_config.py tests/architecture/test_migrations_are_safe.py scripts/check.sh; do
    [ -f "$p/addons/$f" ] || bad "add-on file missing: $f"
  done; ok "python add-ons copy their rules and files"
  head -2 "$p/addons/.claude/rules/python.md" | grep -q '^paths:' && ok "stack rules are path-scoped" || bad "stack rules not path-scoped"
  grep -q "python + django, celery, postgres" "$p/addons/AGENTS.md" && ok "stack recorded in AGENTS.md" || bad "stack not recorded"
  [ ! -e "$p/addons/docs/domain/glossary.md" ] && ! grep -q 'ddd' "$p/addons/AGENTS.md" && ok "DDD docs are off by default for a service"
  [ ! -e "$p/addons/docs/architecture/architecture.md" ] && [ -f "$p/addons/docs/architecture/README.md" ] \
    && ! grep -q '__' "$p/addons/docs/architecture/README.md" && ok "a short architecture summary is copied, not the full docs"
  scaffold --lang go --profile product "$p/prod" && [ -f "$p/prod/docs/domain/glossary.md" ] && grep -q 'glossary' "$p/prod/AGENTS.md" && ok "product profile turns DDD docs on"
  [ "$(jq -r '.version + " " + .lang + " " + .profile' "$p/prod/.agentic-standard.json")" = "$(cat "$here/skills/agentic-project-standard/VERSION") go product" ] && ok "version stamp written" || bad "version stamp"
  for c in github gitlab buildkite none; do scaffold --lang typescript --ci $c "$p/ci-$c"; done
  [ -f "$p/ci-github/.github/workflows/pr-checks.yml" ] && [ -f "$p/ci-github/.github/dependabot.yml" ] && [ ! -e "$p/ci-github/renovate.json" ] \
    && [ -f "$p/ci-gitlab/.gitlab-ci.yml" ] && [ -f "$p/ci-gitlab/renovate.json" ] && [ ! -e "$p/ci-gitlab/.github/workflows" ] \
    && [ -f "$p/ci-buildkite/.buildkite/pipeline.yml" ] && [ -f "$p/ci-buildkite/renovate.json" ] \
    && [ ! -e "$p/ci-none/.github/workflows" ] && [ ! -e "$p/ci-none/renovate.json" ] && ok "--ci writes the right files for github, gitlab, buildkite, none" || bad "--ci file sets"
  grep -rq 'scripts/check.sh' "$p/ci-github/.github/workflows/pr-checks.yml" "$p/ci-gitlab/.gitlab-ci.yml" "$p/ci-buildkite/.buildkite/pipeline.yml" && ok "every pipeline calls scripts/check.sh"
  scaffold --lang python --ci gitlab --python 3.13 --line-length 100 --ai-attribution allowed "$p/prefs"
  grep -q 'python:3.13-bookworm' "$p/prefs/.gitlab-ci.yml" && grep -q '>=3.13' "$p/prefs/pyproject.toml" && grep -q 'line-length = 100' "$p/prefs/pyproject.toml" \
    && grep -q 'trailers on commits are fine' "$p/prefs/AGENTS.md" && ! grep -rq '__[A-Z_]*__' "$p/prefs/AGENTS.md" "$p/prefs/.gitlab-ci.yml" \
    && ok "preferences (--python, --line-length, --ai-attribution) are applied" || bad "preferences not applied"
  "$here/scaffold.sh" --lang rust --json --dry-run "$p/dry" > "$tmp/dry.json" 2>/dev/null
  [ "$(jq -r '.dry_run and (.copied | length > 10) and .lang == "rust"' "$tmp/dry.json")" = true ] && [ ! -e "$p/dry" ] && ok "--json --dry-run reports the plan and writes nothing" || bad "--json --dry-run"
  if "$here/scaffold.sh" --lang go --addons django "$p/bad" >/dev/null 2>&1; then bad "django with go accepted"; else ok "rejects django add-on for non-python"; fi
  if "$here/scaffold.sh" --lang cobol "$p/bad2" >/dev/null 2>&1; then bad "unknown lang accepted"; else ok "rejects unknown language"; fi
  printf '%s\n' "$p/ia" go "postgres" product gitlab ia-svc example.com/acme/ia | "$here/scaffold.sh" --interactive >/dev/null 2>&1
  grep -q "module example.com/acme/ia" "$p/ia/go.mod" 2>/dev/null && grep -q "Profile: product" "$p/ia/AGENTS.md" \
    && [ -f "$p/ia/.claude/rules/postgres.md" ] && [ -f "$p/ia/.gitlab-ci.yml" ] && ok "interactive answers drive the scaffold" || bad "interactive scaffold"
  local before; before=$(find "$p/addons" -type f | wc -l)
  scaffold --lang python --addons django,celery,postgres "$p/addons"
  [ "$(find "$p/addons" -type f | wc -l)" = "$before" ] && grep -q "copied:  0 files" "$tmp/scaffold.log" && ok "re-scaffold is non-destructive" || bad "re-scaffold changed files"

  echo "== core: agent hooks"
  p="$tmp/hooks"; scaffold --lang python "$p"; cd "$p" || return
  gitinit; commit_all; git checkout -qb feat/x
  local H=.claude/hooks
  hook() { printf '%s' "$2" | CLAUDE_PROJECT_DIR="$p" "$H/$1" >/dev/null 2>&1; echo $?; }
  cmdjson() { jq -n --arg c "$1" --arg d "$p" '{tool_input:{command:$c},cwd:$d}'; }
  push() { hook block_push_to_main.sh "$(cmdjson "$1")"; }
  local c
  for c in "git push origin main" "git push origin HEAD:main" "git push --force origin +master" "git push origin 'main'" 'git push origin "main"' \
           "git push --all origin" "git push --mirror origin" "git -c x=y push origin main" "git -C . push origin main" \
           "git push origin HEAD:refs/heads/main" "cd x && git push origin main" "gh api repos/o/r/git/refs/heads/main -X PATCH -f sha=abc"; do
    expect_exit "push guard blocks: $c" 2 "$(push "$c")"
  done
  for c in "git push -u origin feat/x" "git push origin feat/maintenance" "git push origin feat/main-menu" "git status" "gh api repos/o/r/git/refs/heads/main"; do
    expect_exit "push guard allows: $c" 0 "$(push "$c")"
  done
  git checkout -q main; expect_exit "push guard blocks a bare push from main" 2 "$(push 'git push')"; git checkout -q feat/x
  write() { hook block_sensitive_writes.sh "{\"tool_input\":{\"file_path\":\"$1\"}}"; }
  for c in /x/.env /x/.env.production /x/.git/config /x/key.pem /x/deploy/id_rsa; do expect_exit "secret guard blocks write: $c" 2 "$(write $c)"; done
  for c in /x/.env.example /x/app.py /x/environment.py; do expect_exit "secret guard allows write: $c" 0 "$(write $c)"; done
  shw() { hook block_sensitive_writes.sh "$(cmdjson "$1")"; }
  for c in 'echo K=v >> .env' 'printf x > config/.env.production' 'cp .env.example .env' 'tee -a secrets/server.key < x' "sed -i 's/a/b/' .env" 'echo x > .git/config'; do
    expect_exit "secret guard blocks shell write: $c" 2 "$(shw "$c")"
  done
  for c in 'cat .env.example' 'echo x > .env.example' 'echo hi > notes.txt' 'cp a.py b.py'; do expect_exit "secret guard allows: $c" 0 "$(shw "$c")"; done
  expect_exit "secret guard blocks a notebook edit of .env" 2 "$(hook block_sensitive_writes.sh '{"tool_input":{"notebook_path":"/x/.env"}}')"
  expect_exit "guards fail closed on malformed input" 2 "$(hook block_push_to_main.sh '{"tool_input":')"
  # Fail-closed without jq: a PATH with the basic tools but no jq (and then no python3 either).
  local nj="$tmp/nojq" t; mkdir -p "$nj"
  for t in bash cat grep sed tr awk git basename dirname python3; do ln -sf "$(command -v $t)" "$nj/$t"; done
  hook_nj() { printf '%s' "$2" | env PATH="$nj" CLAUDE_PROJECT_DIR="$p" "$H/$1" >/dev/null 2>&1; echo $?; }
  if [ "$(env PATH="$nj" bash -c 'command -v jq' 2>/dev/null)" = "" ]; then
    expect_exit "without jq, the python3 fallback still blocks a push to main" 2 "$(hook_nj block_push_to_main.sh "$(cmdjson 'git push origin main')")"
    expect_exit "without jq, the python3 fallback still allows a feature push" 0 "$(hook_nj block_push_to_main.sh "$(cmdjson 'git push origin feat/x')")"
    rm "$nj/python3"
    expect_exit "with no JSON parser at all, the push guard fails closed" 2 "$(hook_nj block_push_to_main.sh "$(cmdjson 'git push origin feat/x')")"
    expect_exit "with no JSON parser at all, the secret guard fails closed" 2 "$(hook_nj block_sensitive_writes.sh '{"tool_input":{"file_path":"/x/app.py"}}')"
    expect_exit "with no JSON parser, the convenience hooks fail open" 0 "$(hook_nj arch_tests_on_stop.sh '{"stop_hook_active":false}')"
    ln -sf "$(command -v python3)" "$nj/python3"; rm "$nj/grep"
    expect_exit "with a required tool missing, the push guard fails closed" 2 "$(hook_nj block_push_to_main.sh "$(cmdjson 'git push origin feat/x')")"
  else skip "fail-closed checks (couldn't build a PATH without jq)"; fi
  echo "== core: the same guards under other agents' payload shapes"
  local P=block_push_to_main.sh Wr=block_sensitive_writes.sh patch
  expect_exit "copilot (toolArgs as a JSON string): push to main blocked" 2 "$(hook $P "$(jq -n --arg d "$p" '{toolName:"bash",toolArgs:"{\"command\":\"git push origin main\"}",cwd:$d}')")"
  expect_exit "copilot (toolArgs as an object): push to main blocked"     2 "$(hook $P "$(jq -n --arg d "$p" '{toolName:"bash",toolArgs:{command:"git push origin main"},cwd:$d}')")"
  expect_exit "copilot: feature push allowed"                             0 "$(hook $P "$(jq -n --arg d "$p" '{toolName:"bash",toolArgs:{command:"git push origin feat/x"},cwd:$d}')")"
  expect_exit "copilot: edit of .env blocked"                             2 "$(hook $Wr '{"toolName":"edit","toolArgs":{"path":".env"}}')"
  expect_exit "cursor preToolUse: push --all blocked"                     2 "$(hook $P "$(jq -n --arg d "$p" '{tool_name:"Shell",tool_input:{command:"git push --all origin"},workspace_roots:[$d]}')")"
  expect_exit "cursor beforeShellExecution: push to main blocked"         2 "$(hook $P "$(jq -n --arg d "$p" '{command:"git push origin main",cwd:$d}')")"
  expect_exit "gemini run_shell_command: shell write to .env blocked"     2 "$(hook $Wr '{"tool_name":"run_shell_command","tool_input":{"command":"echo K=v > .env"}}')"
  expect_exit "gemini write_file: .env blocked"                           2 "$(hook $Wr '{"tool_name":"write_file","tool_input":{"file_path":"/x/.env"}}')"
  expect_exit "gemini replace: source file allowed"                       0 "$(hook $Wr '{"tool_name":"replace","tool_input":{"file_path":"/x/app.py"}}')"
  patch=$(printf '*** Begin Patch\n*** Update File: src/app.py\n@@\n-a\n+b\n*** Add File: config/.env.production\n+K=v\n*** End Patch')
  expect_exit "codex apply_patch touching .env.production blocked"        2 "$(hook $Wr "$(jq -n --arg c "$patch" '{tool_name:"apply_patch",tool_input:{command:$c}}')")"
  patch=$(printf '*** Begin Patch\n*** Update File: src/app.py\n@@\n-a\n+b\n*** End Patch')
  expect_exit "codex apply_patch on a source file allowed"                0 "$(hook $Wr "$(jq -n --arg c "$patch" '{tool_name:"apply_patch",tool_input:{command:$c}}')")"
  local cfg okc=true
  for cfg in .codex/hooks.json .cursor/hooks.json .github/hooks/agent-guards.json .gemini/settings.json; do
    jq -e . "$cfg" >/dev/null 2>&1 && grep -q 'block_push_to_main.sh' "$cfg" && grep -q 'block_sensitive_writes.sh' "$cfg" || { okc=false; bad "agent config $cfg"; }
  done; $okc && ok "hook configs for codex, cursor, copilot and gemini are valid JSON and call both guards"
  # Run each config's command string exactly as written (not the script directly), from the project
  # root, with that tool's environment and payload shape. A wrong path in a config fails here.
  wired() { # wired <label> <jq filter listing the commands> <config> <env assignment> <blocked payload> <allowed payload>
    local label="$1" filter="$2" cfg="$3" envv="$4" blocked="$5" allowed="$6" n=0 c rc
    while IFS= read -r c; do
      n=$((n + 1))
      case "$c" in *block_push_to_main*)
        rc=$(printf '%s' "$blocked" | env "$envv" sh -c "$c" >/dev/null 2>&1; echo $?); [ "$rc" = 2 ] || { bad "$label: '$c' did not block a push to main (exit $rc)"; return; }
        rc=$(printf '%s' "$allowed" | env "$envv" sh -c "$c" >/dev/null 2>&1; echo $?); [ "$rc" = 0 ] || { bad "$label: '$c' blocked a feature push (exit $rc)"; return; } ;;
      *block_sensitive_writes*)
        rc=$(printf '%s' "$blocked" | env "$envv" sh -c "$c" >/dev/null 2>&1; echo $?); [ "$rc" = 0 ] || [ "$rc" = 2 ] || { bad "$label: '$c' did not run (exit $rc)"; return; } ;;
      esac
    done < <(jq -r "$filter" "$cfg")
    [ "$n" -ge 2 ] && ok "$label: the configured commands run as written and block a push to main" || bad "$label: expected 2 commands in $cfg, found $n"
  }
  wired "codex config"   '.hooks.PreToolUse[].hooks[].command' .codex/hooks.json "X=1" \
    "$(jq -n --arg d "$p" '{tool_name:"Bash",tool_input:{command:"git push origin main"},cwd:$d}')" "$(jq -n --arg d "$p" '{tool_name:"Bash",tool_input:{command:"git push origin feat/x"},cwd:$d}')"
  wired "cursor config"  '.hooks.preToolUse[].command' .cursor/hooks.json "X=1" \
    "$(jq -n --arg d "$p" '{tool_name:"Shell",tool_input:{command:"git push origin main"},workspace_roots:[$d]}')" "$(jq -n --arg d "$p" '{tool_name:"Shell",tool_input:{command:"git push origin feat/x"},workspace_roots:[$d]}')"
  wired "copilot config" '.hooks.preToolUse[].bash' .github/hooks/agent-guards.json "X=1" \
    "$(jq -n --arg d "$p" '{toolName:"bash",toolArgs:{command:"git push origin main"},cwd:$d}')" "$(jq -n --arg d "$p" '{toolName:"bash",toolArgs:{command:"git push origin feat/x"},cwd:$d}')"
  wired "gemini config"  '.hooks.BeforeTool[].hooks[].command' .gemini/settings.json "GEMINI_PROJECT_DIR=$p" \
    "$(jq -n --arg d "$p" '{tool_name:"run_shell_command",tool_input:{command:"git push origin main"},cwd:$d}')" "$(jq -n --arg d "$p" '{tool_name:"run_shell_command",tool_input:{command:"git push origin feat/x"},cwd:$d}')"
  wired "claude config"  '.hooks.PreToolUse[].hooks[].command' .claude/settings.json "CLAUDE_PROJECT_DIR=$p" \
    "$(jq -n --arg d "$p" '{tool_name:"Bash",tool_input:{command:"git push origin main"},cwd:$d}')" "$(jq -n --arg d "$p" '{tool_name:"Bash",tool_input:{command:"git push origin feat/x"},cwd:$d}')"
  [ -f .claude/agents/reviewer.md ] && [ -f .claude/commands/review.md ] && [ -f .claude/commands/new-module.md ] && ok "reviewer subagent and /review, /new-module commands are present"
  scaffold --lang none --agents claude,codex "$tmp/core/agents" && [ -d "$tmp/core/agents/.codex" ] && [ ! -e "$tmp/core/agents/.cursor" ] && [ ! -e "$tmp/core/agents/.gemini" ] && ok "--agents limits which agent configs are written"

  echo "== core: worktree claims"
  local w1
  w1=$(scripts/wt.sh new invoices --paths "components/billing/**,docs/billing.md" 2>/dev/null) && [ "$(git -C "$w1" rev-parse --abbrev-ref HEAD)" = feat/invoices ] && ok "wt.sh new creates a worktree on feat/<name>" || bad "wt.sh new"
  scripts/wt.sh new refunds --paths "components/billing/application/**" >/dev/null 2>&1; expect_exit "an overlapping claim is refused" 3 $?
  scripts/wt.sh new search --paths "components/search/**" >/dev/null 2>&1; expect_exit "a non-overlapping claim is accepted" 0 $?
  [ "$( (cd "$w1" && scripts/wt.sh claims --json) | jq -r 'map(.name) | sort | join(",")')" = "invoices,search" ] && ok "claims are visible from every worktree (--json)" || bad "claims --json"
  scripts/wt.sh done invoices >/dev/null && scripts/wt.sh done search >/dev/null && [ "$(scripts/wt.sh claims)" = "no active claims" ] && [ ! -d "$w1" ] && ok "wt.sh done removes the worktree and the claim" || bad "wt.sh done"

  echo "== core: doctor"
  "$here/doctor.sh" --json . > "$tmp/doc.json"; expect_exit "doctor fails a fresh scaffold (AGENTS.md unfilled, no lockfile)" 1 $?
  [ "$(jq -r '[.checks[] | select(.status == "fail") | .id] | sort | join(",")' "$tmp/doc.json")" = "agents-md,lockfile" ] && ok "doctor names exactly those two failures, each with a fix" || bad "doctor failures: $(jq -c '[.checks[] | select(.status == "fail") | .id]' "$tmp/doc.json")"
  sed -i.bak -E 's/<(One paragraph|e\.g\.|name —|one command|Add versions|Traps that)[^>]*>/filled in/' AGENTS.md && rm -f AGENTS.md.bak; touch uv.lock; git add -A >/dev/null
  "$here/doctor.sh" --json . > "$tmp/doc.json"; expect_exit "doctor passes once those are fixed" 0 $?
  git rm -q --cached uv.lock; rm uv.lock; git checkout -q AGENTS.md 2>/dev/null
  sed -i.bak 's/"version": "[^"]*"/"version": "0.0.1"/' .agentic-standard.json && rm -f .agentic-standard.json.bak
  [ "$("$here/doctor.sh" --json . | jq -r '.checks[] | select(.id == "version") | .status')" = warn ] && ok "doctor warns when the project is behind the standard's version" || bad "doctor version drift"
  git checkout -q .agentic-standard.json 2>/dev/null
  local bare="$tmp/bare"; mkdir -p "$bare/.github/workflows"
  ( cd "$bare" && git init -q -b main && gitinit && printf '{"name":"x"}\n' > package.json && printf 'K=v\n' > .env \
    && printf 'on: push\njobs:\n  a:\n    runs-on: ubuntu-latest\n    steps:\n      - uses: actions/checkout@v4\n' > .github/workflows/ci.yml && commit_all )
  "$here/doctor.sh" --json "$bare" > "$tmp/doc.json"
  [ "$(jq -r '.scaffolded == false and .lang == "typescript" and ([.checks[] | select(.status == "fail") | .id] | contains(["actions-pinned", "tracked-secrets", "gate", "ci"]))' "$tmp/doc.json")" = true ] \
    && ok "doctor audits an existing, never-scaffolded repo (unpinned action, committed .env, no gate)" || bad "doctor on a bare repo"
  if command -v claude >/dev/null 2>&1; then
    quiet claude plugin validate "$here" --strict && ok "claude plugin validate --strict passes" || { bad "plugin validation"; show_log; }
  else skip "plugin validation (claude CLI not installed)"; fi

  [ "$(jq '[.permissions.deny[] | select(startswith("Read(.env") or startswith("Bash(git push --force"))] | length >= 2' .claude/settings.json)" = true ] \
    && ok "settings.json denies reading .env files and force pushes" || bad "permissions block missing"
  if command -v uv >/dev/null 2>&1 && quiet uv lock && quiet uv sync --locked; then
    printf 'import os\nx=1\n' > fmt.py
    expect_exit "format hook autofixes"         0 "$(hook format_on_edit.sh "{\"tool_input\":{\"file_path\":\"$p/fmt.py\"}}")"
    [ "$(cat fmt.py)" = "x = 1" ] && ok "format hook output is clean" || bad "format hook output: $(tr '\n' '|' < fmt.py)"
    printf 'def f():\n    try:\n        pass\n    except Exception:\n        pass\n' > fmt.py
    expect_exit "format hook reports blind except" 2 "$(hook format_on_edit.sh "{\"tool_input\":{\"file_path\":\"$p/fmt.py\"}}")"
    rm fmt.py
    mkdir -p components/billing/domain && printf 'import requests\n' > components/billing/domain/x.py
    expect_exit "stop hook blocks on violation (new untracked dir)" 2 "$(hook arch_tests_on_stop.sh '{"stop_hook_active":false}')"
    expect_exit "stop hook doesn't loop"        0 "$(hook arch_tests_on_stop.sh '{"stop_hook_active":true}')"
    touch .claude/.stop-tests-disabled
    expect_exit "stop hook kill-switch"         0 "$(hook arch_tests_on_stop.sh '{"stop_hook_active":false}')"
    rm -rf .claude/.stop-tests-disabled components/billing
    expect_exit "stop hook passes when clean"   0 "$(hook arch_tests_on_stop.sh '{"stop_hook_active":false}')"
  else
    skip "format + stop hooks (uv not available)"
  fi
  cd "$here" || return
}

# ------------------------------------------------------------------------------------------
section_security() {
  echo "== security: pinned installer, secret scan, dependency scan, commit hook"
  command -v curl >/dev/null 2>&1 || { skip "security (curl not installed)"; return; }
  local p="$tmp/sec"; scaffold --lang none --ci none --name sec "$p"; cd "$p" || return
  gitinit
  # CI is unset for the installer here: in CI it deliberately skips enabling git hooks, and this section tests them.
  if quiet env -u CI scripts/install-tools.sh; then ok "installer fetches gitleaks, osv-scanner, lefthook"; else bad "installer"; show_log; cd "$here"; return; fi
  [ -f .git/hooks/pre-commit ] && ok "installer enables the git hooks (outside CI)" || bad "git hooks not enabled"
  info "$(.tools/bin/gitleaks version 2>/dev/null) / $(.tools/bin/osv-scanner --version 2>/dev/null | head -1) / lefthook $(.tools/bin/lefthook version 2>/dev/null)"
  quiet scripts/install-tools.sh && ! grep -q 'installed' "$tmp/last.log" && ok "installer is idempotent (nothing re-downloaded)" || bad "installer re-downloaded"
  # Tamper: corrupt every pinned gitleaks checksum; the installer must refuse.
  cp scripts/install-tools.sh "$tmp/it.bak"
  sed -E '/install_gitleaks\(\)/,/^}/ s/s=[0-9a-f]{64}/s=0000000000000000000000000000000000000000000000000000000000000000/' "$tmp/it.bak" > scripts/install-tools.sh
  rm -f .tools/bin/gitleaks .tools/bin/.gitleaks-*
  if quiet scripts/install-tools.sh; then bad "tampered checksum accepted"; else grep -q 'CHECKSUM MISMATCH' "$tmp/last.log" && [ ! -x .tools/bin/gitleaks ] && ok "installer rejects a checksum mismatch and installs nothing"; fi
  cp "$tmp/it.bak" scripts/install-tools.sh; quiet scripts/install-tools.sh
  commit_all
  quiet scripts/check.sh && ok "gate passes on a clean repo" || { bad "gate on a clean repo"; show_log; }
  fake_secret > creds.cfg
  if quiet scripts/security.sh; then bad "uncommitted secret (not caught)"; else ok "secret in the working tree is caught"; fi
  git add creds.cfg
  if quiet scripts/security.sh --staged; then bad "staged secret (not caught)"; else ok "staged secret is caught (pre-commit mode)"; fi
  if git commit -qm "oops" >/dev/null 2>&1; then bad "git commit with a secret went through"; else ok "git commit with a secret is blocked by the hook"; fi
  git commit -qm "oops" --no-verify
  rm creds.cfg; git rm -q --cached creds.cfg; commit_all "remove"
  if quiet scripts/security.sh; then bad "secret in git history (not caught)"; else ok "secret left in git history is caught"; fi
  cd "$here" || return
  p="$tmp/sec2"; scaffold --lang none --ci none --name sec2 "$p"; cd "$p" || return
  gitinit; cp -R "$tmp/sec/.tools" .tools; commit_all
  printf 'requests==2.19.0\n' > requirements.txt
  if quiet scripts/security.sh; then bad "vulnerable dependency (not caught)"; else grep -Eq 'PYSEC|GHSA|CVE' "$tmp/last.log" && ok "dependency with known vulnerabilities is caught"; fi
  rm requirements.txt
  cd "$here" || return
}

# ------------------------------------------------------------------------------------------
section_python() {
  echo "== python (+ django, celery, postgres add-ons)"
  command -v uv >/dev/null 2>&1 || { skip "python (uv not installed)"; return; }
  local p="$tmp/py"; scaffold --lang python --addons django,celery,postgres --name demo "$p"; cd "$p" || return
  gitinit
  quiet uv lock && ok "uv lock" || { bad "uv lock"; show_log; }
  info "$(uv --version), $(uv run python --version 2>/dev/null)"
  quiet scripts/install-tools.sh || { bad "install-tools"; show_log; }
  commit_all
  gate_clean
  quiet scripts/new-module.sh orders --domain && quiet scripts/check.sh && ok "new-module creates a module that passes the whole gate" || { bad "new-module + gate"; show_log; }
  quiet uv run pytest components/orders -q -p no:cacheprovider && ok "one module's tests run on their own" || { bad "running one module's tests alone"; show_log; }
  local C=components A="uv run pytest tests/architecture -q -p no:cacheprovider"
  mkdir -p $C/billing/{domain/model,application/use_cases,application/providers,infrastructure} $C/identity/{application,domain} $C/shipping/application
  touch $C/{billing,identity,shipping}/__init__.py
  printf 'from components.identity.application.service import S\n' > $C/billing/application/use_cases/public_ok.py
  printf 'from components.billing.infrastructure import repo\n' > $C/billing/application/providers/wire_ok.py
  quiet $A && ok "legit modules (public API, provider wiring, no domain/) pass" || { bad "legit modules flagged"; show_log; }
  plant "domain imports a framework"           $C/billing/domain/model/x.py 'import requests' $A
  plant "domain relative-imports application"  $C/billing/domain/model/x.py 'from ...application import service' $A
  plant "application imports infrastructure"   $C/billing/application/use_cases/x.py 'from components.billing.infrastructure import repo' $A
  plant "private import of another module"     $C/shipping/application/x.py 'from components.identity.domain.user import User' $A
  plant "module import cycle"                  $C/identity/application/x.py 'from components.billing.application import service' $A
  plant "shared kernel imports a module"       $C/shared_kernel/x.py 'import components.billing' $A
  plant "unit test uses the DB"                $C/billing/tests/unit/test_x.py 'pytestmark = __import__("pytest").mark.django_db' $A
  plant "celery task without explicit name"    $C/billing/infrastructure/tasks.py $'from celery import shared_task\n@shared_task\ndef charge(): ...' $A
  plant "celery task name not routed"          $C/billing/infrastructure/tasks.py $'from celery import shared_task\n@shared_task(name="billing.charge_invoice")\ndef charge(): ...' $A
  plant "non-atomic concurrent index migration" infrastructure/persistence/billing/migrations/0002_idx.py \
    $'from django.contrib.postgres.operations import AddIndexConcurrently\nclass Migration:\n    operations = [AddIndexConcurrently("m", None)]' $A
  plant "irreversible data migration"          infrastructure/persistence/billing/migrations/0003_data.py \
    $'from django.db import migrations\nclass Migration:\n    operations = [migrations.RunPython(lambda a, s: None)]' $A
  mkdir -p $C/billing/utils
  if quiet uv run pytest tests/architecture/test_context_layout.py -q -p no:cacheprovider; then bad "unknown module folder (not caught)"; else ok "unknown module folder"; fi
  rmdir $C/billing/utils
  rm -rf $C/billing $C/identity $C/shipping
  plant "type error (mypy strict)"             $C/shared_kernel/x.py $'def f(a: int) -> str:\n    return a' scripts/check.sh types
  plant "insecure call (ruff security rules)"  $C/shared_kernel/x.py $'import subprocess\n\n\ndef run(cmd: str) -> None:\n    subprocess.run(cmd, shell=True, check=True)' scripts/check.sh lint
  plant "untested code below the coverage floor" $C/shared_kernel/x.py "$(printf 'def a(n: int) -> int:\n    if n > 3:\n        return 1\n    if n > 2:\n        return 2\n    if n > 1:\n        return 3\n    return 4\n\n\ndef b(n: int) -> int:\n    if n > 3:\n        return 1\n    if n > 2:\n        return 2\n    if n > 1:\n        return 3\n    return 4\n')" scripts/check.sh test
  cd "$here" || return
}

# ------------------------------------------------------------------------------------------
section_typescript() {
  echo "== typescript"
  command -v npm >/dev/null 2>&1 || { skip "typescript (node/npm not installed)"; return; }
  local p="$tmp/ts"; scaffold --lang typescript --name demo "$p"; cd "$p" || return
  gitinit
  info "node $(node --version), npm $(npm --version)"
  quiet npm install --ignore-scripts --no-audit --no-fund && ok "npm install" || { bad "npm install"; show_log; return; }
  quiet scripts/install-tools.sh || { bad "install-tools"; show_log; }
  commit_all
  gate_clean
  quiet scripts/new-module.sh orders --domain && quiet scripts/check.sh && ok "new-module creates a module that passes the whole gate" || { bad "new-module + gate"; show_log; }
  local M=src/modules A="npm run -s test:arch"
  mkdir -p $M/billing/{domain,application/providers,infrastructure} $M/identity/{application,domain}
  printf 'export {};\n' > $M/billing/index.ts; printf 'export {};\n' > $M/identity/index.ts
  printf "export const x = 1;\n" > $M/billing/application/ok.ts
  printf "import * as id from '../../identity/index.js';\nexport const y = id;\n" > $M/billing/application/public_ok.ts
  printf "import * as r from '../../infrastructure/repo.js';\nexport const z = r;\n" > $M/billing/application/providers/wire_ok.ts
  quiet $A && ok "legit modules (public index.ts, provider wiring) pass" || { bad "legit modules flagged"; show_log; }
  plant "domain imports an IO package"        $M/billing/domain/x.ts "import pg from 'pg';" $A
  plant "domain imports application"          $M/billing/domain/x.ts "import { x } from '../application/ok.js';" $A
  plant "application imports infrastructure"   $M/billing/application/x.ts "import * as r from '../infrastructure/repo.js';" $A
  plant "private import of another module"     $M/billing/application/x.ts "import * as u from '../../identity/domain/user.js';" $A
  plant "module import cycle"                  $M/identity/application/x.ts "import * as b from '../../billing/index.js';" $A
  plant "shared kernel imports a module"       $M/shared_kernel/x.ts "import * as b from '../billing/index.js';" $A
  plant "unknown module folder"                $M/billing/utils/x.ts "export {};" $A
  rm -rf $M/billing $M/identity
  plant "type error (strict tsc)"              $M/shared_kernel/x.ts "export const n: number = 'one';" scripts/check.sh types
  plant "unused export (knip)"                 $M/shared_kernel/unused.ts "export const neverImported = 1;" scripts/check.sh deadcode
  plant "untested code below the coverage floor" $M/shared_kernel/calc.ts "$(printf 'export function tier(n: number): number {\n  if (n > 3) return 1;\n  if (n > 2) return 2;\n  if (n > 1) return 3;\n  return 4;\n}\n')" scripts/check.sh test
  cd "$here" || return
}

# ------------------------------------------------------------------------------------------
section_go() {
  echo "== go"
  command -v go >/dev/null 2>&1 || { skip "go (toolchain not installed)"; return; }
  local gv; gv="$(go env GOVERSION 2>/dev/null | sed -E 's/^go1\.([0-9]+).*/\1/')"
  if [ -z "$gv" ] || [ "$gv" -lt 21 ] 2>/dev/null; then
    skip "go ($(go env GOVERSION 2>/dev/null) can't fetch the pinned toolchain; needs Go >= 1.21)"; return
  fi
  local p="$tmp/go"; scaffold --lang go --name demo --module example.com/demo "$p"; cd "$p" || return
  gitinit
  info "$(go version)"
  quiet scripts/install-tools.sh golangci-lint govulncheck && ok "install-tools (golangci-lint, govulncheck)" || { bad "install-tools"; show_log; }
  commit_all
  gate_clean
  quiet scripts/new-module.sh orders --domain && quiet scripts/check.sh && ok "new-module creates a module that passes the whole gate" || { bad "new-module + gate"; show_log; }
  local M=internal/modules A="go test ./internal/architecture/..." P="example.com/demo/internal"
  mkdir -p $M/billing/{domain,application/providers,infrastructure} $M/identity/{application,domain}
  printf 'package billing\n' > $M/billing/billing.go; printf 'package identity\n' > $M/identity/identity.go
  printf 'package application\nimport _ "%s/modules/identity"\n' "$P" > $M/billing/application/ok.go
  printf 'package providers\nimport _ "%s/modules/billing/infrastructure"\n' "$P" > $M/billing/application/providers/wire.go
  quiet $A && ok "legit modules (public root package, provider wiring) pass" || { bad "legit modules flagged"; show_log; }
  plant "domain imports a third-party package" $M/billing/domain/x.go $'package domain\nimport _ "github.com/jackc/pgx/v5"' $A
  plant "domain imports application"          $M/billing/domain/x.go "$(printf 'package domain\nimport _ "%s/modules/billing/application"' "$P")" $A
  plant "application imports infrastructure"   $M/billing/application/x.go "$(printf 'package application\nimport _ "%s/modules/billing/infrastructure"' "$P")" $A
  plant "private import of another module"     $M/billing/application/x.go "$(printf 'package application\nimport _ "%s/modules/identity/domain"' "$P")" $A
  plant "module import cycle"                  $M/identity/application/x.go "$(printf 'package application\nimport _ "%s/modules/billing"' "$P")" $A
  plant "shared kernel imports a module"       internal/sharedkernel/x.go "$(printf 'package sharedkernel\nimport _ "%s/modules/billing"' "$P")" $A
  plant "unknown module folder"                $M/billing/utils/x.go 'package utils' $A
  rm -rf $M/billing $M/identity
  mkdir -p $M/pricing/application
  printf 'package pricing\n' > $M/pricing/pricing.go
  plant "untested code below the coverage floor" $M/pricing/application/tier.go "$(printf '// Package application holds use cases.\npackage application\n\n// Tier maps a number to a tier.\nfunc Tier(n int) int {\n\tif n > 3 {\n\t\treturn 1\n\t}\n\tif n > 2 {\n\t\treturn 2\n\t}\n\treturn 3\n}\n')" scripts/check.sh test
  rm -rf $M/pricing
  cd "$here" || return
}

# ------------------------------------------------------------------------------------------
section_rust() {
  echo "== rust"
  command -v cargo >/dev/null 2>&1 || { skip "rust (cargo not installed)"; return; }
  local p="$tmp/rs"; scaffold --lang rust --name demo "$p"; cd "$p" || return
  gitinit
  export CARGO_TARGET_DIR="$tmp/rs-target"
  info "$(rustc --version) / $(cargo clippy --version 2>/dev/null)"
  quiet scripts/install-tools.sh cargo-deny cargo-llvm-cov && ok "install-tools (cargo-deny, cargo-llvm-cov)" || { bad "install-tools"; show_log; }
  commit_all
  gate_clean
  quiet scripts/new-module.sh orders --domain && quiet scripts/check.sh && ok "new-module creates a module that passes the whole gate" || { bad "new-module + gate"; show_log; }
  local A="cargo test -q -p architecture"
  mkdir -p crates/billing/src/{domain,application/providers,infrastructure}
  printf '[package]\nname = "billing"\nversion.workspace = true\nedition.workspace = true\nrust-version.workspace = true\npublish.workspace = true\n\n[lints]\nworkspace = true\n' > crates/billing/Cargo.toml
  printf '//! Billing.\npub mod application;\npub(crate) mod domain;\npub(crate) mod infrastructure;\n' > crates/billing/src/lib.rs
  printf '//! Application.\npub mod providers;\n' > crates/billing/src/application/mod.rs
  printf '//! Wiring.\n' > crates/billing/src/application/providers/mod.rs
  printf '//! domain\n' > crates/billing/src/domain/mod.rs; printf '//! infra\n' > crates/billing/src/infrastructure/mod.rs
  quiet $A && ok "legit module crate (private layers) passes" || { bad "legit module flagged"; show_log; }
  plant "domain uses an IO crate"              crates/billing/src/domain/x.rs 'use sqlx::PgPool;' $A
  plant "domain uses application"              crates/billing/src/domain/x.rs 'use crate::application::service;' $A
  plant "application uses infrastructure"      crates/billing/src/application/x.rs 'use crate::infrastructure::db;' $A
  plant "unknown layer"                        crates/billing/src/utils.rs '//! utils' $A
  cp crates/billing/src/lib.rs "$tmp/lib.rs.bak"; printf 'pub mod application;\npub mod domain;\n' > crates/billing/src/lib.rs
  if quiet $A; then bad "public internals (not caught)"; else ok "public internals"; fi
  cp "$tmp/lib.rs.bak" crates/billing/src/lib.rs
  cp crates/shared_kernel/Cargo.toml "$tmp/sk.bak"; printf '\n[dependencies]\nbilling = { path = "../billing" }\n' >> crates/shared_kernel/Cargo.toml
  if quiet $A; then bad "shared kernel depends on a module (not caught)"; else ok "shared kernel depends on a module"; fi
  cp "$tmp/sk.bak" crates/shared_kernel/Cargo.toml
  printf '//! Application.\npub mod providers;\n\n/// Maps a number to a tier.\n#[must_use]\npub fn tier(n: u64) -> u8 {\n    if n > 3 {\n        1\n    } else if n > 2 {\n        2\n    } else {\n        3\n    }\n}\n' > crates/billing/src/application/mod.rs
  quiet cargo generate-lockfile
  if quiet scripts/check.sh test; then bad "untested code below the coverage floor (not caught)"; else ok "untested code below the coverage floor"; fi
  cd "$here" || return
}

which="${1:-all}"
case "$which" in
  all) section_core; section_security; section_python; section_typescript; section_go; section_rust ;;
  core|security|python|typescript|go|rust) "section_$which" ;;
  *) echo "usage: $0 [all|core|security|python|typescript|go|rust]"; exit 2 ;;
esac
echo
if [ "$fails" -eq 0 ]; then echo "SELFTEST PASSED ($skips skipped)"; else echo "SELFTEST FAILED: $fails check(s), $skips skipped"; exit 1; fi
