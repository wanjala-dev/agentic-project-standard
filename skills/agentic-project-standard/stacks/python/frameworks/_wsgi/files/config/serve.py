"""Run a WSGI app under gunicorn in this process, so gunicorn is PID 1 and receives SIGTERM directly."""

import sys
from typing import NoReturn


def serve_wsgi(app: str) -> NoReturn:  # pragma: no cover - covered end to end by tests/test_serve.py
    from gunicorn.app.wsgiapp import run

    sys.argv = ["gunicorn", "--config", "python:config.gunicorn", app]
    run()
    raise SystemExit(0)
