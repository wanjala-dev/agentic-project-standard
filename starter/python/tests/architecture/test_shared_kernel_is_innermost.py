"""The shared kernel is the innermost ring: it imports no bounded context."""

from tests.architecture._imports import CONTEXTS_DIR, CONTEXTS_PACKAGE, fmt, imports_in, matches, python_files, rel


def test_shared_kernel_imports_no_context():
    violations = [
        f"{rel(f)}:{imp.line} imports {imp.module}"
        for f in python_files(CONTEXTS_DIR / "shared_kernel")
        for imp in imports_in(f)
        if matches(imp.module, CONTEXTS_PACKAGE) and not matches(imp.module, f"{CONTEXTS_PACKAGE}.shared_kernel")
    ]
    assert not violations, fmt(violations, "shared_kernel imports nothing from contexts")
