"""The Flask composition root keeps the runtime contract."""

import pytest

from config import app as app_module
from config import readiness
from config.main import main
from config.settings import Settings


def test_health_endpoints():
    client = app_module.create_app(Settings()).test_client()
    assert client.get("/healthz").status_code == 200
    assert client.get("/readyz").status_code == 200
    assert client.get("/nope").status_code == 404


def test_readiness_fails_when_a_check_fails(monkeypatch: pytest.MonkeyPatch):
    def database() -> None:
        raise ConnectionError("down")

    monkeypatch.setattr(readiness, "checks", lambda _settings: [database])
    response = app_module.create_app(Settings()).test_client().get("/readyz")
    assert response.status_code == 503
    assert b"database unavailable" in response.data


def test_migrate_and_unknown_commands():
    assert main(["migrate"]) == 0
    assert main(["nope"]) == 2
