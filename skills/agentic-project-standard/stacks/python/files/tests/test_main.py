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
