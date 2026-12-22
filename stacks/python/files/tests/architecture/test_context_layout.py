"""Every bounded context follows the canonical layout (agentic-project-standard architecture.md §3).

Why: a predictable shape is what lets people and agents find things and lets the other
architecture tests reason about layers by folder name.
"""

from tests.architecture._imports import CONTEXTS_DIR, contexts, fmt, python_files, rel

REQUIRED = {"application"}  # domain/ is optional: lighter modules skip it (architecture.md §2)
ALLOWED = {"api", "cli", "workers", "application", "domain", "infrastructure", "mappers", "tests", "__pycache__"}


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
        f"{ctx.name}/{p.name}" for ctx in contexts() for p in ctx.iterdir() if p.is_dir() and p.name not in ALLOWED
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
