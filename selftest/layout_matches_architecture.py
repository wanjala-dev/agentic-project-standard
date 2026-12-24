"""architecture.md §3 is the single source of the module layout (and §9 of what a frontend adds to it).
Fail when the layout tests or any scaffolded starter module drift from it.

    python3 selftest/layout_matches_architecture.py <kit-dir> [<scaffolded-project-dir> ...]
"""

import ast
import re
import sys
from pathlib import Path

ALWAYS = {"__init__.py", "__pycache__", "py.typed"}
SHARED = {"shared_kernel", "shared_platform"}


def section3(kit: Path) -> tuple[set[str], dict[str, set[str]]]:
    text = (kit / "architecture.md").read_text(encoding="utf-8")
    block = re.search(r"^## 3\..*?```\n(.*?)```", text, flags=re.S | re.M)
    assert block, "architecture.md has no §3 code block"
    top: set[str] = set()
    inside: dict[str, set[str]] = {}
    current = ""
    for line in block.group(1).splitlines()[1:]:  # skip "<pkg>/<context>/"
        if not line.strip():
            continue
        indent = len(line) - len(line.lstrip(" "))
        name = line.split("#")[0].strip().rstrip("/")
        if indent == 4:
            current = name
            top.add(name)
        elif indent == 8:
            inside.setdefault(current, set()).add(name)
    return top, inside


def section9(kit: Path) -> set[str]:
    """The layer names §9 (Frontends) uses: every `name/` in its text. A frontend's own layers are the
    ones §3 doesn't list."""
    text = (kit / "architecture.md").read_text(encoding="utf-8")
    block = re.search(r"^## 9\..*?(?=^## |\Z)", text, flags=re.S | re.M)
    assert block, "architecture.md has no §9 (Frontends)"
    return set(re.findall(r"`([a-z_]+)/`", block.group(0)))


def literal_assign(path: Path, name: str) -> object:
    for node in ast.walk(ast.parse(path.read_text(encoding="utf-8"))):
        if isinstance(node, ast.Assign) and any(isinstance(t, ast.Name) and t.id == name for t in node.targets):
            return ast.literal_eval(node.value)
    raise AssertionError(f"{path}: no literal {name}")


def check_tests(kit: Path, top: set[str], inside: dict[str, set[str]]) -> list[str]:
    errors = []
    py = kit / "stacks/python/files/tests/architecture/test_context_layout.py"
    allowed = literal_assign(py, "ALLOWED")
    if allowed != top:
        errors.append(f"python ALLOWED {sorted(allowed)} != architecture.md §3 {sorted(top)}")
    py_inside = literal_assign(py, "INSIDE")
    for layer, names in inside.items():
        got = set(py_inside.get(layer, set())) - {"conftest.py"}
        if got != names:
            errors.append(f"python INSIDE[{layer}] {sorted(got)} != §3 {sorted(names)}")
    ts = (kit / "stacks/typescript/files/tests/architecture/boundaries.test.ts").read_text(encoding="utf-8")
    ts_set = re.search(r"ALLOWED_LAYERS = new Set\(\[(.*?)\]", ts, flags=re.S)
    assert ts_set, "typescript boundaries.test.ts has no ALLOWED_LAYERS"
    ts_layers = set(re.findall(r"'([a-z_]+)'", ts_set.group(1))) - {"__tests__"}
    # The TypeScript tests serve backends and frontends (--framework react): §3's layers plus §9's.
    frontend = section9(kit) - top
    if not ts_layers <= top | frontend:
        errors.append(f"typescript ALLOWED_LAYERS has names §3 and §9 don't: {sorted(ts_layers - top - frontend)}")
    if not frontend <= ts_layers:
        errors.append(f"architecture.md §9 names frontend layers the typescript tests don't allow: {sorted(frontend - ts_layers)}")
    go = (kit / "stacks/go/files/internal/architecture/architecture_test.go").read_text(encoding="utf-8")
    go_layers = set(re.findall(r'"([a-z_]+)": true', re.search(r"allowedLayers = map\[string\]bool\{(.*?)\}", go).group(1)))
    if not go_layers <= top:
        errors.append(f"go allowedLayers has names §3 doesn't: {sorted(go_layers - top)}")
    rs = (kit / "stacks/rust/files/crates/architecture/tests/architecture.rs").read_text(encoding="utf-8")
    rs_layers = set(re.findall(r'"([a-z_]+)"', re.search(r'!\[(.*?)\]\.contains', rs).group(1))) - {"lib"}
    if not rs_layers <= top:
        errors.append(f"rust known layers have names §3 doesn't: {sorted(rs_layers - top)}")
    # Ruby: the same names with .rb for .py; a module's tests live in test/modules/<m>/, not in a tests/ layer.
    rb = (kit / "stacks/ruby/files/test/architecture/layout_test.rb").read_text(encoding="utf-8")
    rb_allowed = set(re.findall(r"[a-z_]+", re.search(r"ALLOWED = %w\[(.*?)\]", rb).group(1)))
    if rb_allowed != top - {"tests"}:
        errors.append(f"ruby ALLOWED {sorted(rb_allowed)} != architecture.md §3 without tests/ {sorted(top - {'tests'})}")
    rb_inside = {k: set(v.split()) for k, v in re.findall(r'"([a-z_]+)" => %w\[(.*?)\]', rb)}
    for layer, names in inside.items():
        if layer == "tests":
            continue
        want = {n.removesuffix(".py") + ".rb" if n.endswith(".py") else n for n in names}
        if rb_inside.get(layer, set()) != want:
            errors.append(f"ruby INSIDE[{layer}] {sorted(rb_inside.get(layer, set()))} != §3 {sorted(want)}")
    return errors


