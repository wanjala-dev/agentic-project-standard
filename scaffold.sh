#!/usr/bin/env bash
# Scaffold a project from the agentic-project-standard kit. Never overwrites an existing file:
# anything already present is listed as SKIPPED so you can merge it by hand.
#
#   scaffold.sh                              interactive: asks for everything
#   scaffold.sh [options] <dir>
#     --lang     python | typescript | go | rust | none     (default: python)
#     --addons   comma list: django, celery (python only), postgres (any)
#     --profile  prototype | service | product              (default: service)
#     --name     project name                               (default: dir name)
#     --module   Go module path                             (default: example.com/<name>)
#     --interactive  ask on stdin even when not a terminal (for scripted answers)
#   scaffold.sh <dir> <python|common> [name]                legacy form (common = --lang none)
set -euo pipefail
# Portable to macOS bash 3.2: empty arrays are expanded as ${a[@]+"${a[@]}"} under set -u.

here="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
LANGS="python typescript go rust none"
lang="" addons="" profile="" name="" gomod="" target="" interactive=false

die() { echo "error: $*" >&2; exit 1; }
in_list() { local x="$1"; shift; for y in "$@"; do [ "$x" = "$y" ] && return 0; done; return 1; }

ask() { # ask <var> <prompt> <default> [choices...]
  local __var="$1" prompt="$2" def="$3"; shift 3
  local hint="" answer
  [ "$#" -gt 0 ] && hint=" [$(echo "$*" | tr ' ' '/')]"
  while true; do
    read -r -p "$prompt$hint (default: $def): " answer || die "no input"
    answer="${answer:-$def}"
    if [ "$#" -eq 0 ] || in_list "$answer" "$@"; then printf -v "$__var" '%s' "$answer"; return; fi
    echo "  choose one of: $*"
  done
}

# ---- parse arguments ---------------------------------------------------------------------
if [ "$#" -ge 2 ] && [ "${1#-}" = "$1" ] && in_list "$2" python common; then   # legacy form
  target="$1"; lang="$2"; [ "$lang" = common ] && lang=none; name="${3:-}"
else
  while [ "$#" -gt 0 ]; do
    case "$1" in
      --lang) lang="$2"; shift 2 ;;
      --addons) addons="$2"; shift 2 ;;
      --profile) profile="$2"; shift 2 ;;
      --name) name="$2"; shift 2 ;;
      --module) gomod="$2"; shift 2 ;;
      --interactive) interactive=true; shift ;;
      -h|--help) sed -n '2,14p' "$0"; exit 0 ;;
      -*) die "unknown option $1" ;;
      *) [ -z "$target" ] || die "more than one target dir"; target="$1"; shift ;;
    esac
  done
fi

if [ -z "$target" ] || $interactive; then   # interactive (answers read from stdin)
  $interactive || [ -t 0 ] || die "no target dir given and no terminal to ask on (see --help)"
  echo "agentic-project-standard: new project"
  ask target  "Directory to create the project in" "./my-service"
  ask lang    "Language" "python" $LANGS
  if [ "$lang" = python ]; then
    ask addons "Python add-ons (comma list, or 'none')" "none"
  else
    ask addons "Add-ons: postgres, or 'none'" "none"
  fi
  [ "$addons" = none ] && addons=""
  ask profile "Profile" "service" prototype service product
  ask name    "Project name" "$(basename "$target")"
  if [ "$lang" = go ]; then ask gomod "Go module path" "example.com/$name"; fi
fi

lang="${lang:-python}"; profile="${profile:-service}"
in_list "$lang" $LANGS || die "unknown --lang '$lang' (choose: $LANGS)"
in_list "$profile" prototype service product || die "unknown --profile '$profile'"
mkdir -p "$target"; target="$(cd "$target" && pwd)"
name="${name:-$(basename "$target")}"
[[ "$name" =~ ^[a-z0-9][a-z0-9._-]*$ ]] || die "project name '$name' must be lowercase letters, digits, . _ -"
gomod="${gomod:-example.com/$name}"

addon_list=()
IFS=',' read -r -a _raw <<<"$addons"
for a in "${_raw[@]:-}"; do
  a="$(echo "$a" | tr -d ' ')"; [ -z "$a" ] && continue
  [ -d "$here/stacks/python/addons/$a" ] || die "unknown add-on '$a' (django, celery, postgres)"
  if [ "$a" != postgres ] && [ "$lang" != python ]; then die "add-on '$a' needs --lang python"; fi
  addon_list+=("$a")
done

# ---- copy ----------------------------------------------------------------------------------
copied=(); skipped=()
skip_arch=false; [ "$profile" = prototype ] && skip_arch=true
copy_tree() {
  local src="$1"
  [ -d "$src" ] || return 0
  while IFS= read -r -d '' f; do
    local relp="${f#"$src"/}"
    if $skip_arch && [[ "$relp" =~ (^|/)(tests/architecture|internal/architecture|crates/architecture)/ ]]; then continue; fi
    local dest="$target/$relp"
    if [ -e "$dest" ]; then skipped+=("$relp"); continue; fi
    mkdir -p "$(dirname "$dest")"
    cp -p "$f" "$dest"
    copied+=("$relp")
  done < <(find "$src" -type f ! -name '.DS_Store' ! -path '*/__pycache__/*' ! -path '*/.ruff_cache/*' \
             ! -path '*/.pytest_cache/*' ! -path '*/node_modules/*' ! -path '*/target/*' -print0)
}
copy_file() { # copy_file <src> <dest-rel>
  local dest="$target/$2"
  if [ -e "$dest" ]; then skipped+=("$2"); return; fi
  mkdir -p "$(dirname "$dest")"; cp -p "$1" "$dest"; copied+=("$2")
}

