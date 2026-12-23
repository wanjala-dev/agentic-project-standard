"""URL routes. Each module's driving adapter (its `api/` views) is included here.

Health endpoints are not routes: config.health answers them before routing.
"""

from django.urls import URLPattern, URLResolver, path
from drf_spectacular.views import SpectacularAPIView, SpectacularRedocView, SpectacularSwaggerView

urlpatterns: list[URLPattern | URLResolver] = [
    # The OpenAPI schema, generated from the views. Agents and clients read it instead of guessing.
    path("api/schema/", SpectacularAPIView.as_view(permission_classes=[]), name="schema"),
    # Human-readable docs for the same schema. Public like the schema; restrict both together if needed.
    path("api/docs/", SpectacularSwaggerView.as_view(url_name="schema", permission_classes=[]), name="api-docs"),
    path("api/redoc/", SpectacularRedocView.as_view(url_name="schema", permission_classes=[]), name="api-redoc"),
]
