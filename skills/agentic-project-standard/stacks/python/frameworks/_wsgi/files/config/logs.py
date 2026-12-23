"""JSON log lines on stdout, for the app and for gunicorn (docs/runbooks/runtime.md)."""

from __future__ import annotations

import json
import logging
from typing import Any, override

from config.telemetry import current_request_id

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
        if request_id := current_request_id():
            line["request_id"] = request_id
        for key, value in vars(record).items():
            # Plain values only: frameworks pass objects such as the whole request, whose text holds the
            # raw path and query string.
            if key not in _RECORD_ATTRS and key not in line and isinstance(value, str | int | float | bool):
                line[key] = value
        if record.exc_info:
            line["exc"] = self.formatException(record.exc_info)
        return json.dumps(line)


def logging_config(level: str = "INFO") -> dict[str, Any]:
    """A dictConfig for the app, Django or Flask, and gunicorn alike."""
    return {
        "version": 1,
        "disable_existing_loggers": False,
        "formatters": {"json": {"()": "config.logs.JsonFormatter"}},
        "handlers": {"stdout": {"class": "logging.StreamHandler", "stream": "ext://sys.stdout", "formatter": "json"}},
        "root": {"handlers": ["stdout"], "level": level},
        "loggers": {
            "gunicorn.error": {"handlers": ["stdout"], "level": level, "propagate": False},
            "gunicorn.access": {"handlers": ["stdout"], "level": level, "propagate": False},
        },
    }
