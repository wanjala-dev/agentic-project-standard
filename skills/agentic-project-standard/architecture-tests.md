# Architecture Tests (Fitness Functions)

Architecture tests turn the rules in `architecture.md` into executable checks. Without them,
the architecture is a suggestion that erodes one "just this once" import at a time. They are
**mandatory from the first commit**, run **first** in CI, and run on the agent's Stop hook.

---

## 1. Principles

1. **Static, fast, isolated.** Parse source files (Python `ast`, TS compiler API or
   dependency-cruiser). Never import the app, boot the framework or touch a database. The whole
   suite should run in seconds. In Django, override `django_db_setup` with a no-op and wrap every
   test in `django_db_blocker.block()`, so an accidental ORM query fails loudly.
2. **Auto-discover, never enumerate.** Scan every module/context directory. A new context gets
   every guardrail the moment its folder exists. No per-context test files to forget.
3. **One rule per test file, named as the invariant.** The file name is a sentence:
   `test_domain_is_framework_free.py`, `test_remediation_is_the_sole_writer.py`,
   `test_capabilities_are_gated_at_every_door.py`. The docstring states the rule, **why** it
   exists and where it's documented.
4. **Actionable failures.** Report every violation (not just the first) as
   `path:line imports X; rule; fix`. A developer or agent should be able to fix it without
   reading the test.
5. **Never baseline a real violation to go green.** Fix the code. If a fixture or the test
   itself is wrong, fix that instead.
6. **Allowlists are transitional and may only shrink.** When adopting a rule over existing
   drift, list the exact offenders, each with a comment saying what blocks removal. Add a test
   that **fails if an allowlisted entry no longer violates**, so the list can't rot. New
   entries require explicit review.
7. **Known gaps are strict expected failures.** If the rule is right but the code isn't there yet,
   ship the test as `@pytest.mark.xfail(strict=True, reason="<gap + ticket>")`. When someone
   fixes the gap, the test XPASSes and *fails*, which forces the marker's removal. An invariant
   that silently starts passing is how it rots.
8. **Guard the guards.** Every architecture test asserts an *absence*, so a scanner that silently
   stops finding imports makes the whole suite pass on a broken codebase. The scanner gets its own
   tests that assert a *presence*: it finds every import form (aliased, relative, deferred,
   multi-line, grouped), ignores comments and strings, and resolves paths correctly. Above all it
   names **the layer an import reaches, however the import is spelled**: `from pkg import
   infrastructure`, `use crate::{infrastructure::db}` and `super::super::infrastructure` are all
   imports of infrastructure, and a scanner that records only `pkg` or `infrastructure::db` lets
   them through every rule. Every starter ships these tests.
9. **Every new rule ships with its test.** A rule in `.claude/rules/` or an ADR that says
   "enforced" must point to the test that enforces it. If there's no test, it says "enforced by
   review only".

## 2. Catalogue

### A. Structure
| Test | Asserts |
|---|---|
| `test_context_layout` | Each context has the canonical folders; no unknown top-level folders |
| `test_ports_live_in_application` | Interfaces/ABCs only under `application/ports/` |
| `test_one_controller_one_routes_file` | HTTP adapter isn't split across files |
| `test_naming_conventions` | `*UseCase`, `*Port`, `*Repository`, `*Adapter` match their folder |
| `test_no_stray_files` | No docs or text files in source folders; root holds only the allowed files |

### B. Layer dependencies
| Test | Asserts |
|---|---|
| `test_domain_is_framework_free` | Domain imports only stdlib + shared kernel + its own domain |
| `test_application_is_framework_free` | Application bans framework/ORM/HTTP/queue/SDK prefixes (`django`, `rest_framework`, `celery`, `requests`, `redis`, `stripe`, `boto3`, …) |
| `test_application_is_orm_free` | No ORM model imports in use cases/services/handlers. **Exception: `application/providers/`** (composition root) |
| `test_driving_adapters_are_thin` *(starter)* | Driving adapters (`api`, `cli`, `workers`, `mappers`) import, from their own module, only the application layer, and no ORM, database driver or API client. That is how "thin" is checked: a controller that can't reach a repository can't grow the rule that belongs in the use case |
| `test_shared_kernel_is_innermost` | Shared kernel imports no context |

### C. Module boundaries
| Test | Asserts |
|---|---|
| `test_modules_talk_through_public_api` *(starter)* | Module A imports only B's public API (`application` + `service`/`commands`/`queries`/`events`) or the shared kernel. Everything else in B is private |
| `test_no_module_cycles` *(starter)* | Module dependency graph is a DAG |
| `test_module_owns_its_tables` | Only module X's repositories reference X's tables/models (no cross-module joins) |
| `test_integration_events_are_versioned` | Published events carry a version and only change additively (or via a new version) |

