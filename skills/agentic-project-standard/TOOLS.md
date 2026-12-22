# Tools the standard uses, and their licenses

Everything here is open source and free to use commercially, including inside a company. None needs
a paid plan, a license key or an account. Checked against each project's repository on 2026-12-22.
Versions are pinned in `starter/common/scripts/install-tools.sh` (with SHA-256 checksums) and in
each stack's manifest.

## Security scanners
| Tool | What it does | License |
|---|---|---|
| [gitleaks](https://github.com/gitleaks/gitleaks) (CLI) | Finds secrets in the working tree, staged changes and git history | MIT |
| [osv-scanner](https://github.com/google/osv-scanner) | Finds dependencies with known vulnerabilities, from any lockfile | Apache-2.0 |
| [govulncheck](https://github.com/golang/vuln) | Go: reports vulnerabilities your code can actually reach | BSD-3-Clause |
| [cargo-deny](https://github.com/EmbarkStudios/cargo-deny) | Rust: advisories, licenses, banned crates, allowed sources | MIT OR Apache-2.0 |
| [zizmor](https://github.com/zizmorcore/zizmor) | Audits GitHub Actions workflows | MIT |
| ruff `S` rules | Python: the bandit security checks, built into the linter | MIT |
| gosec (via golangci-lint) | Go: security checks | Apache-2.0 |

**Deliberately not used:** the official `gitleaks-action` for GitHub. Since v2 it is under a commercial
license and needs a license key for organization accounts. The standard runs the MIT-licensed gitleaks
CLI directly instead, which has no such requirement. Semgrep's maintained rule packs are under a
license that restricts some commercial uses, so they are not bundled either.

## Quality tools
| Tool | Used for | License |
|---|---|---|
| [lefthook](https://github.com/evilmartians/lefthook) | Git hooks for every language | MIT |
| ruff, uv | Python lint/format, packaging | MIT OR Apache-2.0 |
| mypy | Python type checking | MIT |
| pytest, pytest-cov, pytest-socket | Python tests, coverage, network blocking | MIT |
| TypeScript, typescript-eslint, ESLint, Prettier, Vitest | TypeScript checks | Apache-2.0 / MIT |
| knip | TypeScript dead code | ISC |
| dependency-cruiser | TypeScript dependency graph rules | MIT |
| golangci-lint | Go linters | GPL-3.0 (see note) |
| clippy, rustfmt | Rust lint/format | MIT OR Apache-2.0 |
| cargo-llvm-cov | Rust coverage | MIT OR Apache-2.0 |

## Update bots
| Tool | Where | License |
|---|---|---|
| Dependabot | GitHub (built in, free) | MIT |
| [Renovate](https://github.com/renovatebot/renovate) | GitLab, Buildkite and anywhere else | AGPL-3.0 (see note) |

**Note on GPL/AGPL tools.** golangci-lint and Renovate are programs you *run*; they are not linked
into or shipped with your software, so their licenses place no conditions on your code. The AGPL
matters only if you modify Renovate itself and offer the modified version to others as a service.
If your company bans these licenses outright, drop golangci-lint for `go vet` + `staticcheck`
(BSD-style/MIT), and use your git host's own update bot.

This is a summary, not legal advice; your company's open-source policy decides.
