"""The Django composition root keeps the runtime contract and fails loud on bad production config."""

import importlib
import sys

import pytest
from django.core.exceptions import ImproperlyConfigured
from django.db import DatabaseError
from django.test import Client

from config.main import flower_argv, main
from config.settings.base import database_from_url
from config.telemetry import ROUTE_KEY, RequestTelemetry


@pytest.mark.django_db
def test_probes_pass_with_a_pod_ip_host_and_plain_http():
    client = Client()
    # Kubelet sends the pod IP as Host; it is not in ALLOWED_HOSTS and must not matter.
    assert client.get("/healthz", HTTP_HOST="10.42.0.7:8080").status_code == 200
    assert client.get("/readyz", HTTP_HOST="10.42.0.7:8080").status_code == 200


def test_readiness_fails_when_the_database_is_down(monkeypatch):
    def broken(*_args, **_kwargs):
        raise DatabaseError("down")

    monkeypatch.setattr("django.db.backends.base.base.BaseDatabaseWrapper.cursor", broken)
    assert Client().get("/readyz").status_code == 503


def test_other_paths_still_go_through_host_validation():
    assert Client().get("/anything", HTTP_HOST="evil.example").status_code == 400


@pytest.mark.django_db
def test_migrate_command_runs():
    assert main(["migrate"]) == 0


def test_unknown_command_fails():
    assert main(["nope"]) == 2


PROD = {"DJANGO_SETTINGS_MODULE": "config.settings.prod", "HOST": "0.0.0.0"}  # noqa: S104 - the image's own value


def test_flower_refuses_to_start_without_credentials_outside_local_settings(monkeypatch):
    assert flower_argv(PROD) is None
    monkeypatch.delenv("FLOWER_BASIC_AUTH", raising=False)
    monkeypatch.delenv("FLOWER_AUTH", raising=False)
    assert main(["flower"]) == 2  # the tests run under config.settings.test, which is not local


def test_flower_without_credentials_listens_on_loopback_only():
    local = {"DJANGO_SETTINGS_MODULE": "config.settings.local", "HOST": "0.0.0.0"}  # noqa: S104
    assert flower_argv(local) == ["flower", "--address=127.0.0.1", "--read_only=true"]
    assert flower_argv({}) == ["flower", "--address=127.0.0.1", "--read_only=true"]


def test_flower_with_credentials_listens_on_host_and_is_read_only_unless_told_otherwise():
    with_auth = {**PROD, "FLOWER_BASIC_AUTH": "ops:a-long-password"}
    assert flower_argv(with_auth) == ["flower", "--address=0.0.0.0", "--read_only=true"]
    assert flower_argv({**with_auth, "FLOWER_READ_ONLY": "false"}) == ["flower", "--address=0.0.0.0"]


def test_database_url_parsing():
    db = database_from_url("postgresql://app:p%40ss@db.internal:6543/app")
    assert (db["HOST"], db["PORT"], db["USER"], db["PASSWORD"], db["NAME"]) == (
        "db.internal",
        "6543",
        "app",
        "p@ss",
        "app",
    )
    with pytest.raises(ImproperlyConfigured):
        database_from_url("mysql://x@y/z")


@pytest.mark.parametrize("missing", ["DJANGO_SECRET_KEY", "DJANGO_ALLOWED_HOSTS", "DATABASE_URL"])
def test_production_settings_refuse_to_start_without_required_config(monkeypatch, missing):
    env = {
        "DJANGO_SECRET_KEY": "x" * 50,
        "DJANGO_ALLOWED_HOSTS": "api.example.com",
        "DATABASE_URL": "postgresql://a@b/c",
    }
    for key, value in env.items():
        monkeypatch.setenv(key, value)
    monkeypatch.delenv(missing)
    for mod in ("config.settings.prod", "config.settings.base"):
        sys.modules.pop(mod, None)
    with pytest.raises(ImproperlyConfigured):
        importlib.import_module("config.settings.prod")
    sys.modules.pop("config.settings.base", None)


def test_openapi_schema_is_served():
    response = Client().get("/api/schema/")
    assert response.status_code == 200
    assert b"openapi" in response.content


@pytest.mark.django_db
def test_postgres_full_text_search_is_available():
    from django.contrib.postgres.search import SearchQuery, SearchVector

    from infrastructure.persistence.identity.models import User

    User.objects.create(username="ada", first_name="Ada", last_name="Lovelace")
    found = User.objects.annotate(search=SearchVector("first_name", "last_name")).filter(search=SearchQuery("lovelace"))
    assert [u.username for u in found] == ["ada"]


def test_requests_are_logged_with_their_route_pattern():
    """config.wsgi wraps Django in the request log, and RouteMiddleware names the URL pattern that served it."""
    assert isinstance(importlib.import_module("config.wsgi").application, RequestTelemetry)
    response = Client().get("/api/schema/")
    assert response.wsgi_request.META[ROUTE_KEY] == "/api/schema/"


def test_a_task_carries_the_id_of_the_request_that_queued_it():
    from types import SimpleNamespace

    from config import celery, telemetry

    token = telemetry.bind_request_id("edge-3")
    try:
        headers: dict[str, object] = {}
        celery.carry_request_id(headers=headers)  # what Celery calls when the request queues the task
    finally:
        telemetry.release_request_id(token)
    assert headers == {"request_id": "edge-3"}

    task = SimpleNamespace(request=SimpleNamespace(request_id=headers["request_id"]))
    celery.adopt_request_id(task_id="t1", task=task)  # in the worker, before the task runs
    assert telemetry.current_request_id() == "edge-3"
    celery.release_request_id(task_id="t1")
    assert telemetry.current_request_id() is None

    celery.adopt_request_id(task_id="t2", task=SimpleNamespace(request=SimpleNamespace()))
    assert len(telemetry.current_request_id() or "") == 32  # queued outside a request: a fresh ID
    celery.release_request_id(task_id="t2")
