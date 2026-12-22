#!/usr/bin/env bash
# Worktrees + task claims, so several agents (or people) can work in one repo without colliding.
#
#   scripts/wt.sh new <name> [--paths "glob,glob"] [--base <ref>] [--force]
#       Creates ../<repo>.worktrees/<name> on branch feat/<name> (from origin/main, or main), and
#       records a claim on the paths you'll touch. Refuses if another claim overlaps (unless --force).
#   scripts/wt.sh claims [--json]     List active claims.
#   scripts/wt.sh done <name>         Remove the worktree and release the claim (the branch is kept).
#
# Claims live in the shared git directory, so every worktree of this clone sees them. They coordinate
# work on ONE machine; across machines, use your issue tracker or draft PRs.
set -euo pipefail
set -f   # claimed paths are globs: never let the shell expand them
root=$(git rev-parse --show-toplevel)
common=$(cd "$root" && cd "$(git rev-parse --git-common-dir)" && pwd)
claims="$common/agentic-claims"; mkdir -p "$claims"
main_root=$(dirname "$common")
wt_base="$(dirname "$main_root")/$(basename "$main_root").worktrees"

overlaps() { # two globs overlap if, with trailing wildcards stripped, one is a prefix of the other
  local a="${1%%\**}" b="${2%%\**}"; a="${a%/}"; b="${b%/}"
  [ -z "$a" ] || [ -z "$b" ] && return 0
  case "$a/" in "$b/"*) return 0 ;; esac
  case "$b/" in "$a/"*) return 0 ;; esac
  return 1
}

cmd="${1:-}"; shift || true
case "$cmd" in
  new)
    name="${1:-}"; shift || true
    [[ "$name" =~ ^[a-z0-9][a-z0-9._-]*$ ]] || { echo "usage: scripts/wt.sh new <name> [--paths \"a/**,b/**\"] [--base ref] [--force]" >&2; exit 2; }
    paths=""; base=""; force=false
    while [ "$#" -gt 0 ]; do case "$1" in
      --paths) paths="$2"; shift 2 ;; --base) base="$2"; shift 2 ;; --force) force=true; shift ;;
      *) echo "wt: unknown option $1" >&2; exit 2 ;; esac; done
    [ -e "$claims/$name" ] && { echo "wt: '$name' is already claimed" >&2; exit 3; }
    if [ -n "$paths" ] && ! $force; then
      for f in $(set +f; ls "$claims" 2>/dev/null); do
        f="$claims/$f"; [ -f "$f" ] || continue
        while IFS= read -r theirs; do
          for mine in $(printf '%s' "$paths" | tr ',' ' '); do
            if overlaps "$mine" "$theirs"; then
              echo "wt: '$mine' overlaps '$theirs', claimed by '$(basename "$f")'. Pick other paths, wait, or pass --force." >&2; exit 3
            fi
          done
        done < <(sed -n 's/^path: //p' "$f")
      done
    fi
    if [ -z "$base" ]; then
      git -C "$main_root" fetch -q origin 2>/dev/null || true
      if git -C "$main_root" rev-parse -q --verify origin/main >/dev/null; then base=origin/main; else base=main; fi
    fi
    mkdir -p "$wt_base"
    git -C "$main_root" worktree add -q "$wt_base/$name" -b "feat/$name" "$base"
    { echo "branch: feat/$name"; echo "worktree: $wt_base/$name"; echo "created: $(date -u +%Y-%m-%dT%H:%M:%SZ)"
      for p in $(printf '%s' "$paths" | tr ',' ' '); do echo "path: $p"; done; } > "$claims/$name"
    echo "$wt_base/$name"
    ;;
  claims)
    if [ "${1:-}" = "--json" ]; then
      first=true; printf '['
      for f in $(set +f; ls "$claims" 2>/dev/null); do
        f="$claims/$f"; [ -f "$f" ] || continue
        $first || printf ', '; first=false
        ps=$(sed -n 's/^path: //p' "$f" | awk '{ printf "%s\"%s\"", (NR > 1 ? ", " : ""), $0 }')
        printf '{"name": "%s", "branch": "%s", "worktree": "%s", "created": "%s", "paths": [%s]}' \
          "$(basename "$f")" "$(sed -n 's/^branch: //p' "$f")" "$(sed -n 's/^worktree: //p' "$f")" "$(sed -n 's/^created: //p' "$f")" "$ps"
      done
      printf ']\n'
    else
      found=false
      for f in $(set +f; ls "$claims" 2>/dev/null); do
        f="$claims/$f"; [ -f "$f" ] || continue; found=true
        printf '%s  (%s)  paths: %s\n' "$(basename "$f")" "$(sed -n 's/^branch: //p' "$f")" "$(sed -n 's/^path: //p' "$f" | tr '\n' ' ')"
      done
      $found || echo "no active claims"
    fi
    ;;
  done)
    name="${1:-}"; [ -n "$name" ] || { echo "usage: scripts/wt.sh done <name>" >&2; exit 2; }
    [ -d "$wt_base/$name" ] && git -C "$main_root" worktree remove "$wt_base/$name"
    rm -f "$claims/$name"
    echo "released '$name' (branch feat/$name kept)"
    ;;
  *) sed -n '2,11p' "$0"; exit 2 ;;
esac
