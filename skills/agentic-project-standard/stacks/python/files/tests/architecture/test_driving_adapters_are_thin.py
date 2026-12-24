"""Driving adapters stay thin: parse the input, call the module's application API, map the result
(architecture.md §2, "Layers and dependency rules").

A driving adapter is what calls INTO a module: ``api/`` (HTTP), ``cli/``, ``workers/`` (scheduled and
queue entry points, message consumers) and ``mappers/`` (wire formats). A test can't measure "thin"
directly, so this one checks what such a file can reach:

- From its own module: only the application's public API (``application`` and its ``service``,
  ``commands``, ``queries`` and ``events``) and other driving-adapter code. Not the domain, not use
  cases, ports or providers, never infrastructure. A controller that can reach the repository ends up
  holding the rule that belongs in the use case, where every other caller would have got it too.
- No storage or network client. Reading rows and calling other systems is a driven adapter's job,
  behind a port.

The web framework, the task queue and the CLI library are the adapter's own tools and are allowed.
Driven adapters (``infrastructure/``) are the other half of the split: they implement the
application's ports and may use the ORM and client libraries.
"""

from tests.architecture._imports import CONTEXTS_PACKAGE, contexts, fmt, imports_in, matches, python_files, rel

DRIVING = {"api", "cli", "workers", "mappers"}
PUBLIC_SUBMODULES = {"service", "commands", "queries", "events"}

STORAGE_AND_CLIENTS = {
    "infrastructure",  # the project's persistence package (ORM models), when the framework has one
    "django.db",
    "sqlalchemy",
    "psycopg",
    "psycopg_pool",
    "pgvector",
    "redis",
    "requests",
    "httpx",
    "aiohttp",
    "boto3",
    "botocore",
    "stripe",
    "openai",
    "anthropic",
    "langchain_openai",
    "langchain_anthropic",
    "langchain_community",
}

# Transitional exemptions: "components/<ctx>/api/<file>.py". Each entry needs a comment saying what
# blocks its removal. This set may only shrink (see the stale-entry test below).
KNOWN_VIOLATIONS: frozenset[str] = frozenset()


def violation(ctx: str, imported: str) -> str | None:
    """Why a driving adapter of module `ctx` may not import `imported`, or None if it may."""
    if any(matches(imported, banned) for banned in STORAGE_AND_CLIENTS):
        return "a storage or network client: put it behind a port, implemented in infrastructure/"
    parts = imported.split(".")
    if parts[0] != CONTEXTS_PACKAGE or len(parts) < 3 or parts[1] != ctx:
        return None  # a library, the shared kernel, or another module (the public-API test covers that)
    if parts[2] in DRIVING:
        return None
    if parts[2] == "application" and (len(parts) == 3 or parts[3] in PUBLIC_SUBMODULES):
        return None
    return f"its own {'.'.join(parts[2:4])}: call application.service with a command or query instead"


def _offenders() -> dict[str, list[str]]:
    found: dict[str, list[str]] = {}
    for ctx in contexts():
        for f in python_files(ctx):
            if f.relative_to(ctx).parts[0] not in DRIVING:
                continue
            for imp in imports_in(f):
                why = violation(ctx.name, imp.module)
                if why:
                    found.setdefault(rel(f), []).append(f"{rel(f)}:{imp.line} imports {imp.module} ({why})")
    return found


def test_driving_adapters_are_thin():
    new = [v for path, vs in _offenders().items() if path not in KNOWN_VIOLATIONS for v in vs]
    assert not new, fmt(new, "driving adapters parse, call application.service and map the result; nothing else")


def test_known_violations_list_has_no_stale_entries():
    stale = sorted(KNOWN_VIOLATIONS - set(_offenders()))
    assert not stale, fmt(stale, "fixed! remove these from KNOWN_VIOLATIONS")


def test_checker_catches_each_violation():
    """Guard the guards."""
    own = f"{CONTEXTS_PACKAGE}.billing"
    for allowed in (
        f"{own}.application",
        f"{own}.application.service",
        f"{own}.application.commands",
        f"{own}.application.queries.invoices",
        f"{own}.api.serializers",
        f"{own}.mappers.invoice_json",
        own,
        f"{CONTEXTS_PACKAGE}.shared_kernel.money",
        f"{CONTEXTS_PACKAGE}.identity.application.service",
        "rest_framework.views",
        "django.http",
        "celery",
        "flask",
    ):
        assert violation("billing", allowed) is None, allowed
    for banned in (
        f"{own}.infrastructure",
        f"{own}.infrastructure.repositories.invoices",
        f"{own}.domain.model.invoice",
        f"{own}.application.use_cases.issue_invoice",
        f"{own}.application.ports.invoices",
        f"{own}.application.providers",
        "infrastructure.persistence.billing.models",
        "django.db",
        "django.db.models",
        "sqlalchemy.orm",
        "requests",
        "boto3",
    ):
        assert violation("billing", banned), banned
