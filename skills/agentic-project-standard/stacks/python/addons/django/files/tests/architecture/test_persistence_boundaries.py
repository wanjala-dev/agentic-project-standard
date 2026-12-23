"""ORM models stay behind each module's infrastructure layer (django RULES.md §3).

Layout: a module's models are the Django app infrastructure/persistence/<module>/ (label <module>).
- Only components/<module>/infrastructure/ imports infrastructure.persistence.<module>: domain,
  application and api code never touch the ORM, and no module imports another module's models.
- A persistence app imports neither module code nor another module's models: foreign keys across
  modules use the "<module>.<Model>" string.
- Each persistence app's label is its folder name, so those strings and migrations line up.
"""

import ast
from pathlib import Path

from tests.architecture._imports import ROOT, contexts, fmt, imports_in, python_files, rel

PERSISTENCE = ROOT / "infrastructure" / "persistence"
PREFIX = "infrastructure.persistence"


def module_file_violation(module: str, layer: str, imported: str) -> str | None:
    """Why a file in components/<module>/<layer>/ may not import `imported`, or None if it may."""
    if imported != PREFIX and not imported.startswith(PREFIX + "."):
        return None
    owner = imported.removeprefix(PREFIX + ".").split(".")[0] if imported != PREFIX else ""
    if owner != module:
        return f"imports another module's models ({imported}); call that module's application service"
    if layer != "infrastructure":
        return f"{layer}/ imports ORM models ({imported}); go through a port implemented in infrastructure/"
    return None


def persistence_file_violation(app: str, imported: str) -> str | None:
    """Why a file in infrastructure/persistence/<app>/ may not import `imported`, or None if it may."""
    if imported == "components" or imported.startswith("components."):
        return f"models import module code ({imported}); models are a storage detail and depend on nothing above"
    if imported.startswith(PREFIX + "."):
        other = imported.removeprefix(PREFIX + ".").split(".")[0]
        if other != app:
            return f"imports another module's models ({imported}); use a string FK: '{other}.<Model>'"
    return None


def _persistence_apps() -> list[Path]:
    return sorted(p for p in PERSISTENCE.iterdir() if (p / "apps.py").is_file()) if PERSISTENCE.is_dir() else []


def test_only_a_modules_infrastructure_imports_its_models():
    found = []
    for ctx in contexts():
        for f in python_files(ctx):
            parts = f.relative_to(ctx).parts
            if "tests" in parts:
                continue
            layer = parts[0] if len(parts) > 1 else ""
            for imp in imports_in(f):
                why = module_file_violation(ctx.name, layer, imp.module)
                if why:
                    found.append(f"{rel(f)}:{imp.line} {why}")
    assert not found, fmt(found, "only components/<module>/infrastructure/ imports infrastructure.persistence.<module>")


def test_persistence_apps_depend_on_nothing_above_them():
    found = []
    for app in _persistence_apps():
        for f in python_files(app):
            for imp in imports_in(f):
                why = persistence_file_violation(app.name, imp.module)
                if why:
                    found.append(f"{rel(f)}:{imp.line} {why}")
    assert not found, fmt(found, "persistence apps import neither module code nor other modules' models")


def test_persistence_app_label_is_its_folder_name():
    wrong = []
    for app in _persistence_apps():
        labels = [
            n.value.value
            for n in ast.walk(ast.parse((app / "apps.py").read_text(encoding="utf-8")))
            if isinstance(n, ast.Assign)
            and any(isinstance(t, ast.Name) and t.id == "label" for t in n.targets)
            and isinstance(n.value, ast.Constant)
        ]
        if labels != [app.name]:
            wrong.append(f"{rel(app / 'apps.py')}: label {labels or 'missing'}, expected '{app.name}'")
    assert not wrong, fmt(wrong, "a persistence app's label is its folder (module) name")


def test_checkers_catch_each_violation():
    """Guard the guards."""
    m = "infrastructure.persistence.billing.models"
    assert module_file_violation("billing", "infrastructure", m) is None
    assert module_file_violation("billing", "application", m)
    assert module_file_violation("billing", "domain", m)
    assert module_file_violation("billing", "api", m)
    assert module_file_violation("orders", "infrastructure", m)  # another module's models
    assert module_file_violation("billing", "application", "components.billing.domain") is None
    assert persistence_file_violation("billing", "components.billing.domain.invoice")
    assert persistence_file_violation("billing", "infrastructure.persistence.identity.models")
    assert persistence_file_violation("billing", "infrastructure.persistence.billing.models") is None
    assert persistence_file_violation("billing", "django.db") is None
