"""gunicorn settings follow the runtime contract, and the WSGI module loads."""

import importlib

import pytest


def test_gunicorn_binds_host_and_port_and_logs_json(monkeypatch: pytest.MonkeyPatch):
    monkeypatch.setenv("HOST", "0.0.0.0")  # noqa: S104 - what the image sets; checked, not bound
    monkeypatch.setenv("PORT", "9999")
    monkeypatch.setenv("WEB_CONCURRENCY", "3")
    conf = importlib.reload(importlib.import_module("config.gunicorn"))
    assert conf.bind == "0.0.0.0:9999"
    assert conf.workers == 3
    assert conf.graceful_timeout < 30  # inside the pod's termination grace period
    assert conf.logconfig_dict["formatters"]["json"]["()"] == "config.logs.JsonFormatter"


def test_wsgi_module_exposes_an_app():
    wsgi = importlib.import_module("config.wsgi")
    assert callable(getattr(wsgi, "application", None) or getattr(wsgi, "app", None))