### D. Test hygiene
| Test | Asserts |
|---|---|
| `test_unit_tests_are_db_free` | No DB markers/fixtures under `tests/unit/` |
| `test_no_live_external_calls` | Test settings pin fake credentials, and clients refuse network calls (LLMs, payments, email) |
| `test_no_test_artifacts_in_repo` | Screenshots/traces/coverage aren't tracked |

### E. Single-source-of-truth invariants (add as the system grows)
| Test | Asserts |
|---|---|
| `test_<x>_is_the_sole_writer` | Only one module writes a given table/record |
| `test_single_<delivery/price/config>_path` | One email path, one price source, one schedule registry |
| `test_one_vocabulary` | One enum/tag vocabulary per concept, no parallel string literals |
| `test_settings_driven_<limits>` | Throttles and timeouts come from settings, not literals |

### F. Security invariants
| Test | Asserts |
|---|---|
| `test_capabilities_are_gated_at_every_door` | Every entry point to a dangerous capability (HTTP, task, handler, agent tool) goes through its authorization check |
| `test_tenant_scope_never_from_payload` | No handler/tool reads tenant/org id from request payload or tool args |
| `test_every_tool_declares_a_risk_tier` | (AI) Each agent tool declares risk + scope |
| `test_sole_<secret>_reader` | Only one module decrypts/reads a given credential |
| `test_secrets_never_enter_build_context` | `.dockerignore` excludes `.env*`, keys |
| `test_structured_log_format` / `test_no_pii_in_logs` | Loggers use the structured helper; no banned fields |
| `test_model_clients_bound_their_calls` | Every external/LLM client call has a timeout |

## 3. Python implementation

### Shared helper (`tests/architecture/_imports.py`)
The starter ships the full version; this is its core.
```python
from __future__ import annotations

import ast
from dataclasses import dataclass
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
CONTEXTS_DIR = ROOT / "src"  # or "components"


@dataclass(frozen=True)
class Import:
    path: Path
    line: int
    module: str


def contexts() -> list[Path]:
    return sorted(p for p in CONTEXTS_DIR.iterdir() if p.is_dir() and not p.name.startswith(("_", ".")))


def python_files(root: Path) -> list[Path]:
    return sorted(p for p in root.rglob("*.py") if "migrations" not in p.parts)


def is_module(dotted: str) -> bool:
    target = ROOT.joinpath(*dotted.split("."))
    return target.is_dir() or target.with_suffix(".py").is_file()


def imports_in(path: Path) -> list[Import]:
    package = list(path.relative_to(ROOT).with_suffix("").parts[:-1])
    tree = ast.parse(path.read_text(encoding="utf-8"), filename=str(path))
    found: list[Import] = []
    for node in ast.walk(tree):
        if isinstance(node, ast.Import):
            found += [Import(path, node.lineno, a.name) for a in node.names]
        elif isinstance(node, ast.ImportFrom):
            up = package[: len(package) - (node.level - 1)] if node.level else []  # relative imports
            base = ".".join([*up, node.module] if node.module else up)
            for a in node.names:
                # `from pkg import infrastructure` is an import of pkg.infrastructure, not of pkg
                sub = f"{base}.{a.name}"
                found.append(Import(path, node.lineno, sub if is_module(sub) else base))
    return found


def matches(module: str, prefix: str) -> bool:
    return module == prefix or module.startswith(prefix + ".")


def fmt(violations: list[str], rule: str) -> str:
    return f"{len(violations)} violation(s) of: {rule}\n  " + "\n  ".join(violations)
```
Notes:
- `ast.walk` also catches imports deferred inside functions. That's intended, because a deferred
  import is still a dependency.
- **Record the most specific module an import reaches.** The rules read the layer from the dotted
  path, so `from components.billing import infrastructure` recorded as `components.billing` passes
  all of them. The starter's scanner also follows attribute access through an imported package
  (`import components.billing` then `components.billing.infrastructure.repo`) and literal dynamic
  imports (`importlib.import_module("…")`, `__import__("…")`). Its guard tests plant each form.

