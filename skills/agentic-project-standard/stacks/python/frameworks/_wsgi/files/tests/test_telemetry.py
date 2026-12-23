"""Every request has an ID, every line logged while serving it carries the ID, and one line names and costs it
(docs/runbooks/runtime.md, "Requests")."""

from __future__ import annotations

import io
import json
import logging
from collections.abc import Callable, Iterable, Iterator
from typing import TYPE_CHECKING
from wsgiref.util import setup_testing_defaults

import pytest

from config.logs import JsonFormatter
from config.telemetry import REQUEST_ID_HEADER, ROUTE_KEY, RequestTelemetry, current_request_id

if TYPE_CHECKING:
    from wsgiref.types import StartResponse, WSGIEnvironment

app_logger = logging.getLogger("tests.app")


type Logged = Callable[[], list[dict[str, object]]]


@pytest.fixture
def logged() -> Iterator[Logged]:
    """Returns the JSON lines logged so far, formatted as they were written (as in production)."""
    stream = io.StringIO()
    handler = logging.StreamHandler(stream)
    handler.setFormatter(JsonFormatter())
    root = logging.getLogger()
    previous = root.level
    root.addHandler(handler)
    root.setLevel(logging.DEBUG)
    try:
        yield lambda: [json.loads(line) for line in stream.getvalue().splitlines()]
    finally:
        root.removeHandler(handler)
        root.setLevel(previous)


def app(environ: WSGIEnvironment, start_response: StartResponse) -> Iterable[bytes]:
    app_logger.info("handling")
    if environ["PATH_INFO"] == "/boom":
        raise RuntimeError("boom")
    environ[ROUTE_KEY] = "/notes/<int:id>"
    start_response("201 Created", [("Content-Type", "text/plain")])
    return [b"ok"]


def call(path: str, request_id: str | None = None) -> dict[str, str]:
    environ: dict[str, object] = {"PATH_INFO": path}
    setup_testing_defaults(environ)
    if request_id is not None:
        environ["HTTP_X_REQUEST_ID"] = request_id
    sent: dict[str, str] = {}

    def start_response(status: str, headers: list[tuple[str, str]], exc_info: object = None) -> object:
        sent.update(headers)
        return None

    b"".join(RequestTelemetry(app)(environ, start_response))  # type: ignore[arg-type]
    return sent


def test_a_request_is_named_and_costed_and_its_lines_carry_its_id(logged: Logged) -> None:
    sent = call("/notes/42?email=someone@example.com", "edge-7f3a.1")
    assert sent[REQUEST_ID_HEADER] == "edge-7f3a.1"
    handling, request = logged()[-2:]
    assert handling["msg"] == "handling"
    assert handling["request_id"] == request["request_id"] == "edge-7f3a.1"
    assert request["msg"] == "request"
    assert request["level"] == "INFO"
    assert request["route"] == "/notes/<int:id>"  # the pattern, never the raw path or query
    assert (request["method"], request["status"]) == ("GET", 201)
    assert isinstance(request["duration_ms"], float)
    assert current_request_id() is None  # nothing leaks into the next request on this thread


@pytest.mark.parametrize("bad", [None, "", "has space", "new\nline", "a" * 129])
def test_an_invalid_or_missing_id_is_replaced(bad: str | None) -> None:
    sent = call("/notes/1", bad)
    assert sent[REQUEST_ID_HEADER] != bad
    assert len(sent[REQUEST_ID_HEADER]) == 32


def test_a_failing_request_is_logged_as_500(logged: Logged) -> None:
    with pytest.raises(RuntimeError):
        call("/boom")
    assert logged()[-1]["status"] == 500
    assert logged()[-1]["route"] == "unmatched"


def test_health_probes_log_at_debug(logged: Logged) -> None:
    def health(environ: WSGIEnvironment, start_response: StartResponse) -> Iterable[bytes]:
        start_response("200 OK", [])
        return [b"ok\n"]

    environ: dict[str, object] = {"PATH_INFO": "/healthz"}
    setup_testing_defaults(environ)
    RequestTelemetry(health)(environ, lambda *_: None)  # type: ignore[arg-type]
    assert (logged()[-1]["level"], logged()[-1]["route"]) == ("DEBUG", "/healthz")


def test_extra_fields_are_logged_but_only_plain_values(logged: Logged) -> None:
    app_logger.info("charged", extra={"order_id": 7, "request": object()})
    assert logged()[-1]["order_id"] == 7
    assert "request" not in logged()[-1]
