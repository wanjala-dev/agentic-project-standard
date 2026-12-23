#!/usr/bin/env bash
# Install pinned, checksum-verified developer tools into ./.tools/bin (gitignored), then enable git hooks.
#
#   scripts/install-tools.sh                 common tools: gitleaks, osv-scanner, trivy, lefthook
#   scripts/install-tools.sh cargo-deny      + extras: golangci-lint, govulncheck (go); cargo-deny,
#                                              cargo-llvm-cov (rust); kubectl, k3d (--deploy k8s); encore;
#                                              tofu (installed automatically in an OpenTofu repo)
#
# Every binary is checked against a SHA-256 pinned below; a mismatch aborts. Go tools are installed with
# `go install module@version`, which the Go checksum database verifies.
# All tools are open source and free for commercial use: gitleaks (MIT), osv-scanner (Apache-2.0),
# trivy (Apache-2.0), lefthook (MIT), kubectl (Apache-2.0), k3d (MIT), the Encore CLI (MPL-2.0), OpenTofu (MPL-2.0), cargo-deny and cargo-llvm-cov
# (MIT/Apache-2.0), golangci-lint (GPL-3.0, run as a tool only), govulncheck (BSD-3).
# To bump a version: change it here with the new checksums from the release's checksum file.
set -euo pipefail
cd "$(dirname "$0")/.."
BIN="$PWD/.tools/bin"; mkdir -p "$BIN"

GITLEAKS=8.30.1
OSV=2.8.1
LEFTHOOK=2.3.3
CARGO_DENY=0.22.3
CARGO_LLVM_COV=0.9.4
GOLANGCI=v2.16.0
GOVULNCHECK=v1.11.0
TRIVY=0.77.0
KUBECTL=v1.35.12
K3D=v5.9.0
ENCORE=v2.0.6
TOFU=1.13.13

os=$(uname -s); arch=$(uname -m)
case "$os-$arch" in
  Linux-x86_64|Linux-amd64) plat=linux-amd64 ;;
  Linux-aarch64|Linux-arm64) plat=linux-arm64 ;;
  Darwin-arm64) plat=darwin-arm64 ;;
  Darwin-x86_64) plat=darwin-amd64 ;;
  *) echo "install-tools: unsupported platform $os-$arch" >&2; exit 1 ;;
esac

sha256() { if command -v sha256sum >/dev/null 2>&1; then sha256sum "$1" | cut -d' ' -f1; else shasum -a 256 "$1" | cut -d' ' -f1; fi; }

# fetch <url> <sha256> <dest>
fetch() {
  local tmp; tmp=$(mktemp)
  curl -fsSL --retry 3 -o "$tmp" "$1"
  local got; got=$(sha256 "$tmp")
  if [ "$got" != "$2" ]; then rm -f "$tmp"; echo "install-tools: CHECKSUM MISMATCH for $1 (expected $2, got $got)" >&2; exit 1; fi
  mv "$tmp" "$3"
}

have() { [ -x "$BIN/$1" ] && [ -f "$BIN/.$1-$2" ]; }
mark() { rm -f "$BIN/.$1-"*; touch "$BIN/.$1-$2"; echo "  installed $1 $2"; }

install_gitleaks() {
  have gitleaks "$GITLEAKS" && return
  local f s
  case $plat in
    linux-amd64) f=linux_x64; s=551f6fc83ea457d62a0d98237cbad105af8d557003051f41f3e7ca7b3f2470eb ;;
    linux-arm64) f=linux_arm64; s=e4a487ee7ccd7d3a7f7ec08657610aa3606637dab924210b3aee62570fb4b080 ;;
    darwin-arm64) f=darwin_arm64; s=b40ab0ae55c505963e365f271a8d3846efbc170aa17f2607f13df610a9aeb6a5 ;;
    darwin-amd64) f=darwin_x64; s=dfe101a4db2255fc85120ac7f3d25e4342c3c20cf749f2c20a18081af1952709 ;;
  esac
  local tgz; tgz=$(mktemp)
  fetch "https://github.com/gitleaks/gitleaks/releases/download/v$GITLEAKS/gitleaks_${GITLEAKS}_$f.tar.gz" "$s" "$tgz"
  tar -xzf "$tgz" -C "$BIN" gitleaks && rm -f "$tgz" && chmod +x "$BIN/gitleaks"
  mark gitleaks "$GITLEAKS"
}

