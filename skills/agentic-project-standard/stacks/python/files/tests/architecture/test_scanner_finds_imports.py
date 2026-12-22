"""The tests that guard the guards.

Every other architecture test asserts an ABSENCE ("no file imports X"). A scanner that silently
stopped finding imports would make all of them pass on a broken codebase. These tests assert a
PRESENCE: the scanner must find every import form, including relative and deferred ones.
"""

import textwrap

from tests.architecture._imports import CONTEXTS_DIR, contexts, imports_in_source


def _modules(source: str) -> set[str]:
    package = ["components", "billing", "domain"]
    return {i.module for i in imports_in_source(textwrap.dedent(source), package)}


def test_finds_every_import_form():
    found = _modules(
        """
        import os
        import requests as r
        from components.identity.application import service
        from . import sibling
        from ..application import ports

        def later():
            import boto3  # deferred imports are still dependencies
        """
    )
    assert {
        "os",
        "requests",
        "components.identity.application",
        "components.billing.domain",
        "components.billing.application",
        "boto3",
    } <= found


def test_ignores_comments_and_strings():
    found = _modules('# import requests\nDOC = "from django import models"\n')
    assert "requests" not in found
    assert "django" not in found


def test_discovers_contexts_but_not_shared_packages():
    names = {c.name for c in contexts()}
    assert "shared_kernel" not in names
    assert CONTEXTS_DIR.is_dir()
