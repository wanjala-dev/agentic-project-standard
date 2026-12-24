# 0002. Scaffolding and doctor in Go, templates described by manifests, the kit embedded in aps

- Status: accepted; built in four steps, completed in v0.15.0 (see "Delivery"). Supersedes [0001](0001-aps-cli-wraps-the-kit-scripts.md)
  for scaffolding and doctor. `aps check` and `aps add module` keep running the project's own scripts.
  Section 6's launchers (scaffold.sh, doctor.sh) were removed in v0.21.0: see [0003](0003-aps-is-the-only-entry-point.md).
- Date: 2026-12-23

## Context

0001 made `aps new` and `aps doctor` wrappers around `scaffold.sh` and `doctor.sh`. That kept one
implementation, but the wrong one to grow: scaffold.sh's behaviour lives in `if`s, a `copy_tree` order,
`subst` and `drop_lines` calls keyed on file names, and an `omit` file. Adding a stack means editing
that logic. A binary that needs a kit checkout beside it isn't a tool you can install. And nothing can
upgrade a project, because nothing records the answers it was made from.

We want: **Go as the single implementation** of scaffolding and doctor, **templates described as
data**, and **the kit inside the binary**, while the scripts generated into projects (`scripts/check.sh`,
`container.sh`, `k8s.sh`, `security.sh`, `install-tools.sh`, hooks) stay bash. They are the project's
own gate and must run with nothing but the project.

## Decision

### 1. Manifests: TOML, schema 1, beside each layer

A **layer** is a directory of template files (a stack, framework, add-on, deploy target, CI variant,
agent, the common starter). Its manifest is the file beside it, `<layer dir>.toml`
(`stacks/python.toml` for `stacks/python/`, `ci/gitlab/python.toml` for `ci/gitlab/python/`). Beside,
not inside: the layer directory stays exactly the files a project gets, and scaffold.sh, which copies
whole directories, can't copy a manifest by mistake while both exist.

A layer manifest declares:

