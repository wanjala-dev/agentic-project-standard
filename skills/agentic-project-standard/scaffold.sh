#!/usr/bin/env bash
# Scaffold a project from the agentic-project-standard kit. Never overwrites an existing file:
# anything already present is listed as SKIPPED so you can merge it by hand.
#
#   scaffold.sh                              interactive: asks for the essentials
#   scaffold.sh [options] <dir>
#     --lang      python | typescript | go | rust | ruby | none (default: python; ruby means Rails)
#     --iac       opentofu: an infrastructure repo instead of an app (OpenTofu on AWS: live/<env> roots,
#                 modules/, bootstrap/, policy/). Not combinable with --lang, --framework, --deploy or
#                 --addons; CI is github or none. No Dockerfile, runtime contract or DDD docs.
#     --framework none | django | flask (python) | encore (typescript) | rails (ruby): a runnable app
#                 django brings the postgres and celery add-ons, Valkey (Redis-compatible) and gunicorn;
#                 encore is Encore v2, self-hosted (never Encore Cloud), with Express and Postgres;
#                 rails is a Rails API on Postgres (Ruby is supported through Rails)
#     --addons    comma list: celery, ai (python only), postgres (any); django = --framework django
#     --no-ai     django without the ai add-on (pgvector, embeddings, LangGraph, a sample knowledge module)
#     --profile   prototype | service | product                 (default: service)
#     --ci        github | gitlab | buildkite | none            (default: github)
#     --deploy    none | k8s: Kustomize manifests + a local k3d cluster  (default: none)
#     --ddd / --no-ddd   strategic DDD docs: glossary, context map, canvas (default: on for product)
#     --agents    comma list of agents to write hook config for: claude, codex, cursor, copilot,
#                 gemini, or "all"                              (default: all)
#     --name      project name                                  (default: dir name)
#     --module    Go module path                                (default: example.com/<name>)
#   House preferences (defaults shown; change them to fit your team):
#     --ai-attribution none | allowed                           (default: none)
#     --python <version>                                        (default: 3.14)
#     --line-length <n>                                         (default: python 120, ts/rust 110)
#   Output:
#     --json      print a machine-readable result on stdout (for agents and scripts)
#     --dry-run   show what would be copied or skipped; write nothing
#     --interactive  ask on stdin even when not a terminal (for scripted answers)
#   Every language stack gets a Dockerfile and the runtime contract (docs/runbooks/runtime.md).
#   scaffold.sh <dir> <python|common> [name]                    legacy form (common = --lang none)
# (end of help)
set -euo pipefail
# Portable to macOS bash 3.2: empty arrays are expanded as ${a[@]+"${a[@]}"} under set -u.

here="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
version="$(cat "$here/VERSION" 2>/dev/null || echo 0.0.0)"
LANGS="python typescript go rust ruby none"
IACS="opentofu"
iac="" iac_conflicts=()
no_ai=false lang="" framework="" addons="" profile="" ci="" deploy="" ddd="" agents="" name="" gomod="" target="" interactive=false
ai_attr="none" pyver="3.14" linelen="" json=false dry=false

die() { echo "error: $*" >&2; exit 1; }
in_list() { local x="$1"; shift; for y in "$@"; do [ "$x" = "$y" ] && return 0; done; return 1; }
say() { $json || echo "$@"; }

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
      --lang) lang="$2"; iac_conflicts+=(--lang); shift 2 ;;
      --iac) iac="$2"; shift 2 ;;
      --no-ai) no_ai=true; iac_conflicts+=(--no-ai); shift ;;
      --framework) framework="$2"; iac_conflicts+=(--framework); shift 2 ;;
      --addons) addons="$2"; iac_conflicts+=(--addons); shift 2 ;;
      --profile) profile="$2"; shift 2 ;;
      --ci) ci="$2"; shift 2 ;;
      --deploy) deploy="$2"; iac_conflicts+=(--deploy); shift 2 ;;
      --ddd) ddd=true; iac_conflicts+=(--ddd); shift ;;
      --no-ddd) ddd=false; shift ;;
      --agents) agents="$2"; shift 2 ;;
      --name) name="$2"; shift 2 ;;
      --module) gomod="$2"; iac_conflicts+=(--module); shift 2 ;;
      --ai-attribution) ai_attr="$2"; shift 2 ;;
      --python) pyver="$2"; shift 2 ;;
      --line-length) linelen="$2"; shift 2 ;;
      --json) json=true; shift ;;
      --dry-run) dry=true; shift ;;
      --interactive) interactive=true; shift ;;
      --version) echo "$version"; exit 0 ;;
      -h|--help) sed -n '2,/^# (end of help)/p' "$0" | sed '$d'; exit 0 ;;
      -*) die "unknown option $1" ;;
      *) [ -z "$target" ] || die "more than one target dir"; target="$1"; shift ;;
    esac
  done
