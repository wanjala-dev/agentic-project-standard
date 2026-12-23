"""The application layer depends on the domain and on ports, never on frameworks or infrastructure.

The one sanctioned exception is ``application/providers/``: the composition root that wires
concrete infrastructure adapters to ports.
"""

from tests.architecture._imports import CONTEXTS_PACKAGE, contexts, fmt, imports_in, python_files, rel

BANNED = {
    "django",
    "rest_framework",
    "celery",
    "fastapi",
    "flask",
    "starlette",
    "sqlalchemy",
    "requests",
    "httpx",
    "aiohttp",
    "redis",
    "boto3",
    "botocore",
    "stripe",
    # Model providers and storage drivers: the application talks to models and vectors through its ports
    # (application/ports); LangChain adapters live in infrastructure. LangGraph itself (orchestration) is allowed.
    "openai",
    "anthropic",
    "langchain_openai",
    "langchain_anthropic",
    "langchain_community",
    "pgvector",
    "psycopg",
    "psycopg_pool",
}

# Transitional exemptions: "components/<ctx>/application/<file>.py". Each entry needs a comment
# saying what blocks its removal. This set may only shrink (see the stale-entry test below).
KNOWN_VIOLATIONS: frozenset[str] = frozenset()


def _is_provider(path) -> bool:
    return "providers" in path.parts


def _offenders() -> dict[str, list[str]]:
    found: dict[str, list[str]] = {}
    for ctx in contexts():
        for f in python_files(ctx / "application"):
            if _is_provider(f):
                continue
            for imp in imports_in(f):
                parts = imp.module.split(".")
                is_infra = parts[0] == "infrastructure" or (
                    parts[0] == CONTEXTS_PACKAGE and len(parts) > 2 and parts[2] in {"infrastructure", "api", "mappers"}
                )
                if parts[0] in BANNED or is_infra:
                    found.setdefault(rel(f), []).append(f"{rel(f)}:{imp.line} imports {imp.module}")
    return found


def test_application_is_framework_and_infrastructure_free():
    new = [v for path, vs in _offenders().items() if path not in KNOWN_VIOLATIONS for v in vs]
    assert not new, fmt(new, "application depends on domain + ports; wire adapters in application/providers/")


def test_known_violations_list_has_no_stale_entries():
    stale = sorted(KNOWN_VIOLATIONS - set(_offenders()))
    assert not stale, fmt(stale, "fixed! remove these from KNOWN_VIOLATIONS")
