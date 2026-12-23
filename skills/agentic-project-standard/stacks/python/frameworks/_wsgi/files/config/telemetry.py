"""Request telemetry, as docs/runbooks/runtime.md ("Requests") describes it: every request has an ID, every
line logged while serving it carries that ID (config.logs adds it), and one line per request names and
costs it.

RequestTelemetry wraps the WSGI app, so it sees every request, health probes and errors included. The
framework tells it which route matched by setting environ[ROUTE_KEY]: the route's pattern, never the raw
path, which can carry IDs or personal data.
"""

from __future__ import annotations

import logging
import re
import secrets
import time
from collections.abc import Iterable
from contextvars import ContextVar, Token
from typing import TYPE_CHECKING

if TYPE_CHECKING:
    from types import TracebackType
    from wsgiref.types import StartResponse, WSGIApplication, WSGIEnvironment

    type ExcInfo = tuple[type[BaseException], BaseException, TracebackType] | tuple[None, None, None]

REQUEST_ID_HEADER = "X-Request-ID"
ROUTE_KEY = "app.route"
HEALTH_PATHS = frozenset({"/healthz", "/readyz"})  # logged at debug: the platform probes them every few seconds

# An incoming ID is kept only when it is short and plain, so a caller can't inject text into the logs.
_VALID_ID = re.compile(r"[A-Za-z0-9._:-]{1,128}")
_request_id: ContextVar[str | None] = ContextVar("request_id", default=None)

logger = logging.getLogger(__name__)


def current_request_id() -> str | None:
    """The ID of the request (or task) being served, or None outside one."""
    return _request_id.get()


def accept_request_id(incoming: str | None) -> str:
    """The caller's ID when it is valid, else a new one."""
    return incoming if incoming and _VALID_ID.fullmatch(incoming) else secrets.token_hex(16)


def bind_request_id(request_id: str) -> Token[str | None]:
    """Makes request_id current, e.g. in a task queued by a request. Hand the token to release_request_id."""
    return _request_id.set(request_id)


def release_request_id(token: Token[str | None]) -> None:
    _request_id.reset(token)


class RequestTelemetry:
    def __init__(self, app: WSGIApplication) -> None:
        self.app = app

    def __call__(self, environ: WSGIEnvironment, start_response: StartResponse) -> Iterable[bytes]:
        request_id = accept_request_id(environ.get("HTTP_X_REQUEST_ID"))
        token = bind_request_id(request_id)
        began = time.perf_counter()
        status = 500  # if the app raises before it starts a response, the server answers 500

        def start(status_line: str, headers: list[tuple[str, str]], exc_info: ExcInfo | None = None) -> object:
            nonlocal status
            status = int(status_line.split(" ", 1)[0])
            headers = [(k, v) for k, v in headers if k.lower() != REQUEST_ID_HEADER.lower()]
            headers.append((REQUEST_ID_HEADER, request_id))
            return start_response(status_line, headers, exc_info)

        try:
            return self.app(environ, start)  # type: ignore[arg-type]  # start has StartResponse's signature
        finally:
            path = environ.get("PATH_INFO", "")
            route = environ.get(ROUTE_KEY) or (path if path in HEALTH_PATHS else "unmatched")
            logger.log(
                logging.DEBUG if path in HEALTH_PATHS and status == 200 else logging.INFO,
                "request",
                extra={
                    "method": environ.get("REQUEST_METHOD", ""),
                    "route": route,
                    "status": status,
                    "duration_ms": round((time.perf_counter() - began) * 1000, 3),
                },
            )
            release_request_id(token)