fi

if [ -z "$target" ] || $interactive; then   # interactive (answers read from stdin)
  $interactive || [ -t 0 ] || die "no target dir given and no terminal to ask on (see --help)"
  echo "agentic-project-standard $version: new project"
  ask target  "Directory to create the project in" "./my-service"
  ask lang    "Language, or opentofu for an infrastructure repo" "python" $LANGS $IACS
  if in_list "$lang" $IACS; then
    iac="$lang"; lang=""
  elif [ "$lang" = python ]; then
    ask framework "Framework" "none" none django flask
    ask addons "Python add-ons (comma list, or 'none')" "none"
  else
    [ "$lang" = typescript ] && ask framework "Framework" "none" none encore
    [ "$lang" = ruby ] && framework=rails
    ask addons "Add-ons: postgres, or 'none'" "none"
  fi
  [ "$addons" = none ] && addons=""
  ask profile "Profile" "service" prototype service product
  if [ -n "$iac" ]; then ask ci "CI system" "github" github none
  else ask ci "CI system" "github" github gitlab buildkite none; fi
  if [ -z "$iac" ] && [ "$lang" != none ]; then ask deploy "Deploy target" "none" none k8s; fi
  ask name    "Project name" "$(basename "$target")"
  if [ "$lang" = go ]; then ask gomod "Go module path" "example.com/$name"; fi
fi

# Infrastructure as code is a project type of its own: none of the application options apply.
if [ -n "$iac" ]; then
  in_list "$iac" $IACS || die "unknown --iac '$iac' (choose: $IACS)"
  [ "${#iac_conflicts[@]}" -eq 0 ] || die "--iac $iac is a project type of its own and can't be combined with ${iac_conflicts[*]} (an infrastructure repo has no language stack, framework, add-ons, deploy target or DDD docs)"
  in_list "${ci:-github}" github none || die "--iac $iac supports --ci github or none for now (GitLab and Buildkite pipelines are planned)"
  lang=none framework=none deploy=none ddd=false
fi
[ "$lang" = ruby ] && [ -z "$framework" ] && framework=rails   # Ruby is supported through Rails
framework="${framework:-none}"
in_list "$framework" none django flask encore rails || die "unknown --framework '$framework' (none, django, flask, encore, rails)"
[ "$lang" = ruby ] && [ "$framework" = none ] && die "--lang ruby needs --framework rails (Ruby is supported through Rails)"
if [ "$framework" != none ]; then
  case "$framework" in django|flask) fwlang=python ;; encore) fwlang=typescript ;; rails) fwlang=ruby ;; esac
  [ -z "$lang" ] || [ "$lang" = "$fwlang" ] || die "--framework $framework needs --lang $fwlang"
  lang=$fwlang
fi
lang="${lang:-python}"; profile="${profile:-service}"; ci="${ci:-github}"; agents="${agents:-all}"; deploy="${deploy:-none}"
in_list "$lang" $LANGS || die "unknown --lang '$lang' (choose: $LANGS)"
in_list "$profile" prototype service product || die "unknown --profile '$profile'"
in_list "$ci" github gitlab buildkite none || die "unknown --ci '$ci' (github, gitlab, buildkite, none)"
in_list "$deploy" none k8s || die "unknown --deploy '$deploy' (none, k8s)"
[ "$deploy" = none ] || [ "$lang" != none ] || die "--deploy $deploy needs a language stack (there is no app image to deploy)"
in_list "$ai_attr" none allowed || die "unknown --ai-attribution '$ai_attr' (none, allowed)"
[[ "$pyver" =~ ^3\.[0-9]+$ ]] || die "--python must look like 3.14"
[ -z "$linelen" ] || [[ "$linelen" =~ ^[0-9]+$ ]] || die "--line-length must be a number"
[ -z "$ddd" ] && { [ "$profile" = product ] && ddd=true || ddd=false; }
# Every choice is checked before anything is written, so a rejected one leaves nothing behind.
if [ -d "$target" ]; then name="${name:-$(basename "$(cd "$target" && pwd)")}"; else name="${name:-$(basename "$target")}"; fi
[[ "$name" =~ ^[a-z0-9][a-z0-9._-]*$ ]] || die "project name '$name' must be lowercase letters, digits, . _ -"
gomod="${gomod:-example.com/$name}"
# Name for images, Kubernetes objects and the k3d cluster: DNS-1123 (lowercase, digits, '-'), <= 30 chars.
k8s_name="$(printf '%s' "$name" | tr '._' '--' | cut -c1-30 | sed 's/-*$//')"

