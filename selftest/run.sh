#!/usr/bin/env bash
# Self-test for the standard. Scaffolds throwaway projects, proves each stack's checks pass when
# clean and its architecture tests catch every planted violation, and pipes payloads through hooks.
#
#   selftest/run.sh [all|core|python|typescript|go|rust]    (default: all)
#
# core = scaffold options + hooks (needs git, jq). Each language section needs its toolchain
# (uv / node+npm / go + golangci-lint / cargo); missing toolchains are reported as SKIPPED, and CI
# runs every section with its toolchain installed.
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

# plant <description> <file> <content> <check command...>: write file, expect the check to FAIL, remove file
plant() {
  local desc="$1" file="$2" content="$3"; shift 3
  mkdir -p "$(dirname "$file")"; printf '%s\n' "$content" > "$file"
  if quiet "$@"; then bad "$desc (not caught)"; else ok "$desc"; fi
  rm -f "$file"
}

# ------------------------------------------------------------------------------------------
section_core() {
  echo "== core: scaffold options"
  local p="$tmp/core"
  scaffold "$p/legacy" python legacy && [ -f "$p/legacy/pyproject.toml" ] && ok "legacy form (<dir> python <name>)"
  scaffold --lang none --name plain "$p/plain" && [ ! -f "$p/plain/pyproject.toml" ] && [ -f "$p/plain/AGENTS.md" ] && ok "--lang none gives only the common kit"
  scaffold --lang python --profile prototype "$p/proto" && [ ! -d "$p/proto/tests/architecture" ] \
    && [ "$(jq 'has("hooks") and (.hooks | has("Stop"))' "$p/proto/.claude/settings.json")" = false ] \
    && ok "prototype profile drops architecture tests and the Stop hook"
  grep -q "Profile: prototype" "$p/proto/AGENTS.md" && ok "profile recorded in AGENTS.md" || bad "profile not recorded in AGENTS.md"
  scaffold --lang python --addons django,celery,postgres "$p/addons"
  for f in .claude/rules/django.md .claude/rules/celery.md .claude/rules/postgres.md .claude/rules/python.md \
           components/shared_platform/celery_config.py tests/architecture/test_migrations_are_safe.py; do
    [ -f "$p/addons/$f" ] || bad "add-on file missing: $f"
  done; ok "python add-ons copy their rules and files"
  grep -q "python + django, celery, postgres" "$p/addons/AGENTS.md" && ok "stack recorded in AGENTS.md" || bad "stack not recorded"
  if "$here/scaffold.sh" --lang go --addons django "$p/bad" >/dev/null 2>&1; then bad "django with go accepted"; else ok "rejects django add-on for non-python"; fi
  if "$here/scaffold.sh" --lang cobol "$p/bad2" >/dev/null 2>&1; then bad "unknown lang accepted"; else ok "rejects unknown language"; fi
  printf '%s\n' "$p/ia" go "postgres" product ia-svc example.com/acme/ia | "$here/scaffold.sh" --interactive >/dev/null 2>&1
  grep -q "module example.com/acme/ia" "$p/ia/go.mod" 2>/dev/null && grep -q "Profile: product" "$p/ia/AGENTS.md" \
    && [ -f "$p/ia/.claude/rules/postgres.md" ] && ok "interactive answers drive the scaffold" || bad "interactive scaffold"
  local before; before=$(find "$p/addons" -type f | wc -l)
  scaffold --lang python --addons django,celery,postgres "$p/addons"
  [ "$(find "$p/addons" -type f | wc -l)" = "$before" ] && grep -q "copied:  0 files" "$tmp/scaffold.log" && ok "re-scaffold is non-destructive" || bad "re-scaffold changed files"

  echo "== core: hooks"
  p="$tmp/hooks"; scaffold --lang python "$p"; cd "$p" || return
  gitinit; git add -A >/dev/null && git commit -qm init && git checkout -qb feat/x
  local H=.claude/hooks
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
section_python() {
  echo "== python (+ django, celery, postgres add-ons)"
  command -v uv >/dev/null 2>&1 || { skip "python (uv not installed)"; return; }
  local p="$tmp/py"; scaffold --lang python --addons django,celery,postgres --name demo "$p"; cd "$p" || return
  info "$(uv --version), $(uv run python --version 2>/dev/null)"
  quiet uv lock && quiet uv sync --locked && ok "uv lock + sync --locked" || { bad "uv lock/sync"; show_log; }
  quiet uv run pytest -q -p no:cacheprovider && ok "pytest (clean)" || { bad "pytest (clean)"; show_log; }
  quiet uv run ruff check . && ok "ruff check" || { bad "ruff check"; show_log; }
  quiet uv run ruff format --check . && ok "ruff format" || { bad "ruff format"; show_log; }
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
  cd "$here" || return
}

# ------------------------------------------------------------------------------------------
section_typescript() {
  echo "== typescript"
  command -v npm >/dev/null 2>&1 || { skip "typescript (node/npm not installed)"; return; }
  local p="$tmp/ts"; scaffold --lang typescript --name demo "$p"; cd "$p" || return
  info "node $(node --version), npm $(npm --version)"
  quiet npm install --ignore-scripts --no-audit --no-fund && ok "npm install" || { bad "npm install"; show_log; return; }
  for s in format lint typecheck test:arch depcruise test; do
    quiet npm run -s "$s" && ok "npm run $s (clean)" || { bad "npm run $s (clean)"; show_log; }
  done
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
  info "$(go version)"
  [ -z "$(gofmt -l .)" ] && ok "gofmt (clean)" || bad "gofmt (clean)"
  quiet go mod tidy -diff && ok "go mod tidy" || { bad "go mod tidy"; show_log; }
  quiet go vet ./... && ok "go vet (clean)" || { bad "go vet"; show_log; }
  if command -v golangci-lint >/dev/null 2>&1; then quiet golangci-lint run ./... && ok "golangci-lint (clean)" || { bad "golangci-lint"; show_log; }; else skip "golangci-lint not installed"; fi
  quiet go test ./... && ok "go test (clean)" || { bad "go test (clean)"; show_log; }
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
  cd "$here" || return
}

# ------------------------------------------------------------------------------------------
section_rust() {
  echo "== rust"
  command -v cargo >/dev/null 2>&1 || { skip "rust (cargo not installed)"; return; }
  local p="$tmp/rs"; scaffold --lang rust --name demo "$p"; cd "$p" || return
  export CARGO_TARGET_DIR="$tmp/rs-target"
  info "$(rustc --version) / $(cargo clippy --version 2>/dev/null)"
  quiet cargo fmt --all --check && ok "cargo fmt (clean)" || { bad "cargo fmt"; show_log; }
  quiet cargo clippy --workspace --all-targets --locked -- -D warnings && ok "clippy -D warnings (clean)" || { bad "clippy"; show_log; }
  quiet cargo test --workspace --locked && ok "cargo test (clean)" || { bad "cargo test (clean)"; show_log; }
  local A="cargo test -q -p architecture"
  mkdir -p crates/billing/src/{domain,application/providers,infrastructure}
  printf '[package]\nname = "billing"\nversion.workspace = true\nedition.workspace = true\npublish.workspace = true\n' > crates/billing/Cargo.toml
  printf 'pub mod application;\npub(crate) mod domain;\npub(crate) mod infrastructure;\n' > crates/billing/src/lib.rs
  printf 'pub mod providers;\n' > crates/billing/src/application/mod.rs
  printf 'use crate::infrastructure::db;\n' > crates/billing/src/application/providers/mod.rs
  printf '//! domain\n' > crates/billing/src/domain/mod.rs; printf '//! infra\n' > crates/billing/src/infrastructure/mod.rs
  quiet $A && ok "legit module crate (private layers, provider wiring) pass" || { bad "legit module flagged"; show_log; }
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
  cd "$here" || return
}

which="${1:-all}"
case "$which" in
  all) section_core; section_python; section_typescript; section_go; section_rust ;;
  core|python|typescript|go|rust) "section_$which" ;;
  *) echo "usage: $0 [all|core|python|typescript|go|rust]"; exit 2 ;;
esac
echo
if [ "$fails" -eq 0 ]; then echo "SELFTEST PASSED ($skips skipped)"; else echo "SELFTEST FAILED: $fails check(s), $skips skipped"; exit 1; fi
