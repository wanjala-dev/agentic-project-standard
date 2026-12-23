# shellcheck shell=bash
# Sourced by scaffold.sh and doctor.sh: they run the aps binary (the Go implementation, with this kit
# embedded) for this kit's VERSION. See docs/adr/0002-scaffolding-engine-in-go-with-manifests.md.
#
# Where aps comes from, in order:
#   1. $APS_BIN, if set (an aps binary you trust);
#   2. the release for VERSION, cached after it was verified;
#   3. the release for VERSION, downloaded from GitHub and verified: its SHA-256 against the release's
#      checksums.txt, and its build provenance with `gh attestation verify` when gh is installed and logged
#      in (otherwise checksum only, with a warning; APS_REQUIRE_ATTESTATION=1 makes that an error);
#   4. a build from this checkout (the skill is a checkout of the repository), when Go >= 1.27 is installed;
#   5. otherwise, an error that says how to get it.
# A checksum or attestation failure stops; it never falls back to something else.
#
# The kit used is always the one beside this script ($APS_KIT_DIR), so a checkout's own files are what get
# scaffolded and compared against.
#
# For tests: APS_RELEASE_BASE_URL (default: this repository's GitHub releases), APS_CACHE_DIR (default:
# $XDG_CACHE_HOME or ~/.cache, then agentic-project-standard).

aps_repo="wanjala-dev/agentic-project-standard"

aps_sha256() {
  if command -v sha256sum >/dev/null 2>&1; then sha256sum "$1" | awk '{print $1}'
  else shasum -a 256 "$1" | awk '{print $1}'; fi
}

# aps_release <version> <cache>: prints the path of a verified release binary, or returns 1 when there is
# none to be had (unsupported platform, no network, not published), 3 when verification fails.
aps_release() {
  local v="$1" cache="$2" os arch dir base archive tmp want got
  case "$(uname -s)" in Linux) os=linux ;; Darwin) os=darwin ;; *) return 1 ;; esac
  case "$(uname -m)" in x86_64 | amd64) arch=amd64 ;; arm64 | aarch64) arch=arm64 ;; *) return 1 ;; esac
  dir="$cache/aps/$v/${os}_$arch"
  if [ -x "$dir/aps" ] && [ -f "$dir/.verified" ]; then echo "$dir/aps"; return 0; fi
  # Not published (yet): don't ask again for an hour.
  if [ -f "$dir/.unavailable" ] && [ -n "$(find "$dir/.unavailable" -mmin -60 2>/dev/null)" ]; then return 1; fi
  command -v curl >/dev/null 2>&1 && command -v tar >/dev/null 2>&1 || return 1
  base="${APS_RELEASE_BASE_URL:-https://github.com/$aps_repo/releases/download}/v$v"
  archive="aps_${v}_${os}_${arch}.tar.gz"
  tmp="$(mktemp -d)"
  if ! curl -fsSL --retry 2 -o "$tmp/$archive" "$base/$archive" 2>/dev/null || ! curl -fsSL -o "$tmp/checksums.txt" "$base/checksums.txt" 2>/dev/null; then
    rm -rf "$tmp"; mkdir -p "$dir" && touch "$dir/.unavailable"; return 1
  fi
  want="$(awk -v f="$archive" '$2 == f || $2 == "*"f {print $1}' "$tmp/checksums.txt")"
  got="$(aps_sha256 "$tmp/$archive")"
  if [ -z "$want" ] || [ "$want" != "$got" ]; then
    rm -rf "$tmp"
    echo "error: aps v$v: $archive does not match the release's checksums.txt (want ${want:-nothing}, got $got); refusing to run it" >&2
    return 3
  fi
  if command -v gh >/dev/null 2>&1 && gh auth status >/dev/null 2>&1; then
    if ! gh attestation verify "$tmp/$archive" --repo "$aps_repo" >/dev/null 2>&1; then
      rm -rf "$tmp"
      echo "error: aps v$v: $archive has no valid build-provenance attestation from $aps_repo (gh attestation verify); refusing to run it" >&2
      return 3
    fi
  elif [ "${APS_REQUIRE_ATTESTATION:-}" = 1 ]; then
    rm -rf "$tmp"
    echo "error: aps v$v: APS_REQUIRE_ATTESTATION=1, but gh is not installed or not logged in, so the attestation can't be verified" >&2
    return 3
  else
    echo "warning: aps v$v: checksum verified; build provenance not verified (install gh and run 'gh auth login' to verify it)" >&2
  fi
  rm -rf "$dir"; mkdir -p "$dir"
  tar -xzf "$tmp/$archive" -C "$dir" aps && rm -rf "$tmp" && touch "$dir/.verified" && echo "$dir/aps"
}

# aps_build <checkout> <cache>: builds aps from a checkout with Go >= 1.27 and prints its path; returns 1
# when this isn't a checkout or there is no such Go, 3 when the build itself fails.
aps_build() {
  local root="$1" cache="$2" gv minor out
  [ -f "$root/go.mod" ] && [ -d "$root/cli/cmd/aps" ] || return 1
  command -v go >/dev/null 2>&1 || return 1
  gv="$(go env GOVERSION 2>/dev/null)"   # go1.27.5
  minor="${gv#go1.}"; minor="${minor%%[!0-9]*}"
  [ "${gv#go1.}" != "$gv" ] && [ -n "$minor" ] && [ "$minor" -ge 27 ] || return 1
  out="$cache/aps/checkout"; mkdir -p "$out"
  if ! (cd "$root" && go build -o "$out/aps.$$" ./cli/cmd/aps) >&2; then
    rm -f "$out/aps.$$"; echo "error: building aps from $root failed (see above)" >&2; return 3
  fi
  mv -f "$out/aps.$$" "$out/aps" && echo "$out/aps"
}

# aps_launch <scaffold|doctor> <exit code when aps can't be had> [arguments...]
aps_launch() {
  local cmd="$1" fail="$2" here root version cache bin rc
  shift 2
  here="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
  root="$(cd "$here/../.." && pwd)"
  version="$(cat "$here/VERSION")"
  cache="${APS_CACHE_DIR:-${XDG_CACHE_HOME:-$HOME/.cache}/agentic-project-standard}"
  export APS_KIT_DIR="$here"
  if [ -n "${APS_BIN:-}" ]; then exec "$APS_BIN" "__$cmd" "$@"; fi
  # A verification or build failure (3) stops here; only "not available" (1) moves on to the next source.
  rc=0; bin="$(aps_release "$version" "$cache")" || rc=$?
  case "$rc" in 0) exec "$bin" "__$cmd" "$@" ;; 1) ;; *) exit "$fail" ;; esac
  rc=0; bin="$(aps_build "$root" "$cache")" || rc=$?
  case "$rc" in 0) exec "$bin" "__$cmd" "$@" ;; 1) ;; *) exit "$fail" ;; esac
  {
    echo "error: $cmd.sh runs aps v$version (the kit's Go implementation), and none is available here:"
    echo "  - no aps v$version release could be downloaded for this platform (it isn't published yet, or there is no network), and"
    echo "  - Go 1.27 or later isn't installed to build it from this checkout."
    echo "Install Go 1.27+ (https://go.dev/dl/) and run this again, or set APS_BIN to an aps binary."
  } >&2
  exit "$fail"
}
