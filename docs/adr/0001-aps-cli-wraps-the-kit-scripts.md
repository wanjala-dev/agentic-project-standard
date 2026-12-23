# 0001. The aps CLI wraps the kit's scripts and finds a kit checkout

- Status: superseded by [0002](0002-scaffolding-engine-in-go-with-manifests.md) for `aps new` and
  `aps doctor` (v0.10.0, preview). `aps check` and `aps add module` still work as described here.
- Date: 2026-12-22

## Context

The kit is a set of bash scripts (`scaffold.sh`, `doctor.sh`) plus the files they copy, and every
scaffolded project carries its own scripts (`scripts/check.sh`, `scripts/new-module.sh`). Agents read
and run those scripts directly, and `selftest/run.sh` proves what they do. We want one gh-style command
(`aps`) with help, examples, shell completion and stable exit codes, without creating a second
implementation that can drift from the scripts.

Two questions: how the CLI is built, and how it finds the kit's files.

## Decision

**1. Go and cobra, wrapping the scripts.** `aps` is a Go program using
[cobra](https://github.com/spf13/cobra) (Apache-2.0), the command library behind `gh` and `kubectl`.
It gives subcommands, POSIX flags, generated help and bash/zsh/fish/PowerShell completion
([cobra completions](https://cobra.dev/docs/how-to-guides/shell-completion/)). Each command calls a
script as `bash <script> <args>` and returns its exit code unchanged (a signal becomes 128+n). The
scripts stay the single source of truth that agents read. `aps new` declares scaffold.sh's flags so it
can offer help and completion, but passes through only the flags the user set, so scaffold.sh's
defaults and validation apply. A unit test parses scaffold.sh's option parser and fails if the two lists
drift. The CLI follows the conventions in [clig.dev](https://clig.dev/): output on stdout and messages on
stderr, `--json` for machines, flags taking precedence over environment variables over defaults, and
prompts only on a terminal (scaffold.sh already does this).

**2. Find a kit checkout; don't embed or download one.** The kit is found, in order, from:
1. `--kit <dir>`;
2. `$APS_KIT_DIR`;
3. the directories above the running binary (after resolving symlinks).

Each can be the kit directory or a repository root containing `skills/agentic-project-standard/`. An
explicit `--kit` or `$APS_KIT_DIR` that doesn't point at a kit is an error, never a silent fallback to
another kit. `aps check` and `aps add module` don't need the kit at all: they look for `scripts/check.sh`
in the current directory and its parents.

## Options considered for finding the kit

| Option | For | Against |
|---|---|---|
| **Embed the kit in the binary** (`go:embed`) | One self-contained file | `go:embed` patterns can't contain `..` and can't match files outside the package's module ([embed docs](https://pkg.go.dev/embed)). The Go stack's starter has its own `go.mod`, which makes it a separate module, so it can't be embedded even from a root module. Embedded files have no file modes, so scripts and hooks lose the executable bit. Working around both means a generated archive that has to be rebuilt and kept in sync. |
| **Fetch a pinned, checksum-verified kit release into a cache** | Standalone install; the kit version can be chosen per project | Needs published releases with checksums (and ideally build-provenance attestations, verified with `gh attestation verify`), which don't exist yet. A network step on first use. Can't be tested before releases exist. |
| **Find a kit checkout** (chosen) | Runs exactly the files agents read and the self-test proves. No duplication, no network. File modes come from git. Testable today. Works for a binary built in a checkout, and for a release archive that ships `skills/` beside the binary (GoReleaser archives can include extra files). | A bare `go install` binary needs `$APS_KIT_DIR` or `--kit`. |

## Consequences

- `aps new` output is byte-for-byte scaffold.sh's. The `cli` self-test section proves it: the same files,
  modes and report for four option sets, plus identical `--json --dry-run` output and exit codes.
- The CLI's version equals the kit's `VERSION` (a test enforces it), so `aps version` can show both and
  any mismatch is obvious.
- Usage errors (unknown flag or command, no kit, no project) exit 2, as `doctor.sh` and `check.sh` do.
  With `--json`, they are also written to stdout as `{"error": ...}`.
- Windows needs `bash` on `PATH` (Git Bash or WSL), as the scripts already do.

## Later (not in this change)

- **Distribution:** GoReleaser archives that include `skills/` (found by the lookup above), Homebrew,
  WinGet and deb packages, with build-provenance attestations. Publishing as a `gh` extension needs a
  repository named `gh-*`, which is the owner's decision.
- **Upgrades:** a Copier/cruft-style `aps upgrade`. The stamp (`.agentic-standard.json`) would record
  the answers and the template ref, and upgrades would use a 3-way merge between the old template, the
  new template and the project.
- **A fetched kit** (the cache option above), once releases with checksums exist.
