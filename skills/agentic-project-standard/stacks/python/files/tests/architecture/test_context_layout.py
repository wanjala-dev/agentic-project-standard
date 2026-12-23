"""Every bounded context follows the canonical layout (agentic-project-standard architecture.md §3).

Why: a predictable shape is what lets people and agents find things and lets the other
architecture tests reason about layers by folder name.
"""

from tests.architecture._imports import CONTEXTS_DIR, contexts, fmt, python_files, rel

REQUIRED = {"application"}  # domain/ is optional: lighter modules skip it (architecture.md §2)

# architecture.md §3, verbatim. A module may drop parts it doesn't need, never add its own. The kit's
# self-test checks these sets against §3, so this file and the document can't drift apart.
ALLOWED = {"api", "mappers", "cli", "workers", "application", "domain", "infrastructure", "tests"}
INSIDE = {
    "application": {
        "service.py",
        "commands.py",
        "queries.py",
        "events.py",
        "use_cases",
        "ports",
        "handlers",
        "providers",
    },
    "domain": {"model", "events.py", "services.py", "policies.py", "errors.py"},
    "infrastructure": {"repositories", "adapters", "outbox"},
    "tests": {"unit", "integration", "conftest.py"},
}
ALWAYS = {"__init__.py", "__pycache__", "py.typed"}


def test_contexts_root_exists():
    assert CONTEXTS_DIR.is_dir(), f"{CONTEXTS_DIR} is missing; configure CONTEXTS_PACKAGE in _imports.py"


def test_contexts_have_required_layers():
    missing = [
        f"{ctx.name}: missing {sorted(REQUIRED - {p.name for p in ctx.iterdir()})}"
        for ctx in contexts()
        if not {p.name for p in ctx.iterdir()} >= REQUIRED
    ]
    assert not missing, fmt(missing, "every module has application/ (its public API lives there)")


def test_contexts_have_no_unknown_top_level_folders():
    unknown = [
        f"{ctx.name}/{p.name}"
        for ctx in contexts()
        for p in ctx.iterdir()
        if p.is_dir() and p.name not in ALLOWED | ALWAYS
    ]
    assert not unknown, fmt(unknown, f"context top-level folders are limited to {sorted(ALLOWED)}")


def test_ports_live_only_in_application_ports():
    misplaced = [
        rel(f)
        for ctx in contexts()
        for f in python_files(ctx)
        if "ports" in f.parts and f.relative_to(ctx).parts[:2] != ("application", "ports")
    ]
    assert not misplaced, fmt(misplaced, "ports (interfaces) live only under application/ports/")


def test_layers_contain_only_the_parts_architecture_md_names():
    unknown = [
        f"{ctx.name}/{layer}/{p.name}"
        for ctx in contexts()
        for layer, names in INSIDE.items()
        if (ctx / layer).is_dir()
        for p in (ctx / layer).iterdir()
        if p.name not in names | ALWAYS
    ]
    assert not unknown, fmt(
        unknown,
        "inside a layer, only architecture.md §3's parts: "
        + "; ".join(f"{layer}/ {{{', '.join(sorted(n))}}}" for layer, n in INSIDE.items()),
    )