install_osv() {
  have osv-scanner "$OSV" && return
  local f s
  case $plat in
    linux-amd64) f=linux_amd64; s=57f5f728d1d2e5fe74c38e9e900d3ce707316b206360cfc3a798eb997d183b1f ;;
    linux-arm64) f=linux_arm64; s=883a9bd165b837e92a745ec87d7a307d663420009f553d1a78415a399a7d63fc ;;
    darwin-arm64) f=darwin_arm64; s=93c32a5854767fe0d99a5065ee082d9d9f62a20499b3dae2d0d7d21e62d84fe5 ;;
    darwin-amd64) f=darwin_amd64; s=a4c9f489224ef5e0696fb7bb4d85bacdf24b668107af0c072f91298d68662c45 ;;
  esac
  fetch "https://github.com/google/osv-scanner/releases/download/v$OSV/osv-scanner_$f" "$s" "$BIN/osv-scanner"
  chmod +x "$BIN/osv-scanner"; mark osv-scanner "$OSV"
}

install_lefthook() {
  have lefthook "$LEFTHOOK" && return
  local f s
  case $plat in
    linux-amd64) f=Linux_x86_64; s=4c3fe083094aac832cd739a7bc66db729d176c4094b5a6440de122634504d7d7 ;;
    linux-arm64) f=Linux_arm64; s=88f74d941442643f64d47ae88b0d7ab9bd33b96d2ebf561996cb4f2fe03b2956 ;;
    darwin-arm64) f=MacOS_arm64; s=4ad2e85a039f06d1d8436625575bc9e9b90ed67f527e11e0d7564e50b6579576 ;;
    darwin-amd64) f=MacOS_x86_64; s=c8f2a02abc29db4c7294d79e5753ba8863dca6cc9ee6a66756e1c219fcf87aae ;;
  esac
  fetch "https://github.com/evilmartians/lefthook/releases/download/v$LEFTHOOK/lefthook_${LEFTHOOK}_$f" "$s" "$BIN/lefthook"
  chmod +x "$BIN/lefthook"; mark lefthook "$LEFTHOOK"
}

install_cargo_deny() {
  have cargo-deny "$CARGO_DENY" && return
  local t s
  case $plat in
    linux-amd64) t=x86_64-unknown-linux-musl; s=f035cdae94653ba549241b4ef9e442b35649e9f7f5c1ee462381571763a9ff8c ;;
    linux-arm64) t=aarch64-unknown-linux-musl; s=7058ed596d0c395c793f8b9da2a5f9c1701bcf80988bead0e3774b30fc15b68d ;;
    darwin-arm64) t=aarch64-apple-darwin; s=be9bf38764d7b87998a27cd1897e507161bd6ac18fca12609cb292b6853ba4c9 ;;
    *) echo "install-tools: no pinned cargo-deny build for $plat; install with: cargo install --locked cargo-deny@$CARGO_DENY" >&2; return 1 ;;
  esac
  local tgz dir; tgz=$(mktemp); dir=$(mktemp -d)
  fetch "https://github.com/EmbarkStudios/cargo-deny/releases/download/$CARGO_DENY/cargo-deny-$CARGO_DENY-$t.tar.gz" "$s" "$tgz"
  tar -xzf "$tgz" -C "$dir" && mv "$dir/cargo-deny-$CARGO_DENY-$t/cargo-deny" "$BIN/cargo-deny" && rm -rf "$tgz" "$dir"
  chmod +x "$BIN/cargo-deny"; mark cargo-deny "$CARGO_DENY"
}

install_cargo_llvm_cov() {
  have cargo-llvm-cov "$CARGO_LLVM_COV" && return
  local t s
  case $plat in
    linux-amd64) t=x86_64-unknown-linux-musl; s=bbb821cd0a04d712d80a667724b86139373fdf534e51cdbf158ece6d90613267 ;;
    linux-arm64) t=aarch64-unknown-linux-musl; s=b167ba9b715c7d250583b39e7f5c69ede91e68eafe0d40d2b447b13bb4278505 ;;
    darwin-arm64) t=aarch64-apple-darwin; s=9e913b05b0c9760dd1149be824af3f57aa2f5123d546f6a15f200bd24f48ae21 ;;
    darwin-amd64) t=x86_64-apple-darwin; s=00bd9128d1212c7643f7a9251313999f38d4ffa0dc1de309b8a83e92b7c54683 ;;
  esac
  local tgz; tgz=$(mktemp)
  fetch "https://github.com/taiki-e/cargo-llvm-cov/releases/download/v$CARGO_LLVM_COV/cargo-llvm-cov-$t.tar.gz" "$s" "$tgz"
  tar -xzf "$tgz" -C "$BIN" cargo-llvm-cov && rm -f "$tgz" && chmod +x "$BIN/cargo-llvm-cov"
  command -v rustup >/dev/null 2>&1 && rustup component add llvm-tools-preview >/dev/null 2>&1 || true
  mark cargo-llvm-cov "$CARGO_LLVM_COV"
}