| Key | Meaning |
|---|---|
| `tree` | the directory copied whole (`"."`, `"files"`, or `""` for none) |
| `files` | single files copied to a chosen path (`RULES.md` -> `.claude/rules/python.md`; a glob into a directory) |
| `executable` | globs written with mode 0755 (embedded files have no modes) |
| `renames` | tree path -> project path, for names go:embed can't carry (`go.mod.tmpl` -> `go.mod`) |
| `omit` | project paths no later layer may write (a framework replacing the stack's server) |
| `lang`, `implies`, `sets_framework` | a framework's language and the add-ons it needs; an add-on that is a framework alias |
| `requires` | rules checked when the framework or add-on is chosen, each with its error message |
| `values` | stack facts used in text (`public_api`, `arch_tests_dir`, `arch_cmd`) |
| `transform` | edits to files written this run: `replace`/`with`, `regex`/`with` (line by line), `drop_lines_containing`, `drop_lines_matching` (+ `unless_contains`), `set_content`, `json_delete` |

`kit.toml` holds what is kit-wide: the options (values or pattern, conditional defaults, error text, and
where each value's manifest is), the rules, the interactive prompts, **the ordered list of layers** with
their conditions (most specific first; the first copy of a path wins), kit-wide excludes and ignores,
placeholders that appear in many layers (`__K8S_NAME__`), generated files (`.claude/arch-tests.cmd`), the
directories every project gets, and the next steps.

Conditions are tables, AND-ed: `{ lang = "python" }`, `{ framework = ["django", "flask"] }`,
`{ deploy_not = "none" }`, `{ addons_has = "postgres" }`, `{ addons_lacks = "ai" }`, `{ ddd = true }`,
`{ any = [{...}, {...}] }`. Text refers to values as `${name}`. There is no expression language and no
template language: every bash `if` became a condition on a layer, a transform, a rule or a next step.

**Strictness.** Every manifest says `schema = 1`; the engine refuses another. Decoding rejects unknown
keys, so a typo fails instead of being ignored. The engine then checks every condition against the
option values (`framework = "djanga"` fails), every `${name}`, glob and regular expression, and that each
`tree` exists. Schema tests check the manifests against the files: `executable` must equal the git mode
of every file it covers; every `__NAME__` in a layer must have a transform that replaces it at that
file's project path; per-item layers (add-ons, agents) must not write the same path, so the order a user
lists them in can't change the result; every layer directory must have a manifest (a short, shrinking
list names the ones not ported yet).

**Why TOML.** It has comments, a small spec, and no implicit typing ([TOML v1.0.0](https://toml.io/en/v1.0.0)).
YAML's implicit typing (in YAML 1.1, `on`/`no` read as booleans and leading-zero numbers as octal) is a
known trap for exactly the values manifests hold, such as file modes; YAML 1.2 "removed many of the
problematic implicit typing recommendations", but parsers differ in which version they follow
([YAML 1.2.2, §1.2](https://yaml.org/spec/1.2.2/#12-yaml-history));
JSON has no comments ([RFC 8259](https://www.rfc-editor.org/rfc/rfc8259)). CUE or Jsonnet would add a
language to learn for what is a few tables. The decoder is [go-toml v2](https://github.com/pelletier/go-toml)
(MIT), whose `DisallowUnknownFields` gives the strict decode. The Go structs in
`cli/internal/modules/scaffolding/domain/manifest.go` are the schema.

Precedent: Copier describes a template's questions and their conditions as data in `copier.yml` and
records the answers in the project ([Copier: configuring a template](https://copier.readthedocs.io/en/stable/configuring/)).
We take the data-described choices and the recorded answers, not the Jinja templating: the kit's files
stay plain files that are valid on their own, with a few `__NAME__` placeholders.

### 2. The engine

A new module, `scaffolding`, with the Go stack's layers (`domain` pure, `application` with ports,
`infrastructure` adapters) and the CLI's architecture tests:

1. **parse** scaffold.sh's command line (including the legacy `<dir> python|common [name]` form);
2. **prompt** (kit.toml's prompts; shown only when stdin is a terminal, as bash's `read -p`);
3. **resolve** the choices in scaffold.sh's order, so the first error is the same one, with the messages
   from the manifests;
4. **plan**: the active layers in order; every tree, then every single file, then generated files; a
   path already in the project is skipped (listed once), a path already planned is shadowed (not a skip);
5. **render** each file through the transforms that match its project path;
6. **write** with `O_EXCL` (never overwrites, never follows a symlink planted at the path), the empty
   directories, the stamp, then `git init` unless the target is inside a work tree.

`--dry-run` and `--json` print the same report, byte for byte, as scaffold.sh.

### 3. The kit embedded in the binary: go.mod at the repository root

`//go:embed` patterns can't contain `..` and can't leave the package's module
([embed](https://pkg.go.dev/embed)), and the kit is at `skills/agentic-project-standard`, outside
`cli/`. Options:

| Option | Against |
|---|---|
| **go.mod at the repository root** (chosen); the root package (`kit.go`) embeds `all:skills/agentic-project-standard` | A root `.go` file in a repository that is mostly a skill. Go commands are scoped to `./cli/... .` because one template (Encore's `tools/migrate-wait`) is a Go file inside the kit. |
| A generated copy of the kit under `cli/`, embedded from there | Two copies that must be kept in sync, and a build step before every build: the drift 0001 rejected. |
| Fetch a kit release at run time | Needs the network and published releases; not testable today. |

With go.mod at the root, the module's version is the kit's tag: `go install
github.com/wanjala-dev/agentic-project-standard/cli/cmd/aps@vX.Y.Z` builds a binary carrying exactly kit
vX.Y.Z, and the CLI's import paths don't change. It also keeps releases a single-module project:
GoReleaser's monorepo support (a module in a subdirectory with prefixed tags) is a Pro feature
([GoReleaser Pro](https://goreleaser.com/pro/)).

What embedding loses, and how the manifests restore it:
- **Modes**: embedded files are read-only with no executable bit; `executable` globs restore them, and a
  test keeps them equal to git's. (`starter/common/scripts/_check_lib.sh` was 0644 in git while every
  project got it 0755 from scaffold.sh's blanket `chmod`; it is now 0755 in git, like `hooks/_lib.sh`.)
- **Directories with a go.mod** are separate modules, and the go command skips them silently when it
  walks an embedded directory (verified with Go 1.27.5). The Go starter has one, so it becomes
  `go.mod.tmpl` and `renames` restores the name. That rename needs a scaffold.sh change too, so it lands
  with the Go stack's manifest (step 2), and until then the schema test lists `stacks/go` as not ported.
- **Dot and underscore files** (`.claude/`, `_wsgi`, `_lib.sh`) are excluded from a walk unless the
  pattern starts with `all:`, so it does.

`--kit <dir>` and `$APS_KIT_DIR` still select a kit directory, read from disk, for kit development.
Without them the embedded kit is used; the engine never looks beside the binary.

### 4. The stamp, schema 2, and how a future upgrade uses it

`.agentic-standard.json` keeps schema 1's keys first, in the same order and format (`doctor.sh` reads
the first `"key": value` line it finds, so it keeps working), then adds:

```json
  "schema": 2,
  "answers": {"name": "svc", "module": "example.com/svc", "no_ai": false, "ai_attribution": "none", "python": "3.14", "line_length": ""},
  "template": {"kit_version": "0.11.0", "source": "embedded", "revision": "<git sha aps was built from>"}
```

With the top-level choices, `answers` is every input the engine takes, so the project can be
regenerated exactly. `template.source` says whether the kit was embedded (then `revision` identifies
it) or a kit directory (then `revision` is empty, since the binary's revision says nothing about it).

**Schema 3 adds `files`** (v0.16.1), always the last key: every project path the kit has a file for,
written or already there, one per line and sorted. It is how a re-run tells a file the project deleted on
purpose (in `files`, missing now: left out and listed, `--restore` writes it again) from one the kit
added since (not in `files`: written). Each run adds its paths; nothing else in the stamp changes. A
stamp from before schema 3 gains `files` on its next re-run; for that run, git history stands in for it:
a path deleted (or moved away) in the commits after the one that added the stamp counts as deleted. A
file removed before its first commit under an old stamp can't be told apart and is written again. A stamp
aps can't edit safely is left as it is, with a warning.

**Migration from schema 1** (no `"schema"` key): the top-level keys are read as they are; the missing
answers are inferred from the project (`name` from the directory, `module` from go.mod, `python` from
`.python-version`, `line_length` from pyproject.toml, `.prettierrc.json` or rustfmt.toml,
`ai_attribution` from AGENTS.md's rule line, `no_ai` = django without the ai add-on) and the template
is the tag of `version`. An upgrade would show the inferred answers for confirmation before using them.

**Upgrade (designed, not built).** Copier's update regenerates a fresh project from the old template
version with the recorded answers, diffs it against the project to get the project's own changes, applies
the new template, and re-applies those changes ([Copier: updating a project](https://copier.readthedocs.io/en/stable/updating/)).
`aps upgrade` would do the same as a three-way merge per file: base = the old version rendered from the
answers (every aps release embeds its kit, so the old version is the old aps binary, `aps new --json`
into a temporary directory), ours = the project, theirs = the new version; `git merge-file` per file,
conflicts left as markers.

### 5. Doctor in Go

A module of its own, `doctor`: the checks are pure functions over a read-only `Repo` port (the disk and
git in production, an in-memory repository in unit tests) and a `Kit` port (the version and the current
hook scripts, from the embedded kit, so no checkout is needed). The same checks, ids, details, fixes,
`--json` document and exit codes as `doctor.sh`, in the same order (step 3).

Its parity test found four doctor.sh bugs, fixed in both:
1. An OpenTofu repo that wasn't scaffolded was detected only with a provider lock file in the root
   *and* one in a `live/<env>` root (`ls` of both fails when either is missing); either now suffices.
2. The `:latest` check meant to skip comment lines, but its filter ran on `file:line:` output and never
   matched, so `# FROM x:latest` failed the check.
3. On macOS, a Dockerfile with no named stages passed "pinned by digest" whatever its base images:
   `grep -vxE "scratch|"` is an error to BSD grep, which then printed nothing.
4. `--help` printed a line of the script's code (`set -uo pipefail`).

Lists in details are in byte order everywhere (hook scripts, actions, base images, the `:latest` files),
not readdir or locale order.

### 6. Distribution, and scaffold.sh and doctor.sh as launchers (v0.15.0)

**aps is the only implementation.** `aps new` and `aps doctor` run the engine and doctor; scaffold.sh and
doctor.sh are launchers that run the same code through hidden `aps __scaffold` and `aps __doctor`
commands, which take their command lines verbatim (the legacy `<dir> python|common [name]` form,
`--help` and `--version` included). SKILL.md keeps pointing at scaffold.sh and doctor.sh, so the skill
works as before.

**The launcher** (`skills/agentic-project-standard/aps-launch.sh`, sourced by both) gets aps for the kit's
VERSION, in this order:
1. `$APS_BIN`, when set;
2. the release for VERSION, cached after it was verified;
3. the release downloaded from GitHub (`aps_<version>_<os>_<arch>.tar.gz`), its SHA-256 checked against
   the release's `checksums.txt`, and its build provenance with `gh attestation verify --repo
   wanjala-dev/agentic-project-standard` when gh is installed and logged in; otherwise checksum only, with
   a warning (`APS_REQUIRE_ATTESTATION=1` makes that an error);
4. a build from the checkout the skill is, with Go 1.27 or later (cached; rebuilt incrementally);
5. otherwise an error that says how to get it.
A checksum or attestation failure stops; it never falls back to a build. A release that isn't published
is remembered for an hour, so a checkout ahead of its release doesn't ask on every run. The kit used is
always the one beside the launcher, so a checkout's own files are what get scaffolded. The `cli` self-test
proves each path: the build in a checkout with Go (same tree as `aps new`), a release downloaded,
verified, cached and run without Go, a tampered release refused with no fallback, and the message with
neither Go nor a release.

Why the checksum comes from the release and not from the repository: sums for a release can only be
committed after the release exists, so the kit at that tag couldn't carry its own. The attestation is
what ties a downloaded archive to this repository's release workflow; the checksum guards against a
corrupted or swapped download.

- **GoReleaser (OSS)** (`.goreleaser.yaml`): builds for linux, darwin and windows on amd64 and arm64
  (`CGO_ENABLED=0`, `-trimpath`, commit timestamps for reproducible files, the version stamped from the
  tag); archives named as the launcher expects; `checksums.txt`; an SPDX SBOM per archive with Syft (only
  installer and disk-image SBOMs are Pro, [GoReleaser SBOMs](https://goreleaser.com/customization/sbom/)).
  No Pro feature is used ([GoReleaser Pro](https://goreleaser.com/pro/)). Checked with `goreleaser check`
  and a snapshot build (v2.20.5).
- **A release workflow that runs only on `v*` tags** (`.github/workflows/release.yml`): it refuses a tag
  that isn't the kit's VERSION, runs GoReleaser, then attests every file in `checksums.txt` with
  `actions/attest` (`id-token: write`, `attestations: write`; [GoReleaser attestations](https://goreleaser.com/customization/attestations/),
  [GitHub artifact attestations](https://docs.github.com/en/actions/security-for-github-actions/using-artifact-attestations/using-artifact-attestations-to-establish-provenance-for-builds)).
  Only the owner pushes tags; this work pushed none.
- **Add-ons are the manifests that exist**: the `addons` option has no list; every
  `stacks/python/addons/<name>.toml` is an add-on, and the error lists them.

### 7. scaffold.sh bugs the parity test found

Fixed in both in step 2 (v0.13.0), and kept fixed by `TestParityFixedBashBugs`; since then the comparison
normalizes nothing but the temporary directories' paths:
1. A file two layers provide that already exists is listed twice in `skipped`.
2. A choice rejected after the target directory is created (name, add-on, agent) leaves an empty directory.
3. An add-on or agent listed twice is copied, stamped and reported twice.
4. `chmod +x scripts/*.sh .claude/hooks/*.sh` changes the project's own scripts even when they were skipped.
5. Add-on names are checked against a directory, so `--addons ../addons` is accepted and the run fails
   half-way through copying.
6. Within a layer, files were listed in `find`'s readdir order, which depends on the filesystem. Both now
   list them in byte order of the path (`LC_ALL=C sort -z`), and copy single files (rules, templates)
   most specific first, like the trees, so `copied` is the same list in the same order everywhere.

## Delivery

1. **Manifest schema, engine, embedding** (this change): the common layers and the whole Python stack
   (Django, Flask, every add-on, k8s, every CI) and `--lang none`, without touching scaffold.sh or
   doctor.sh. Preview: `aps new --engine go`. The engine already parses and checks `--iac` (its value,
   the app options it refuses, its CI rule) with scaffold.sh's messages; the OpenTofu layer itself is
   ported in step 2. Parity: a seeded covering array over 11 dimensions (every pair of supported values,
   57 option sets), 43 fixed cases (existing files, interactive answers, legacy forms, every rejection,
   `--iac` included), re-scaffolding, in the `cli` self-test section.
2. **Every layer described** (v0.13.0): TypeScript and Encore, Go (its `go.mod` is now `go.mod.tmpl`,
   restored by `renames`), Rust, Ruby and Rails (`ruby_app` derived; `ruby_version` read from the kit's
   `.ruby-version` by a file-sourced value), OpenTofu, the Encore and Rails deploy layers and every CI
   variant; the scaffold.sh fixes above. Parity, compared in order with no normalization: a covering
   array over every stack (94 option sets), 81 fixed cases including all 27 combinations of the core
   self-test's leftover scan, the cli section's option sets, interactive runs for each stack and `--iac`.
3. **Doctor in Go** (v0.14.0), with the fixes above. Preview: `aps doctor --engine go`. Parity: 35
   repositories (clean scaffolds of every stack, each check's mistake planted, schema 1 and 2 stamps,
   repositories never scaffolded, OpenTofu ones included), each audited as text, as `--json` and from
   inside, byte for byte with the same exit code, plus the usage errors.
4. **The switch** (v0.15.0): `aps new` and `aps doctor` run the Go implementations; scaffold.sh and
   doctor.sh are launchers (section 6); the bash implementations, the `omit` files and the parity tests
   that compared against them are gone; add-ons come from the manifests; GoReleaser config and the
   tag-only release workflow.

## Consequences

- Adding a stack is adding files and a manifest; the engine doesn't change.
- Until step 4, scaffold.sh and the manifests both described the kit, kept in step by the parity tests.
  Since step 4 there is one implementation; the schema tests (modes, placeholders, layer manifests) and
  every self-test section, which scaffold through scaffold.sh and so through aps, guard it.
- scaffold.sh and doctor.sh need aps: a published release (no Go needed) or Go 1.27+ in a checkout.
- One more dependency in the binary: go-toml v2 (MIT), listed in TOOLS.md.