### Layer purity
```python
"""Domain must be framework-free. Rule: architecture.md §1. Why: domain logic must be
testable and portable without the framework, ORM, or network."""
from tests.architecture._imports import contexts, fmt, imports_in, matches, python_files

BANNED = {"django", "rest_framework", "celery", "requests", "httpx", "redis", "boto3", "stripe", "sqlalchemy"}


def test_domain_is_framework_free():
    violations = []
    for ctx in contexts():
        for f in python_files(ctx / "domain") if (ctx / "domain").exists() else []:
            for imp in imports_in(f):
                if any(matches(imp.module, b) for b in BANNED) or ".infrastructure" in imp.module:
                    violations.append(f"{f.relative_to(ctx.parent)}:{imp.line} imports {imp.module}")
    assert not violations, fmt(violations, "domain imports only stdlib + shared kernel + own domain")
```

### Cross-context boundary (simplified; the starter ships the stricter public-API version)
```python
def test_no_cross_context_infrastructure():
    names = {c.name for c in contexts()}
    violations = []
    for ctx in contexts():
        for f in python_files(ctx):
            for imp in imports_in(f):
                parts = imp.module.split(".")
                # e.g. src.billing.infrastructure.repositories
                if len(parts) >= 3 and parts[1] in names and parts[1] != ctx.name and parts[2] in {"infrastructure", "mappers"}:
                    violations.append(f"{f.relative_to(ctx.parent)}:{imp.line} imports {imp.module}")
    assert not violations, fmt(violations, "use the other context's application service, a port, or an event")
```

### Composition-root exception
```python
def _is_provider(path) -> bool:
    return "providers" in path.parts  # application/providers/ may wire infrastructure
```
Apply it in `test_application_is_orm_free`. It's the **only** sanctioned exception.

### Transitional allowlist that can only shrink
```python
KNOWN_VIOLATIONS = frozenset({
    # billing: invoice service reads ORM directly. Blocked on extracting InvoiceReader port (#123).
    "billing/application/services/invoice_service.py",
})


def test_rule_holds_outside_allowlist():
    offenders = _find_offenders()
    new = offenders - KNOWN_VIOLATIONS
    assert not new, fmt(sorted(new), "new violation; fix it, don't allowlist it")


def test_allowlist_has_no_stale_entries():
    stale = KNOWN_VIOLATIONS - _find_offenders()
    assert not stale, fmt(sorted(stale), "fixed! remove these from KNOWN_VIOLATIONS")
```

### Known gap as a strict expected failure
```python
import pytest

@pytest.mark.xfail(strict=True, reason="Background task path to X skips the permission check (#456)")
def test_capabilities_are_gated_at_every_door():
    ...
```

### Unit tests are DB-free
```python
import re
DB_MARK = re.compile(r"pytest\.mark\.django_db|@pytest\.mark\.db\b|db_session")

def test_unit_tests_are_db_free():
    violations = [
        str(f) for ctx in contexts() for f in python_files(ctx / "tests" / "unit")
        if (ctx / "tests" / "unit").exists() and DB_MARK.search(f.read_text())
    ]
    assert not violations, fmt(violations, "unit tests use in-memory fakes; move DB tests to integration/")
```

### Library alternatives (use when the project outgrows hand-rolled tests)
The starter's AST tests have zero dependencies and cover the core set. Two maintained tools do
the boundary part declaratively, with better incremental-adoption tooling:

- **tach** (Rust, fast): declare modules and their allowed dependencies in `tach.toml`; it
  enforces **public interfaces** (other modules may only use what a module exports), forbids
  cycles, and can mark modules "unchecked" while you adopt it gradually. A good fit for the
  module rules (catalogue C) in a growing modular monolith. https://github.com/tach-org/tach
- **import-linter**: contracts for **layers** (B) and **independence** (C) in `pyproject.toml`.
  https://github.com/seddonym/import-linter

Either way, keep the AST tests for what these tools don't express (layout, test hygiene,
single-writer and security invariants: catalogue A, D, E, F). Static import analysis can't see a
dynamic import whose name is computed at run time (the starter's scanner does see
`importlib.import_module("a.literal.name")`). Don't write one in domain/application code.

`import-linter` example:
```toml
[tool.importlinter]
root_package = "src"

[[tool.importlinter.contracts]]
name = "Layers"
type = "layers"
containers = ["src.billing", "src.identity"]
layers = ["api | cli | workers", "infrastructure", "application", "domain"]

[[tool.importlinter.contracts]]
name = "Contexts are independent"
type = "independence"
modules = ["src.billing.infrastructure", "src.identity.infrastructure"]
```

## 4. Other languages (all shipped in `stacks/<language>/files`)

Every stack enforces the same rules, thin driving adapters included (`api` and `workers`, plus `cli`
and `mappers` where the layout has them).

