"""/healthz and /readyz, answered before any other middleware.

Why first: Kubernetes probes arrive with the pod's IP as the Host header, which ALLOWED_HOSTS would
reject with a 400, and over plain HTTP, which SECURE_SSL_REDIRECT would answer with a 301. Either
way every probe fails and no pod ever becomes ready.
"""

import logging
from collections.abc import Callable

from django.db import DatabaseError, connections
from django.http import HttpRequest, HttpResponse

from config.telemetry import ROUTE_KEY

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


class RouteMiddleware:
    """Records the URL pattern that served the request (e.g. /api/notes/<int:pk>) for the request log. The
    pattern, not the path: a path can carry IDs or personal data."""

    def __init__(self, get_response: Callable[[HttpRequest], HttpResponse]) -> None:
        self.get_response = get_response

    def __call__(self, request: HttpRequest) -> HttpResponse:
        response = self.get_response(request)
        if request.resolver_match is not None:
            request.META[ROUTE_KEY] = f"/{request.resolver_match.route}"
        return response
