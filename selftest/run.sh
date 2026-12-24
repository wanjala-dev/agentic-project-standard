#!/usr/bin/env bash
# Self-test for the standard. Scaffolds throwaway projects and proves that each claim holds:
# the gate passes on a clean scaffold, planted problems are caught, and the hooks block what they say.
#
#   selftest/run.sh [all|core|security|python|django|flask|encore|react|ruby|typescript|go|rust|cli|iac|deploy]    (default: all)
#
# core     = scaffold options + agent hooks (needs git, jq)
# security = pinned installer, secret scan, vulnerable-dependency scan, git commit hook (needs network)
# django   = --framework django against real Postgres (pgvector) and Valkey containers (needs docker)
# cli      = the aps command (cli/): lint, unit tests, the Go engine's parity with scaffold.sh and the Go
#            doctor's with doctor.sh, and aps new/doctor/check/add module against the real scripts
#            (needs go >= 1.21, jq and network)
# iac      = --iac opentofu: the gate on a clean scaffold, and every planted policy mistake caught
#            (keyless; needs curl, python3, jq and network; never touches a cloud account)
# deploy   = --deploy k8s on a throwaway k3d cluster: phased deploy, NetworkPolicy and Pod Security
#            enforcement, a failing migration (needs docker and network; never touches other clusters)
# Each language section needs its toolchain (uv / node+npm / go >= 1.21 / cargo) and network.
# Missing toolchains are reported as SKIPPED, never as passed; CI runs every section.
set -uo pipefail
here="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
tmp="$(mktemp -d)"
# Containers and clusters a section starts register their cleanup here, so they go away however the run ends.
cleanups=()
on_exit() { local c; for c in ${cleanups[@]+"${cleanups[@]}"}; do eval "$c" >/dev/null 2>&1; done; rm -rf "$tmp"; }
trap on_exit EXIT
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

