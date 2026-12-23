"""The API contract (config/openapi.json), enforced.

Every request is checked against it before a view runs: a path it doesn't list is a 404, a method a 405,
anything else it doesn't allow a 400, each as JSON in the contract's Error shape. With
`validate_responses` (the tests), every response is checked too and a mismatch raises, so the contract
and the code can't drift apart. Change the contract first, in the same change as the code.
"""

import json
from pathlib import Path
from typing import Any

from flask import Flask, Response, g, jsonify, request
from openapi_core import OpenAPI
from openapi_core.contrib.flask import FlaskOpenAPIRequest, FlaskOpenAPIResponse
from openapi_core.exceptions import OpenAPIError
from openapi_core.templating.paths.exceptions import OperationNotFound, PathNotFound, PathsNotFound, ServerNotFound
from werkzeug.routing import RequestRedirect

CONTRACT_PATH = Path(__file__).with_name("openapi.json")
# Views that serve the contract itself (config/api_docs.py) aren't part of it.
UNCHECKED_BLUEPRINTS = frozenset({"api_docs"})


def load_contract() -> dict[str, Any]:
    contract: dict[str, Any] = json.loads(CONTRACT_PATH.read_text(encoding="utf-8"))
    return contract


def error_response(status: int, code: str, message: str | None = None) -> Response:
    body = {"error": code} if message is None else {"error": code, "message": message}
    response = jsonify(body)
    response.status_code = status
    return response


def enforce(app: Flask, contract: dict[str, Any], *, validate_responses: bool = False) -> None:
    spec = OpenAPI.from_dict(contract)  # checks the document itself: an invalid contract fails at startup

    def checked() -> bool:
        # A redirect Flask's routing answers itself (/api/docs -> /api/docs/) isn't an operation.
        redirect = isinstance(request.routing_exception, RequestRedirect)
        return not redirect and request.blueprint not in UNCHECKED_BLUEPRINTS

    @app.before_request
    def check_request() -> Response | None:
        if not checked():
            return None
        try:
            spec.validate_request(FlaskOpenAPIRequest(request))
            g.contract_request_ok = True
        except PathNotFound, PathsNotFound, ServerNotFound:
            return error_response(404, "not_found")
        except OperationNotFound:
            return error_response(405, "method_not_allowed")
        except OpenAPIError as error:
            return error_response(400, "invalid_request", str(error))
        return None

    if validate_responses:

        @app.after_request
        def check_response(response: Response) -> Response:
            # Only answers to requests the contract allowed: a refused request's error isn't an operation's.
            if checked() and g.get("contract_request_ok", False):
                spec.validate_response(FlaskOpenAPIRequest(request), FlaskOpenAPIResponse(response))
            return response
