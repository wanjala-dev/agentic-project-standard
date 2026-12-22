#!/usr/bin/env bash
# Security scans shared by every stack (tools from scripts/install-tools.sh):
#   secrets           gitleaks (MIT)        whole git history, or only staged changes with --staged
#   dependencies      osv-scanner (Apache)  every lockfile in the repo, against the OSV database
# Stack-specific scanners (govulncheck, cargo-deny) run from scripts/check.sh.
#
#   scripts/security.sh            full scan (CI, pre-push)
#   scripts/security.sh --staged   secrets in staged changes only (pre-commit; offline)
#
# Exceptions: gitleaks → .gitleaksignore (fingerprints); osv-scanner → osv-scanner.toml
# ([[IgnoredVulns]] with id, reason and ignoreUntil). Every exception needs a reason and an expiry.
set -euo pipefail
cd "$(dirname "$0")/.."
export PATH="$PWD/.tools/bin:$PATH"
need() { command -v "$1" >/dev/null 2>&1 || { echo "security: '$1' not found. Run scripts/install-tools.sh" >&2; exit 2; }; }

need gitleaks
if [ "${1:-}" = "--staged" ]; then
  exec gitleaks git --pre-commit --staged --redact --no-banner --exit-code 1 .
fi

echo "==> secrets (gitleaks)"
if git rev-parse --verify -q HEAD >/dev/null 2>&1; then
  gitleaks git --redact --no-banner --exit-code 1 .
fi
# Also scan the working tree for secrets not yet committed: exactly the files git sees
# (tracked + untracked, minus .gitignore'd paths like .venv and node_modules).
tree=$(mktemp -d); trap 'rm -rf "$tree"' EXIT
git ls-files --cached --others --exclude-standard -z \
  | while IFS= read -r -d '' f; do [ -f "$f" ] && mkdir -p "$tree/$(dirname "$f")" && cp "$f" "$tree/$f"; done
gitleaks dir --redact --no-banner --exit-code 1 "$tree"

echo "==> vulnerable dependencies (osv-scanner)"
need osv-scanner
rc=0; osv-scanner scan source --recursive . || rc=$?
case $rc in
  0) ;;
  128) echo "    no lockfiles or manifests to scan yet" ;;   # osv-scanner: "no package sources found"
  *) exit "$rc" ;;
esac