# plant <description> <file> <content> <check command...>: write file, expect the check to FAIL (with $expect
# in its output, when set), remove file
plant() {
  local desc="$1" file="$2" content="$3"; shift 3
  mkdir -p "$(dirname "$file")"; printf '%s\n' "$content" > "$file"
  if quiet "$@"; then bad "$desc (not caught)"
  elif [ -n "${expect:-}" ] && ! grep -qF -- "$expect" "$tmp/last.log"; then bad "$desc (failed without \"$expect\")"; show_log
  else ok "$desc"; fi
  rm -f "$file"
}
# image_contract <image>: the runtime contract (docs/runbooks/runtime.md), checked against a built image
# under the same restrictions the Kubernetes manifests apply (read-only root, no capabilities).
image_contract() { # image_contract <image> [extra docker run args, e.g. --network and -e for a framework's settings]
  local img="$1" name="selftest-contract-$$" port code took h r n; shift
  if ! command -v docker >/dev/null 2>&1 || ! docker image inspect "$img" >/dev/null 2>&1; then skip "runtime contract (no docker, or the gate didn't build $img)"; return; fi
  port=$((20000 + RANDOM % 20000))
  docker run -d --name "$name" --read-only --tmpfs /tmp --cap-drop ALL --security-opt no-new-privileges \
    -p "127.0.0.1:$port:8080" "$@" "$img" >/dev/null || { bad "container starts"; return; }
  for _ in $(seq 1 50); do curl -fsS "localhost:$port/healthz" >/dev/null 2>&1 && break; sleep 0.2; done
  h=$(curl -s -o /dev/null -w '%{http_code}' "localhost:$port/healthz"); r=$(curl -s -o /dev/null -w '%{http_code}' "localhost:$port/readyz")
  n=$(curl -s -o /dev/null -w '%{http_code}' "localhost:$port/nope")
  took=$(date +%s); docker stop -t 15 "$name" >/dev/null; took=$(($(date +%s) - took)); code=$(docker inspect -f '{{.State.ExitCode}}' "$name")
  local first; first=$(docker logs "$name" 2>&1 | head -1)
  jq -e . >/dev/null 2>&1 <<<"$first" && local json=true || local json=false
  docker rm "$name" >/dev/null
  [ "$h $r $n" = "200 200 404" ] && ok "image serves /healthz and /readyz (read-only root, no capabilities)" || bad "health endpoints: healthz=$h readyz=$r unknown=$n"
  [ "$code" = 0 ] && [ "$took" -lt 10 ] && ok "SIGTERM drains and exits 0 (${took}s)" || bad "SIGTERM: exit $code after ${took}s"
  $json && ok "logs are JSON lines on stdout" || bad "first log line is not JSON: $first"
  docker run --rm --read-only --tmpfs /tmp --cap-drop ALL "$@" "$img" migrate >/dev/null 2>&1 && ok "'migrate' runs and exits 0" || bad "migrate command"
  case "$(docker image inspect -f '{{.Config.User}}' "$img")" in ''|0|0:*|root|root:*) bad "image runs as root" ;; [0-9]*) ok "image runs as a numeric non-root user" ;; *) bad "image user is not numeric" ;; esac
}
# api_docs <base url>: Swagger UI at /api/docs/ with its JavaScript served by the app (the page names no other
# origin), for the OpenAPI contract at /api/schema, titled after the project ("demo").
api_docs() {
  local base="$1" docs asset
  docs=$(curl -s "$base/api/docs/")
  asset=$(grep -oE '/api/docs/swagger-ui-bundle\.js' <<<"$docs" | head -1)
  if [ -n "$asset" ] && ! grep -qE 'https?://' <<<"$docs" && [ "$(curl -s -o /dev/null -w '%{http_code}' "$base$asset")" = 200 ] \
     && [ "$(curl -s "$base/api/schema" | jq -r '.openapi[0:2] + " " + .info.title')" = "3. demo API" ]; then
    ok "the image serves Swagger UI at /api/docs/ with its own assets (no CDN), for the OpenAPI 3 contract at /api/schema"
  else bad "swagger UI in the image (asset: ${asset:-none})"; fi
}
# image_api_docs <image> [docker run args]: start the image as the cluster runs it, then api_docs.
image_api_docs() {
  local img="$1" name="selftest-docs-$$" port=$((20000 + RANDOM % 20000)); shift
  docker image inspect "$img" >/dev/null 2>&1 || { skip "swagger UI in the image (the gate didn't build $img)"; return; }
  docker run -d --name "$name" --read-only --tmpfs /tmp --cap-drop ALL -p "127.0.0.1:$port:8080" "$@" "$img" >/dev/null \
    && cleanups=("docker rm -f $name" ${cleanups[@]+"${cleanups[@]}"})
  for _ in $(seq 1 50); do curl -fsS "localhost:$port/healthz" >/dev/null 2>&1 && break; sleep 0.2; done
  api_docs "http://localhost:$port"
  docker rm -f "$name" >/dev/null
}
# plant_edit <description> <file> <perl substitution> <check command...>: edit a committed file, expect the check
# to FAIL (with $expect in its output, when set), restore it. For mistakes in existing code.
plant_edit() {
  local desc="$1" file="$2" edit="$3"; shift 3
  perl -0pi -e "$edit" "$file"
  if git diff --quiet -- "$file"; then bad "$desc (the edit didn't apply)"
  elif quiet "$@"; then bad "$desc (not caught)"
  elif [ -n "${expect:-}" ] && ! grep -q "$expect" "$tmp/last.log"; then bad "$desc (failed without \"$expect\")"; show_log
  else ok "$desc"; fi
  git checkout -q -- "$file"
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
  grep -q "python/django + celery, postgres" "$p/addons/AGENTS.md" && ok "stack recorded in AGENTS.md (the django add-on means the django framework)" || bad "stack not recorded"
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
  "$here/scaffold.sh" --iac opentofu --json "$p/iac-json" > "$tmp/iac.json" 2>/dev/null
  [ "$(jq -r '.iac + " " + .lang + " " + (.copied | map(select(. == "live/dev/env.tf")) | length | tostring)' "$tmp/iac.json")" = "opentofu none 1" ] \
    && [ "$(jq -r '.iac' "$p/iac-json/.agentic-standard.json")" = opentofu ] && [ "$(jq -r '.iac' "$p/prod/.agentic-standard.json")" = none ] \
    && ok "--iac opentofu is recorded in --json and the stamp (iac: none for an app)" || bad "--iac in --json / stamp"
  if "$here/scaffold.sh" --lang go --addons django "$p/bad" >/dev/null 2>&1; then bad "django with go accepted"; else ok "rejects django add-on for non-python"; fi
  if "$here/scaffold.sh" --lang cobol "$p/bad2" >/dev/null 2>&1; then bad "unknown lang accepted"; else ok "rejects unknown language"; fi
  printf '%s\n' "$p/ia" go "postgres" product gitlab k8s ia-svc example.com/acme/ia | "$here/scaffold.sh" --interactive >/dev/null 2>&1
  grep -q "module example.com/acme/ia" "$p/ia/go.mod" 2>/dev/null && grep -q "Profile: product" "$p/ia/AGENTS.md" \
    && [ -f "$p/ia/.claude/rules/postgres.md" ] && [ -f "$p/ia/.gitlab-ci.yml" ] && [ -f "$p/ia/deploy/k3d/cluster.yaml" ] && ok "interactive answers drive the scaffold" || bad "interactive scaffold"
  printf '%s\n' "$p/ia-iac" opentofu service github ia-infra | "$here/scaffold.sh" --interactive >/dev/null 2>&1
  [ "$(jq -r .iac "$p/ia-iac/.agentic-standard.json" 2>/dev/null)" = opentofu ] && [ -f "$p/ia-iac/live/prod/env.tf" ] && [ -f "$p/ia-iac/.github/workflows/apply.yml" ] \
    && ok "interactive mode offers opentofu (an infrastructure repo)" || bad "interactive iac scaffold"
  echo "== core: containers and --deploy"
  local d df okd=true
  for df in "$here"/skills/agentic-project-standard/stacks/*/files/Dockerfile; do
    grep -E '^FROM ' "$df" | grep -vq '@sha256:[0-9a-f]\{64\}' && { okd=false; bad "unpinned FROM in ${df#$here/}"; }
    tail -3 "$df" | grep -qE '^USER [1-9][0-9]*:[0-9]+' || { okd=false; bad "no numeric non-root USER near the end of ${df#$here/}"; }
  done; $okd && ok "every stack Dockerfile pins its base images by digest and runs as a numeric non-root user"
  [ -f "$p/addons/Dockerfile" ] && [ -f "$p/addons/docs/runbooks/runtime.md" ] && [ -f "$p/addons/compose.yml" ] && [ ! -e "$p/addons/deploy" ]     && ok "a stack gets a Dockerfile and the runtime contract; postgres adds compose.yml; no deploy/ without --deploy" || bad "container files"
  [ ! -e "$p/plain/Dockerfile" ] && ok "--lang none has no Dockerfile" || bad "--lang none got a Dockerfile"
  scaffold --lang go --addons postgres --deploy k8s --name my_svc.v2 "$p/k8s"
  d="$p/k8s"
  for f in deploy/k8s/base/deployment.yaml deploy/k8s/base/networkpolicy.yaml deploy/k8s/base/migrate-job.yaml deploy/k8s/overlays/local/kustomization.yaml            deploy/k8s/overlays/prod/kustomization.yaml deploy/k8s/components/postgres-local/postgres.yaml deploy/k3d/cluster.yaml scripts/k8s.sh docs/runbooks/kubernetes.md; do
    [ -f "$d/$f" ] || bad "--deploy k8s file missing: $f"
  done
  ! grep -rq '__K8S_NAME__' "$d/deploy" "$d/scripts" "$d/docs" "$d/compose.yml" && grep -q 'name: my-svc-v2' "$d/deploy/k3d/cluster.yaml"     && ok "--deploy k8s writes base, overlays, k3d config and runbook, named DNS-safe (my_svc.v2 -> my-svc-v2)" || bad "k8s name substitution"
  grep -q 'components/postgres-local' "$d/deploy/k8s/overlays/local/kustomization.yaml" && ok "with postgres, the local overlay includes the in-cluster database" || bad "postgres component not wired"
  scaffold --lang typescript --deploy k8s "$p/k8s-nopg"
  ! grep -q 'components' "$p/k8s-nopg/deploy/k8s/overlays/local/kustomization.yaml" && [ ! -e "$p/k8s-nopg/deploy/k8s/components" ]     && ok "without postgres, no database component" || bad "database component without the add-on"
  [ "$(jq -r .deploy "$d/.agentic-standard.json")" = k8s ] && grep -q 'deploy: k8s' "$d/AGENTS.md" && ok "deploy target recorded in the stamp and AGENTS.md" || bad "deploy not recorded"
  if "$here/scaffold.sh" --lang none --deploy k8s "$p/bad3" >/dev/null 2>&1; then bad "--deploy k8s without a language accepted"; else ok "rejects --deploy k8s without a language stack"; fi
  if "$here/scaffold.sh" --lang go --deploy nomad "$p/bad4" >/dev/null 2>&1; then bad "unknown deploy target accepted"; else ok "rejects an unknown deploy target"; fi
  scaffold --lang python --python 3.13 "$p/py313"
  grep -q '^FROM python:3.13-slim-bookworm$' "$p/py313/Dockerfile" && [ "$("$here/doctor.sh" --json "$p/py313" | jq -r '.checks[] | select(.id == "images-pinned") | .status')" = warn ]     && ok "--python 3.13 drops the 3.14 digest and doctor flags the unpinned base until it's re-pinned" || bad "--python base image handling"

  # architecture.md §3 is the single source of the module layout: the layout tests of every stack and
  # every scaffolded starter module must match it (selftest/layout_matches_architecture.py).
  local L="python3 $here/selftest/layout_matches_architecture.py $here/skills/agentic-project-standard"
  quiet $L && ok "every stack's layout test matches architecture.md §3" || { bad "layout tests drift from architecture.md §3"; show_log; }
  scaffold --lang python --name lay-py "$p/lay-py" && (cd "$p/lay-py" && quiet scripts/new-module.sh orders --domain)
  scaffold --framework django --name lay-dj "$p/lay-dj" && (cd "$p/lay-dj" && quiet scripts/new-module.sh orders --domain --persistence)
  scaffold --framework flask --name lay-fl "$p/lay-fl"
  scaffold --lang ruby --name lay-rb "$p/lay-rb" && (cd "$p/lay-rb" && quiet scripts/new-module.sh orders --domain)
  if "$here/scaffold.sh" --lang ruby --framework none "$p/bad6" >/dev/null 2>&1; then bad "--lang ruby --framework none accepted"; else ok "Ruby is supported through Rails (--lang ruby --framework none is refused)"; fi
  scaffold --framework rails --ci gitlab --name rb-gl "$p/rb-gl"; scaffold --framework rails --ci buildkite --name rb-bk "$p/rb-bk"; scaffold --framework rails --name rb-gh "$p/rb-gh"
  scaffold --framework django --ci gitlab --name dj-gl "$p/dj-gl"; scaffold --framework django --ci buildkite --name dj-bk "$p/dj-bk"; scaffold --framework django --name dj-gh "$p/dj-gh"
  scaffold --lang python --ci gitlab --name py-gl "$p/py-gl"
  local db_ci=true
  for f in "$p/rb-gh/.github/workflows/pr-checks.yml" "$p/rb-gl/.gitlab-ci.yml" "$p/rb-bk/.buildkite/compose.ci.yml" \
           "$p/dj-gh/.github/workflows/pr-checks.yml" "$p/dj-gl/.gitlab-ci.yml" "$p/dj-bk/.buildkite/compose.ci.yml"; do
    grep -q 'pgvector/pgvector:.*@sha256:' "$f" && grep -qE '(TEST_)?DATABASE_URL' "$f" || { db_ci=false; echo "        no Postgres service in $f"; }
  done
  grep -q 'pgvector' "$p/py-gl/.gitlab-ci.yml" && db_ci=false
  grep -q 'python:3.14-bookworm' "$p/dj-bk/.buildkite/compose.ci.yml" || db_ci=false
  $db_ci && ok "Rails and Django pipelines (GitHub, GitLab, Buildkite) run the gate beside a pinned Postgres; plain Python has none" || bad "database CI services"
  grep -q 'package-ecosystem: bundler' "$p/rb-gh/.github/dependabot.yml" && ok "Dependabot updates the Gemfile.lock pins" || bad "ruby dependabot"
  if "$here/scaffold.sh" --framework encore --lang python "$p/bad5" >/dev/null 2>&1; then bad "--framework encore with --lang python accepted"; else ok "rejects a framework with the wrong language"; fi
  scaffold --framework encore --ci gitlab --name enc-gl "$p/enc-gl"; scaffold --framework encore --ci buildkite --name enc-bk "$p/enc-bk"
  scaffold --lang typescript --ci gitlab --name ts-gl "$p/ts-gl"
  grep -q 'node:26.15.1-trixie' "$p/enc-gl/.gitlab-ci.yml" && grep -q 'user: node' "$p/enc-gl/.gitlab-ci.yml" && grep -q 'docker-buildx' "$p/enc-gl/.gitlab-ci.yml" \
    && grep -q 'propagate-uid-gid: true' "$p/enc-bk/.buildkite/pipeline.yml" && grep -q 'image: docker:29' "$p/ts-gl/.gitlab-ci.yml" \
    && ok "Encore pipelines run the gate on glibc 2.39+ as a non-root user (framework CI variant); plain TypeScript keeps its own" || bad "encore CI variant"
  # Every stack, framework and CI under one distinctive name: no template placeholder (__NAME__) or the kit's
  # sample name ("demo") may survive into a project, in any file.
  local spec ci cis n leftovers="" d="$p/names"
  for spec in "--lang python" "--framework django --deploy k8s" "--framework flask --addons postgres" "--framework encore --deploy k8s" \
              "--lang ruby --deploy k8s" "--lang typescript --deploy k8s" "--lang go" "--lang rust" "--lang none" "--iac opentofu"; do
    cis="github gitlab buildkite"; [ "$spec" = "--iac opentofu" ] && cis="github none"   # IaC: GitHub CI only, for now
    for ci in $cis; do
      n=$(printf '%s' "$spec $ci" | tr -cd 'a-z' | cut -c1-30)
      # shellcheck disable=SC2086 # spec is a list of flags
      "$here/scaffold.sh" $spec --ci "$ci" --name zebra-api "$d/$n" >/dev/null 2>&1 || leftovers+="scaffold failed: $spec $ci; "
    done
  done
  leftovers+=$(grep -rlE '__[A-Z][A-Z0-9_]+__' "$d" --exclude-dir=.git | xargs grep -lvE '__(init|main|name|file|dirname|tests)__' 2>/dev/null | head -3 | tr '\n' ' ')
  leftovers+=$(grep -rliw 'demo' "$d" --exclude-dir=.git | head -3 | tr '\n' ' ')
  [ -z "$leftovers" ] && ok "no placeholder or sample name survives scaffolding, in any stack, framework or CI" || bad "leftovers in scaffolds: $leftovers"
  grep -q '"TITLE": "zebra-api API"' "$d"/frameworkdjango*/config/settings/base.py && ok "the Django API schema is titled with the project name" || bad "django API title"
  scaffold --lang typescript --deploy k8s --name ts-k8s "$p/ts-k8s"
  grep -qx 'deploy' "$p/ts-k8s/.prettierignore" && ok "TypeScript + --deploy k8s: Prettier leaves the Kubernetes manifests alone" || bad "prettier would reformat deploy/"
  quiet $L "$p/lay-py" "$p/lay-dj" "$p/lay-fl" "$p/lay-rb" && ok "starter modules (python, django, flask, rails, and new-module output) follow architecture.md §3" \
    || { bad "a scaffold's module layout drifts from architecture.md §3"; show_log; }
  mkdir -p "$p/lay-dj/components/identity/infrastructure/persistence" && : > "$p/lay-dj/components/identity/domain/user.py" \
    && : > "$p/lay-dj/components/identity/infrastructure/persistence/models.py"
  if quiet $L "$p/lay-dj"; then bad "layout drift (not caught)"
  else grep -q 'domain/user.py' "$tmp/last.log" && grep -q 'persistence/models.py: ORM models belong' "$tmp/last.log" \
    && ok "the checker catches an entity outside domain/model/ and models inside a component" || { bad "layout checker messages"; show_log; }; fi

  # Scaffolding into an existing worktree or a subdirectory of a repo must not run `git init`: in a
  # worktree it re-initializes the shared repo and rewrites core settings in the main .git/config.
  local gr="$tmp/gitrepo"; mkdir -p "$gr" && git -C "$gr" init -q -b main && (cd "$gr" && gitinit && git commit -q --allow-empty -m init)
  git -C "$gr" config core.filemode false; cp "$gr/.git/config" "$tmp/gitconfig.before"
  git -C "$gr" worktree add -q "$tmp/gitwt" -b feat/scaffold-here
  scaffold --lang none --ci none --name wt "$tmp/gitwt"
  cmp -s "$tmp/gitconfig.before" "$gr/.git/config" && [ -f "$tmp/gitwt/.git" ] && grep -q 'git init skipped' "$tmp/scaffold.log" \
    && ok "scaffolding into a worktree leaves the main repo's .git/config alone (no git init)" || bad "scaffold ran git init in a worktree"
  scaffold --lang none --ci none --name sub "$gr/services/sub"
  [ ! -e "$gr/services/sub/.git" ] && ok "scaffolding into a subdirectory of a repo doesn't nest a second repo" || bad "nested repo created"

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
  local c f okcmd=true
  for c in pr adr feature; do
    [ "$(head -1 ".claude/commands/$c.md" 2>/dev/null)" = "---" ] && grep -q '^description: ' ".claude/commands/$c.md" && grep -q '^Don.t:$' ".claude/commands/$c.md" \
      || { okcmd=false; bad "/$c command missing, or without its frontmatter or don't-list"; }
  done; $okcmd && ok "/pr, /adr and /feature commands are present, each with frontmatter and a don't-list"
  # Every repo path the commands name must exist in the scaffold, except placeholders (NNNN) and the ones
  # they only use "if it exists".
  okcmd=true; local bt='`'
  while IFS= read -r f; do
    f="${f%/}"
    case "$f" in *NNNN*|docs/domain/glossary.md|docs/architecture/context-map.md|scripts/new-module.sh) continue ;; esac
    [ -e "$f" ] || { okcmd=false; bad "/pr, /adr or /feature names $f, which the scaffold doesn't have"; }
  done < <(grep -ohE "${bt}(AGENTS[.]md|(scripts|docs)/[^${bt}<* ]*)" .claude/commands/pr.md .claude/commands/adr.md .claude/commands/feature.md | tr -d "$bt" | sort -u)
  $okcmd && ok "every path the /pr, /adr and /feature commands name exists in a scaffolded project"
  grep -q '^Enforced by: ' docs/adr/template.md && grep -q 'attribution' AGENTS.md && grep -q 'gh pr create --draft' .claude/commands/pr.md \
    && ok "the ADR template has an Enforced by line, and AGENTS.md has the attribution line /pr reads" || bad "ADR Enforced-by line or AGENTS.md attribution line missing"
  grep -q 'disprove' .claude/agents/reviewer.md && [ "$(sed -n 's/^tools: //p' .claude/agents/reviewer.md)" = "Read, Glob, Grep, Bash" ] \
    && ok "the reviewer disproves findings before reporting, with read-only tools" || bad "reviewer prompt or tools changed"
  [ -f "$tmp/core/iac-json/.claude/commands/pr.md" ] && [ -f "$tmp/core/iac-json/.claude/commands/adr.md" ] && [ ! -e "$tmp/core/iac-json/.claude/commands/feature.md" ] \
    && ok "an --iac repo gets /pr and /adr but not /feature (it has no modules)" || bad "--iac commands"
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
  if quiet env -u CI scripts/install-tools.sh; then ok "installer fetches gitleaks, osv-scanner, trivy, lefthook"; else bad "installer"; show_log; cd "$here"; return; fi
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
  echo "== python (+ celery, postgres add-ons)"
  command -v uv >/dev/null 2>&1 || { skip "python (uv not installed)"; return; }
  local p="$tmp/py"; scaffold --lang python --addons celery,postgres --name demo "$p"; cd "$p" || return
  gitinit
  quiet uv lock && ok "uv lock" || { bad "uv lock"; show_log; }
  info "$(uv --version), $(uv run python --version 2>/dev/null)"
  quiet scripts/install-tools.sh || { bad "install-tools"; show_log; }
  commit_all
  gate_clean
  image_contract demo:dev
  quiet scripts/new-module.sh orders --domain && quiet scripts/check.sh && ok "new-module creates a module that passes the whole gate" || { bad "new-module + gate"; show_log; }
  quiet uv run pytest components/orders -q -p no:cacheprovider && ok "one module's tests run on their own" || { bad "running one module's tests alone"; show_log; }
  local C=components A="uv run pytest tests/architecture -q -p no:cacheprovider"
  mkdir -p $C/billing/{domain/model,application/use_cases,application/providers,infrastructure,api} $C/identity/{application,domain} $C/shipping/application
  touch $C/{billing,identity,shipping}/__init__.py
  printf 'from components.identity.application.service import S\n' > $C/billing/application/use_cases/public_ok.py
  printf 'from components.billing.infrastructure import repo\n' > $C/billing/application/providers/wire_ok.py
  printf 'from components.billing.application import service\nfrom components.billing.application.commands import Pay\n' > $C/billing/api/views_ok.py
  quiet $A && ok "legit modules (public API, provider wiring, a controller on the application API, no domain/) pass" || { bad "legit modules flagged"; show_log; }
  plant "domain imports a framework"           $C/billing/domain/model/x.py 'import requests' $A
  plant "domain relative-imports application"  $C/billing/domain/model/x.py 'from ...application import service' $A
  plant "application imports infrastructure"   $C/billing/application/use_cases/x.py 'from components.billing.infrastructure import repo' $A
  plant "private import of another module"     $C/shipping/application/use_cases/x.py 'from components.identity.domain.user import User' $A
  plant "module import cycle"                  $C/identity/application/use_cases/x.py 'from components.billing.application import service' $A
  plant "shared kernel imports a module"       $C/shared_kernel/x.py 'import components.billing' $A
  # The same dependencies, spelled so that a scanner which records only the package would miss them.
  local infra="imports components.billing.infrastructure" idom="imports components.identity.domain"
  expect="$infra" plant "application imports infrastructure by name (from package import layer)" $C/billing/application/use_cases/x.py 'from components.billing import infrastructure' $A
  expect="$infra" plant "application imports infrastructure by name, relatively"  $C/billing/application/use_cases/x.py 'from ... import infrastructure' $A
  expect="$infra" plant "application imports infrastructure dynamically"          $C/billing/application/use_cases/x.py $'import importlib\n\nrepo = importlib.import_module("components.billing.infrastructure")' $A
  expect="$idom" plant "private import of another module by name"                 $C/shipping/application/use_cases/x.py 'from components.identity import domain' $A
  expect="$idom" plant "another module's internals reached through its package"   $C/shipping/application/use_cases/x.py $'import components.identity\n\nUSER = components.identity.domain.User' $A
  # Driving adapters stay thin (test_driving_adapters_are_thin).
  expect="its own infrastructure" plant "controller imports its module's infrastructure" $C/billing/api/x.py 'from components.billing.infrastructure import repo' $A
  expect="its own infrastructure" plant "controller imports infrastructure by name"      $C/billing/api/x.py 'from components.billing import infrastructure' $A
  expect="its own domain" plant "controller imports its module's domain"                 $C/billing/api/x.py 'from components.billing.domain.model import invoice' $A
  expect="its own application.use_cases" plant "controller calls a use case directly"    $C/billing/api/x.py 'from components.billing.application.use_cases import pay' $A
  expect="a storage or network client" plant "controller imports the ORM"                $C/billing/api/x.py 'from django.db import transaction' $A
  expect="a storage or network client" plant "worker calls an HTTP client"               $C/billing/workers/x.py 'import httpx' $A
  plant "unit test uses the DB"                $C/billing/tests/unit/test_x.py 'pytestmark = __import__("pytest").mark.django_db' $A
  plant "celery task without explicit name"    $C/billing/workers/tasks.py $'from celery import shared_task\n@shared_task\ndef charge(): ...' $A
  plant "celery task name not routed"          $C/billing/workers/tasks.py $'from celery import shared_task\n@shared_task(name="billing.charge_invoice")\ndef charge(): ...' $A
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
# start_services <prefix>: throwaway Postgres (with pgvector) and Valkey on free localhost ports and a
# private network; exports DATABASE_URL / REDIS_URL / CELERY_BROKER_URL for the host and sets $svc_net.
start_services() {
  local pre="$1" pg_port=$((30000 + RANDOM % 10000)) kv_port=$((40000 + RANDOM % 10000))
  svc_net="$pre-net"
  docker network create "$svc_net" >/dev/null && cleanups+=("docker network rm $svc_net")
  docker run -d --name "$pre-pg" --network "$svc_net" -e POSTGRES_USER=app -e POSTGRES_PASSWORD=local-only -e POSTGRES_DB=app \
    -p "127.0.0.1:$pg_port:5432" pgvector/pgvector:1.0.0-pg18-trixie@sha256:63e9cea029fb69c2afb405eadc3e39e40d0619028d7745d203c04fd3352d3f2d >/dev/null \
    && cleanups=("docker rm -f $pre-pg" ${cleanups[@]+"${cleanups[@]}"})
  docker run -d --name "$pre-kv" --network "$svc_net" -p "127.0.0.1:$kv_port:6379" \
    valkey/valkey:9.2.2-trixie@sha256:4f4df4329a2987d49cc51196136f523cbba2f8bd331cca23a7d85ca058e2d28d >/dev/null \
    && cleanups=("docker rm -f $pre-kv" ${cleanups[@]+"${cleanups[@]}"})
  for _ in $(seq 1 60); do docker exec "$pre-pg" pg_isready -h 127.0.0.1 -U app -d app >/dev/null 2>&1 && break; sleep 1; done
  export DATABASE_URL="postgresql://app:local-only@127.0.0.1:$pg_port/app" REDIS_URL="redis://127.0.0.1:$kv_port/1" CELERY_BROKER_URL="redis://127.0.0.1:$kv_port/0"
}

