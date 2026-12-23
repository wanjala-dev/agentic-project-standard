"""Composition root: reads configuration once, wires adapters to ports and runs the process.

Runtime contract (docs/runbooks/runtime.md):

    python -m components.main            serve HTTP on HOST:PORT (defaults 127.0.0.1:8080; the image sets HOST=0.0.0.0)
    python -m components.main migrate    apply schema migrations, then exit (its own step or Job, never at startup)

/healthz answers while the process is alive; /readyz once it can take traffic. On SIGTERM it stops
accepting work, finishes in-flight requests and exits 0. Logs are JSON lines on stdout; each request gets an
ID (X-Request-ID), every line logged while serving it carries the ID, and one line per request names and
costs it.

This uses the standard library so the starter has no runtime dependencies. When you add a web
framework (Django, FastAPI, ...), keep the same contract: same commands, endpoints and signal handling.
"""

from __future__ import annotations

import json
import logging
import os
import re
import secrets
import signal
import sys
import threading
import time
from contextvars import ContextVar
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from types import FrameType
from typing import Any, override
from urllib.parse import urlsplit

logger = logging.getLogger("components.main")
HEALTH_PATHS = {"/healthz", "/readyz"}  # readiness: add dependency checks (database, queue) to /readyz
REQUEST_ID_HEADER = "X-Request-ID"
# An incoming ID is kept only when it is short and plain, so a caller can't inject text into the logs.
_VALID_ID = re.compile(r"[A-Za-z0-9._:-]{1,128}")
_request_id: ContextVar[str | None] = ContextVar("request_id", default=None)
# A LogRecord's own attributes. Anything else on a record came from `extra=` and becomes a field.
_RECORD_ATTRS = frozenset(vars(logging.LogRecord("", 0, "", 0, "", None, None))) | {"message", "asctime"}


class JsonFormatter(logging.Formatter):
    @override
    def format(self, record: logging.LogRecord) -> str:
        line: dict[str, Any] = {
            "time": self.formatTime(record),
            "level": record.levelname,
            "logger": record.name,
            "msg": record.getMessage(),
        }
        if request_id := _request_id.get():
            line["request_id"] = request_id
        for key, value in vars(record).items():
            if key not in _RECORD_ATTRS and key not in line and isinstance(value, str | int | float | bool):
                line[key] = value
        if record.exc_info:
            line["exc"] = self.formatException(record.exc_info)
        return json.dumps(line)


class HealthHandler(BaseHTTPRequestHandler):
    def do_GET(self) -> None:
        incoming = self.headers.get(REQUEST_ID_HEADER)
        request_id = incoming if incoming and _VALID_ID.fullmatch(incoming) else secrets.token_hex(16)
        token = _request_id.set(request_id)
        began = time.perf_counter()
        path = urlsplit(self.path).path
        status = 200 if path in HEALTH_PATHS else 404
        try:
            body = b"ok\n" if status == 200 else b"not found\n"
            self.send_response(status)
            self.send_header("Content-Type", "text/plain; charset=utf-8")
            self.send_header("Content-Length", str(len(body)))
            self.send_header(REQUEST_ID_HEADER, request_id)
            self.end_headers()
            self.wfile.write(body)
        finally:
            # One line per request: the route, never the raw path, which can carry IDs or personal data.
            # Health probes log at debug: the platform sends one every few seconds.
            logger.log(
                logging.DEBUG if status == 200 else logging.INFO,
                "request",
                extra={
                    "method": "GET",
                    "route": path if status == 200 else "unmatched",
                    "status": status,
                    "duration_ms": round((time.perf_counter() - began) * 1000, 3),
                },
            )
            _request_id.reset(token)

    @override
    def log_message(self, format: str, *args: object) -> None:
        logger.debug(format, *args)


def make_server(host: str, port: int) -> ThreadingHTTPServer:
    server = ThreadingHTTPServer((host, port), HealthHandler)
    server.daemon_threads = False  # shutdown waits for in-flight requests
    return server


def serve(server: ThreadingHTTPServer) -> None:
    def on_term(signum: int, _frame: FrameType | None) -> None:
        logger.info("shutting down (signal %d)", signum)
        threading.Thread(target=server.shutdown, daemon=True).start()  # shutdown() blocks; not from the handler

    signal.signal(signal.SIGTERM, on_term)
    signal.signal(signal.SIGINT, on_term)
    host, port = server.server_address[:2]
    logger.info("listening on %s:%s", host, port)
    with server:
        server.serve_forever()


def main(argv: list[str]) -> int:
    handler = logging.StreamHandler(sys.stdout)
    handler.setFormatter(JsonFormatter())
    logging.basicConfig(level=os.environ.get("LOG_LEVEL", "INFO"), handlers=[handler], force=True)
    command = argv[0] if argv else "serve"
    if command == "serve":
        serve(make_server(os.environ.get("HOST", "127.0.0.1"), int(os.environ.get("PORT", "8080"))))
        return 0
    if command == "migrate":
        logger.info("migrate: no migrations yet")  # wire your migration tool here
        return 0
    logger.error("unknown command %r (use: serve, migrate)", command)
    return 2


if __name__ == "__main__":  # pragma: no cover - the process entry point; main() is tested
    sys.exit(main(sys.argv[1:]))