addon_list=()
IFS=',' read -r -a _raw <<<"$addons"
for a in ${_raw[@]+"${_raw[@]}"}; do
  a="$(echo "$a" | tr -d ' ')"; [ -z "$a" ] && continue
  in_list "$a" ${addon_list[@]+"${addon_list[@]}"} && continue   # listed twice: once is enough
  if [ "$a" = django ]; then   # kept for compatibility: the django add-on is now the django framework
    [ "$framework" = flask ] && die "add-on 'django' conflicts with --framework flask"
    framework=django
  fi
  in_list "$a" django celery ai postgres || die "unknown add-on '$a' (django, celery, ai, postgres)"
  [ "$a" = ai ] && [ "$framework" != django ] && die "add-on 'ai' needs --framework django"
  if [ "$a" != postgres ] && [ "$lang" != python ]; then die "add-on '$a' needs --lang python"; fi
  addon_list+=("$a")
done

# Django is a full service: its rules and migration tests (the django add-on), Postgres, and Celery.
implied=()
if [ "$framework" = django ] || [ "$framework" = encore ] || [ "$framework" = rails ]; then
  case "$framework" in
    django) needed="django postgres celery"; $no_ai || needed="$needed ai" ;;
    *)      needed="postgres" ;;   # the Encore and Rails starters store notes in Postgres
  esac
  for a in $needed; do
    in_list "$a" ${addon_list[@]+"${addon_list[@]}"} || { addon_list+=("$a"); [ "$a" = django ] || implied+=("$a"); }
  done
fi

AGENT_TOOLS="claude codex cursor copilot gemini"
agent_list=()
[ "$agents" = all ] && agents="$(echo $AGENT_TOOLS | tr ' ' ',')"
IFS=',' read -r -a _raw <<<"$agents"
for a in ${_raw[@]+"${_raw[@]}"}; do
  a="$(echo "$a" | tr -d ' ')"; [ -z "$a" ] && continue
  in_list "$a" $AGENT_TOOLS || die "unknown agent '$a' (choose: $AGENT_TOOLS, all)"
  in_list "$a" ${agent_list[@]+"${agent_list[@]}"} || agent_list+=("$a")
done

$dry || mkdir -p "$target"
if [ -d "$target" ]; then target="$(cd "$target" && pwd)"; fi

# ---- copy ----------------------------------------------------------------------------------
copied=(); skipped=(); omit=()
skip_arch=false; [ "$profile" = prototype ] && skip_arch=true
fwdir="$here/stacks/$lang/frameworks/$framework"
# A framework replaces some stack files outright (the stdlib server); they're listed in its omit file.
if [ "$framework" != none ] && [ -f "$fwdir/omit" ]; then while IFS= read -r l; do [ -n "$l" ] && omit+=("$l"); done < "$fwdir/omit"; fi
iacdir="$here/stacks/iac-$iac"
# An infrastructure repo has no image and no app modules: the common kit's container and module pieces are left out.
if [ -n "$iac" ] && [ -f "$iacdir/omit" ]; then while IFS= read -r l; do [ -n "$l" ] && omit+=("$l"); done < "$iacdir/omit"; fi
copy_tree() {
  local src="$1"
  [ -d "$src" ] || return 0
  while IFS= read -r -d '' f; do
    local relp="${f#"$src"/}"
    # go:embed (the aps binary carries the kit) skips directories holding a go.mod, so the kit names it go.mod.tmpl.
    case "$relp" in go.mod.tmpl|*/go.mod.tmpl) relp="${relp%.tmpl}" ;; esac
    if $skip_arch && [[ "$relp" =~ (^|/)(tests/architecture|internal/architecture|crates/architecture)/ ]]; then continue; fi
    in_list "$relp" ${omit[@]+"${omit[@]}"} && continue
    copy_file "$f" "$relp"
  done < <(find "$src" -type f ! -name '.DS_Store' ! -path '*/__pycache__/*' ! -path '*/.ruff_cache/*' \
             ! -path '*/.pytest_cache/*' ! -path '*/node_modules/*' ! -path '*/target/*' -print0 | LC_ALL=C sort -z)   # sorted: the same order on every filesystem
}
copy_file() { # copy_file <src> <dest-rel>
  local dest="$target/$2"
  if [ -e "$dest" ] || in_list "$2" ${copied[@]+"${copied[@]}"}; then
    # shadowed by this run's own copy: not a skip; and a path two layers provide is listed once
    in_list "$2" ${copied[@]+"${copied[@]}"} || in_list "$2" ${skipped[@]+"${skipped[@]}"} || skipped+=("$2")
    return
  fi
  if ! $dry; then mkdir -p "$(dirname "$dest")"; cp -p "$1" "$dest"; fi
  copied+=("$2")
}

