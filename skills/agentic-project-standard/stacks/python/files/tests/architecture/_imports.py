"""Shared helpers for architecture tests: context discovery + static import scanning.

Configure the two constants below for the project; every test reads them.
"""

from __future__ import annotations

import ast
import functools
from collections.abc import Callable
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


def is_module(dotted: str) -> bool:
    """True if `dotted` names a package or module in this repo: a folder or a .py file under ROOT."""
    target = ROOT.joinpath(*dotted.split("."))
    return target.is_dir() or target.with_suffix(".py").is_file()


def imports_in(path: Path) -> list[Import]:
    """Every module a file depends on, including imports deferred inside functions.

    Relative imports are resolved against the file's package so `from ..infrastructure import x`
    can't slip past a boundary test.
    """
    package = list(path.relative_to(ROOT).with_suffix("").parts[:-1])
    return imports_in_source(path.read_text(encoding="utf-8"), package, path)


def imports_in_source(
    source: str, package: list[str], path: Path = ROOT, in_repo: Callable[[str], bool] = is_module
) -> list[Import]:
    """Scan source text as if it lived in `package` (a list like ["components", "billing", "domain"]).

    Each import is recorded as the most specific module it reaches, because the rules read the layer
    from the dotted path:
    - `from components.billing import infrastructure` is `components.billing.infrastructure`, not
      `components.billing`, when the imported name is a module in this repo (`in_repo`);
    - `import components.billing` followed by `components.billing.infrastructure.repo.save()` is
      `components.billing.infrastructure.repo`;
    - `importlib.import_module("x.y")` and `__import__("x.y")` with a literal name are `x.y`.
    A dynamic import whose name is computed at run time can't be seen: don't write one in a module.
    """
    tree = ast.parse(source, filename=str(path))
    known = functools.cache(in_repo)
    found: dict[tuple[int, str], Import] = {}
    bound: dict[str, str] = {}  # local name -> the module it is bound to

    def add(line: int, module: str) -> None:
        found.setdefault((line, module), Import(path, line, module))

    for node in ast.walk(tree):
        if isinstance(node, ast.Import):
            for alias in node.names:
                add(node.lineno, alias.name)
                # `import a.b.c as x` binds `x` to a.b.c; without `as` it binds `a`.
                top = alias.name.split(".")[0]
                bound[alias.asname or top] = alias.name if alias.asname else top
        elif isinstance(node, ast.ImportFrom):
            up = package[: max(len(package) - (node.level - 1), 0)] if node.level else []
            base = ".".join([*up, node.module] if node.module else up)
            if not base:
                continue
            for alias in node.names:
                submodule = f"{base}.{alias.name}"
                if alias.name != "*" and known(submodule):
                    add(node.lineno, submodule)
                    bound[alias.asname or alias.name] = submodule
                else:
                    add(node.lineno, base)
        elif isinstance(node, ast.Call) and _name(node.func) in {"import_module", "__import__"} and node.args:
            name = node.args[0]
            if isinstance(name, ast.Constant) and isinstance(name.value, str) and not name.value.startswith("."):
                add(node.lineno, name.value)

    # Attribute access through a bound module: `billing.infrastructure.repo` reaches that submodule.
    for node in ast.walk(tree):
        if isinstance(node, ast.Attribute):
            chain = _chain(node)
            if chain and chain[0] in bound:
                dotted = [bound[chain[0]], *chain[1:]]
                for end in range(len(dotted), 1, -1):
                    if known(".".join(dotted[:end])):
                        add(node.lineno, ".".join(dotted[:end]))
                        break
    return sorted(found.values(), key=lambda i: (i.line, i.module))


def _name(func: ast.expr) -> str:
    """`import_module` for both `import_module(...)` and `importlib.import_module(...)`."""
    return func.attr if isinstance(func, ast.Attribute) else func.id if isinstance(func, ast.Name) else ""


def _chain(node: ast.Attribute) -> list[str]:
    """`a.b.c` as ["a", "b", "c"]; empty when the chain doesn't start at a plain name."""
    parts: list[str] = []
    cur: ast.expr = node
    while isinstance(cur, ast.Attribute):
        parts.append(cur.attr)
        cur = cur.value
    return [cur.id, *reversed(parts)] if isinstance(cur, ast.Name) else []


def matches(module: str, prefix: str) -> bool:
    return module == prefix or module.startswith(prefix + ".")


def rel(path: Path) -> str:
    return str(path.relative_to(ROOT))


def fmt(violations: list[str], rule: str) -> str:
    return f"{len(violations)} violation(s) of: {rule}\n  " + "\n  ".join(violations)