- **TypeScript:** `tests/architecture/` runs in Vitest. `scan.ts` is a comment- and string-aware
  import scanner (static, imports no app code). `boundaries.test.ts` enforces layout, domain
  purity, application ≠ infrastructure, thin driving adapters, public `index.ts` only between
  modules, no module cycles and an innermost shared kernel. With `--framework react` the driving adapter
  is `presentation/` (components and hooks), `shell.test.ts` keeps the application shell honest (it
  imports modules only through `index.ts`, and no module imports it), and ESLint refuses the browser's
  network and storage APIs outside `infrastructure/`: that rule is about a global being used, not a
  file being imported, so it belongs to the linter. `scanner.test.ts` guards the scanner. `dependency-cruiser` adds a
  graph-level second check in CI.
- **Go:** `internal/architecture/` uses `go/parser` (imports only) over `internal/modules/<m>/`.
  The same rules apply; a module's public API is its root package. The compiler already forbids
  package cycles, so the tests forbid *module*-level cycles. golangci-lint v2 adds depth (gosec,
  wrapcheck, errorlint…).
- **Rust:** one crate per module in a workspace, so the **compiler** enforces public APIs (crate
  visibility) and Cargo forbids crate cycles. `crates/architecture/` tests what the compiler can't:
  layering inside a module crate (`crate::infrastructure` from `domain`…), internals not exposed as
  `pub mod`, no IO crates in the domain, thin driving adapters, and an innermost shared kernel. Its
  scanner writes out every leaf of a `use` tree (`use crate::{infrastructure::db}`) and makes
  `self::` and `super::` paths absolute, so a dependency reads the same however it is written.
- **Ruby (Rails):** Ruby has no imports; code reaches other code by naming constants, autoloaded
  by Zeitwerk (file path = constant name). `test/architecture/scan.rb` parses files with Prism (no app
  code loaded) and resolves each constant reference lexically, innermost scope first, against the
  constants `app/modules` defines; an unresolved name is external (core, a gem, Rails). The tests then
  apply the same rules: a pure domain, application ≠ infrastructure (providers excepted), thin driving
  adapters (`driving_adapters_test.rb`), other modules only through `app/modules/<module>.rb`, no module
  cycles, and the §3 layout. Guard tests check the
  resolver. The gate's `zeitwerk:check` makes sure every file defines the constant its path names, which
  the resolver relies on.
- **Java/Kotlin:** ArchUnit expresses all of the above directly.
- **OpenTofu (`--iac opentofu`):** infrastructure has no imports, so the "architecture tests" are policy
  checks, run by `scripts/check.sh policy` (and the Stop hook, via `.claude/arch-tests.cmd`). trivy's
  built-in AWS checks catch insecure resources (public buckets, a missing public access block,
  unencrypted storage, open ingress inside a security group). The repo's own Rego in `policy/` adds what
  they miss and the structure rules: SSH/RDP open to the internet through the standalone rule resources
  (`admin_ports.rego`), any Allow of `*`/`*:*` in a managed or inline IAM policy (`iam_wildcards.rego`),
  no provider block inside a module and no module reaching into another (`module_boundaries.rego`, on
  trivy's `terraform-raw` input), and the required `default_tags` on every AWS provider
  (`required_tags.rego`, on the adapted `cloud` input, which resolves locals). Two rules are
  plain text checks in `check.sh`, because trivy hands Rego evaluated values rather than source: no
  literal 12-digit account ID outside an `env.tf`, and no `../` out of a module's directory. The
  self-test plants each mistake and requires the finding's ID in the output.

## 5. Wiring

- **Location:** `tests/architecture/`, with its own conftest that blocks DB access.
- **CI order:** lint → **architecture** → unit → integration → build. Architecture runs first
  because it's the fastest and its failures explain the others.
- **Agent hook:** a Stop hook runs `tests/architecture/` when source files changed and exits 2 with
  the failure tail, so the agent fixes violations before handing back. Give it a kill-switch file for
  messy WIP branches.
- **Run it on the branch's code:** in containerized setups, mount the worktree over the app
  directory so you test the branch, not the deployed image.

## 6. When to add a new architecture test

- A boundary or invariant was violated once in review or in prod: **encode it so it can't recur.**
- A new ADR makes a binding decision: its "Consequences" section names the test.
- A second implementation of something appears (second scanner, second payment provider):
  add the test that keeps the extension point honest ("adding a source changes nothing downstream").
- A security property is claimed anywhere (docs, sales, a questionnaire): it gets a test.