# Most specific first: the first copy of a path wins. Framework (+ add-on variants), shared WSGI
# pieces, then the language stack, so a framework's check.sh or Dockerfile beats the stack's, and a
# stack's beats the common one.
if [ "$framework" != none ]; then
  for a in ${addon_list[@]+"${addon_list[@]}"}; do copy_tree "$fwdir/with-$a/files"; done
  copy_tree "$fwdir/files"
  [ "$lang" = python ] && copy_tree "$here/stacks/python/frameworks/_wsgi/files"
fi
[ "$lang" != none ] && copy_tree "$here/stacks/$lang/files"
[ -n "$iac" ] && copy_tree "$iacdir/files"
for a in ${addon_list[@]+"${addon_list[@]}"}; do copy_tree "$here/stacks/python/addons/$a/files"; done
copy_tree "$here/starter/common"
$ddd && copy_tree "$here/starter/ddd"
[ "$lang" != none ] && copy_tree "$here/starter/runtime"
if [ "$deploy" = k8s ]; then
  copy_tree "$here/starter/deploy-k8s"
  in_list postgres ${addon_list[@]+"${addon_list[@]}"} && copy_tree "$here/starter/deploy-k8s-postgres"
  [ "$framework" = django ] && copy_tree "$here/starter/deploy-k8s-django"
  [ "$framework" = encore ] && copy_tree "$here/starter/deploy-k8s-encore"
  [ "$framework" = rails ] && copy_tree "$here/starter/deploy-k8s-rails"
fi
for a in ${agent_list[@]+"${agent_list[@]}"}; do [ "$a" != claude ] && copy_tree "$here/starter/agents/$a"; done

# CI: one small pipeline file per provider; they all call scripts/check.sh.
if [ "$ci" != none ]; then
  # A framework can override the language's pipeline (ci/<ci>/<lang>-<framework>/); copied first, so it wins.
  [ "$framework" != none ] && [ -d "$here/ci/$ci/$lang-$framework" ] && copy_tree "$here/ci/$ci/$lang-$framework"
  if [ -n "$iac" ]; then copy_tree "$here/ci/$ci/iac-$iac"; else copy_tree "$here/ci/$ci/$lang"; fi
  [ "$ci" != github ] && copy_file "$here/ci/renovate/renovate.json" "renovate.json"   # Dependabot is GitHub-only
fi