install_trivy() {
  have trivy "$TRIVY" && return
  local f s
  case $plat in
    linux-amd64) f=Linux-64bit; s=c9504e6ff8184b91e8e7266c84ad8538f76347f1e5488e07cb083855883cd9a6 ;;
    linux-arm64) f=Linux-ARM64; s=fd74c0251b136a68532f1cdbe38c3a52c2da1b4f11b0b81f643babfbc36ca595 ;;
    darwin-arm64) f=macOS-ARM64; s=83a0ed9b360e31c07b9bdfed3dadea01136f83fbe3b7f6f57112b2aa033783c5 ;;
    darwin-amd64) f=macOS-64bit; s=80418b41b3371b2013a28d438f6051e0d430ba6619a71efb4bcb423b367fdfd7 ;;
  esac
  local tgz; tgz=$(mktemp)
  fetch "https://github.com/aquasecurity/trivy/releases/download/v$TRIVY/trivy_${TRIVY}_$f.tar.gz" "$s" "$tgz"
  tar -xzf "$tgz" -C "$BIN" trivy && rm -f "$tgz" && chmod +x "$BIN/trivy"
  mark trivy "$TRIVY"
}

install_kubectl() {
  have kubectl "$KUBECTL" && return
  local s
  case $plat in
    linux-amd64) s=8f92535a14b567adbda5b48f8192105ad42f53027d9b5f9edb869451809917e6 ;;
    linux-arm64) s=5b00a68918f73c03b370264504ba5d378b39493d3267130b69f29cab0e019569 ;;
    darwin-arm64) s=c280c3ea64814f06deba5c8ff4bb8e275d5ea0e58a31bf4c0225fc2e59ef23d1 ;;
    darwin-amd64) s=b7df868e1fdc3decede81585420833708f79bc31b221c12eaafe30c8f80a9158 ;;
  esac
  fetch "https://dl.k8s.io/release/$KUBECTL/bin/${plat%-*}/${plat#*-}/kubectl" "$s" "$BIN/kubectl"
  chmod +x "$BIN/kubectl"; mark kubectl "$KUBECTL"
}

install_k3d() {
  have k3d "$K3D" && return
  local s
  case $plat in
    linux-amd64) s=06d8f25bc3a971c4eb29e0ff08429b180402db0f4dec838c9eac427e296800a0 ;;
    linux-arm64) s=03cde5cf23e6e8e67de5a039ecf26e5b85aca82fba3e5d13dadf904cd218a250 ;;
    darwin-arm64) s=fe106541d5d0a3f18debcd4d432a16f8c0ce3e6ddc06f8fbb6f696a122313e00 ;;
    darwin-amd64) s=b4aabc37534f95b9c764e7823f2df923f50d57600837aa60a06266cce47db732 ;;
  esac
  fetch "https://github.com/k3d-io/k3d/releases/download/$K3D/k3d-$plat" "$s" "$BIN/k3d"
  chmod +x "$BIN/k3d"; mark k3d "$K3D"
}

install_encore() { # the Encore CLI (MPL-2.0); its Linux build needs glibc 2.39+ (Debian 13, Ubuntu 24.04)
  have encore "$ENCORE" && return
  local t s
  case $plat in
    linux-amd64) t=x86_64-unknown-linux-gnu; s=024c1ecb79620bad77cfa4be5deaa94c67ee3052217bef5028052d9946a4f63a ;;
    linux-arm64) t=aarch64-unknown-linux-gnu; s=4c26fb0ef48b137c1b2f51a94a2692d3c3445682f87ee33eaf790c84455a4694 ;;
    darwin-arm64) t=aarch64-apple-darwin; s=daafcae43a7344e53952ab0c98cd94d029a1148a202cc2dc1f350683399edd7e ;;
    darwin-amd64) t=x86_64-apple-darwin; s=1c34ffe6b022a04e6a5d2ab349ae9e96c3d2a20d3971f86de884f6e07d02175d ;;
  esac
  local tgz dir; tgz=$(mktemp); dir="$PWD/.tools/encore"
  fetch "https://github.com/encoredev/encore/releases/download/$ENCORE/encore-$t.tar.gz" "$s" "$tgz"
  rm -rf "$dir" && mkdir -p "$dir" && tar -xzf "$tgz" -C "$dir" && rm -f "$tgz"
  ln -sf "$dir/bin/encore" "$BIN/encore"   # the CLI finds its helpers next to its real path
  mark encore "$ENCORE"
}

