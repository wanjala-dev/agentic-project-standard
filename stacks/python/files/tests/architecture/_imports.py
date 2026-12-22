"""Shared helpers for architecture tests: context discovery + static import scanning.

Configure the two constants below for the project; every test reads them.
"""

from __future__ import annotations

import ast
from dataclasses import dataclass
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]
CONTEXTS_PACKAGE = "components"  # top-level package that holds the bounded contexts
CONTEXTS_DIR = ROOT / CONTEXTS_PACKAGE

# Cross-cutting packages under CONTEXTS_DIR that are NOT bounded contexts.
SHARED = {"shared_kernel", "shared_platform"}


@dataclass(frozen=True)
class Import:
    path: Path
    line: int
    module: str


def contexts() -> list[Path]:
    """Every bounded context, discovered automatically (new folder = covered)."""
    if not CONTEXTS_DIR.is_dir():
        return []
    return sorted(
        p for p in CONTEXTS_DIR.iterdir() if p.is_dir() and not p.name.startswith(("_", ".")) and p.name not in SHARED
    )


def python_files(root: Path) -> list[Path]:
    if not root.is_dir():
        return []
    return sorted(p for p in root.rglob("*.py") if "migrations" not in p.parts and "__pycache__" not in p.parts)


def imports_in(path: Path) -> list[Import]:
    """All absolute imports in a file, including ones deferred inside functions.

    Relative imports are resolved against the file's package so `from ..infrastructure import x`
    can't slip past a boundary test.
    """
    package = list(path.relative_to(ROOT).with_suffix("").parts[:-1])
    return imports_in_source(path.read_text(encoding="utf-8"), package, path)


def imports_in_source(source: str, package: list[str], path: Path = ROOT) -> list[Import]:
    """Scan source text as if it lived in `package` (a list like ["components", "billing", "domain"])."""
    tree = ast.parse(source, filename=str(path))
    found: list[Import] = []
    for node in ast.walk(tree):
        if isinstance(node, ast.Import):
            found += [Import(path, node.lineno, alias.name) for alias in node.names]
        elif isinstance(node, ast.ImportFrom):
            if node.level == 0:
                if node.module:
                    found.append(Import(path, node.lineno, node.module))
            else:
                base = package[: len(package) - (node.level - 1)] if node.level > 1 else package
                module = ".".join([*base, node.module] if node.module else base)
                found.append(Import(path, node.lineno, module))
    return found


def matches(module: str, prefix: str) -> bool:
    return module == prefix or module.startswith(prefix + ".")


def rel(path: Path) -> str:
    return str(path.relative_to(ROOT))


def fmt(violations: list[str], rule: str) -> str:
    return f"{len(violations)} violation(s) of: {rule}\n  " + "\n  ".join(violations)
