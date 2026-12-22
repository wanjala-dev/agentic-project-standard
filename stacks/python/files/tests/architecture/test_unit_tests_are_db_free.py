"""Unit tests use in-memory fakes behind ports: no DB markers or fixtures under tests/unit/."""

import re

from tests.architecture._imports import ROOT, fmt, rel

DB_USAGE = re.compile(r"pytest\.mark\.django_db|\bdjango_db\b|\bdb_session\b|\btransactional_db\b")


def test_unit_tests_are_db_free():
    violations = [
        rel(f)
        for f in ROOT.rglob("tests/unit/**/*.py")
        if ".venv" not in f.parts and DB_USAGE.search(f.read_text(encoding="utf-8"))
    ]
    assert not violations, fmt(violations, "unit tests are DB-free; move DB tests to tests/integration/")
