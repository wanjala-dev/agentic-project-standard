"""The API contract is served and enforced: the OpenAPI document, Swagger UI with no CDN, and every route
documented. (Every response the tests get is checked against the contract: see tests/test_flask.py.)"""

import re

from flask import Flask
from flask.testing import FlaskClient

from config import app as app_module
from config import openapi
from config.api_docs import VENDOR
from config.settings import Settings


def client() -> tuple[Flask, FlaskClient]:
    app = app_module.create_app(Settings(), validate_responses=True)
    app.testing = True
    return app, app.test_client()


def test_schema_is_openapi_3_and_named_after_the_project():
    _, c = client()
    response = c.get("/api/schema")
    assert response.status_code == 200
    schema = response.get_json()
    assert schema["openapi"].startswith("3.")
    assert schema["info"]["title"] == "__PROJECT_NAME__ API"


def test_docs_page_loads_its_assets_from_the_app_not_a_cdn():
    assert (VENDOR / "swagger-ui-bundle.js").is_file(), "run: uv run python scripts/swagger_ui.py"
    _, c = client()
    assert c.get("/api/docs").status_code == 308  # to /api/docs/
    response = c.get("/api/docs/")
    assert response.status_code == 200
    html = response.get_data(as_text=True)
    assert not re.search(r"https?://", html), "the page references no other origin"
    assets = re.findall(r'(?:src|href)="([^"]+)"', html)
    assert "/api/docs/swagger-ui-bundle.js" in assets
    for asset in assets:
        got = c.get(asset)
        assert got.status_code == 200, asset
        assert got.data, asset
    assert "default-src 'self'" in response.headers["Content-Security-Policy"]
    assert c.get("/api/docs/.pin").status_code == 404  # only the listed files


def test_requests_outside_the_contract_are_refused():
    _, c = client()
    assert c.get("/nope").get_json() == {"error": "not_found"}
    response = c.post("/healthz")
    assert response.status_code == 405
    assert response.get_json() == {"error": "method_not_allowed"}


def test_every_route_is_in_the_contract_and_every_operation_is_routed():
    app, _ = client()
    routed = set()
    for rule in app.url_map.iter_rules():
        if rule.endpoint == "static" or rule.endpoint.split(".")[0] in openapi.UNCHECKED_BLUEPRINTS:
            continue
        path = re.sub(r"<(?:[^:<>]+:)?([^<>]+)>", r"{\1}", rule.rule)
        routed |= {(path, m.lower()) for m in rule.methods or () if m not in {"HEAD", "OPTIONS"}}
    documented = {(path, method) for path, item in openapi.load_contract()["paths"].items() for method in item}
    assert routed - documented == set(), "routes missing from config/openapi.json"
    assert documented - routed == set(), "operations in config/openapi.json with no route"
