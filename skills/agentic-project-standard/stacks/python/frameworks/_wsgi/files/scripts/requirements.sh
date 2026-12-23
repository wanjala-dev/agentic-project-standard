#!/usr/bin/env bash
# requirements/*.txt, generated from uv.lock (the source of truth) for tools and platforms that want
# pip-style files. Pinned, with hashes: `pip install --require-hashes -r requirements/base.txt`.
#
#   scripts/requirements.sh           regenerate them (after `uv add`, `uv lock --upgrade-package`, ...)
#   scripts/requirements.sh --check   fail if they don't match uv.lock (a gate step)
#
#   requirements/base.txt          runtime dependencies (what the image installs)
#   requirements/development.txt   runtime + every dev/test group
set -euo pipefail
cd "$(dirname "$0")/.."
gen() { # gen <dir>
  mkdir -p "$1"
  uv export --locked --quiet --no-dev --no-emit-project > "$1/base.txt"
  uv export --locked --quiet --all-groups --no-emit-project > "$1/development.txt"
}
if [ "${1:-}" = "--check" ]; then
  tmp=$(mktemp -d); trap 'rm -rf "$tmp"' EXIT
  gen "$tmp"
  for f in base.txt development.txt; do
    cmp -s "$tmp/$f" "requirements/$f" || { echo "requirements/$f is out of date with uv.lock: run scripts/requirements.sh" >&2; exit 1; }
  done
  echo "    requirements/ matches uv.lock"
else
  gen requirements
  echo "wrote requirements/base.txt and requirements/development.txt from uv.lock"
fi
