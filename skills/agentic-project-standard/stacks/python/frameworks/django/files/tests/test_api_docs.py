"""The API contract is served out of the box: the OpenAPI schema and its docs pages, with no CDN."""

from django.test import Client


def test_schema_is_openapi_3_and_named_after_the_project():
    response = Client().get("/api/schema/", HTTP_ACCEPT="application/vnd.oai.openapi+json")
    assert response.status_code == 200
    schema = response.json()
    assert schema["openapi"].startswith("3.")
    assert schema["info"]["title"] == "__PROJECT_NAME__ API"


def test_docs_pages_load_their_assets_from_the_app_not_a_cdn():
    for path in ("/api/docs/", "/api/redoc/"):
        response = Client().get(path)
        assert response.status_code == 200, path
        html = response.content.decode()
        assert "/static/drf_spectacular_sidecar/" in html, path
        assert "cdn.jsdelivr.net" not in html and "unpkg.com" not in html, path
