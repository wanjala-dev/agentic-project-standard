"""The composition root keeps the runtime contract: health endpoints, commands, graceful shutdown."""

import json
import logging
import os
import signal
import threading
import urllib.request
from urllib.error import HTTPError

import pytest

from components.main import JsonFormatter, main, make_server, serve


def _get(port: int, path: str) -> int:
    with urllib.request.urlopen(f"http://127.0.0.1:{port}{path}", timeout=5) as resp:
        return int(resp.status)


def test_health_endpoints_answer_and_shutdown_is_clean():
    server = make_server("127.0.0.1", 0)
    port = server.server_address[1]
    thread = threading.Thread(target=server.serve_forever)
    thread.start()
    try:
        assert _get(port, "/healthz") == 200
        assert _get(port, "/readyz") == 200
        with pytest.raises(HTTPError) as err:
            _get(port, "/nope")
        assert err.value.code == 404
    finally:
        server.shutdown()
        thread.join(timeout=5)
        server.server_close()
    assert not thread.is_alive()


def test_sigterm_stops_serving():
    previous = {s: signal.getsignal(s) for s in (signal.SIGTERM, signal.SIGINT)}
    server = make_server("127.0.0.1", 0)
    port = server.server_address[1]

    def send_sigterm_once_serving() -> None:
        assert _get(port, "/healthz") == 200
        os.kill(os.getpid(), signal.SIGTERM)

    sender = threading.Thread(target=send_sigterm_once_serving)
    sender.start()
    try:
        serve(server)  # returns only once SIGTERM has shut the server down
    finally:
        sender.join(timeout=5)
        for sig, handler in previous.items():
            signal.signal(sig, handler)


def test_migrate_command_succeeds():
    assert main(["migrate"]) == 0


def test_unknown_command_fails():
    assert main(["nope"]) == 2


def test_logs_are_json_lines():
    record = logging.LogRecord("x", logging.INFO, __file__, 1, "hello %s", ("world",), None)
    assert json.loads(JsonFormatter().format(record))["msg"] == "hello world"


def test_exceptions_are_logged_with_their_traceback():
    try:
        raise ValueError("boom")
    except ValueError as exc:
        record = logging.LogRecord("x", logging.ERROR, __file__, 1, "failed", (), (type(exc), exc, exc.__traceback__))
    assert "ValueError: boom" in json.loads(JsonFormatter().format(record))["exc"]


def test_each_request_has_an_id_and_one_line_that_names_and_costs_it(caplog: pytest.LogCaptureFixture):
    caplog.set_level(logging.DEBUG, logger="components.main")
    server = make_server("127.0.0.1", 0)
    port = server.server_address[1]
    thread = threading.Thread(target=server.serve_forever)
    thread.start()
    try:
        ok = urllib.request.Request(f"http://127.0.0.1:{port}/healthz", headers={"X-Request-ID": "edge-1"})
        with urllib.request.urlopen(ok, timeout=5) as resp:  # noqa: S310 - a fixed http:// URL
            assert resp.headers["X-Request-ID"] == "edge-1"
        bad = urllib.request.Request(f"http://127.0.0.1:{port}/u/someone@example.com", headers={"X-Request-ID": "a b"})
        with pytest.raises(HTTPError) as err:
            urllib.request.urlopen(bad, timeout=5)  # noqa: S310 - a fixed http:// URL
        assert len(err.value.headers["X-Request-ID"]) == 32  # an invalid ID is replaced
    finally:
        server.shutdown()
        thread.join(timeout=5)
        server.server_close()
    health, missing = [r for r in caplog.records if r.getMessage() == "request"]
    assert (health.levelname, health.__dict__["route"], health.__dict__["status"]) == ("DEBUG", "/healthz", 200)
    assert (missing.levelname, missing.__dict__["route"], missing.__dict__["status"]) == ("INFO", "unmatched", 404)
    assert isinstance(missing.__dict__["duration_ms"], float)


def test_lines_logged_during_a_request_carry_its_id():
    from components.main import _request_id

    token = _request_id.set("edge-2")
    try:
        record = logging.LogRecord("x", logging.INFO, __file__, 1, "working", (), None)
        record.__dict__["order_id"] = 7
        line = json.loads(JsonFormatter().format(record))
    finally:
        _request_id.reset(token)
    assert (line["request_id"], line["order_id"]) == ("edge-2", 7)
