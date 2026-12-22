"""Architecture tests are static: they parse source files and never touch a database.

If pytest-django is installed, DB setup is a no-op and every test runs inside
``django_db_blocker.block()``, so an accidental ORM query fails loudly instead of passing on
whatever data happens to exist.
"""

from __future__ import annotations

import importlib.util

import pytest

if importlib.util.find_spec("pytest_django") is not None:

    @pytest.fixture(scope="session")
    def django_db_setup():
        yield

    @pytest.fixture(autouse=True)
    def _block_db_access(django_db_blocker):
        with django_db_blocker.block():
            yield
