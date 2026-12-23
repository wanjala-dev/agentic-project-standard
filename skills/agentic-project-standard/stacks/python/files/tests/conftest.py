"""Suite-wide safety rails.

1. Keyless: credentials for paid/live services are scrubbed before any test runs, so no SDK can
   bill or reach a real account. Add your providers' variables to LIVE_CREDENTIAL_PREFIXES.
2. Unit tests can't use the network: anything under a ``tests/unit/`` folder is auto-marked
   ``unit`` and runs with sockets disabled (pytest-socket). Unix sockets stay allowed.
"""

from __future__ import annotations

import os

import pytest

LIVE_CREDENTIAL_PREFIXES = (
    "OPENAI_",
    "ANTHROPIC_",
    "AWS_ACCESS_KEY",
    "AWS_SECRET",
    "AWS_SESSION_TOKEN",
    "STRIPE_",
    "SENDGRID_",
    "GITHUB_TOKEN",
    "LANGSMITH_",  # LangChain tracing: off in tests, so no run is sent anywhere
    "LANGCHAIN_",
    "AI_EMBEDDINGS",  # the ai add-on's model choice: tests use the keyless defaults
    "AI_CHAT_MODEL",
)


def pytest_configure(config: pytest.Config) -> None:
    for key in list(os.environ):
        if key.startswith(LIVE_CREDENTIAL_PREFIXES):
            del os.environ[key]


def pytest_collection_modifyitems(items: list[pytest.Item]) -> None:
    for item in items:
        if "/tests/unit/" in str(item.path).replace(os.sep, "/"):
            item.add_marker(pytest.mark.unit)


@pytest.fixture(autouse=True)
def _no_network_in_unit_tests(request: pytest.FixtureRequest):
    if request.node.get_closest_marker("unit") is None:
        yield
        return
    from pytest_socket import disable_socket, enable_socket

    disable_socket(allow_unix_socket=True)
    try:
        yield
    finally:
        enable_socket()
