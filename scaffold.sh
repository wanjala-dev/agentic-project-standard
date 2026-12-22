#!/usr/bin/env bash
# Copy the agentic-project-standard starter kit into a repo. Never overwrites an existing file:
# anything already present is listed as SKIPPED so you can merge it by hand.
#
#   scaffold.sh <target-dir> [profile] [project-name]
#     profile: python (default) | common   (common = stack-neutral files only)
set -euo pipefail

here="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
target="${1:?usage: scaffold.sh <target-dir> [python|common] [project-name]}"
profile="${2:-python}"
name="${3:-$(basename "$(cd "$target" 2>/dev/null && pwd || echo "$target")")}"

case "$profile" in python|common) ;; *) echo "unknown profile: $profile (python|common)" >&2; exit 1 ;; esac
mkdir -p "$target"
target="$(cd "$target" && pwd)"

copied=(); skipped=()
copy_tree() {
  local src="$1"
  while IFS= read -r -d '' f; do
    local relp="${f#"$src"/}"
    local dest="$target/$relp"
    if [ -e "$dest" ]; then skipped+=("$relp"); continue; fi
    mkdir -p "$(dirname "$dest")"
    cp -p "$f" "$dest"
    copied+=("$relp")
  done < <(find "$src" -type f ! -name '.DS_Store' ! -path '*/__pycache__/*' ! -path '*/.ruff_cache/*' ! -path '*/.pytest_cache/*' -print0)
}

copy_tree "$here/starter/common"
[ "$profile" = "python" ] && copy_tree "$here/starter/python"

# Agent instructions: AGENTS.md is the tool-neutral source; CLAUDE.md imports it.
for doc in AGENTS.md CLAUDE.md; do
  [ -e "$target/$doc" ] && skipped+=("$doc") || { cp "$here/templates/$doc" "$target/$doc"; copied+=("$doc"); }
done
mkdir -p "$target/.claude/rules"
for r in "$here"/templates/rules/*.md; do
  d="$target/.claude/rules/$(basename "$r")"
  [ -e "$d" ] && skipped+=(".claude/rules/$(basename "$r")") || { cp "$r" "$d"; copied+=(".claude/rules/$(basename "$r")"); }
done
mkdir -p "$target"/docs/{adr,architecture,plans,runbooks,reference,domain/contexts}
d="$target/docs/architecture/architecture.md"
[ -e "$d" ] && skipped+=("docs/architecture/architecture.md") || { cp "$here/architecture.md" "$d"; copied+=("docs/architecture/architecture.md"); }
[ -e "$target/docs/adr/template.md" ] || cp "$here/templates/adr.md" "$target/docs/adr/template.md"

# Fill the project name.
if [ -f "$target/pyproject.toml" ]; then
  sed -i.bak "s/__PROJECT_NAME__/$name/" "$target/pyproject.toml" && rm -f "$target/pyproject.toml.bak"
fi
sed -i.bak "s/<project name>/$name/" "$target/AGENTS.md" && rm -f "$target/AGENTS.md.bak"

chmod +x "$target"/.claude/hooks/*.sh 2>/dev/null || true
[ -d "$target/.git" ] || git -C "$target" init -q -b main

echo "Scaffolded '$name' ($profile) into $target"
echo "  copied:  ${#copied[@]} files"
if [ "${#skipped[@]}" -gt 0 ]; then
  echo "  SKIPPED (already exist, merge by hand):"
  printf '    %s\n' "${skipped[@]}"
fi
cat <<'NEXT'
Next:
  1. Pick the profile (prototype/service/product) and fill in AGENTS.md (facts only).
  2. Write ADR 0002 (stack). Start docs/domain/glossary.md and docs/architecture/context-map.md.
  3. python: uv lock && uv sync      (commit uv.lock; CI installs with --locked)
  4. python: uv run pytest -q        (passes on an empty repo)
  5. Verify the hooks by piping payloads (see the header of each .claude/hooks/*.sh).
  6. On GitHub: enable secret scanning + push protection and Dependabot alerts; protect main.
NEXT