def check_project(project: Path, top: set[str], inside: dict[str, set[str]]) -> list[str]:
    errors = []
    comps = project / "components"
    for ctx in sorted(p for p in comps.iterdir() if p.is_dir() and p.name not in SHARED | ALWAYS) if comps.is_dir() else []:
        for p in ctx.iterdir():
            if p.name not in top | ALWAYS:
                errors.append(f"{project.name}: components/{ctx.name}/{p.name} is not in architecture.md §3")
            elif p.is_dir() and p.name in inside:
                for q in p.iterdir():
                    if q.name not in inside[p.name] | ALWAYS | {"conftest.py"}:
                        errors.append(f"{project.name}: components/{ctx.name}/{p.name}/{q.name} is not in §3's {p.name}/")
    rb_mods = project / "app" / "modules"
    for ctx in sorted(p for p in rb_mods.iterdir() if p.is_dir() and p.name not in SHARED) if rb_mods.is_dir() else []:
        for p in ctx.iterdir():
            if p.name not in top - {"tests"}:
                errors.append(f"{project.name}: app/modules/{ctx.name}/{p.name} is not in architecture.md §3")
            elif p.is_dir() and p.name in inside:
                want = {n.removesuffix(".py") + ".rb" if n.endswith(".py") else n for n in inside[p.name]}
                for q in p.iterdir():
                    if q.name not in want | {".keep"}:
                        errors.append(f"{project.name}: app/modules/{ctx.name}/{p.name}/{q.name} is not in §3's {p.name}/")
    for models in project.rglob("models.py"):
        r = models.relative_to(project).parts
        if ".venv" in r or "node_modules" in r:
            continue
        if r[:2] != ("infrastructure", "persistence") or len(r) != 4:
            errors.append(f"{project.name}: {'/'.join(r)}: ORM models belong in infrastructure/persistence/<module>/ (§3)")
    return errors


def main() -> int:
    kit = Path(sys.argv[1])
    top, inside = section3(kit)
    errors = check_tests(kit, top, inside)
    for project in sys.argv[2:]:
        errors += check_project(Path(project), top, inside)
    for e in errors:
        print(e)
    return 1 if errors else 0


if __name__ == "__main__":
    sys.exit(main())
