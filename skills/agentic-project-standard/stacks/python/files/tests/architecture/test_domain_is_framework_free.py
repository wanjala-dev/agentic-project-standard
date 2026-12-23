"""Domain imports only stdlib, the shared kernel and its own context's domain.

Why: business rules must be testable and portable without the framework, ORM or network.
"""

from tests.architecture._imports import CONTEXTS_PACKAGE, contexts, fmt, imports_in, matches, python_files, rel

THIRD_PARTY_BANNED = {
    "django",
    "rest_framework",
    "celery",
    "fastapi",
    "flask",
    "starlette",
    "pydantic",
    "sqlalchemy",
    "requests",
    "httpx",
    "aiohttp",
    "redis",
    "boto3",
    "botocore",
    "stripe",
    "openai",
    "anthropic",
    "langchain",
    "langchain_core",
    "langchain_openai",
    "langchain_anthropic",
    "langchain_community",
    "langgraph",
    "pgvector",
    "psycopg",
}


def test_domain_is_framework_free():
    violations = []
    for ctx in contexts():
        own_domain = f"{CONTEXTS_PACKAGE}.{ctx.name}.domain"
        for f in python_files(ctx / "domain"):
            for imp in imports_in(f):
                top = imp.module.split(".")[0]
                if top in THIRD_PARTY_BANNED:
                    violations.append(f"{rel(f)}:{imp.line} imports {imp.module} (framework/IO)")
                elif matches(imp.module, CONTEXTS_PACKAGE) and not (
                    matches(imp.module, own_domain) or matches(imp.module, f"{CONTEXTS_PACKAGE}.shared_kernel")
                ):
                    violations.append(f"{rel(f)}:{imp.line} imports {imp.module} (outside own domain)")
    assert not violations, fmt(violations, "domain imports only stdlib + shared kernel + its own domain")
