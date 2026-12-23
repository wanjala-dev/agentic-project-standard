"""The API contract, served: the OpenAPI document at /api/schema and Swagger UI at /api/docs/.

Swagger UI's files are swagger-ui-dist, fetched pinned and verified by scripts/swagger_ui.py into
vendor/swagger-ui/ (by `scripts/check.sh install` locally, by a build stage in the image). The page loads
nothing from another origin and carries a Content-Security-Policy that allows only its own files.
"""

from html import escape
from pathlib import Path
from typing import Any

from flask import Blueprint, Response, jsonify, send_from_directory

from config.openapi import error_response

VENDOR = Path(__file__).resolve().parent.parent / "vendor" / "swagger-ui"
ASSETS = {"swagger-ui.css": "text/css", "swagger-ui-bundle.js": "text/javascript", "favicon-32x32.png": "image/png"}
CSP = "default-src 'self'; img-src 'self' data:; style-src 'self' 'unsafe-inline'; object-src 'none'; base-uri 'self'; frame-ancestors 'self'"
INITIALIZER = """window.addEventListener('load', function () {
  window.ui = SwaggerUIBundle({ url: '/api/schema', dom_id: '#swagger-ui', deepLinking: true, validatorUrl: null });
});
"""
PAGE = """<!doctype html>
<html lang="en">
  <head>
    <meta charset="utf-8">
    <meta name="viewport" content="width=device-width, initial-scale=1">
    <title>{title}</title>
    <link rel="stylesheet" href="/api/docs/swagger-ui.css">
    <link rel="icon" type="image/png" href="/api/docs/favicon-32x32.png">
  </head>
  <body>
    <div id="swagger-ui"></div>
    <script src="/api/docs/swagger-ui-bundle.js"></script>
    <script src="/api/docs/swagger-initializer.js"></script>
  </body>
</html>
"""


def blueprint(contract: dict[str, Any]) -> Blueprint:
    bp = Blueprint("api_docs", __name__, url_prefix="/api")
    html = PAGE.format(title=escape(contract["info"]["title"]))

    @bp.get("/schema")
    def schema() -> Response:
        return jsonify(contract)

    @bp.get("/docs/")
    def docs() -> Response:
        response = Response(html, mimetype="text/html")
        response.headers["Content-Security-Policy"] = CSP
        return response

    @bp.get("/docs/swagger-initializer.js")
    def initializer() -> Response:
        return Response(INITIALIZER, mimetype="text/javascript")

    @bp.get("/docs/<name>")
    def asset(name: str) -> Response:
        if name not in ASSETS:
            return error_response(404, "not_found")
        return send_from_directory(VENDOR, name, mimetype=ASSETS[name], max_age=3600)

    return bp
