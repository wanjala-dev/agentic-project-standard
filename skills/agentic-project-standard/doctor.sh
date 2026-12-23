#!/usr/bin/env bash
# doctor: check whether a repo meets the agentic-project-standard, and say how to fix what doesn't.
# Works on scaffolded repos and on existing repos you want to bring up to standard.
#
#   doctor.sh [dir]            human-readable report
#   doctor.sh --json [dir]     machine-readable report (for agents and CI)
#
# Exit code: 0 = no failures (warnings allowed), 1 = at least one failure, 2 = usage error.
# Read-only: it never changes the repo.
set -uo pipefail
here="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
kit_version="$(cat "$here/VERSION" 2>/dev/null || echo 0.0.0)"
json=false; dir="."
for a in "$@"; do
  case "$a" in
    --json) json=true ;;
    -h|--help) sed -n '2,9{s/^# \{0,1\}//;p;}' "$0"; exit 0 ;;
    -*) echo "doctor: unknown option $a" >&2; exit 2 ;;
    *) dir="$a" ;;
  esac
done
[ -d "$dir" ] || { echo "doctor: no such directory: $dir" >&2; exit 2; }
cd "$dir" || exit 2

ids=(); statuses=(); details=(); fixes=()
add() { ids+=("$1"); statuses+=("$2"); details+=("$3"); fixes+=("${4:-}"); }
stamp_get() { sed -nE "s/.*\"$1\": *\"?([^\",]*)\"?,?.*/\1/p" .agentic-standard.json 2>/dev/null | head -1; }

# ---- what kind of project is this? -------------------------------------------------------
scaffolded=false; lang=""; profile="service"; ci=""; project_version=""; iac=""
if [ -f .agentic-standard.json ]; then
  scaffolded=true
  lang=$(stamp_get lang); profile=$(stamp_get profile); ci=$(stamp_get ci); project_version=$(stamp_get version); iac=$(stamp_get iac)
