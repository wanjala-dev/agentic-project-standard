"""A module only touches another module through its public API (agentic-project-standard architecture.md §1).

Public API of module X: ``components.X.application`` and its ``service``, ``commands``,
``queries`` and ``events`` modules. Everything else in X (domain, use cases, ports,
infrastructure, adapters) is private, so it can change without breaking anyone.
"""

from tests.architecture._imports import CONTEXTS_PACKAGE, contexts, fmt, imports_in, python_files, rel

PUBLIC_SUBMODULES = {"service", "commands", "queries", "events"}


def is_public(parts: list[str]) -> bool:
    """parts = ["components", "<ctx>", ...]."""
    if len(parts) == 2:  # `import components.billing`: the package itself
        return True
    if parts[2] != "application":
        return False
    return len(parts) == 3 or parts[3] in PUBLIC_SUBMODULES


def test_modules_talk_through_public_api():
    names = {c.name for c in contexts()}
    violations = []
    for ctx in contexts():
        for f in python_files(ctx):
            for imp in imports_in(f):
                parts = imp.module.split(".")
                if (
                    len(parts) >= 2
                    and parts[0] == CONTEXTS_PACKAGE
                    and parts[1] in names
                    and parts[1] != ctx.name
                    and not is_public(parts)
                ):
                    violations.append(f"{rel(f)}:{imp.line} imports {imp.module}")
    assert not violations, fmt(
        violations,
        "use the other module's application.service/commands/queries/events, the shared kernel, or its events",
    )
