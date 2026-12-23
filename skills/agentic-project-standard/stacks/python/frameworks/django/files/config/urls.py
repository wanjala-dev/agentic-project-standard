"""URL routes. Each module's driving adapter (its `api/` views) is included here.

Health endpoints are not routes: config.health answers them before routing.
"""

from django.urls import URLPattern, URLResolver, path
from drf_spectacular.views import SpectacularAPIView

urlpatterns: list[URLPattern | URLResolver] = [
    # The OpenAPI schema, generated from the views. Agents and clients read it instead of guessing.
    path("api/schema/", SpectacularAPIView.as_view(permission_classes=[]), name="schema"),
]
