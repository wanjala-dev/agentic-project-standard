"""Celery tasks follow the add-on rules (celery RULES.md §4, §7, §8, §10).

Statically scans for task decorators (`@shared_task(...)`, `@app.task(...)`, `@<x>.task(...)`):
- explicit ``name="<module>.<verb>_<noun>"`` where <module> is the owning context;
- ``soft_time_limit`` and ``time_limit`` set together, or neither (config defaults apply);
- every task name is matched by a route in TASK_ROUTES (the routing SSOT);
- no blanket ``"*"`` in task_annotations.
"""

import ast
import fnmatch
import re
from collections.abc import Iterator, Mapping

from components.shared_platform import celery_config
from tests.architecture._imports import CONTEXTS_DIR, ROOT, fmt, rel

NAME_RE = re.compile(r"^[a-z][a-z0-9_]*\.[a-z][a-z0-9_]*$")


def _is_task_decorator(dec: ast.expr) -> ast.Call | None:
    call = dec if isinstance(dec, ast.Call) else None
    func = call.func if call else dec
    name = func.attr if isinstance(func, ast.Attribute) else func.id if isinstance(func, ast.Name) else ""
    if name in {"shared_task", "task"}:
        return call or ast.Call(func=func, args=[], keywords=[])
    return None


def find_tasks(source: str) -> Iterator[tuple[int, str, dict[str, object]]]:
    """Yield (lineno, func_name, kwargs) for every task-decorated function."""
    for node in ast.walk(ast.parse(source)):
        if isinstance(node, (ast.FunctionDef, ast.AsyncFunctionDef)):
            for dec in node.decorator_list:
                call = _is_task_decorator(dec)
                if call is not None:
                    kwargs: dict[str, object] = {
                        k.arg: (k.value.value if isinstance(k.value, ast.Constant) else ...)
                        for k in call.keywords
                        if k.arg
                    }
                    yield node.lineno, node.name, kwargs


def problems_in(source: str, context: str, label: str, routes: Mapping[str, object]) -> list[str]:
    out = []
    for line, fn, kw in find_tasks(source):
        where = f"{label}:{line} {fn}"
        name = kw.get("name")
        if not isinstance(name, str) or not NAME_RE.match(name):
            out.append(f"{where}: needs explicit name='<module>.<verb>_<noun>'")
            continue
        if name.split(".")[0] != context:
            out.append(f"{where}: name '{name}' must start with its module '{context}.'")
        if ("soft_time_limit" in kw) != ("time_limit" in kw):
            out.append(f"{where}: set soft_time_limit and time_limit together")
        if not any(name == r or fnmatch.fnmatchcase(name, r) for r in routes):
            out.append(f"{where}: '{name}' matches no route in TASK_ROUTES")
    return out


def test_tasks_follow_the_rules():
    violations = []
    for path in sorted(CONTEXTS_DIR.rglob("*.py")):
        parts = path.relative_to(CONTEXTS_DIR).parts
        if "tests" in parts or parts[0] in {"shared_kernel", "shared_platform"}:
            continue
        violations += problems_in(path.read_text(encoding="utf-8"), parts[0], rel(path), celery_config.TASK_ROUTES)
    assert not violations, fmt(violations, "Celery task rules")


def test_no_blanket_task_annotation():
    assert "*" not in celery_config.task_annotations, "retry policy goes on a base task class, not '*'"


def test_checker_catches_each_violation():
    """Guard the guard."""
    src = (
        "@shared_task\ndef a(): ...\n"
        "@shared_task(name='billing.do_it', soft_time_limit=5)\ndef b(): ...\n"
        "@app.task(name='other.do_it')\ndef c(): ...\n"
        "@shared_task(name='billing.unrouted')\ndef d(): ...\n"
        "@shared_task(name='billing.ok_task', soft_time_limit=5, time_limit=6)\ndef e(): ...\n"
    )
    found = problems_in(src, "billing", "x.py", {"billing.do_*": {}, "billing.ok_*": {}, "other.*": {}})
    assert len(found) == 4, found
    assert not any(" e:" in f for f in found)
    assert ROOT.is_dir()
