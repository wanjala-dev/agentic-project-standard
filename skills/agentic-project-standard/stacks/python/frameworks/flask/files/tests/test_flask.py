"""The Flask composition root keeps the runtime contract."""

import pytest
from flask.testing import FlaskClient

from config import app as app_module
from config import readiness
from config.main import main
from config.settings import Settings


def client() -> FlaskClient:
    """Every test checks its responses against the contract (config/openapi.json)."""
    app = app_module.create_app(Settings(), validate_responses=True)
    app.testing = True
    return app.test_client()


def test_health_endpoints():
    client_ = client()
    assert client_.get("/healthz").status_code == 200
    assert client_.get("/readyz").status_code == 200
    assert client_.get("/nope").status_code == 404


def test_readiness_fails_when_a_check_fails(monkeypatch: pytest.MonkeyPatch):
    def database() -> None:
        raise ConnectionError("down")

    monkeypatch.setattr(readiness, "checks", lambda _settings: [database])
    response = client().get("/readyz")
    assert response.status_code == 503
    assert b"database unavailable" in response.data


def test_migrate_and_unknown_commands():
    assert main(["migrate"]) == 0
    assert main(["nope"]) == 2
