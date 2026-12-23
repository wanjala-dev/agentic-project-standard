"""The Flask app factory: wires settings, routes and readiness checks. Modules' driving adapters
(their `api/` blueprints) are registered here."""

import logging
import logging.config

from flask import Flask, Response

from config import readiness
from config.logs import logging_config
from config.settings import Settings

logger = logging.getLogger(__name__)


def create_app(settings: Settings | None = None) -> Flask:
    settings = settings or Settings()
    logging.config.dictConfig(logging_config(settings.log_level))
    app = Flask(__name__)
    ready_checks = readiness.checks(settings)

    @app.get("/healthz")
    def healthz() -> Response:  # liveness: the process answers; no dependency checks here
        return Response("ok\n", mimetype="text/plain")

    @app.get("/readyz")
    def readyz() -> Response:  # readiness: can serve traffic now
        for check in ready_checks:
            try:
                check()
            except Exception:  # any failing dependency means not ready; logged with its traceback
                logger.warning("readiness check %s failed", check.__name__, exc_info=True)
                return Response(f"{check.__name__} unavailable\n", status=503, mimetype="text/plain")
        return Response("ok\n", mimetype="text/plain")

    return app