# Single files, in the same most-specific-first order as the trees: the stack's rules, then the templates.
case "$framework" in flask|encore) copy_file "$fwdir/RULES.md" ".claude/rules/$framework.md" ;; esac
[ "$lang" != none ] && copy_file "$here/stacks/$lang/RULES.md" ".claude/rules/$lang.md"
[ -n "$iac" ] && copy_file "$iacdir/RULES.md" ".claude/rules/$iac.md"
for a in ${addon_list[@]+"${addon_list[@]}"}; do copy_file "$here/stacks/python/addons/$a/RULES.md" ".claude/rules/$a.md"; done
for doc in AGENTS.md CLAUDE.md; do copy_file "$here/templates/$doc" "$doc"; done
for r in "$here"/templates/rules/*.md; do copy_file "$r" ".claude/rules/$(basename "$r")"; done
copy_file "$here/templates/architecture-summary.md" "docs/architecture/README.md"
copy_file "$here/templates/adr.md" "docs/adr/template.md"
$dry || mkdir -p "$target"/docs/{adr,architecture,plans,runbooks,reference}

case "$lang" in
  python)     arch_cmd="";                                    arch_dir='`tests/architecture/`';    public_api='`<module>/application/{service,commands,queries,events}`' ;;
  typescript) arch_cmd="npm run -s test:arch";                arch_dir='`tests/architecture/`';    public_api="the module's \`index.ts\`" ;;
  go)         arch_cmd="go test ./internal/architecture/..."; arch_dir='`internal/architecture/`'; public_api="the module's root package" ;;
  rust)       arch_cmd="cargo test -q -p architecture";       arch_dir='`crates/architecture/`';   public_api="what the module crate's \`lib.rs\` exports" ;;
  ruby)       arch_cmd="scripts/check.sh arch";               arch_dir='`test/architecture/`';     public_api='`app/modules/<module>.rb`' ;;
  *)          arch_cmd="";                                    arch_dir="your architecture tests";  public_api="its public API" ;;
esac
# For infrastructure, the policy checks (trivy + policy/*.rego) are the architecture tests.
[ -n "$iac" ] && arch_cmd="scripts/check.sh policy"

was_copied() { in_list "$1" ${copied[@]+"${copied[@]}"}; }
stack_line="$lang"; [ "$framework" != none ] && stack_line="$lang/$framework"
[ -n "$iac" ] && stack_line="iac/$iac on AWS"
shown=(); for a in ${addon_list[@]+"${addon_list[@]}"}; do [ "$a" = django ] || shown+=("$a"); done
[ "${#shown[@]}" -gt 0 ] && stack_line="$stack_line + $(IFS=,; echo "${shown[*]}" | sed 's/,/, /g')"

if ! $dry; then
  # Stop-hook command for non-Python stacks.
  if [ -n "$arch_cmd" ] && ! $skip_arch && [ ! -e "$target/.claude/arch-tests.cmd" ]; then
    echo "$arch_cmd" > "$target/.claude/arch-tests.cmd"; copied+=(".claude/arch-tests.cmd")
  fi

  # ---- fill placeholders (only in files copied this run) ---------------------------------
  subst() { # subst <rel> <from> <to>
    if was_copied "$1" && [ -f "$target/$1" ]; then
      sed -i.bak "s#$2#$3#g" "$target/$1" && rm -f "$target/$1.bak"
    fi
  }
  drop_lines() { # drop_lines <rel> <marker>: remove lines containing the marker
    if was_copied "$1" && [ -f "$target/$1" ]; then
      grep -v -- "$2" "$target/$1" > "$target/$1.tmp" || true; mv "$target/$1.tmp" "$target/$1"
    fi
  }
  subst pyproject.toml __PROJECT_NAME__ "$name"
  subst package.json __PROJECT_NAME__ "$name"
  subst config/settings/base.py __PROJECT_NAME__ "$name"
  in_list ai ${addon_list[@]+"${addon_list[@]}"} || drop_lines pyproject.toml '# ai:'   # the ai add-on's dependencies
  subst tests/test_api_docs.py __PROJECT_NAME__ "$name"
  if [ "$lang" = ruby ]; then   # the Rails application's constant: my-api -> MyApi (Ruby constants start with a letter)
    rb_app=$(printf '%s' "$name" | awk -F'[-._]' '{ for (i = 1; i <= NF; i++) printf "%s%s", toupper(substr($i, 1, 1)), substr($i, 2) }')
    [[ "$rb_app" =~ ^[A-Z] ]] || rb_app="App$rb_app"
    subst config/application.rb __RUBY_APP__ "$rb_app"
  fi
  if [ "$lang" = go ]; then for f in ${copied[@]+"${copied[@]}"}; do case "$f" in *.go|go.mod|.golangci.yml) subst "$f" __GO_MODULE__ "$gomod" ;; esac; done; fi
  # Infrastructure names (S3 buckets, IAM roles, KMS aliases) take the DNS-safe form of the project name.
  if [ -n "$iac" ]; then for f in ${copied[@]+"${copied[@]}"}; do case "$f" in *.tf) subst "$f" __PROJECT_NAME__ "$k8s_name" ;; *.md) subst "$f" __PROJECT_NAME__ "$name" ;; esac; done; fi
  for f in ${copied[@]+"${copied[@]}"}; do case "$f" in scripts/container.sh|scripts/k8s.sh|scripts/encore-infra.sh|compose.yml|deploy/*.yaml|deploy/*.json|docs/runbooks/*.md) subst "$f" __K8S_NAME__ "$k8s_name" ;; esac; done
  # Overlays list every optional component; keep the ones this project has.
  if [ "$deploy" = k8s ]; then
    for o in local prod; do
      ko="deploy/k8s/overlays/$o/kustomization.yaml"
      in_list postgres ${addon_list[@]+"${addon_list[@]}"} || drop_lines "$ko" 'components/postgres-local'
      [ "$framework" = django ] || { drop_lines "$ko" 'components/valkey-local'; drop_lines "$ko" 'components/celery'; drop_lines "$ko" 'components/django'; }
      [ "$framework" = encore ] || { drop_lines "$ko" 'components/encore'; drop_lines "$ko" '# encore'; }
      [ "$framework" = rails ] || drop_lines "$ko" 'components/rails'

      if was_copied "$ko" && ! grep -q '\.\./components/' "$target/$ko"; then drop_lines "$ko" '^components:'; fi
    done
  fi
  # Flask + postgres: the readiness check needs the driver.
  if [ "$framework" = flask ] && in_list postgres ${addon_list[@]+"${addon_list[@]}"} && was_copied pyproject.toml; then
    sed -i.bak -E 's|^([[:space:]]*)# ("psycopg\[binary\][^"]*",)  \(postgres add-on\)$|\1\2|' "$target/pyproject.toml" && rm -f "$target/pyproject.toml.bak"
  fi

  # House preferences.
  if [ "$ai_attr" = none ]; then attr="No AI co-author or attribution trailers on commits or PRs."
  else attr="AI co-author trailers on commits are fine; keep your tool's default."; fi
  subst AGENTS.md __AI_ATTRIBUTION__ "$attr"
  subst .claude/rules/branching.md __AI_ATTRIBUTION__ "$attr"
  for f in .gitlab-ci.yml .buildkite/pipeline.yml .buildkite/compose.ci.yml; do subst "$f" __PYTHON_VERSION__ "$pyver"; done
  if [ "$lang" = python ] && [ "$pyver" != 3.14 ]; then
    subst pyproject.toml '>=3.14' ">=$pyver"
    subst pyproject.toml 'py314' "py$(echo "$pyver" | tr -d .)"
    was_copied .python-version && echo "$pyver" > "$target/.python-version"
    # The pinned digest belongs to the 3.14 image: drop it rather than run a mismatched base. doctor flags
    # the unpinned FROM until you pin the new one.
    subst Dockerfile 'python:3.14-slim-bookworm@sha256:[0-9a-f]*' "python:$pyver-slim-bookworm"
  fi
  if [ -n "$linelen" ]; then
    subst pyproject.toml 'line-length = 120' "line-length = $linelen"
    subst .prettierrc.json '"printWidth": 110' "\"printWidth\": $linelen"
    subst rustfmt.toml 'max_width = 110' "max_width = $linelen"
  fi

  subst AGENTS.md "<project name>" "$name"
  subst AGENTS.md "- Profile: <prototype | service | product>." "- Profile: $profile."
  subst AGENTS.md "<Language + framework + versions, database, queue, frontend, infra target. Link the stack ADR.>" \
    "Scaffolded as: $stack_line (CI: $ci, deploy: $deploy). <Add versions, database, queue, frontend, infra target; link the stack ADR.>"
  if $ddd; then subst AGENTS.md ' <!--ddd-->' ''; else drop_lines AGENTS.md '<!--ddd-->'; fi
  { [ "$lang" = none ] || [ "$framework" = encore ]; } && drop_lines AGENTS.md 'scripts/new-module.sh'
  subst docs/architecture/README.md __STANDARD_VERSION__ "$version"
  subst docs/architecture/README.md __PUBLIC_API__ "$public_api"
  subst docs/architecture/README.md __ARCH_TESTS__ "$arch_dir"

  # Prototype: no Stop hook (there are no architecture tests to run).
  if $skip_arch && was_copied ".claude/settings.json" && command -v jq >/dev/null 2>&1; then
    jq 'del(.hooks.Stop)' "$target/.claude/settings.json" > "$target/.claude/settings.json.tmp" \
      && mv "$target/.claude/settings.json.tmp" "$target/.claude/settings.json"
  fi

  # Version stamp: what this project was scaffolded from, so `doctor` can report drift.
  if [ ! -e "$target/.agentic-standard.json" ]; then
    addons_json=""; for a in ${addon_list[@]+"${addon_list[@]}"}; do addons_json="$addons_json${addons_json:+, }\"$a\""; done
    agents_json=""; for a in ${agent_list[@]+"${agent_list[@]}"}; do agents_json="$agents_json${agents_json:+, }\"$a\""; done
    cat > "$target/.agentic-standard.json" <<EOF
{
  "standard": "agentic-project-standard",
  "version": "$version",
  "lang": "$lang",
  "framework": "$framework",
  "iac": "${iac:-none}",
  "addons": [$addons_json],
  "profile": "$profile",
  "ci": "$ci",
  "deploy": "$deploy",
  "ddd": $ddd,
  "agents": [$agents_json]
}
EOF
    copied+=(".agentic-standard.json")
  fi

  # Scripts and hooks this run wrote are executable even from a kit checkout that lost its modes; files the
  # project already had are its own and stay as they are.
  for f in ${copied[@]+"${copied[@]}"}; do
    if [[ "$f" =~ ^(\.claude/hooks|scripts)/[^/]+\.sh$ ]]; then chmod +x "$target/$f"; fi
  done
  # Only initialize a repo when the target isn't already inside one. A worktree's .git is a file, and a
  # subdirectory of a repo has none at all: `git init` there would re-initialize the shared repository
  # (rewriting core settings in the main repo's .git/config) or nest a second repo inside the first.
  if git -C "$target" rev-parse --is-inside-work-tree >/dev/null 2>&1; then
    git_note="already inside a git work tree ($(git -C "$target" rev-parse --show-toplevel)): git init skipped"
  else
    git -C "$target" init -q -b main
    git_note="initialized a git repository on main"
  fi
fi

# ---- report --------------------------------------------------------------------------------
next=("Fill in AGENTS.md (facts only): what this is, commands, invariants. Write ADR 0002 (stack).")
case "$lang" in
  python)     case "$framework" in
                none)   next+=("uv lock && scripts/install-tools.sh && scripts/check.sh   (commit uv.lock)")
                        in_list celery ${addon_list[@]+"${addon_list[@]}"} && next+=("celery: uv add celery redis   (config: components/shared_platform/celery_config.py)") ;;
                *)      next+=("uv lock && scripts/requirements.sh && scripts/install-tools.sh && scripts/check.sh   (commit uv.lock and requirements/)") ;;
              esac
              [ "$framework" = django ] && next+=("Run it: docker compose up -d --wait && uv run python manage.py migrate && uv run python -m config.main   (worker: uv run python -m config.main worker)")
              [ "$framework" = flask ] && next+=("Run it: uv run python -m config.main   (http://localhost:8080/healthz)") ;;
  typescript) if [ "$framework" = encore ]; then
                next+=("npm install && (cd services/api && npm install) && scripts/install-tools.sh && scripts/check.sh   (commit both package-lock.json files)")
                next+=("Run it: DISABLE_ENCORE_TELEMETRY=1 .tools/bin/encore run   (Encore starts Postgres itself; no Docker, no account)")
              else
                next+=("npm install && scripts/install-tools.sh && scripts/check.sh   (commit package-lock.json)")
              fi ;;
  go)         next+=("scripts/install-tools.sh golangci-lint govulncheck && scripts/check.sh   (module: $gomod)") ;;
  rust)       next+=("scripts/install-tools.sh cargo-deny cargo-llvm-cov && scripts/check.sh") ;;
  ruby)       next+=("bundle lock --add-platform x86_64-linux aarch64-linux && bundle install && scripts/install-tools.sh   (commit Gemfile.lock; Ruby $(cat "$here/stacks/ruby/files/.ruby-version" | sed 's/ruby-//'))")
              next+=("docker compose up -d --wait && bin/rails db:prepare && scripts/check.sh   (tests and the schema check need Postgres; .env.example)") ;;
  none)       if [ -n "$iac" ]; then
                next+=("Set the account IDs, region and repository in live/*/env.tf and bootstrap/env.tf (the only files where an account ID may appear)")
                next+=("scripts/install-tools.sh && scripts/check.sh   (installs the pinned tofu; the gate needs no AWS credentials)")
                next+=("Bootstrap the state bucket, KMS key and GitHub OIDC roles once, by hand: docs/runbooks/bootstrap.md")
              else
                next+=("scripts/install-tools.sh, then add your stack's steps to scripts/check.sh")
              fi ;;
