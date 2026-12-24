"""The tests that guard the guards.

Every other architecture test asserts an ABSENCE ("no file imports X"). A scanner that silently
stopped finding imports would make all of them pass on a broken codebase. These tests assert a
PRESENCE: the scanner must find every import form, including relative, deferred and dynamic ones,
and must name the layer an import reaches however the import is spelled.
"""

import textwrap

from tests.architecture._imports import CONTEXTS_DIR, contexts, imports_in_source, is_module

# The modules that "exist" for these tests, so they don't depend on what the project contains.
REPO = {
    "components",
    "components.billing",
    "components.billing.domain",
    "components.billing.application",
    "components.billing.infrastructure",
    "components.identity",
    "components.identity.domain",
    "components.identity.domain.model",
    "components.identity.application",
    "components.identity.application.use_cases",
    "components.identity.infrastructure",
    "components.identity.infrastructure.repo",
}


def _modules(source: str) -> set[str]:
    package = ["components", "billing", "domain"]
    return {i.module for i in imports_in_source(textwrap.dedent(source), package, in_repo=REPO.__contains__)}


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


def test_importing_a_layer_by_name_is_an_import_of_that_layer():
    """`from package import submodule` reaches the submodule. Recorded as just the package, it would
    pass every rule that reads the layer from the dotted path."""
    assert "components.billing.infrastructure" in _modules("from components.billing import infrastructure")
    assert "components.billing.infrastructure" in _modules("from .. import infrastructure as infra")
    assert "components.identity.domain" in _modules("from components.identity import application, domain")
    assert "components.identity.application.use_cases" in _modules(
        "from components.identity.application import use_cases"
    )


def test_importing_a_name_that_is_not_a_module_is_an_import_of_its_package():
    """A class or function re-exported by a package is not a submodule: the dependency is the package."""
    found = _modules("from components.identity.application import IdentityService")
    assert "components.identity.application" in found
    assert "components.identity.application.IdentityService" not in found
    assert "components.identity.application" in _modules("from components.identity.application import *")


def test_finds_a_layer_reached_through_a_package_attribute():
    found = _modules(
        """
        import components.identity
        from components import identity as idn

        def save(user):
            components.identity.infrastructure.repo.save(user)
            return idn.domain.model.User
        """
    )
    assert {"components.identity.infrastructure.repo", "components.identity.domain.model"} <= found


def test_finds_dynamic_imports_with_a_literal_name():
    found = _modules(
        """
        import importlib

        repo = importlib.import_module("components.identity.infrastructure.repo")
        sdk = __import__("boto3")
        """
    )
    assert {"components.identity.infrastructure.repo", "boto3"} <= found


def test_ignores_comments_and_strings():
    found = _modules('# import requests\nDOC = "from django import models"\n')
    assert "requests" not in found
    assert "django" not in found


def test_is_module_reads_this_repo():
    assert is_module("tests.architecture")  # a package
    assert is_module("tests.architecture._imports")  # a module
    assert not is_module("tests.architecture.is_module")  # a function in a module
    assert not is_module("requests")  # a library


def test_discovers_contexts_but_not_shared_packages():
    names = {c.name for c in contexts()}
    assert "shared_kernel" not in names
    assert CONTEXTS_DIR.is_dir()