section_django() {
  echo "== django (--framework django: postgres, celery, valkey)"
  command -v uv >/dev/null 2>&1 || { skip "django (uv not installed)"; return; }
  command -v docker >/dev/null 2>&1 && docker info >/dev/null 2>&1 || { skip "django (docker not running: the suite needs Postgres)"; return; }
  local p="$tmp/dj" pre="selftest-dj-$$"; scaffold --framework django --deploy k8s --name demo "$p"; cd "$p" || return
  grep -q 'added for django: postgres celery ai' "$tmp/scaffold.log" && ok "--framework django brings the postgres, celery and ai add-ons" || bad "implied add-ons"
  [ -f components/knowledge/application/use_cases/answer.py ] && [ -f infrastructure/persistence/knowledge/migrations/0002_checkpoints.py ] && [ -f .claude/rules/ai.md ] \
    && grep -q '"langgraph>=' pyproject.toml && ok "ai add-on: the knowledge module, its persistence app and migrations, LangGraph, and its rules" || bad "ai add-on files"
  "$here/scaffold.sh" --framework django --no-ai --name noai "$tmp/dj-noai" >/dev/null 2>&1
  [ ! -e "$tmp/dj-noai/components/knowledge" ] && [ ! -e "$tmp/dj-noai/infrastructure/persistence/knowledge" ] && ! grep -qE '"(langgraph|langchain-core|pgvector)>=' "$tmp/dj-noai/pyproject.toml" \
    && ok "--no-ai leaves the ai add-on out entirely (no module, no dependencies)" || bad "--no-ai"
  [ -f config/settings/base.py ] && [ -f config/settings/local.py ] && [ -f config/settings/dev.py ] && [ -f config/settings/test.py ] && [ -f config/settings/prod.py ] \
    && [ ! -e components/main.py ] && [ -f compose.yml ] && [ -f .env.example ] && [ ! -e .env ] \
    && ok "settings per environment (base, local, dev, test, prod), compose.yml and .env.example; no stdlib server" || bad "django layout"
  [ -f deploy/k8s/components/celery/celery.yaml ] && [ -f deploy/k8s/components/valkey-local/valkey.yaml ] && grep -q 'components/celery' deploy/k8s/overlays/prod/kustomization.yaml \
    && ok "--deploy k8s adds Celery worker + beat (all environments) and a local Valkey" || bad "django k8s components"
  grep -q '"flower>=' pyproject.toml && [ -f deploy/k8s/components/flower-local/flower.yaml ] && grep -q 'components/flower-local' deploy/k8s/overlays/local/kustomization.yaml \
    && ! grep -q 'flower' deploy/k8s/overlays/prod/kustomization.yaml \
    && ok "Flower ships with Django: a dependency, and a component of the local overlay only (never prod by default)" || bad "flower files"
  gitinit
  start_services "$pre"
  quiet uv lock && quiet scripts/requirements.sh && ok "uv lock, and requirements/ generated from it" || { bad "uv lock / requirements"; show_log; }
  grep -q '^django==' requirements/base.txt && grep -q -- '--hash=sha256:' requirements/base.txt && ok "requirements/base.txt pins Django, with hashes" || bad "requirements/base.txt"
  quiet scripts/install-tools.sh || { bad "install-tools"; show_log; }
  commit_all
  gate_clean
  local env_args=(--network "$svc_net" -e "DATABASE_URL=postgresql://app:local-only@$pre-pg:5432/app" -e "REDIS_URL=redis://$pre-kv:6379/1"
    -e "CELERY_BROKER_URL=redis://$pre-kv:6379/0" -e "DJANGO_SECRET_KEY=selftest-$(od -An -N24 -tx1 /dev/urandom | tr -d ' \n')" -e DJANGO_ALLOWED_HOSTS=localhost
    -e DJANGO_SECURE_SSL_REDIRECT=false)   # as on a local cluster: no TLS proxy in front
  docker run --rm --read-only --tmpfs /tmp --cap-drop ALL "${env_args[@]}" demo:dev migrate > "$tmp/migrate.log" 2>&1
  grep -q 'Applying identity.0001_initial' "$tmp/migrate.log" && ok "the image's migrate applies the custom user model's migration to Postgres" || bad "migrate in the image"
  grep -q 'Applying knowledge.0002_checkpoints' "$tmp/migrate.log" && docker exec "$pre-pg" psql -U app -d app -tAc "SELECT extname FROM pg_extension WHERE extname='vector'" | grep -q vector \
    && docker exec "$pre-pg" psql -U app -d app -tAc "SELECT to_regclass('checkpoints')" | grep -q checkpoints \
    && ok "migrate enables pgvector and creates the knowledge tables and LangGraph's checkpoint tables" || { bad "ai migrations in the image"; tail -5 "$tmp/migrate.log"; }
  image_contract demo:dev "${env_args[@]}"
  # Swagger UI in the production image: the page, and its JavaScript served by WhiteNoise (no CDN).
  local dc="$pre-docs" dport=$((20000 + RANDOM % 20000)) docs asset
  docker run -d --name "$dc" --read-only --tmpfs /tmp --cap-drop ALL -p "127.0.0.1:$dport:8080" "${env_args[@]}" demo:dev >/dev/null \
    && cleanups=("docker rm -f $dc" ${cleanups[@]+"${cleanups[@]}"})
  for _ in $(seq 1 50); do curl -fsS "localhost:$dport/healthz" >/dev/null 2>&1 && break; sleep 0.2; done
  docs=$(curl -s "localhost:$dport/api/docs/")
  asset=$(grep -oE '/static/drf_spectacular_sidecar/swagger-ui-dist/swagger-ui-bundle[^"]*\.js' <<<"$docs" | head -1)
  [ -n "$asset" ] && [ "$(curl -s -o /dev/null -w '%{http_code}' "localhost:$dport$asset")" = 200 ] \
    && [ "$(curl -s "localhost:$dport/api/schema/?format=json" | jq -r .info.title)" = "demo API" ] \
    && ok "the image serves Swagger UI at /api/docs/ with its own assets, for the OpenAPI schema at /api/schema/" || bad "swagger UI in the image (asset: ${asset:-none})"
  docker rm -f "$dc" >/dev/null
  local w="$pre-worker" age code
  docker run -d --name "$w" --read-only --tmpfs /tmp --cap-drop ALL "${env_args[@]}" demo:dev worker >/dev/null && cleanups=("docker rm -f $w" ${cleanups[@]+"${cleanups[@]}"})
  sleep 15
  age=$(docker exec "$w" python -c "import os,time; print(int(time.time() - os.path.getmtime('/tmp/celery-worker-alive')))" 2>/dev/null)
  [ -n "$age" ] && [ "$age" -lt 30 ] && ok "the Celery worker connects to Valkey and keeps its liveness file fresh (${age}s old)" || { bad "celery worker liveness"; docker logs "$w" 2>&1 | tail -10; }
  docker stop -t 30 "$w" >/dev/null; code=$(docker inspect -f '{{.State.ExitCode}}' "$w")
  docker logs "$w" 2>&1 | grep -q 'SecurityWarning' && bad "Celery warns about the image's user" || ok "no Celery security warnings (named non-root user)"
  [ "$code" = 0 ] && ok "the worker shuts down warm on SIGTERM and exits 0" || bad "worker exit code $code"
  # Flower shows task arguments and can control workers: under production settings it starts only with
  # credentials, serves its UI behind them, and is read-only.
  docker run --rm --read-only --tmpfs /tmp --cap-drop ALL "${env_args[@]}" demo:dev flower > "$tmp/flower.log" 2>&1; code=$?
  [ "$code" = 2 ] && grep -q 'FLOWER_BASIC_AUTH' "$tmp/flower.log" && ok "flower refuses to start without credentials under production settings (exit 2)" \
    || { bad "flower without credentials: exit $code"; tail -5 "$tmp/flower.log"; }
  local fl="$pre-flower" fport=$((20000 + RANDOM % 20000)) fcodes="" fmem
  http() { curl -s -o /dev/null -w '%{http_code}' "$@"; }
  docker run -d --name "$fl" --read-only --tmpfs /tmp --cap-drop ALL --memory 384m -p "127.0.0.1:$fport:5555" -e FLOWER_BASIC_AUTH=ops:selftest-only -e FLOWER_MAX_TASKS=10000 "${env_args[@]}" demo:dev flower >/dev/null \
    && cleanups=("docker rm -f $fl" ${cleanups[@]+"${cleanups[@]}"})
  for _ in $(seq 1 60); do [ "$(http "localhost:$fport/healthcheck")" = 200 ] && break; sleep 0.5; done
  fcodes="$(http "localhost:$fport/healthcheck") $(http "localhost:$fport/") $(http -u ops:wrong "localhost:$fport/") $(http -u ops:selftest-only "localhost:$fport/")"
  fcodes="$fcodes $(http -u ops:selftest-only "localhost:$fport/api/workers") $(http -u ops:selftest-only -X POST "localhost:$fport/api/worker/shutdown/none")"
  fmem=$(docker stats --no-stream --format '{{.MemUsage}}' "$fl" 2>/dev/null)
  [ "$fcodes" = "200 401 401 200 200 403" ] && ok "flower in the image: health check open, UI and API behind the credentials, control refused (read-only); ${fmem:-?} of the pod's 384 MiB limit" \
    || { bad "flower in the image: got '$fcodes' (health, no auth, wrong password, auth, API, shutdown)"; docker logs "$fl" 2>&1 | tail -8; }
  docker rm -f "$fl" >/dev/null

  [ -f infrastructure/persistence/identity/models.py ] && [ -f components/identity/infrastructure/repositories/users.py ] && [ -f components/identity/domain/model/user.py ] && [ ! -e components/identity/infrastructure/persistence ] \
    && ok "ORM models live in infrastructure/persistence/<module>/; the module's repository maps them to domain entities" || bad "django model layout"
  local M=infrastructure/persistence/identity
  cp $M/models.py "$tmp/models.bak"
  printf '    nickname = __import__("django.db.models", fromlist=["x"]).CharField(max_length=40, default="")\n' >> $M/models.py
  if quiet scripts/check.sh migrations; then bad "model change without a migration (not caught)"; else ok "a model change without its migration is caught (makemigrations --check)"; fi
  cp "$tmp/models.bak" $M/models.py
  cp config/settings/prod.py "$tmp/prod.bak"; printf '\nSECURE_HSTS_SECONDS = 0\n' >> config/settings/prod.py
  if quiet scripts/check.sh deploycheck; then bad "insecure production setting (not caught)"; else ok "an insecure production setting is caught (check --deploy)"; fi
  cp "$tmp/prod.bak" config/settings/prod.py
  local A="uv run pytest tests/architecture -q -p no:cacheprovider"
  plant "non-atomic concurrent index migration" $M/migrations/0002_idx.py \
    $'from django.contrib.postgres.operations import AddIndexConcurrently\nclass Migration:\n    operations = [AddIndexConcurrently("m", None)]' $A
  plant "irreversible data migration"          $M/migrations/0003_data.py \
    $'from django.db import migrations\nclass Migration:\n    operations = [migrations.RunPython(lambda a, s: None)]' $A
  plant "application layer imports ORM models"  components/identity/application/use_cases/x.py 'from infrastructure.persistence.identity.models import User' $A
  plant "application imports a model provider SDK" components/knowledge/application/use_cases/llm.py "import openai" scripts/check.sh arch
  plant "domain layer imports ORM models"       components/identity/domain/model/x.py 'from infrastructure.persistence.identity import models' $A
  mkdir -p components/billing/application components/billing/infrastructure && touch components/billing/__init__.py
  plant "a module imports another module's models" components/billing/infrastructure/repositories/x.py 'from infrastructure.persistence.identity.models import User' $A
  rm -rf components/billing
  plant "models import module code"             $M/x.py 'from components.identity.domain.user import User' $A
  quiet scripts/new-module.sh orders --domain --persistence && [ -f infrastructure/persistence/orders/apps.py ] && quiet scripts/check.sh \
    && ok "new-module --persistence adds a module and its ORM app (installed automatically) that pass the whole gate" || { bad "new-module --persistence + gate"; show_log; }
  printf 'six==1.17.0\n' >> requirements/base.txt
  if quiet scripts/check.sh requirements; then bad "hand-edited requirements/ (not caught)"; else ok "requirements/ out of sync with uv.lock is caught"; fi
  git checkout -q requirements/base.txt
  unset DATABASE_URL REDIS_URL CELERY_BROKER_URL
  cd "$here" || return
}