copy_tree "$here/starter/common"
[ "$lang" != none ] && copy_tree "$here/stacks/$lang/files"
for a in "${addon_list[@]:-}"; do [ -n "$a" ] && copy_tree "$here/stacks/python/addons/$a/files"; done

for doc in AGENTS.md CLAUDE.md; do copy_file "$here/templates/$doc" "$doc"; done
for r in "$here"/templates/rules/*.md; do copy_file "$r" ".claude/rules/$(basename "$r")"; done
[ "$lang" != none ] && copy_file "$here/stacks/$lang/RULES.md" ".claude/rules/$lang.md"
for a in "${addon_list[@]:-}"; do [ -n "$a" ] && copy_file "$here/stacks/python/addons/$a/RULES.md" ".claude/rules/$a.md"; done
mkdir -p "$target"/docs/{adr,architecture,plans,runbooks,reference,domain/contexts}
copy_file "$here/architecture.md" "docs/architecture/architecture.md"
copy_file "$here/operations.md" "docs/architecture/operations.md"
copy_file "$here/templates/adr.md" "docs/adr/template.md"

# Stop-hook command for non-Python stacks.
case "$lang" in
  typescript) cmd="npm run -s test:arch" ;;
  go) cmd="go test ./internal/architecture/..." ;;
  rust) cmd="cargo test -q -p architecture" ;;
  *) cmd="" ;;
esac
if [ -n "$cmd" ] && ! $skip_arch && [ ! -e "$target/.claude/arch-tests.cmd" ]; then
  echo "$cmd" > "$target/.claude/arch-tests.cmd"; copied+=(".claude/arch-tests.cmd")
fi

# ---- fill placeholders (only in files copied this run) -----------------------------------
was_copied() { in_list "$1" ${copied[@]+"${copied[@]}"}; }
subst() { # subst <rel> <from> <to>
  if was_copied "$1" && [ -f "$target/$1" ]; then
    sed -i.bak "s#$2#$3#g" "$target/$1" && rm -f "$target/$1.bak"
  fi
}
subst pyproject.toml __PROJECT_NAME__ "$name"
subst package.json __PROJECT_NAME__ "$name"
if [ "$lang" = go ]; then for f in ${copied[@]+"${copied[@]}"}; do case "$f" in *.go|go.mod|.golangci.yml) subst "$f" __GO_MODULE__ "$gomod" ;; esac; done; fi
stack_line="$lang"; [ "${#addon_list[@]}" -gt 0 ] && [ -n "${addon_list[0]:-}" ] && stack_line="$lang + $(IFS=,; echo "${addon_list[*]:-}" | sed 's/,/, /g')"
subst AGENTS.md "<project name>" "$name"
subst AGENTS.md "- Profile: <prototype | service | product>." "- Profile: $profile."
subst AGENTS.md "<Language + framework + versions, database, queue, frontend, infra target. Link the stack ADR.>" \
  "Scaffolded as: $stack_line. <Add versions, database, queue, frontend, infra target; link the stack ADR.>"

# Prototype: no Stop hook (there are no architecture tests to run).
if $skip_arch && was_copied ".claude/settings.json" && command -v jq >/dev/null 2>&1; then
  jq 'del(.hooks.Stop)' "$target/.claude/settings.json" > "$target/.claude/settings.json.tmp" \
    && mv "$target/.claude/settings.json.tmp" "$target/.claude/settings.json"
fi

chmod +x "$target"/.claude/hooks/*.sh 2>/dev/null || true
[ -d "$target/.git" ] || git -C "$target" init -q -b main

# ---- report --------------------------------------------------------------------------------
echo "Scaffolded '$name' ($stack_line, $profile) into $target"
echo "  copied:  ${#copied[@]} files"
if [ "${#skipped[@]}" -gt 0 ]; then
  echo "  SKIPPED (already exist, merge by hand):"
  printf '    %s\n' "${skipped[@]}"
fi
echo "Next:"
echo "  1. Fill in AGENTS.md (facts only). Write ADR 0002 (stack). Start docs/domain/glossary.md + context map."
case "$lang" in
  python) echo "  2. uv lock && uv sync && uv run pytest -q        (commit uv.lock; CI uses --locked)"
          for a in "${addon_list[@]:-}"; do case "$a" in
            django) echo "     django: uv add django djangorestframework && uv add --dev pytest-django django-stubs" ;;
            celery) echo "     celery: uv add celery redis   (config: components/shared_platform/celery_config.py)" ;;
          esac; done ;;
  typescript) echo "  2. npm install && npm test && npm run lint        (commit package-lock.json; CI uses npm ci)" ;;
  go) echo "  2. go test ./... && golangci-lint run            (module: $gomod; commit go.sum)" ;;
  rust) echo "  2. cargo test --workspace && cargo clippy --workspace --all-targets -- -D warnings" ;;
  none) echo "  2. Add your stack's lint, test and CI setup; see architecture-tests.md." ;;
esac
echo "  3. Verify the hooks by piping payloads (see each .claude/hooks/*.sh header)."
echo "  4. On GitHub: secret scanning + push protection, Dependabot alerts, protect main."
