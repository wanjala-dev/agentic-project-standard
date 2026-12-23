"""/healthz and /readyz, answered before any other middleware.

Why first: Kubernetes probes arrive with the pod's IP as the Host header, which ALLOWED_HOSTS would
reject with a 400, and over plain HTTP, which SECURE_SSL_REDIRECT would answer with a 301. Either
way every probe fails and no pod ever becomes ready.
"""

import logging
from collections.abc import Callable

from django.db import DatabaseError, connections
from django.http import HttpRequest, HttpResponse

logger = logging.getLogger(__name__)


class HealthCheckMiddleware:
    def __init__(self, get_response: Callable[[HttpRequest], HttpResponse]) -> None:
        self.get_response = get_response

    def __call__(self, request: HttpRequest) -> HttpResponse:
        if request.path == "/healthz":  # liveness: the process answers; no dependency checks here
            return HttpResponse("ok\n", content_type="text/plain")
        if request.path == "/readyz":  # readiness: can serve traffic now
            try:
                with connections["default"].cursor() as cursor:
                    cursor.execute("SELECT 1")
            except DatabaseError:
                logger.warning("readiness: database unavailable", exc_info=True)
                return HttpResponse("database unavailable\n", status=503, content_type="text/plain")
            return HttpResponse("ok\n", content_type="text/plain")
        return self.get_response(request)
