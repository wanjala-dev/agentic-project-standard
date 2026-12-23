"""URL routes. Each module's driving adapter (its `api/urls.py`) is included under /api/<module>/.

Health endpoints are not routes: config.health answers them before routing.
"""

import importlib
from pathlib import Path

from django.urls import URLPattern, URLResolver, include, path
from drf_spectacular.views import SpectacularAPIView, SpectacularRedocView, SpectacularSwaggerView


def module_routes() -> list[URLResolver]:
    """Every module with an api/urls.py, mounted at /api/<module>/: adding a module adds its routes."""
    root = Path(__file__).resolve().parents[1] / "components"
    return [
        path(f"api/{p.name}/", include(importlib.import_module(f"components.{p.name}.api.urls")))
        for p in sorted(root.iterdir())
        if (p / "api" / "urls.py").is_file()
    ]


urlpatterns: list[URLPattern | URLResolver] = [
    # The OpenAPI schema, generated from the views. Agents and clients read it instead of guessing.
    path("api/schema/", SpectacularAPIView.as_view(permission_classes=[]), name="schema"),
    # Human-readable docs for the same schema. Public like the schema; restrict both together if needed.
    path("api/docs/", SpectacularSwaggerView.as_view(url_name="schema", permission_classes=[]), name="api-docs"),
    path("api/redoc/", SpectacularRedocView.as_view(url_name="schema", permission_classes=[]), name="api-redoc"),
    *module_routes(),
]