section_flask() {
  echo "== flask (--framework flask + postgres)"
  command -v uv >/dev/null 2>&1 || { skip "flask (uv not installed)"; return; }
  local p="$tmp/fl"; scaffold --framework flask --addons postgres --name demo "$p"; cd "$p" || return
  grep -q '^    "psycopg\[binary\]' pyproject.toml && [ -f .claude/rules/flask.md ] && [ ! -e components/main.py ] \
    && ok "flask + postgres: database driver enabled, Flask rules, no stdlib server" || bad "flask layout"
  gitinit
  quiet uv lock && quiet scripts/requirements.sh && ok "uv lock, and requirements/ generated from it" || { bad "uv lock / requirements"; show_log; }
  quiet scripts/install-tools.sh || { bad "install-tools"; show_log; }
  commit_all
  gate_clean
  image_contract demo:dev
  image_api_docs demo:dev
  expect="mimetype not found" plant_edit "a response that doesn't match the API contract fails the tests" config/app.py \
    's/Response\("ok\\n", mimetype="text\/plain"\)/Response(\x27{"ok": true}\x27, mimetype="application\/json")/' scripts/check.sh test
  expect="INTEGRITY MISMATCH" plant_edit "a swagger-ui-dist download that doesn't match the pinned integrity is refused" scripts/swagger_ui.py \
    's/^INTEGRITY = "sha512-./INTEGRITY = "sha512-A/m' scripts/check.sh install
  cd "$here" || return
}

# ------------------------------------------------------------------------------------------
section_encore() {
  echo "== encore (--framework encore: Encore v2, self-hosted)"
  local nv; nv=$(node -p 'process.versions.node.split(".")[0]' 2>/dev/null || echo 0)
  [ "$nv" -ge 26 ] 2>/dev/null || { skip "encore (needs Node 26+; found $(node --version 2>/dev/null || echo none))"; return; }
  [ "$(id -u)" != 0 ] || { skip "encore (Encore's local Postgres refuses to run as root)"; return; }
  command -v docker >/dev/null 2>&1 && docker info >/dev/null 2>&1 || { skip "encore (docker not running)"; return; }
  local p="$tmp/enc" pre="selftest-enc-$$"; scaffold --framework encore --deploy k8s --name demo "$p"; cd "$p" || return
  [ -f services/api/encore.service.json ] && [ -f gateways/public/encore.gateway.json ] && [ -f deploy/k8s/overlays/local/encore-infra.json ] \
    && [ -f .claude/rules/encore.md ] && [ ! -e src ] && [ ! -e Dockerfile ] && [ ! -e compose.yml ] \
    && ok "encore layout: a service package, a public gateway, committed infra configs; no stdlib server or compose" || bad "encore layout"
  grep -q 'DISABLE_ENCORE_TELEMETRY=1' scripts/check.sh && grep -q 'DISABLE_ENCORE_TELEMETRY=1' scripts/container.sh && grep -q 'DISABLE_ENCORE_TELEMETRY=1' scripts/encore-infra.sh \
    && ok "every script that runs the Encore CLI turns its telemetry off" || bad "encore telemetry not disabled everywhere"
  gitinit
  quiet npm install --no-audit --no-fund && (cd services/api && quiet npm install --no-audit --no-fund) && ok "npm install (root tooling + the api service)" || { bad "npm install"; show_log; cd "$here"; return; }
  quiet scripts/install-tools.sh && [ -x .tools/bin/encore ] && ok "install-tools adds the pinned Encore CLI for an Encore app" || { bad "install-tools"; show_log; }
  commit_all
  gate_clean

  start_services "$pre"
  docker run --rm --network "$svc_net" demo-migrate:dev -path /migrations/api \
    -database "postgres://app:local-only@$pre-pg:5432/app?sslmode=disable" up 2>&1 | grep -q 'create_notes' \
    && ok "the migrations image applies the service's migrations (golang-migrate)" || bad "migrations image"
  jq --arg h "$pre-pg:5432" '.sql_servers[0].host = $h' deploy/k8s/overlays/local/encore-infra.json > "$tmp/infra.json"
  local c="$pre-app" port=$((20000 + RANDOM % 20000)) code took
  docker run -d --name "$c" --network "$svc_net" --read-only --tmpfs /tmp --cap-drop ALL --security-opt no-new-privileges -p "127.0.0.1:$port:8080" \
    -v "$tmp/infra.json:/etc/encore/infra.json:ro" -e ENCORE_INFRA_CONFIG_PATH=/etc/encore/infra.json -e DATABASE_PASSWORD=local-only \
    -e ENCORE_SERVICE_AUTH_KEY="selftest-$(od -An -N16 -tx1 /dev/urandom | tr -d ' \n')" demo:dev >/dev/null && cleanups=("docker rm -f $c" ${cleanups[@]+"${cleanups[@]}"})
  for _ in $(seq 1 60); do [ "$(curl -s -o /dev/null -w '%{http_code}' "localhost:$port/readyz")" = 200 ] && break; sleep 0.5; done
  local h r n post list
  h=$(curl -s -o /dev/null -w '%{http_code}' "localhost:$port/healthz"); r=$(curl -s -o /dev/null -w '%{http_code}' "localhost:$port/readyz")
  n=$(curl -s -o /dev/null -w '%{http_code}' "localhost:$port/nope")
  post=$(curl -s -o /dev/null -w '%{http_code}' -X POST -H 'content-type: application/json' -d '{"body":"hello"}' "localhost:$port/api/notes")
  list=$(curl -s "localhost:$port/api/notes")
  [ "$h $r $n" = "200 200 404" ] && ok "self-hosted image: /healthz and /readyz through the gateway, unknown paths 404 (read-only root, no capabilities)" || bad "self-hosted health: $h $r $n"
  [ "$post" = 201 ] && grep -q '"hello"' <<<"$list" && ok "self-hosted image reads and writes Postgres through the infra config" || bad "self-hosted notes: POST $post, list $list"
  api_docs "http://localhost:$port"
  [ "$(curl -s -o /dev/null -w '%{http_code}' -X POST -H 'content-type: application/json' -d '{"text":"x"}' "localhost:$port/api/notes")" = 400 ] \
    && ok "the image refuses a request body the API contract doesn't allow (400)" || bad "contract request validation in the image"
  took=$(date +%s); docker stop -t 30 "$c" >/dev/null; took=$(($(date +%s) - took)); code=$(docker inspect -f '{{.State.ExitCode}}' "$c")
  [ "$code" = 0 ] && [ "$took" -lt 15 ] && ok "SIGTERM drains and exits 0 (${took}s)" || bad "SIGTERM: exit $code after ${took}s"
  case "$(docker image inspect -f '{{.Config.User}}' demo:dev)" in ''|0|0:*|root|root:*) bad "image runs as root" ;; [0-9]*) ok "image runs as a numeric non-root user" ;; *) bad "image user not numeric" ;; esac
  unset DATABASE_URL REDIS_URL CELERY_BROKER_URL

  plant "a service imports another service's files" services/billing/x.ts "import { app } from '../api/app.ts'; export const a = app;" scripts/check.sh arch
  rmdir services/billing 2>/dev/null
  plant "domain imports a framework"          services/api/src/modules/notes/domain/model/x.ts "import express from 'express'; export const e = express;" scripts/check.sh arch
  expect="must NOT have additional properties" plant_edit "a response that doesn't match the API contract fails the tests" services/api/src/modules/notes/api/routes.ts \
    's/json\(result\.note\)/json({ ...result.note, created: true })/' scripts/check.sh test
  cp deploy/encore/local.json "$tmp/local.json.bak"
  jq '.cors.allow_origins_without_credentials = ["*"]' "$tmp/local.json.bak" > deploy/encore/local.json
  if quiet scripts/encore-infra.sh --check; then bad "CORS \"*\" (not caught)"; else grep -q 'allows any origin' "$tmp/last.log" && ok "a \"*\" CORS policy is refused" || { bad "CORS \"*\" message"; show_log; }; fi
  jq '.gateways.public.origins = ["*"]' "$tmp/local.json.bak" > deploy/encore/local.json
  if quiet scripts/encore-infra.sh --check; then bad "gateway without its own URL (not caught)"; else grep -q 'its own URL first' "$tmp/last.log" && ok "a gateway's origins must start with its own URL (\"*\" only as the catch-all after it)" || { bad "origins message"; show_log; }; fi
  cp "$tmp/local.json.bak" deploy/encore/local.json
  cp gateways/public/encore.gateway.json "$tmp/gw.bak"
  jq '.expose += [{"service": "api", "path": "/internal/{*rest}"}]' "$tmp/gw.bak" > gateways/public/encore.gateway.json
  if quiet scripts/check.sh image; then bad "route exposed without regenerating the infra config (not caught)"; else grep -q 'out of date' "$tmp/last.log" && ok "a newly exposed route must be committed to the infra config (review sees it)" || { bad "stale infra message"; show_log; }; fi
  cp "$tmp/gw.bak" gateways/public/encore.gateway.json
  cd "$here" || return
}