esac
if [ "$lang" != none ]; then
  if [ "$framework" = encore ]; then
    next+=("Container: scripts/container.sh build (the Encore image + the migrations image; self-hosting: docs/runbooks/encore.md)")
  else
    next+=("Container: scripts/container.sh build, then docker run --rm -p 8080:8080 $k8s_name:dev (contract: docs/runbooks/runtime.md)")
  fi
fi
if [ "$lang" = python ] && [ "$pyver" != 3.14 ]; then
  next+=("Pin the Dockerfile's base image: docker buildx imagetools inspect python:$pyver-slim-bookworm, then add @sha256:<digest> to both FROM lines")
fi
if [ "$deploy" = k8s ]; then
  next+=("Kubernetes: scripts/install-tools.sh kubectl k3d && scripts/k8s.sh up && scripts/k8s.sh deploy && scripts/k8s.sh forward (docs/runbooks/kubernetes.md)")
fi
if [ -n "$linelen" ]; then case "$lang" in
  python)     next+=("You changed the line length: reformat once with 'uv run ruff format .' before the first check.") ;;
  typescript) next+=("You changed the line length: reformat once with 'npm run format:write' before the first check.") ;;
  rust)       next+=("You changed the line length: reformat once with 'cargo fmt --all' before the first check.") ;;
