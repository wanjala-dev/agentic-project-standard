"""Migrations are safe to run against a live database (django add-on RULES.md §14-15).

- Concurrent index operations only work outside a transaction: the migration must set
  ``atomic = False``, or Postgres rejects it at deploy time.
- Data migrations must be reversible: ``RunPython`` takes a reverse function (or
  ``RunPython.noop``), and ``RunSQL`` takes ``reverse_sql``.
"""

import ast
from pathlib import Path

from tests.architecture._imports import ROOT, fmt, rel

CONCURRENT_OPS = {"AddIndexConcurrently", "RemoveIndexConcurrently"}


def migration_files() -> list[Path]:
    return sorted(
        p for p in ROOT.rglob("migrations/[0-9]*.py") if ".venv" not in p.parts and "site-packages" not in p.parts
    )


def _call_name(node: ast.Call) -> str:
    f = node.func
    return f.attr if isinstance(f, ast.Attribute) else f.id if isinstance(f, ast.Name) else ""


def _sets_atomic_false(tree: ast.Module) -> bool:
    return any(
        isinstance(node, ast.Assign)
        and any(isinstance(t, ast.Name) and t.id == "atomic" for t in node.targets)
        and isinstance(node.value, ast.Constant)
        and node.value.value is False
        for node in ast.walk(tree)
    )


def check(path: Path, label: str | None = None) -> list[str]:
    label = label or rel(path)
    tree = ast.parse(path.read_text(encoding="utf-8"))
    problems = []
    atomic_false = _sets_atomic_false(tree)
    for node in ast.walk(tree):
        if not isinstance(node, ast.Call):
            continue
        name = _call_name(node)
        kwargs = {k.arg for k in node.keywords}
        if name in CONCURRENT_OPS and not atomic_false:
            problems.append(f"{label}:{node.lineno} {name} needs `atomic = False` on the Migration")
        if name == "RunPython" and len(node.args) < 2 and "reverse_code" not in kwargs:
            problems.append(f"{label}:{node.lineno} RunPython without a reverse function (use RunPython.noop)")
        if name == "RunSQL" and len(node.args) < 2 and "reverse_sql" not in kwargs:
            problems.append(f"{label}:{node.lineno} RunSQL without reverse_sql")
    return problems


def test_migrations_are_safe():
    violations = [v for f in migration_files() for v in check(f)]
    assert not violations, fmt(violations, "migrations must be lock-safe and reversible")


def test_checker_catches_unsafe_migrations(tmp_path):
    """Guard the guard: the checker must flag each unsafe form."""
    bad = tmp_path / "migrations" / "0002_bad.py"
    bad.parent.mkdir()
    bad.write_text(
        "from django.db import migrations\n"
        "from django.contrib.postgres.operations import AddIndexConcurrently\n"
        "class Migration(migrations.Migration):\n"
        "    operations = [\n"
        "        AddIndexConcurrently('m', None),\n"
        "        migrations.RunPython(lambda a, s: None),\n"
        "        migrations.RunSQL('select 1'),\n"
        "    ]\n"
    )
    found = check(bad, label=bad.name)
    assert len(found) == 3, found
