# Contributing

Thanks for helping. The one rule: **every claim the standard makes has a test.**

## Setup
```bash
git clone https://github.com/wanjala-dev/agentic-project-standard.git && cd agentic-project-standard
selftest/run.sh core        # needs git, jq, Go 1.27+ (the self-test builds aps from the checkout; or set APS_BIN), uv for the hook tests
selftest/run.sh security    # needs network
selftest/run.sh python      # also: typescript, go, rust (each needs its toolchain)
```
Sections whose toolchain is missing are reported as SKIPPED, never as passed. CI runs all of them.
No toolchain locally? Run a section in its pinned image, for example:
`docker run --rm -v "$PWD":/kit -w /kit rust:1.100.1-bookworm bash -c 'rustup component add rustfmt clippy; selftest/run.sh rust'`

## Making a change
1. Branch from `main` (`feat/…` or `fix/…`). `main` only takes pull requests.
2. Change the kit under `skills/agentic-project-standard/`.
3. Add or extend a self-test that fails without your change: a planted problem that must be caught,
   or a clean scaffold that must pass. A rule without a test doesn't ship.
4. Run the affected self-test sections, and `claude plugin validate . --strict` if you touched plugin files.
5. Add a line to `CHANGELOG.md`. Bump `skills/agentic-project-standard/VERSION` and
   `.claude-plugin/plugin.json` together when the change affects scaffolded projects.

## Adding a stack or add-on
A stack is `stacks/<lang>/{files/, RULES.md}` plus `ci/<provider>/<lang>/`, each with a manifest beside it
(`stacks/<lang>.toml`, `ci/<provider>/<lang>.toml`; see `kit.toml` and ADR 0002); an add-on is
`stacks/python/addons/<name>/` with `<name>.toml`, and exists once its manifest does. It needs: a
`scripts/check.sh` with the standard steps, architecture tests with scanner self-tests ("guard the
guards"), a `scripts/new-module.sh`, pinned versions, and a `section_<lang>` in `selftest/run.sh` that
proves the gate passes clean and catches each planted violation. Only add one that has worked in a
real project.

## Tools and licenses
New tools must be open source and free for commercial use without a key or account. Add them to
`TOOLS.md` with the license, and pin them (with a checksum if they are downloaded binaries).

## Keep it generic
No company names, private paths, personal details or secrets, in code, docs, tests or commit messages.