esac; fi
[ -n "$iac" ] && [ "$ci" = github ] && next+=("On GitHub: create environments dev and prod (prod with required reviewers) and set the repository variables AWS_PLAN_ROLE_ARN, AWS_APPLY_ROLE_ARN and AWS_REGION (docs/runbooks/plan-apply.md)")
case "$ci" in
  github)    next+=("On GitHub: turn on secret scanning + push protection and Dependabot alerts; protect main (require the Check job).") ;;
  gitlab)    next+=("On GitLab: protect main, require the pipeline to pass, and enable the Renovate bot (renovate.json).") ;;
  buildkite) next+=("On Buildkite: create the pipeline (reads .buildkite/pipeline.yml); protect main in your git host; enable Renovate.") ;;
  none)      next+=("No CI config written: run scripts/check.sh in your pipeline, and protect main.") ;;
esac

if $json; then
  jstr() { printf '%s' "$1" | sed 's/\\/\\\\/g; s/"/\\"/g'; }
  jarr() { local out="" x; for x in "$@"; do out="$out${out:+, }\"$(jstr "$x")\""; done; printf '[%s]' "$out"; }
  printf '{"name": "%s", "version": "%s", "target": "%s", "lang": "%s", "framework": "%s", "iac": "%s", "addons": %s, "profile": "%s", "ci": "%s", "deploy": "%s", "ddd": %s, "agents": %s, "dry_run": %s, "git": "%s", "copied": %s, "skipped": %s, "next": %s}\n' \
    "$(jstr "$name")" "$version" "$(jstr "$target")" "$lang" "$framework" "${iac:-none}" "$(jarr ${addon_list[@]+"${addon_list[@]}"})" "$profile" "$ci" "$deploy" "$ddd" \
    "$(jarr ${agent_list[@]+"${agent_list[@]}"})" "$dry" "$(jstr "${git_note:-}")" "$(jarr ${copied[@]+"${copied[@]}"})" "$(jarr ${skipped[@]+"${skipped[@]}"})" "$(jarr "${next[@]}")"
  exit 0
fi

$dry && echo "DRY RUN: nothing written."
echo "Scaffolded '$name' ($stack_line, $profile, ci: $ci, deploy: $deploy) into $target"
echo "  copied:  ${#copied[@]} files"
[ -n "${git_note:-}" ] && echo "  git:     $git_note"
[ "${#implied[@]}" -gt 0 ] && echo "  added for $framework: ${implied[*]} (the $framework starter needs them)"
if [ "${#skipped[@]}" -gt 0 ]; then
  echo "  SKIPPED (already exist, merge by hand):"
  printf '    %s\n' "${skipped[@]}"
fi
echo "Next:"
i=1; for n in "${next[@]}"; do echo "  $i. $n"; i=$((i + 1)); done
