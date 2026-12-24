# 0003. aps is the only entry point: scaffold.sh and doctor.sh are removed

- Status: accepted (v0.21.0). Supersedes section 6 of [0002](0002-scaffolding-engine-in-go-with-manifests.md)
  where it keeps scaffold.sh and doctor.sh as launchers. The rest of 0002 stands.
- Date: 2026-12-24
- Enforced by: the `cli` self-test (the scripts and the launcher don't exist, the docs name none, the hidden
  commands are usage errors) and `TestCommandsReachTheirTargets` in `cli/cmd/aps`.

## Context

0002 made `aps` the only implementation of scaffolding and doctor, and kept `scaffold.sh` and `doctor.sh`
as launchers: ten-line scripts that found an `aps` binary for the kit's version (a cached release, a
download checked against its checksum and attestation, or a build from the checkout) and ran it through
hidden `aps __scaffold` and `aps __doctor` commands. The reason was that the skill would keep working with
nothing installed.

That left two ways to do one thing, and the second one cost more than it looked:

- **Two names for every command.** The docs, the skill and the examples said `scaffold.sh`; the tool said
  `aps new`. A reader could fairly conclude there were two implementations, or that the script was the
  real one.
- **A second command line to keep alive.** The hidden commands took the scripts' command lines verbatim,
  so the engine kept a parser for forms `aps new` can't express: the legacy `<dir> python|common [name]`
  form, and its own `--help` and `--version` beside cobra's. The full option reference was reachable only
  through the script; `aps new --help` showed cobra's one-line flag summaries.
- **A launcher that was a small package manager in bash:** download, checksum, attestation, cache, build
  fallback, an hour-long memory of unpublished releases. About 140 lines with their own failure modes, and
  a fifth of the `cli` self-test existed to prove them.
- **A version nobody could run.** Between a version bump and its tag there is no release, so on a machine
  without Go 1.27 the launcher could run nothing, while an installed `aps` of the previous version sat on
  the PATH unused.

## Decision

`aps` is the kit's only entry point.

1. **Removed:** `scaffold.sh` and `doctor.sh` (at the repository root and in the skill), `aps-launch.sh`,
   the hidden `aps __scaffold` and `aps __doctor` commands, the legacy positional form, and the engine's
   own `--help` and `--version` (cobra answers those).
2. **`aps new --help` carries the full option reference** the script printed: what each choice brings, and
   its default.
3. **People and agents install `aps`** the way any command-line tool is installed, with no script in
   between:
   - `go install github.com/wanjala-dev/agentic-project-standard/cli/cmd/aps@latest` with Go 1.27+ (the
     kit is embedded, so this is complete; Go's checksum database verifies the source); or
   - the release archive for the platform, checked before it is run: `gh release download`, the checksum
     against `checksums.txt`, and `gh attestation verify`. README.md and SKILL.md give the five commands.
4. **The skill says to check `aps version`** against the `VERSION` beside it and to install or upgrade
   `aps` when it is missing or older. The kit an installed `aps` scaffolds from is the one embedded in it;
   `--kit` and `$APS_KIT_DIR` remain for kit development.
5. **The self-test and the evals use `aps`:** `$APS_BIN` when set, otherwise a build from the checkout,
   always with the checkout's kit.
6. **A project's own scripts stay** (`scripts/check.sh`, `scripts/new-module.sh` and the rest). They are
   the project's gate: git hooks, agents' hooks and CI run them with nothing installed, and `aps check`
   and `aps add module` run them. This decision is about how the kit is entered, not about what a project
   contains.

## Alternatives

| Alternative | Why not |
|---|---|
| Keep the launchers, change only the docs to say `aps` | The second command line, the launcher and its tests stay, for a path the docs no longer mention. |
| An `install.sh` that downloads and verifies the release | It is the launcher's download half under another name: a shell script to maintain and to trust before the verified binary exists. The five commands it would run fit in the README, where they can be read before they are run. |
| A Homebrew tap | A second repository and a release step for one platform. Worth doing when there are users asking for it. |

## Consequences

- One name in every doc and every error message. `doctor`'s fixes say `aps new`.
- **A version is usable once it is tagged.** `go install …@latest` and the release download both resolve
  to the newest tag, so a merged version that isn't tagged reaches nobody outside a checkout. Tagging is
  the release step and stays with the owner.
- **The download is verified by the person installing, not by a script on every run.** The checksum and
  attestation checks are two of the five commands; someone who skips them isn't stopped. `go install`
  verifies through Go's checksum database regardless.
- **The skill's text and the installed tool can differ in version.** A plugin update brings a newer
  SKILL.md while `aps` stays as installed; the skill tells the agent to compare versions first.
- Anything that called `scaffold.sh` or `doctor.sh` breaks and must call `aps new` or `aps doctor`. The
  options are the same; the directory can come before or after them.
- The `cli` self-test loses the launcher's cases (release download, tampered checksum, no Go) and gains
  direct checks of `aps new` and `aps doctor`.