# OpenTofu (MPL-2.0). Checksums from the release's tofu_<version>_SHA256SUMS. That file is also signed
# with cosign (keyless, by OpenTofu's release workflow); to check the signature yourself:
#   cosign verify-blob --certificate tofu_<v>_SHA256SUMS.pem --signature tofu_<v>_SHA256SUMS.sig \
#     --certificate-identity "https://github.com/opentofu/opentofu/.github/workflows/release.yml@refs/heads/v1.13" \
#     --certificate-oidc-issuer https://token.actions.githubusercontent.com tofu_<v>_SHA256SUMS
# OpenTofu sends no telemetry (it dropped the version-check "checkpoint" call); its OpenTelemetry tracing
# is opt-in and off unless OTEL_TRACES_EXPORTER is set.
install_tofu() {
  have tofu "$TOFU" && return
  local s
  case $plat in
    linux-amd64) s=a3abfbe70027d0fe860b3c47d8fb4cdc7c306a74cc7ffaf1761cd7a99234088f ;;
    linux-arm64) s=379df860e3b0961bb78d25762a6ef2b670a461cf40df4da9684221b4d9625a8e ;;
    darwin-arm64) s=adc367bc4250e6654d937750c45c9d07eab312ada42dabbb9c5d52faaa0e1268 ;;
    darwin-amd64) s=a6af28fad7da89039391e2b5f9b1fc98ea022c974f839f00b12caee41a102530 ;;
  esac
  local tgz; tgz=$(mktemp)
  fetch "https://github.com/opentofu/opentofu/releases/download/v$TOFU/tofu_${TOFU}_${plat%-*}_${plat#*-}.tar.gz" "$s" "$tgz"
  tar -xzf "$tgz" -C "$BIN" tofu && rm -f "$tgz" && chmod +x "$BIN/tofu"
  mark tofu "$TOFU"
}
is_opentofu() { # an OpenTofu repo: scaffolded with --iac opentofu, or a root with a committed lock file
  grep -qs '"iac": *"opentofu"' .agentic-standard.json && return 0
  ls .terraform.lock.hcl live/*/.terraform.lock.hcl bootstrap/.terraform.lock.hcl >/dev/null 2>&1
}

install_go_tool() { # install_go_tool <name> <module@version-path> <version>
  have "$1" "$3" && return
  command -v go >/dev/null 2>&1 || { echo "install-tools: $1 needs Go on PATH" >&2; return 1; }
  GOBIN="$BIN" go install "$2@$3"
  mark "$1" "$3"
}

echo "Installing pinned tools into .tools/bin ($plat)"
install_gitleaks
install_osv
install_trivy
install_lefthook
[ -d deploy/k8s ] && install_kubectl   # the gate's iac step renders the Kustomize overlays
[ -f encore.app.json ] && install_encore   # the gate runs encore test, check and build
if is_opentofu; then install_tofu; fi   # the gate runs tofu fmt, validate and test
for extra in "$@"; do
  case "$extra" in
    cargo-deny) install_cargo_deny ;;
    cargo-llvm-cov) install_cargo_llvm_cov ;;
    golangci-lint) install_go_tool golangci-lint github.com/golangci/golangci-lint/v2/cmd/golangci-lint "$GOLANGCI" ;;
    govulncheck) install_go_tool govulncheck golang.org/x/vuln/cmd/govulncheck "$GOVULNCHECK" ;;
    kubectl) install_kubectl ;;
    k3d) install_k3d ;;
    encore) install_encore ;;
    tofu) install_tofu ;;
    *) echo "install-tools: unknown tool '$extra'" >&2; exit 1 ;;
  esac
done

# Git hooks for humans (agents use .claude/hooks). Skipped in CI.
if [ -z "${CI:-}" ] && [ -d .git ] && [ -f lefthook.yml ]; then
  "$BIN/lefthook" install >/dev/null && echo "  git hooks enabled (lefthook)"
fi