# ------------------------------------------------------------------------------------------
section_react() {
  echo "== react (--framework react: a single-page app on Vite, served by nginx)"
  command -v npm >/dev/null 2>&1 || { skip "react (node/npm not installed)"; return; }
  node -e 'process.exit(Number(process.versions.node.split(".")[0]) >= 26 ? 0 : 1)' 2>/dev/null \
    || { skip "react (needs Node 26+; found $(node --version 2>/dev/null || echo none))"; return; }
  local p="$tmp/react"; scaffold --framework react --name demo "$p"; cd "$p" || return
  grep -q "Scaffolded 'demo' (typescript/react," "$tmp/scaffold.log" && ok "--framework react means TypeScript" || bad "react implies typescript"
  [ -f src/main.tsx ] && [ -f src/app/composition.ts ] && [ -f src/modules/notes/index.ts ] && [ -f src/modules/notes/domain/note.ts ] \
    && [ -f src/modules/notes/application/ports/notes.ts ] && [ -f src/modules/notes/application/providers/index.ts ] && [ -f src/modules/notes/infrastructure/httpNotes.ts ] \
    && [ -f src/modules/notes/presentation/NotesPage.tsx ] && [ -f src/modules/shared_kernel/index.ts ] && [ -f docker/nginx.conf ] && [ -x docker/entrypoint.sh ] \
    && [ -f docs/architecture/frontend.md ] && [ -f .claude/rules/react.md ] && [ -f .claude/rules/typescript.md ] && [ ! -e src/main.ts ] && [ ! -e tsconfig.build.json ] \
    && grep -q '<title>demo</title>' index.html \
    && ok "the layout: a shell (main.tsx, app/), a module with domain, application, infrastructure and presentation, an nginx image; no Node server" || bad "react layout"
  gitinit
  info "node $(node --version), npm $(npm --version)"
  quiet npm install --ignore-scripts --no-audit --no-fund && ok "npm install" || { bad "npm install"; show_log; return; }
  quiet scripts/install-tools.sh || { bad "install-tools"; show_log; }
  commit_all
  gate_clean
  quiet npm run -s build && [ -f dist/index.html ] && ls dist/assets/*.js >/dev/null 2>&1 && ok "vite build writes dist/ with hashed assets" || { bad "vite build"; show_log; }
  rm -rf dist
  quiet scripts/new-module.sh orders --domain && [ -d src/modules/orders/presentation ] && quiet scripts/check.sh \
    && ok "new-module creates a module (with presentation/) that passes the whole gate" || { bad "new-module + gate"; show_log; }
  rm -rf src/modules/orders

  # The image: the runtime contract, then what a frontend adds to it.
  image_contract demo:dev
  if docker image inspect demo:dev >/dev/null 2>&1; then
    local c="selftest-react-$$" port=$((20000 + RANDOM % 20000)) u asset got
    u="localhost:$port"
    http() { curl -s -o /dev/null -w '%{http_code}' "$@"; }
    header() { curl -sI "${@:2}" | tr -d '\r' | grep -i "^$1:" | cut -d' ' -f2-; }
    docker run -d --name "$c" --read-only --tmpfs /tmp --cap-drop ALL -e API_BASE_URL=https://api.example.com/v1 -p "127.0.0.1:$port:8080" demo:dev >/dev/null \
      && cleanups=("docker rm -f $c" ${cleanups[@]+"${cleanups[@]}"})
    for _ in $(seq 1 50); do [ "$(http "$u/healthz")" = 200 ] && break; sleep 0.2; done
    [ "$(curl -s "$u/config.json")" = '{"apiBaseUrl":"https://api.example.com/v1"}' ] && [ "$(header cache-control "$u/config.json")" = no-store ] \
      && ok "the image serves its runtime configuration from the environment at /config.json, never cached" || bad "runtime config: $(curl -s "$u/config.json")"
    got="$(http "$u/") $(http -H 'Accept: text/html,application/xhtml+xml' "$u/orders/42") $(http -H 'Accept: application/json' "$u/orders/42") $(http -H 'Accept: text/html' "$u/assets/nope.js")"
    [ "$got" = "200 200 404 404" ] && ok "a browser asking for a page gets the app (client-side routes survive a reload); anything else that isn't a file gets a 404" \
      || bad "page routing: got '$got' (page, deep link as a browser, deep link as a script, missing asset)"
    asset=$(curl -s "$u/" | grep -oE '/assets/[^"]+\.js' | head -1)
    [ -n "$asset" ] && [ "$(http "$u$asset")" = 200 ] && [ "$(header cache-control "$u$asset")" = "public, max-age=31536000, immutable" ] && [ "$(header cache-control "$u/")" = no-cache ] \
      && ok "hashed assets are cached for good; the page itself is never cached" || bad "cache headers (asset: ${asset:-none})"
    header content-security-policy "$u/" | grep -q "default-src 'self'" && [ "$(header x-content-type-options "$u$asset")" = nosniff ] && [ "$(header x-frame-options "$u/nope")" = DENY ] \
      && ok "security headers on every response: page, asset and 404 (the CSP allows scripts and styles from this origin only)" || bad "security headers"
    [ "$(header x-request-id -H 'X-Request-ID: abc-123' "$u/")" = abc-123 ] && header x-request-id -H 'X-Request-ID: not valid"}' "$u/" | grep -qE '^[0-9a-f]{32}$' \
      && ok "a valid X-Request-ID is kept and returned; an invalid one is replaced" || bad "request IDs"
    docker stop -t 15 "$c" >/dev/null
    docker logs "$c" 2>&1 | jq -es 'length > 3 and all(.[]; type == "object")
        and any(.[]; .msg == "request" and .route == "/assets/*" and (.duration_ms | type) == "number" and (.request_id | length) > 0)
        and (any(.[]; .route == "/healthz") | not) and (tostring | contains("orders/42") | not)' >/dev/null \
      && ok "every log line is JSON; a request line has its ID, its route (never the raw path) and a duration; health probes aren't logged" \
      || { bad "request logs"; docker logs "$c" 2>&1 | head -5; }
    docker rm -f "$c" >/dev/null
    docker run --rm --read-only --tmpfs /tmp --cap-drop ALL -e 'API_BASE_URL=x","admin":"true' demo:dev >"$tmp/last.log" 2>&1
    expect_exit "an API_BASE_URL that would break out of the config file is refused at startup" 2 $?
  else skip "react image checks (the gate didn't build demo:dev)"; fi

  # The frontend rules (docs/architecture/frontend.md): architecture tests for imports, lint for browser APIs.
  local N=src/modules/notes A="npm run -s test:arch" L="npm run -s lint"
  expect="presentation/x.ts:1 imports ../infrastructure/memoryNotes" plant "a component imports infrastructure" $N/presentation/x.ts \
    $'import { memoryNotes } from \'../infrastructure/memoryNotes\';\nexport const y = memoryNotes;' $A
  expect="presentation/x.ts:1 imports ../domain/note" plant "a component imports the domain (the application re-exports what it may name)" $N/presentation/x.ts \
    $'import type { Note } from \'../domain/note\';\nexport type Y = Note;' $A
  expect="no-restricted-globals" plant "a component calls fetch" $N/presentation/x.ts "export const load = () => fetch('/api/notes');" $L
  expect="no-restricted-properties" plant "a component reads window.localStorage" $N/presentation/x.ts "export const token = () => window.localStorage.getItem('t');" $L
  expect="no-restricted-globals" plant "a use case reads localStorage" $N/application/x.ts "export const token = () => localStorage.getItem('t');" $L
  expect="application/x.ts:1 imports react" plant "a use case imports React" $N/application/x.ts $'import { useState } from \'react\';\nexport const y = useState;' $A
  expect="domain/x.ts:1 imports react" plant "the domain imports React" $N/domain/x.ts $'import { useState } from \'react\';\nexport const y = useState;' $A
  expect="src/app/x.ts:1 imports ../modules/notes/application/service" plant "the shell reaches past a module's index.ts" src/app/x.ts \
    $'import { notesService } from \'../modules/notes/application/service\';\nexport const y = notesService;' $A
  expect="presentation/x.ts:1 imports ../../../app/App" plant "a module imports the shell" $N/presentation/x.ts $'import { App } from \'../../../app/App\';\nexport const y = App;' $A
  expect="no-restricted-imports" plant "a Node built-in in browser code" $N/infrastructure/x.ts $'import { readFileSync } from \'node:fs\';\nexport const y = readFileSync;' $L
  printf "export const load = () => fetch('/api/notes');\n" > $N/infrastructure/ok.ts
  quiet $L && ok "fetch is allowed where it belongs: a module's infrastructure" || { bad "fetch refused in infrastructure"; show_log; }
  rm -f $N/infrastructure/ok.ts
  plant "type error (strict tsc)"              src/modules/shared_kernel/x.ts "export const n: number = 'one';" scripts/check.sh types
  expect="says what is wrong with an empty note" plant_edit "a use case that stops applying the domain's rule fails the component test" $N/application/service.ts \
    's/if \(!parsed\.ok\) return parsed;/if (!parsed.ok) return { ok: true, note: await gateway.add(input) };/' npm run -s test
  plant "untested code below the coverage floor" src/modules/shared_kernel/calc.ts "$(for i in 1 2 3 4 5 6; do printf 'export function tier%s(n: number): number {\n  if (n > 3) return 1;\n  if (n > 2) return 2;\n  if (n > 1) return 3;\n  return 4;\n}\n' "$i"; done)" scripts/check.sh test
  cd "$here" || return
}
section_ruby() {
  echo "== ruby (--framework rails: Rails API on Postgres)"
  ruby -e 'exit(Gem::Version.new(RUBY_VERSION) >= Gem::Version.new("4.0") ? 0 : 1)' 2>/dev/null \
    || { skip "ruby (needs Ruby 4.0+; found $(ruby -e 'print RUBY_VERSION' 2>/dev/null || echo none))"; return; }
  command -v docker >/dev/null 2>&1 && docker info >/dev/null 2>&1 || { skip "ruby (docker not running: the suite needs Postgres)"; return; }
  local p="$tmp/rb" pre="selftest-rb-$$"; scaffold --lang ruby --deploy k8s --name demo "$p"; cd "$p" || return
  grep -q 'added for rails: postgres' "$tmp/scaffold.log" && ok "--lang ruby means Rails, and brings the postgres rules" || bad "ruby implies rails + postgres"
  [ -f app/modules/notes.rb ] && [ -f app/modules/notes/infrastructure/repositories/note_record.rb ] && [ -f app/modules/notes/domain/model/note.rb ] \
    && [ -f test/modules/notes/unit/service_test.rb ] && [ -f test/modules/notes/integration/api_test.rb ] && [ -f .claude/rules/ruby.md ] \
    && [ -f compose.yml ] && [ -f .env.example ] && [ ! -e config/master.key ] && [ ! -e config/credentials.yml.enc ] && grep -q '^module Demo$' config/application.rb \
    && ok "§3 layout: modules in app/modules (records beside their repository), tests in test/modules/<m>/{unit,integration}; no credentials file" || bad "rails layout"
  [ -f deploy/k8s/components/rails-local/kustomization.yaml ] && grep -q 'components/rails-local' deploy/k8s/overlays/local/kustomization.yaml \
    && ! grep -q 'components/rails' deploy/k8s/overlays/prod/kustomization.yaml && ok "--deploy k8s adds local-only Rails settings" || bad "rails k8s component"
  gitinit
  start_services "$pre"
  export TEST_DATABASE_URL="${DATABASE_URL%/app}/app_test"
  { quiet bundle lock --add-platform x86_64-linux aarch64-linux && quiet bundle install; } && ok "bundle lock + install" || { bad "bundle"; show_log; cd "$here"; return; }
  grep -qE '^    (actiontext|actioncable|actionmailbox|activestorage) ' Gemfile.lock && bad "unused Rails frameworks are in Gemfile.lock" || ok "only the Rails frameworks the app loads are installed"
  quiet scripts/install-tools.sh || { bad "install-tools"; show_log; }
  commit_all
  gate_clean
  local env_args=(--network "$svc_net" -e "DATABASE_URL=postgresql://app:local-only@$pre-pg:5432/app" -e ALLOWED_HOSTS=localhost
    -e "SECRET_KEY_BASE=selftest-$(od -An -N48 -tx1 /dev/urandom | tr -d ' \n')")
  image_contract demo:dev "${env_args[@]}"
  image_api_docs demo:dev "${env_args[@]}"
  expect="Committee::InvalidResponse" plant_edit "a response that doesn't match the API contract fails the tests" app/modules/notes/mappers/note_json.rb \
    's/createdAt:/created_at:/' scripts/check.sh test
  expect="INTEGRITY MISMATCH" plant_edit "a swagger-ui-dist download that doesn't match the pinned integrity is refused" scripts/swagger_ui.rb \
    's/INTEGRITY = "sha512-./INTEGRITY = "sha512-A/' scripts/check.sh install

  plant "domain names Active Record"            app/modules/notes/domain/model/bad.rb $'module Notes\n  module Domain\n    module Model\n      class Bad < ActiveRecord::Base\n      end\n    end\n  end\nend' scripts/check.sh arch
  plant "application names its own infrastructure" app/modules/notes/application/use_cases/leak.rb $'module Notes\n  module Application\n    module UseCases\n      class Leak\n        def x = Infrastructure::Repositories::NoteRecord\n      end\n    end\n  end\nend' scripts/check.sh arch
  expect="its own infrastructure" plant "a controller names its module's infrastructure (driving adapters stay thin)" app/modules/notes/api/leak.rb $'module Notes\n  module Api\n    class Leak\n      def x = Infrastructure::Repositories::NoteRecord\n    end\n  end\nend' scripts/check.sh arch
  expect="a storage or network client" plant "a controller names Active Record" app/modules/notes/api/leak.rb $'module Notes\n  module Api\n    class Leak\n      def x = ActiveRecord::Base.connection\n    end\n  end\nend' scripts/check.sh arch
  plant "a layer name §3 doesn't list"          app/modules/notes/helpers/x.rb $'module Notes\n  module Helpers\n    X = 1\n  end\nend' scripts/check.sh arch
  rmdir app/modules/notes/helpers app/modules/notes/application/use_cases 2>/dev/null
  plant "a file that doesn't define the constant its path names" app/modules/notes/application/misnamed.rb $'module Notes\n  module Application\n    class Other\n    end\n  end\nend' scripts/check.sh autoload
  quiet scripts/new-module.sh billing --domain && quiet scripts/check.sh arch autoload \
    && ok "scripts/new-module.sh creates a module that passes the architecture tests" || { bad "new-module"; show_log; }
  plant "another module's internals are named"  app/modules/billing/application/charge.rb $'module Billing\n  module Application\n    class Charge\n      def x = Notes::Application::Service\n    end\n  end\nend' scripts/check.sh arch
  rm -rf app/modules/billing app/modules/billing.rb test/modules/billing
  printf 'class AddTitle < ActiveRecord::Migration[8.1]\n  def change = add_column(:notes, :title, :text)\nend\n' > db/migrate/20991231000000_add_title.rb
  if quiet scripts/check.sh schema; then bad "migration without its db/schema.rb change (not caught)"; else ok "a migration without its db/schema.rb change is caught"; fi
  rm -f db/migrate/20991231000000_add_title.rb; git checkout -q -- db/schema.rb
  unset DATABASE_URL REDIS_URL CELERY_BROKER_URL TEST_DATABASE_URL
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
  image_contract demo:dev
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
  expect="api/x.ts:1 imports ../infrastructure/repo.js" plant "api imports its module's infrastructure (driving adapters stay thin)" $M/billing/api/x.ts "import * as r from '../infrastructure/repo.js';" $A
  expect="api/x.ts:1 imports ../domain/note.js" plant "api imports its module's domain"  $M/billing/api/x.ts "import type { Note } from '../domain/note.js';" $A
  expect="workers/x.ts:1 imports pg" plant "a worker imports a database driver"          $M/billing/workers/x.ts "import pg from 'pg';" $A
  plant "unknown module folder"                $M/billing/utils/x.ts "export {};" $A
  rm -rf $M/billing $M/identity
  plant "type error (strict tsc)"              $M/shared_kernel/x.ts "export const n: number = 'one';" scripts/check.sh types
  plant "unused export (knip)"                 $M/shared_kernel/unused.ts "export const neverImported = 1;" scripts/check.sh deadcode
  # Enough untested code to fall below the floor however much the starter's own (tested) code grows.
  plant "untested code below the coverage floor" $M/shared_kernel/calc.ts "$(for i in 1 2 3 4; do printf 'export function tier%s(n: number): number {\n  if (n > 3) return 1;\n  if (n > 2) return 2;\n  if (n > 1) return 3;\n  return 4;\n}\n' "$i"; done)" scripts/check.sh test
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
  image_contract demo:dev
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
  expect="its own infrastructure" plant "api imports its module's infrastructure (driving adapters stay thin)" $M/billing/api/x.go "$(printf 'package api\nimport _ "%s/modules/billing/infrastructure"' "$P")" $A
  expect="its own domain" plant "api imports its module's domain"            $M/billing/api/x.go "$(printf 'package api\nimport _ "%s/modules/billing/domain"' "$P")" $A
  expect="a storage or network client" plant "a worker imports database/sql" $M/billing/workers/x.go $'package workers\nimport _ "database/sql"' $A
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
  image_contract demo:dev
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
  # The same dependency, written so that a scanner reading token by token would miss it.
  expect="uses crate::infrastructure::db" plant "application uses infrastructure in a grouped use" crates/billing/src/application/x.rs 'use crate::{domain::Note, infrastructure::db};' $A
  expect="uses crate::infrastructure::db" plant "application uses infrastructure through super::" crates/billing/src/application/x.rs 'use super::super::infrastructure::db;' $A
  expect="uses sqlx" plant "domain uses an IO crate under another name"       crates/billing/src/domain/x.rs 'use sqlx as store;' $A
  expect="uses crate::infrastructure::db" plant "api uses infrastructure (driving adapters stay thin)" crates/billing/src/api/x.rs 'use crate::infrastructure::db;' $A
  expect="uses crate::domain::Note" plant "api uses the domain"                crates/billing/src/api/x.rs 'use crate::domain::Note;' $A
  expect="uses sqlx::PgPool" plant "a worker uses a storage crate"             crates/billing/src/workers.rs 'use sqlx::PgPool;' $A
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

# ------------------------------------------------------------------------------------------
# --deploy k8s, end to end on a throwaway k3d cluster. Isolation: a uniquely named cluster and a private
# KUBECONFIG, so neither your other clusters nor your current kubectl context are visible to this test.
section_deploy() {
  echo "== deploy (--deploy k8s on a throwaway k3d cluster)"
  command -v docker >/dev/null 2>&1 && docker info >/dev/null 2>&1 || { skip "deploy (docker not running)"; return; }
  local p="$tmp/k8s" cluster="aps-selftest-$$" ns=demo
  scaffold --lang go --addons postgres --deploy k8s --ci none --name demo --module example.com/demo "$p"; cd "$p" || return
  gitinit; commit_all
  quiet scripts/install-tools.sh kubectl k3d && ok "install-tools (trivy, kubectl, k3d)" || { bad "install-tools"; show_log; cd "$here"; return; }
  export PATH="$p/.tools/bin:$PATH" KUBECONFIG="$tmp/kubeconfig" K3D_CLUSTER="$cluster"; : > "$KUBECONFIG"
  # Stand-in for a laptop whose current context points at a real (say, production) cluster.
  kubectl config set-cluster prod-elsewhere --server=https://prod.invalid:6443 >/dev/null
  kubectl config set-context prod-elsewhere --cluster=prod-elsewhere >/dev/null && kubectl config use-context prod-elsewhere >/dev/null
  quiet scripts/check.sh iac && ok "rendered overlays and Dockerfile pass the trivy config scan" || { bad "iac on a clean scaffold"; show_log; }
  cp deploy/k8s/base/deployment.yaml "$tmp/dep.bak"
  perl -pe 's/allowPrivilegeEscalation: false/allowPrivilegeEscalation: true\n            privileged: true/' "$tmp/dep.bak" > deploy/k8s/base/deployment.yaml
  if quiet scripts/check.sh iac; then bad "privileged container (not caught)"; else ok "privileged container is caught by the iac step"; fi
  cp "$tmp/dep.bak" deploy/k8s/base/deployment.yaml
  cp Dockerfile "$tmp/df.bak"; sed 's/^USER .*/USER root/' "$tmp/df.bak" > Dockerfile
  if quiet scripts/check.sh iac; then bad "image running as root (not caught)"; else ok "Dockerfile running as root is caught by the iac step"; fi
  cp "$tmp/df.bak" Dockerfile

  # Cleanup is scoped to the cluster this test created, by name, whatever happens below.
  cleanups=("k3d cluster delete $cluster" ${cleanups[@]+"${cleanups[@]}"})
  quiet scripts/k8s.sh up && ok "scripts/k8s.sh up creates the cluster" || { bad "k8s.sh up"; show_log; cd "$here"; return; }
  [ "$(kubectl config current-context 2>/dev/null)" = prod-elsewhere ] && ok "creating the cluster leaves the current kubectl context alone" || bad "k8s.sh up switched the current context"
  if quiet scripts/k8s.sh deploy; then ok "scripts/k8s.sh deploy: database -> migrate Job -> web rollout"; else bad "k8s.sh deploy"; show_log; cd "$here"; return; fi
  local K="kubectl --context k3d-$cluster -n $ns"
  $K logs job/demo-migrate 2>/dev/null | grep -q 'no migrations yet' && ok "the migrate Job ran the image's migrate command" || bad "migrate job logs"
  $K port-forward svc/demo 18089:80 >/dev/null 2>&1 & local pf=$!
  local hz=""; for _ in $(seq 1 30); do hz=$(curl -fsS localhost:18089/healthz 2>/dev/null) && break; sleep 0.5; done; kill "$pf" 2>/dev/null; wait "$pf" 2>/dev/null
  [ "$hz" = ok ] && ok "the Service answers /healthz through a port-forward" || bad "port-forward /healthz"
  quiet $K run privileged --image=busybox --restart=Never --privileged -- true && bad "privileged pod admitted (Pod Security not enforced)" || ok "Pod Security 'restricted' rejects a privileged pod"

  # NetworkPolicy: long-lived probe pods, then a pause, because kube-router programs a new pod's
  # firewall a few seconds after it starts (a pod's very first packets are not yet filtered).
  local bb='busybox:1.37.0@sha256:5b0da975d434fb4475a57a353c505122dffbe8b066b7414a3a4391e20bc41028'
  probe_pod() { # probe_pod <namespace> <name> <labels-json>
    kubectl --context "k3d-$cluster" -n "$1" run "$2" --restart=Never --image="$bb" --overrides="$(jq -nc --arg img "$bb" --argjson l "$3" \
      '{apiVersion:"v1",metadata:{labels:$l},spec:{automountServiceAccountToken:false,terminationGracePeriodSeconds:0,securityContext:{runAsNonRoot:true,runAsUser:65534,seccompProfile:{type:"RuntimeDefault"}},containers:[{name:"p",image:$img,command:["sleep","600"],securityContext:{allowPrivilegeEscalation:false,capabilities:{drop:["ALL"]}}}]}}')" >/dev/null
  }
  kubectl --context "k3d-$cluster" create namespace other >/dev/null
  probe_pod "$ns" p-app '{"app.kubernetes.io/name":"demo"}'; probe_pod "$ns" p-none '{"role":"probe"}'; probe_pod other p-other '{"role":"probe"}'
  kubectl --context "k3d-$cluster" wait --for=condition=Ready -n "$ns" pod/p-app pod/p-none --timeout=120s >/dev/null
  kubectl --context "k3d-$cluster" wait --for=condition=Ready -n other pod/p-other --timeout=120s >/dev/null
  sleep 15
  local pg web; pg=$($K get pod postgres-0 -o jsonpath='{.status.podIP}'); web=$($K get pod -l app.kubernetes.io/component=web -o jsonpath='{.items[0].status.podIP}')
  reach() { # reach <namespace> <pod> <allow|deny> <description> <command>
    local got=deny word=blocked; kubectl --context "k3d-$cluster" -n "$1" exec "$2" -- sh -c "$5" >/dev/null 2>&1 && got=allow
    [ "$3" = allow ] && word=allowed
    [ "$got" = "$3" ] && ok "netpol: $4 is $word" || bad "netpol: $4 should be $word (got: $got)"
  }
  reach "$ns" p-app  allow "app pod -> postgres:5432"           "nc -z -w 3 postgres 5432"
  reach "$ns" p-app  allow "app pod -> cluster DNS"             "nslookup kubernetes.default.svc.cluster.local"
  reach "$ns" p-app  deny  "app pod -> the internet"            "nc -z -w 3 1.1.1.1 443"
  reach "$ns" p-none deny  "other pod in the namespace -> postgres" "nc -z -w 3 $pg 5432"
  reach "$ns" p-none deny  "other pod in the namespace -> DNS"  "nslookup -timeout=3 kubernetes.default.svc.cluster.local"
  reach other p-other deny "another namespace -> web pod"       "nc -z -w 3 $web 8080"
  reach other p-other deny "another namespace -> postgres"      "nc -z -w 3 $pg 5432"
  reach other p-other allow "another namespace -> the internet (control: no policy there)" "nc -z -w 3 1.1.1.1 443"

  # A failing migration stops the deploy and leaves the running version serving.
  local before after; before=$($K get deploy demo -o jsonpath='{.spec.template.spec.containers[0].image}')
  cp cmd/server/main.go "$tmp/main.bak"
  perl -0pe 's|logger.Info\("migrate: no migrations yet"\) // wire your migration tool here\n\t\treturn nil|return errors.New("selftest: migration failed")|' "$tmp/main.bak" > cmd/server/main.go
  grep -q 'selftest: migration failed' cmd/server/main.go || bad "could not plant a failing migration"
  if quiet scripts/k8s.sh deploy; then bad "deploy with a failing migration succeeded"
  else
    after=$($K get deploy demo -o jsonpath='{.spec.template.spec.containers[0].image}')
    grep -q 'selftest: migration failed' "$tmp/last.log" && [ "$before" = "$after" ] \
      && ok "a failing migration stops the deploy, prints the Job's logs, and the old version keeps serving" || { bad "failed-migration handling"; show_log; }
  fi
  cp "$tmp/main.bak" cmd/server/main.go

  # Django + Celery in the same cluster: Postgres and Valkey, then migrate, then web + worker + beat.
  if command -v uv >/dev/null 2>&1; then
    local dj="$tmp/k8s-dj" D="kubectl --context k3d-$cluster -n demo-dj"
    scaffold --framework django --deploy k8s --ci none --name demo-dj "$dj"; cd "$dj" || return
    cp -R "$p/.tools" .tools; gitinit; quiet uv lock || { bad "uv lock (django)"; show_log; }; commit_all
    if quiet scripts/k8s.sh deploy; then ok "django deploy: postgres + valkey -> migrate Job -> web, worker, beat, flower"; else bad "django k8s deploy"; show_log; fi
    $D logs job/demo-dj-migrate 2>/dev/null | grep -q 'identity.0001_initial' && ok "the migrate Job applied the Django migrations to Postgres" || bad "django migrate job"
    [ "$($D get deploy demo-dj-worker demo-dj-beat -o jsonpath='{.items[*].status.readyReplicas}')" = "1 1" ] && ok "worker and beat are running (beat: one replica)" || bad "worker/beat not ready"
    [ "$($D get deploy demo-dj-flower -o jsonpath='{.status.readyReplicas}')" = 1 ] && ok "flower is running in the local cluster, with the local overlay's credentials" \
      || { bad "flower not ready"; $D logs deploy/demo-dj-flower 2>&1 | tail -8; }
    $D port-forward svc/demo-dj 18088:80 >/dev/null 2>&1 & local pf2=$!
    local rz=""; for _ in $(seq 1 30); do rz=$(curl -s -o /dev/null -w '%{http_code}' localhost:18088/readyz 2>/dev/null); [ "$rz" = 200 ] && break; sleep 0.5; done; kill "$pf2" 2>/dev/null; wait "$pf2" 2>/dev/null
    [ "$rz" = 200 ] && ok "django /readyz is 200 in the cluster (database reachable through the NetworkPolicy)" || bad "django readyz in cluster: $rz"
    sleep 40
    [ "$($D get pods -l app.kubernetes.io/component=worker -o jsonpath='{.items[0].status.containerStatuses[0].restartCount}')" = 0 ] \
      && ok "the worker's liveness probe passes (no restarts)" || bad "worker restarted"
    cd "$p" || return
  else skip "django deploy (uv not installed)"; fi

  # Encore, self-hosted in the same cluster: migrations image -> Job, infra config from a ConfigMap.
  local nv; nv=$(node -p 'process.versions.node.split(".")[0]' 2>/dev/null || echo 0)
  if [ "$nv" -ge 26 ] 2>/dev/null && [ "$(id -u)" != 0 ]; then
    local en="$tmp/k8s-enc" EN="kubectl --context k3d-$cluster -n demo-enc"
    scaffold --framework encore --deploy k8s --ci none --name demo-enc "$en"; cd "$en" || return
    cp -R "$p/.tools" .tools; gitinit
    { quiet npm install --no-audit --no-fund && (cd services/api && quiet npm install --no-audit --no-fund) && quiet scripts/install-tools.sh; } || { bad "encore install"; show_log; }
    commit_all
    if quiet scripts/k8s.sh deploy; then ok "encore deploy: postgres -> migrations Job -> app (infra config from a ConfigMap)"
    else bad "encore k8s deploy"; show_log; $EN get pods,svc,endpointslices -o wide 2>&1 | sed 's/^/        /'; fi
    $EN logs job/demo-enc-migrate 2>/dev/null | grep -q 'create_notes' && ok "the migrate Job ran golang-migrate with the service's migrations" || bad "encore migrate job"
    $EN port-forward svc/demo-enc 18087:80 >/dev/null 2>&1 & local pf3=$!
    local st=""; for _ in $(seq 1 30); do st=$(curl -s -o /dev/null -w '%{http_code}' localhost:18087/readyz 2>/dev/null); [ "$st" = 200 ] && break; sleep 0.5; done
    local made; made=$(curl -s -o /dev/null -w '%{http_code}' -X POST -H 'content-type: application/json' -d '{"body":"in k8s"}' localhost:18087/api/notes)
    kill "$pf3" 2>/dev/null; wait "$pf3" 2>/dev/null
    [ "$st" = 200 ] && [ "$made" = 201 ] && ok "encore /readyz and a write through the gateway work in the cluster" || bad "encore in cluster: readyz $st, POST $made"
    cd "$p" || return
  else skip "encore deploy (needs Node 26+ and a non-root user)"; fi

  # Rails in the same cluster: the image's `migrate` in the Job, then Puma behind the probes.
  if ruby -e 'exit(Gem::Version.new(RUBY_VERSION) >= Gem::Version.new("4.0") ? 0 : 1)' 2>/dev/null; then
    local rn="$tmp/k8s-rb" RN="kubectl --context k3d-$cluster -n demo-rb"
    scaffold --framework rails --deploy k8s --ci none --name demo-rb "$rn"; cd "$rn" || return
    cp -R "$p/.tools" .tools; gitinit
    { quiet bundle lock --add-platform x86_64-linux aarch64-linux && quiet scripts/install-tools.sh; } || { bad "rails lock"; show_log; }
    commit_all
    if quiet scripts/k8s.sh deploy; then ok "rails deploy: postgres -> migrate Job (bin/rails db:migrate) -> Puma"
    else bad "rails k8s deploy"; show_log; $RN get pods -o wide 2>&1 | sed 's/^/        /'; fi
    $RN port-forward svc/demo-rb 18088:80 >/dev/null 2>&1 & local pf4=$!
    local rs=""; for _ in $(seq 1 30); do rs=$(curl -s -o /dev/null -w '%{http_code}' localhost:18088/readyz 2>/dev/null); [ "$rs" = 200 ] && break; sleep 0.5; done
    local rmade; rmade=$(curl -s -o /dev/null -w '%{http_code}' -X POST -H 'content-type: application/json' -d '{"body":"in k8s"}' localhost:18088/api/notes)
    kill "$pf4" 2>/dev/null; wait "$pf4" 2>/dev/null
    [ "$rs" = 200 ] && [ "$rmade" = 201 ] && ok "rails /readyz and a write work in the cluster (host check passes the probes)" || bad "rails in cluster: readyz $rs, POST $rmade"
    cd "$p" || return
  else skip "rails deploy (needs Ruby 4.0+)"; fi
  quiet scripts/k8s.sh down && ok "scripts/k8s.sh down deletes the cluster" || bad "k8s.sh down"
  unset KUBECONFIG K3D_CLUSTER
  cd "$here" || return
}
# ------------------------------------------------------------------------------------------
section_cli() {
  echo "== cli: the aps command (cli/)"
  command -v go >/dev/null 2>&1 || { skip "cli (go toolchain not installed)"; return; }
  command -v jq >/dev/null 2>&1 || { skip "cli (jq not installed)"; return; }
  local gv; gv="$(go env GOVERSION 2>/dev/null | sed -E 's/^go1\.([0-9]+).*/\1/')"
  if [ -z "$gv" ] || [ "$gv" -lt 21 ] 2>/dev/null; then
    skip "cli ($(go env GOVERSION 2>/dev/null) can't fetch the pinned toolchain; needs Go >= 1.21)"; return
  fi
  # go.mod is at the repository root (so aps can embed the kit); the CLI's packages are ./cli/... and the
  # root package that embeds the kit.
  local bin="$tmp/cli-bin/aps" p="$tmp/cli" tools="$tmp/cli-tools" kitv d pkgs="./cli/... ."
  kitv="$(cat "$here/skills/agentic-project-standard/VERSION")"
  cd "$here" || return
  info "$(go version)"
  # The same checks the Go stack's gate runs, with the tool versions pinned in install-tools.sh.
  quiet go mod tidy -diff && ok "go.mod and go.sum are tidy" || { bad "go mod tidy -diff"; show_log; }
  # shellcheck disable=SC2086 # pkgs is a list of package patterns
  quiet go vet $pkgs && ok "go vet" || { bad "go vet"; show_log; }
  local pin_lint pin_vuln
  pin_lint=$(sed -n 's/^GOLANGCI=//p' "$here/skills/agentic-project-standard/starter/common/scripts/install-tools.sh")
  pin_vuln=$(sed -n 's/^GOVULNCHECK=//p' "$here/skills/agentic-project-standard/starter/common/scripts/install-tools.sh")
  if GOBIN="$tools" quiet go install "github.com/golangci/golangci-lint/v2/cmd/golangci-lint@$pin_lint" \
     && GOBIN="$tools" quiet go install "golang.org/x/vuln/cmd/govulncheck@$pin_vuln"; then
    # shellcheck disable=SC2086
    quiet "$tools/golangci-lint" run $pkgs && ok "golangci-lint $pin_lint (the Go stack's config, gofumpt included)" || { bad "golangci-lint"; show_log; }
    # shellcheck disable=SC2086
    quiet "$tools/govulncheck" $pkgs && ok "govulncheck $pin_vuln: no reachable vulnerabilities" || { bad "govulncheck"; show_log; }
  else bad "installing golangci-lint $pin_lint and govulncheck $pin_vuln"; show_log; fi
  # shellcheck disable=SC2086
  if quiet go test -race -count=1 -coverprofile="$tmp/cli-cover.out" -coverpkg=./cli/internal/modules/... $pkgs; then
    local total; total=$(go tool cover -func="$tmp/cli-cover.out" | awk '/^total:/ {gsub("%","",$3); print $3}')
    awk -v t="$total" 'BEGIN { exit (t + 0 >= 80) ? 0 : 1 }' && ok "unit and architecture tests pass with -race; coverage of internal/modules ${total}% (floor 80%)" || bad "coverage ${total}% is below the 80% floor"
  else bad "go test"; show_log; fi
  quiet go build -o "$bin" ./cli/cmd/aps && ok "builds the aps binary" || { bad "go build"; show_log; return; }

  echo "== cli: the kit"
  local v; v=$(cd "$tmp" && env -u APS_KIT_DIR "$bin" version --json)
  [ "$(jq -r '.cli + " " + .kit + " " + .kit_source' <<<"$v")" = "$kitv $kitv embedded" ] && ok "CLI version equals the kit's VERSION ($kitv), and the kit is the one embedded in aps" || bad "aps version: $v"
  v=$(cd "$tmp" && APS_KIT_DIR="$here" "$bin" --kit "$here/skills/agentic-project-standard" version --json)
  [ "$(jq -r '.kit_source' <<<"$v")" = flag ] && ok "--kit beats \$APS_KIT_DIR beats the embedded kit" || bad "precedence: $v"
  (cd "$tmp" && "$bin" --kit "$tmp" doctor >/dev/null 2>&1); expect_exit "a --kit that isn't a kit: usage error" 2 $?
  [ "$(cd "$tmp" && "$bin" --kit "$tmp" doctor --json 2>/dev/null | jq -r 'has("error")')" = true ] && ok "with --json, the error is a JSON document on stdout" || bad "--json error document"
  # The binary carries its kit: copied away from any checkout, with no kit to find, it scaffolds.
  mkdir -p "$tmp/lonely" && cp "$bin" "$tmp/lonely/aps"
  if (cd "$tmp/lonely" && env -u APS_KIT_DIR ./aps new --framework flask --addons postgres --ci gitlab "$p/embedded" >/dev/null 2>&1) \
     && [ -f "$p/embedded/config/readiness.py" ] && [ "$(jq -r .template.source "$p/embedded/.agentic-standard.json")" = embedded ]; then
    ok "the aps binary scaffolds from the kit embedded in it (no checkout needed)"
  else bad "scaffolding from the embedded kit"; fi

  echo "== cli: scaffold.sh and doctor.sh launch aps"
  # With no release of this VERSION published, a checkout with Go builds aps once and runs it.
  local lc="$tmp/launcher-cache" lr="$tmp/launcher-release" plat rel
  APS_CACHE_DIR="$lc" APS_RELEASE_BASE_URL="file://$lr" quiet "$here/scaffold.sh" --lang none --ci none "$p/launched" \
    && [ -x "$lc/aps/checkout/aps" ] && [ -f "$p/launched/scripts/check.sh" ] \
    && ok "in a checkout with Go, scaffold.sh builds aps from the checkout and scaffolds" || { bad "launcher: build from the checkout"; show_log; }
  # With no Go and no release, both stop with a message that says what to do.
  # A PATH with the tools the launcher uses, and no go (or gh).
  local nogo="$tmp/nogo-bin" t
  mkdir -p "$nogo"
  for t in bash sh env cat dirname uname mkdir mktemp rm mv touch find awk sed grep tar gzip curl sha256sum shasum; do
    command -v "$t" >/dev/null 2>&1 && ln -sf "$(command -v "$t")" "$nogo/$t"
  done
  PATH="$nogo" APS_CACHE_DIR="$tmp/empty-cache" APS_RELEASE_BASE_URL="file://$lr" "$here/scaffold.sh" --lang none "$p/nogo" >"$tmp/last.log" 2>&1; rs=$?
  [ "$rs" = 1 ] && grep -q 'Go 1.27 or later isn.t installed' "$tmp/last.log" && grep -q 'Install Go 1.27+ (https://go.dev/dl/)' "$tmp/last.log" && [ ! -e "$p/nogo" ] \
    && ok "with no Go and no release, scaffold.sh fails (exit 1) and says how to get aps" || { bad "launcher without Go or a release (exit $rs)"; show_log; }
  PATH="$nogo" APS_CACHE_DIR="$tmp/empty-cache" APS_RELEASE_BASE_URL="file://$lr" "$here/doctor.sh" . >"$tmp/last.log" 2>&1
  expect_exit "with no Go and no release, doctor.sh fails as a usage error" 2 $?
  # A release: downloaded, checked against checksums.txt, cached, run; a tampered one refused. (gh is kept
  # logged out, so the attestation isn't checked: these archives come from this test, not from a release.)
  case "$(uname -s)/$(uname -m)" in Linux/x86_64) plat=linux_amd64 ;; Linux/aarch64) plat=linux_arm64 ;; Darwin/arm64) plat=darwin_arm64 ;; Darwin/x86_64) plat=darwin_amd64 ;; esac
  rel="$lr/v$kitv"; mkdir -p "$rel" "$tmp/relbin" && cp "$bin" "$tmp/relbin/aps"
  (cd "$tmp/relbin" && tar -czf "$rel/aps_${kitv}_$plat.tar.gz" aps) && (cd "$rel" && aps_sum() { if command -v sha256sum >/dev/null; then sha256sum "$@"; else shasum -a 256 "$@"; fi; }; aps_sum "aps_${kitv}_$plat.tar.gz" > checksums.txt)
  local gh_off=(env -u GH_TOKEN -u GITHUB_TOKEN GH_CONFIG_DIR="$tmp/no-gh")
  "${gh_off[@]}" PATH="$nogo" APS_CACHE_DIR="$tmp/rel-cache" APS_RELEASE_BASE_URL="file://$lr" "$here/scaffold.sh" --lang none --ci none "$p/released" >"$tmp/last.log" 2>&1
  [ -f "$p/released/scripts/check.sh" ] && [ -f "$tmp/rel-cache/aps/$kitv/$plat/.verified" ] && grep -q 'checksum verified; build provenance not verified' "$tmp/last.log" \
    && ok "a release is downloaded, checked against its checksums.txt, cached and run (no Go needed)" || { bad "launcher: release download"; show_log; }
  "${gh_off[@]}" PATH="$nogo" APS_CACHE_DIR="$tmp/rel-cache" APS_RELEASE_BASE_URL="file:///nowhere" "$here/doctor.sh" "$p/released" >/dev/null 2>&1
  expect_exit "the cached release runs offline (doctor finds the unfilled AGENTS.md)" 1 $?
  # Tamper with the checksum. Not with a hex digit: one time in sixteen it would be the digit already there.
  sed -i.bak 's/^./z/' "$rel/checksums.txt" && rm -f "$rel/checksums.txt.bak"
  "${gh_off[@]}" APS_CACHE_DIR="$tmp/tampered-cache" APS_RELEASE_BASE_URL="file://$lr" "$here/scaffold.sh" --lang none "$p/tampered" >"$tmp/last.log" 2>&1; rs=$?
  [ "$rs" = 1 ] && grep -q 'does not match the release.s checksums.txt' "$tmp/last.log" && [ ! -e "$p/tampered" ] && [ ! -e "$tmp/tampered-cache/aps/checkout" ] \
    && ok "a release that doesn't match its checksum is refused, with no fallback to a build" || { bad "launcher: tampered release (exit $rs)"; show_log; }
  export APS_KIT_DIR="$here"

  echo "== cli: aps new is scaffold.sh (through the launcher, built from the checkout)"
  local i=0 opts same=true
  for opts in "--lang go --profile product --ci gitlab" \
              "--framework django --deploy k8s --agents claude,codex" \
              "--lang typescript --no-ddd --ai-attribution allowed --line-length 100 --name web-app" \
              "--lang none --ci none"; do
    i=$((i + 1)); mkdir -p "$p/sh/$i" "$p/aps/$i"
    # shellcheck disable=SC2086 # word-splitting the option list is intended
    "$here/scaffold.sh" $opts "$p/sh/$i/demo" >"$tmp/sh.out" 2>&1; local rs=$?
    # shellcheck disable=SC2086
    "$bin" new $opts "$p/aps/$i/demo" >"$tmp/aps.out" 2>&1; local ra=$?
    if [ "$rs $ra" != "0 0" ]; then same=false; bad "new $opts: scaffold.sh exit $rs, aps exit $ra"; continue; fi
    if ! diff -r -x .git "$p/sh/$i/demo" "$p/aps/$i/demo" >"$tmp/diff.out"; then same=false; bad "aps new $opts: files differ"; head -20 "$tmp/diff.out"; fi
    if [ "$(cd "$p/sh/$i/demo" && find . -path ./.git -prune -o -type f -perm -u+x -print | sort)" != "$(cd "$p/aps/$i/demo" && find . -path ./.git -prune -o -type f -perm -u+x -print | sort)" ]; then
      same=false; bad "aps new $opts: executable bits differ"
    fi
    [ "$(sed "s#$p/sh/#X/#" "$tmp/sh.out")" = "$(sed "s#$p/aps/#X/#" "$tmp/aps.out")" ] || { same=false; bad "aps new $opts: output differs"; }
  done
  $same && ok "scaffold.sh (launched) and aps new write the same files, modes and report ($i option sets)"
  local js ja
  js=$("$here/scaffold.sh" --lang rust --addons postgres --json --dry-run "$p/dry/demo"; echo "exit=$?")
  ja=$("$bin" new --lang rust --addons postgres --json --dry-run "$p/dry/demo"; echo "exit=$?")
  [ "$js" = "$ja" ] && [ ! -e "$p/dry" ] && jq -e '.dry_run' >/dev/null <<<"${ja%exit=*}" && ok "--json --dry-run: identical JSON, nothing written" || bad "--json --dry-run differs"
  "$here/scaffold.sh" --lang cobol "$p/bad" >/dev/null 2>&1; rs=$?
  "$bin" new --lang cobol "$p/bad" >/dev/null 2>&1; expect_exit "a rejected scaffold passes its exit code through" "$rs" $?

  echo "== cli: aps doctor"
  local target rd ra2 name
  mkdir -p "$p/empty"
  for target in "$p/sh/1/demo" "$p/empty" "$p/missing"; do
    name="${target#"$p"/}"
    "$here/doctor.sh" --json "$target" >"$tmp/d1.json" 2>/dev/null; rd=$?
    "$bin" doctor --json "$target" >"$tmp/d2.json" 2>/dev/null; ra2=$?
    if [ "$rd" = "$ra2" ] && cmp -s "$tmp/d1.json" "$tmp/d2.json"; then ok "doctor $name: exit $rd and the JSON report pass through"
    else bad "doctor $name: doctor.sh exit $rd, aps exit $ra2"; fi
  done
  "$bin" doctor --bogus >/dev/null 2>&1; expect_exit "unknown option: usage error, as doctor.sh" 2 $?

  echo "== cli: aps check"
  d="$p/sh/4/demo"   # --lang none: shared steps only (format, lint, security, iac, image)
  [ "$("$bin" -C "$d" check --list)" = "$("$d/scripts/check.sh" --list)" ] && ok "aps check --list is check.sh --list" || bad "check --list"
  [ "$(cd "$d/docs" && "$bin" check --list)" = "$("$d/scripts/check.sh" --list)" ] && ok "finds the project from a subdirectory" || bad "check from a subdirectory"
  quiet "$bin" -C "$d" check format lint && grep -q 'CHECK PASSED: format lint' "$tmp/last.log" && ok "runs the named steps" || { bad "check format lint"; show_log; }
  "$bin" -C "$d" check nosuch >/dev/null 2>&1; expect_exit "unknown step: check.sh's exit 2 passes through" 2 $?
  sed -i.bak 's/^step_format() .*/step_format() { echo planted; return 1; }/' "$d/scripts/check.sh" && rm -f "$d/scripts/check.sh.bak"
  "$bin" -C "$d" check format lint >"$tmp/last.log" 2>&1; expect_exit "a failing step: exit 1 passes through" 1 $?
  "$bin" -C "$d" check --keep-going format lint >"$tmp/last.log" 2>&1
  grep -q '==> lint' "$tmp/last.log" && ok "--keep-going runs the steps after a failure" || { bad "--keep-going"; show_log; }
  quiet "$bin" -C "$d" check --skip format format lint && grep -q 'format (skipped: CHECK_SKIP)' "$tmp/last.log" && ok "--skip sets CHECK_SKIP" || { bad "--skip"; show_log; }
  "$bin" -C "$p/empty" check >/dev/null 2>&1; expect_exit "outside a project: usage error" 2 $?
  "$bin" __complete -C "$d" check "" 2>/dev/null | grep -qx lint && ok "shell completion offers the project's steps" || bad "step completion"
  "$bin" completion bash | grep -q '__aps' && ok "aps completion bash" || bad "completion bash"

  echo "== cli: aps add module"
  d="$p/aps/1/demo"   # go, product
  quiet "$bin" -C "$d" add module orders --domain && [ -d "$d/internal/modules/orders/domain" ] && ok "creates a Go module with a domain layer" || { bad "add module (go)"; show_log; }
  (cd "$d" && quiet go test ./internal/architecture/...) && ok "the new module passes the project's architecture tests" || { bad "architecture tests after add module"; show_log; }
  "$bin" -C "$d" add module orders >/dev/null 2>&1; expect_exit "an existing module: new-module.sh's exit 1 passes through" 1 $?
  "$bin" -C "$d" add module Bad >/dev/null 2>&1; expect_exit "an invalid name: new-module.sh's exit 2 passes through" 2 $?
  "$bin" -C "$d" add module pay --persistence >/dev/null 2>&1; expect_exit "--persistence on a Go project: refused" 2 $?
  [ ! -e "$d/internal/modules/pay" ] && ok "a refused option creates nothing" || bad "refused --persistence still created the module"
  d="$p/aps/2/demo"   # django
  quiet "$bin" -C "$d/components" add module billing --domain --persistence \
    && [ -d "$d/components/billing/domain" ] && [ -f "$d/infrastructure/persistence/billing/models.py" ] \
    && ok "creates a Django module with its ORM app (--persistence)" || { bad "add module --persistence (django)"; show_log; }
  unset APS_KIT_DIR
}

. "$here/selftest/iac.sh"   # section_iac

which="${1:-all}"
case "$which" in
  all) section_core; section_security; section_python; section_django; section_flask; section_encore; section_react; section_ruby; section_typescript; section_go; section_rust; section_cli; section_iac; section_deploy ;;
  core|security|python|django|flask|encore|react|ruby|typescript|go|rust|cli|iac|deploy) "section_$which" ;;
  *) echo "usage: $0 [all|core|security|python|django|flask|encore|react|ruby|typescript|go|rust|cli|iac|deploy]"; exit 2 ;;
esac
echo
if [ "$fails" -eq 0 ]; then echo "SELFTEST PASSED ($skips skipped)"; else echo "SELFTEST FAILED: $fails check(s), $skips skipped"; exit 1; fi