fi
[ "$iac" = none ] && iac=""
# An OpenTofu repo that wasn't scaffolded: a provider lock file in the root or a live/<env> root, and no
# app manifest. (Each is tested on its own: ls of both fails when either is missing.)
if [ -z "$iac" ] && { [ -z "$lang" ] || [ "$lang" = none ]; } && [ ! -f pyproject.toml ] && [ ! -f package.json ] && [ ! -f go.mod ] \
  && [ ! -f Cargo.toml ] && [ ! -f Gemfile ] \
  && { [ -f .terraform.lock.hcl ] || ls live/*/.terraform.lock.hcl >/dev/null 2>&1; }; then iac=opentofu; fi
if [ -z "$lang" ] || [ "$lang" = none ]; then
  if [ -f pyproject.toml ]; then lang=python; elif [ -f package.json ]; then lang=typescript
  elif [ -f go.mod ]; then lang=go; elif [ -f Cargo.toml ]; then lang=rust; elif [ -f Gemfile ]; then lang=ruby; else lang="${lang:-none}"; fi
fi
scaffold_cmd="scaffold.sh --lang $lang ."
[ -n "$iac" ] && scaffold_cmd="scaffold.sh --iac $iac ."

if $scaffolded; then
  add stamp pass "scaffolded from the standard v$project_version (${iac:+iac/}${iac:-$lang}, $profile)"
  if [ "$project_version" = "$kit_version" ]; then add version pass "up to date with the standard (v$kit_version)"
  else add version warn "scaffolded from v$project_version; the standard is now v$kit_version" \
    "Read the changelog, then re-run '$scaffold_cmd' (it never overwrites) and merge the files it lists as skipped. Update \"version\" in .agentic-standard.json when done."; fi
else
  add stamp warn "not scaffolded from the standard (no .agentic-standard.json); detected: ${iac:+iac/}${iac:-$lang}" \
    "Run '$scaffold_cmd' in this repo. It only adds missing files and lists existing ones to merge by hand."
fi

# ---- agent instructions ------------------------------------------------------------------
if [ -f AGENTS.md ]; then
  unfilled=$(grep -cE '<(One paragraph|e\.g\.|name —|one command|Language \+|Add versions|Traps that)' AGENTS.md || true)
  if [ "$unfilled" -gt 0 ]; then add agents-md fail "AGENTS.md has $unfilled unfilled placeholder(s)" "Fill in what the project is, its commands, modules and invariants with facts about this repo."
  else add agents-md pass "AGENTS.md is present and filled in"; fi
  lines=$(wc -l < AGENTS.md | tr -d ' ')
  if [ "$lines" -gt 150 ]; then add agents-md-size warn "AGENTS.md is $lines lines; long always-on instructions cost tokens and dilute the important rules" "Trim it to repo-specific facts; move enforcement into hooks, tests or CI."
  else add agents-md-size pass "AGENTS.md is $lines lines"; fi
else
  add agents-md fail "no AGENTS.md" "Run '$scaffold_cmd', then fill in AGENTS.md."
fi
if [ -f CLAUDE.md ]; then
  if grep -q '@AGENTS.md' CLAUDE.md; then add claude-md pass "CLAUDE.md imports AGENTS.md"
  else add claude-md warn "CLAUDE.md doesn't import AGENTS.md, so the two can drift" "Start CLAUDE.md with the line '@AGENTS.md' and keep only Claude-specific notes below it."; fi
else add claude-md pass "no CLAUDE.md (Claude Code reads AGENTS.md directly)"; fi

# ---- the gate ----------------------------------------------------------------------------
if [ -x scripts/check.sh ]; then add gate pass "scripts/check.sh is present and executable"
elif [ -f scripts/check.sh ]; then add gate fail "scripts/check.sh is not executable" "chmod +x scripts/check.sh"
else add gate fail "no scripts/check.sh (the single gate that git hooks, agents and CI run)" "Run '$scaffold_cmd'."; fi
if [ -x scripts/security.sh ] && [ -x scripts/install-tools.sh ]; then add security-scripts pass "secret and dependency scanning scripts are present"
else add security-scripts fail "scripts/security.sh or scripts/install-tools.sh is missing" "Run '$scaffold_cmd'."; fi
if [ -x .tools/bin/gitleaks ]; then add tools pass "pinned tools are installed (.tools/bin)"
else add tools warn "pinned tools are not installed on this machine" "Run scripts/install-tools.sh"; fi
if [ -f .git/hooks/pre-commit ] && grep -q lefthook .git/hooks/pre-commit 2>/dev/null; then add git-hooks pass "git hooks are enabled (lefthook)"
else add git-hooks warn "git hooks are not enabled on this machine" "Run scripts/install-tools.sh (it runs 'lefthook install')."; fi

# ---- agent guardrails --------------------------------------------------------------------
if [ -f .claude/settings.json ]; then
  if grep -q 'block_push_to_main.sh' .claude/settings.json && grep -q 'block_sensitive_writes.sh' .claude/settings.json; then
    add guard-hooks pass "guard hooks are wired in .claude/settings.json"
  else add guard-hooks fail ".claude/settings.json doesn't run the guard hooks" "Merge the hooks block from the standard's starter/common/.claude/settings.json."; fi
  if grep -q '"deny"' .claude/settings.json && grep -q 'Read(.env' .claude/settings.json; then add permissions pass "permission rules deny reading .env files"
  else add permissions fail "no permission rules denying .env reads and force pushes" "Merge the permissions block from the standard's starter/common/.claude/settings.json."; fi
else
  add guard-hooks fail "no .claude/settings.json (agent hooks and permission rules)" "Run '$scaffold_cmd'."
fi
stale=""; missing=""
for h in _lib.sh block_push_to_main.sh block_sensitive_writes.sh; do
  if [ ! -f ".claude/hooks/$h" ]; then missing="$missing $h"
  elif [ -f "$here/starter/common/.claude/hooks/$h" ] && ! cmp -s ".claude/hooks/$h" "$here/starter/common/.claude/hooks/$h"; then stale="$stale $h"; fi
done
if [ -n "$missing" ]; then add hook-files fail "missing hook scripts:$missing" "Run '$scaffold_cmd'."
elif [ -n "$stale" ]; then add hook-files warn "hook scripts differ from the standard's current version:$stale" "If you didn't change them on purpose, copy the current ones from the standard's starter/common/.claude/hooks/."
else add hook-files pass "hook scripts match the standard"; fi
nonexec=$(find .claude/hooks -name '*.sh' ! -name '_lib.sh' ! -perm -u+x 2>/dev/null | LC_ALL=C sort | tr '\n' ' ')
[ -n "$nonexec" ] && add hook-exec fail "hook scripts are not executable: $nonexec" "chmod +x .claude/hooks/*.sh"

# ---- architecture ------------------------------------------------------------------------
if [ "$profile" = prototype ]; then add arch-tests skip "prototype profile: architecture tests not required"
elif [ -n "$iac" ]; then   # for infrastructure, the policy checks are the architecture tests
  if ls policy/*.rego >/dev/null 2>&1; then add arch-tests pass "policy checks are present (policy/*.rego, run by scripts/check.sh policy)"
  else add arch-tests fail "no policy checks (policy/*.rego)" "Run '$scaffold_cmd' to add the standard's Rego checks, then fix what they report."; fi
else
  case "$lang" in
    python|typescript) adir=tests/architecture ;; go) adir=internal/architecture ;; rust) adir=crates/architecture ;;
    ruby) adir=test/architecture ;; *) adir="" ;;
  esac
  if [ -z "$adir" ]; then add arch-tests warn "no language stack detected, so no architecture tests to check" "See the standard's architecture-tests.md for how to write them for your stack."
  elif [ -d "$adir" ]; then add arch-tests pass "architecture tests are present ($adir)"
  else add arch-tests fail "no architecture tests ($adir)" "Run '$scaffold_cmd' to add them, then fix what they report."; fi
fi

# ---- dependencies and pins ---------------------------------------------------------------
case "$lang" in
  python) lock=uv.lock ;; typescript) lock=package-lock.json ;; rust) lock=Cargo.lock ;; ruby) lock=Gemfile.lock ;; *) lock="" ;;
esac
if [ -n "$iac" ]; then   # every root commits its provider lock file; modules don't
  roots=""; for d in live/*/ bootstrap/ ./; do ls "$d"*.tf >/dev/null 2>&1 && grep -lqs 'backend "' "$d"*.tf && roots="$roots ${d%/}"; done
  missing_locks=""; for d in $roots; do
    f="$d/.terraform.lock.hcl"; f="${f#./}"
    if [ ! -f "$f" ]; then missing_locks="$missing_locks $f (missing)"
    elif git rev-parse --git-dir >/dev/null 2>&1 && ! git ls-files --error-unmatch "$f" >/dev/null 2>&1; then missing_locks="$missing_locks $f (not committed)"; fi
  done
  if [ -z "$roots" ]; then add lockfile warn "no OpenTofu roots with a backend found" "Each root (live/<env>/) needs a backend block and a committed .terraform.lock.hcl."
  elif [ -n "$missing_locks" ]; then add lockfile fail "provider lock files:$missing_locks" "Run 'tofu -chdir=<root> providers lock -platform=linux_amd64 -platform=linux_arm64 -platform=darwin_arm64 -platform=darwin_amd64' and commit the file."
  else add lockfile pass "every root commits .terraform.lock.hcl (scripts/check.sh lockfile checks the platforms)"; fi
elif [ -n "$lock" ]; then
  alt=""; [ "$lang" = typescript ] && { [ -f pnpm-lock.yaml ] && alt=pnpm-lock.yaml; [ -f yarn.lock ] && alt=yarn.lock; }
  [ "$lang" = python ] && { [ -f poetry.lock ] && alt=poetry.lock; }
  if [ -f "$lock" ] || [ -n "$alt" ]; then
    f="${alt:-$lock}"; [ -f "$lock" ] && f="$lock"
    if git ls-files --error-unmatch "$f" >/dev/null 2>&1 || ! git rev-parse --git-dir >/dev/null 2>&1; then add lockfile pass "lockfile is committed ($f)"
    else add lockfile fail "$f exists but is not committed" "git add $f"; fi
  else add lockfile fail "no lockfile ($lock)" "Create it (python: uv lock; typescript: npm install; ruby: bundle lock) and commit it."; fi
fi
unpinned=$(grep -rhoE 'uses: +[^ #]+@[^ #]+' .github/workflows 2>/dev/null | grep -vE '@[0-9a-f]{40}$' | grep -v 'uses: *\./' | LC_ALL=C sort -u | tr '\n' ' ')
if [ -d .github/workflows ]; then
  if [ -n "$unpinned" ]; then add actions-pinned fail "GitHub Actions not pinned by commit SHA: $unpinned" "Pin each action to a full commit SHA with the version in a comment (uses: org/action@<sha> # v1.2.3)."
  else add actions-pinned pass "GitHub Actions are pinned by commit SHA"; fi
fi
# Files in a fixed order (a directory's files sorted, not in readdir order); comment lines don't count.
latest_files=$( (LC_ALL=C; shopt -s nullglob; for f in Dockerfile* docker-compose*.yml compose*.yml .gitlab-ci.yml; do [ -e "$f" ] && echo "$f"; done
                 find .buildkite -type f 2>/dev/null | LC_ALL=C sort) )
latest=""
if [ -n "$latest_files" ]; then
  # shellcheck disable=SC2086 # one file per line; the kit's file names have no spaces
  latest=$(IFS=$'\n'; grep -rnHE '(image:|FROM|docker#[^:]*:).*:latest|image: *[a-z0-9./-]+ *$' $latest_files 2>/dev/null \
    | grep -vE '^[^:]*:[0-9]+:[[:space:]]*#' | head -3 | tr '\n' ' ')
fi
if [ -n "$latest" ]; then add no-latest fail "unpinned or :latest container image: $latest" "Pin an exact tag (and a digest for images you execute)."
else add no-latest pass "no :latest container images"; fi
# ---- containers and deploy ---------------------------------------------------------------
if [ -f Dockerfile ]; then
  stages=$(sed -nE 's/^FROM .* AS ([A-Za-z0-9_.-]+).*/\1/Ip' Dockerfile | tr '\n' '|')   # FROM <stage> is not an image
  # An empty alternative ("scratch|") is an error to BSD grep, which then printed nothing: unpinned images passed on macOS.
  nodigest=$(grep -E '^FROM ' Dockerfile | awk '{print $2}' | grep -v '@sha256:' | grep -vxE "scratch${stages:+|${stages%|}}" | LC_ALL=C sort -u | tr '\n' ' ')
  if [ -n "$nodigest" ]; then add images-pinned warn "Dockerfile base images without a digest: $nodigest" "Pin each FROM by tag and digest (docker buildx imagetools inspect <image:tag> prints it); the update bot bumps both."
  else add images-pinned pass "Dockerfile base images are pinned by digest"; fi
  if grep -qE '^USER +([1-9][0-9]*)(:[0-9]+)? *$' Dockerfile; then add image-user pass "the image runs as a numeric non-root user"
  else add image-user fail "the Dockerfile doesn't end with a numeric non-root USER" "Add 'USER 65532:65532' (or the base image's numeric non-root uid) so Kubernetes can enforce runAsNonRoot."; fi
elif [ -f encore.app.json ]; then
  add container pass "Encore builds the service image (encore build docker; base image in encore.service.json)"
elif [ "$lang" != none ]; then
  add container warn "no Dockerfile" "Re-run '$scaffold_cmd' to add the stack's Dockerfile and docs/runbooks/runtime.md."
fi
if [ -d deploy/k8s ]; then
  if grep -rqs 'name: default-deny' deploy/k8s; then add netpol pass "Kubernetes manifests start from a default-deny NetworkPolicy"
  else add netpol warn "no default-deny NetworkPolicy under deploy/k8s" "Add one (see the standard's starter/deploy-k8s/deploy/k8s/base/networkpolicy.yaml) and allow traffic explicitly."; fi
fi
if [ -f .github/dependabot.yml ] || [ -f renovate.json ] || [ -f .renovaterc ] || [ -f .renovaterc.json ]; then add update-bot pass "a dependency update bot is configured"
else add update-bot warn "no dependency update bot configured (pins without updates go stale)" "Add .github/dependabot.yml (GitHub) or renovate.json (anywhere)."; fi

# ---- CI ----------------------------------------------------------------------------------
ci_files=$(ls .github/workflows/*.yml .github/workflows/*.yaml .gitlab-ci.yml .buildkite/pipeline.yml 2>/dev/null | tr '\n' ' ')
if [ -z "$ci_files" ]; then
  if [ "$ci" = none ]; then add ci warn "no CI config (scaffolded with --ci none)" "Make sure your pipeline runs scripts/check.sh."
  else add ci fail "no CI pipeline found" "Re-run the scaffold with --ci github|gitlab|buildkite, or call scripts/check.sh from your pipeline."; fi
elif grep -lq 'scripts/check.sh' $ci_files 2>/dev/null; then add ci pass "CI runs scripts/check.sh"
else add ci fail "CI doesn't run scripts/check.sh, so it can pass while the local gate fails" "Call scripts/check.sh from your pipeline (see the standard's ci/ templates)."; fi

# ---- secrets -----------------------------------------------------------------------------
if [ -f .gitignore ] && grep -qE '^\.env' .gitignore; then add gitignore pass ".gitignore covers .env files"
else add gitignore fail ".gitignore doesn't cover .env files" "Add '.env', '.env.*' and '!.env.example' to .gitignore."; fi
if git rev-parse --git-dir >/dev/null 2>&1; then
  tracked=$(git ls-files | grep -E '(^|/)\.env($|\.)|\.pem$|(^|/)id_rsa' | grep -vE '\.env\.(example|sample|template)$' | head -5 | tr '\n' ' ')
  if [ -n "$tracked" ]; then add tracked-secrets fail "secret-shaped files are committed: $tracked" "Remove them from git (and history), rotate the secrets, and keep an .env.example instead."
  else add tracked-secrets pass "no secret-shaped files are committed"; fi
fi

# ---- report ------------------------------------------------------------------------------
pass=0; fail=0; warn=0; skipc=0
for s in "${statuses[@]}"; do case "$s" in pass) pass=$((pass+1));; fail) fail=$((fail+1));; warn) warn=$((warn+1));; skip) skipc=$((skipc+1));; esac; done

if $json; then
  jstr() { printf '%s' "$1" | sed 's/\\/\\\\/g; s/"/\\"/g' | tr -d '\n'; }
  printf '{"standard_version": "%s", "project_version": "%s", "scaffolded": %s, "lang": "%s", "iac": "%s", "profile": "%s", "summary": {"pass": %d, "fail": %d, "warn": %d, "skip": %d}, "checks": [' \
    "$kit_version" "$project_version" "$scaffolded" "$lang" "${iac:-none}" "$profile" "$pass" "$fail" "$warn" "$skipc"
  for i in "${!ids[@]}"; do
    [ "$i" -gt 0 ] && printf ', '
    printf '{"id": "%s", "status": "%s", "detail": "%s", "fix": "%s"}' "${ids[$i]}" "${statuses[$i]}" "$(jstr "${details[$i]}")" "$(jstr "${fixes[$i]}")"
  done
  printf ']}\n'
else
  echo "agentic-project-standard doctor (standard v$kit_version) — $(pwd)"
  for i in "${!ids[@]}"; do
    case "${statuses[$i]}" in pass) mark="ok  ";; fail) mark="FAIL";; warn) mark="warn";; *) mark="skip";; esac
    printf '  %s  %-16s %s\n' "$mark" "${ids[$i]}" "${details[$i]}"
    if [ "${statuses[$i]}" != pass ] && [ -n "${fixes[$i]}" ]; then printf '        fix: %s\n' "${fixes[$i]}"; fi
  done
  echo "Result: $pass passed, $fail failed, $warn warnings"
fi
[ "$fail" -eq 0 ]
