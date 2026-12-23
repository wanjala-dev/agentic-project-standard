---
paths:
  - "**/*.py"
---

# Flask Rules (framework)

Flask is a **framework adapter**, not the architecture: routes and blueprints live at the edges;
business rules live in the module's domain/application layers (`architecture.md`).

1. **App factory only.** `config/app.py:create_app(settings)` wires everything; no module-level app
   except `config/wsgi.py`. Tests build their own app with the settings they need.
2. **Settings are read once** into `config/settings.py:Settings` from the environment. Nothing reads
   `os.environ` at request time.
3. **One blueprint per module**, in the module's `api/` folder, registered in `create_app`. Views parse
   input into a command, call the module's application service, and map the result. No business logic
   or SQL in views.
4. **The API contract is `config/openapi.json`** (OpenAPI 3), and it changes first, in the same change as
   the code. `config/openapi.py` checks every request against it before a view runs (an unlisted path is
   a 404, a body or parameter it doesn't allow a 400); tests build the app with
   `create_app(settings, validate_responses=True)`, so a response that doesn't match fails them, and
   `tests/test_api_docs.py` fails on a route the contract doesn't list or an operation with no route.
   The app serves it at `/api/schema` and Swagger UI at `/api/docs/` (`config/api_docs.py`), with Swagger
   UI's files fetched pinned and verified by `scripts/swagger_ui.py` into `vendor/swagger-ui/`
   (gitignored; `scripts/check.sh install` and the image build fetch it). No CDN.
5. **Readiness checks** for hard dependencies go in `config/readiness.py`; `/healthz` never checks
   dependencies.
6. **Database:** SQLAlchemy 2.x with explicit sessions per request (or psycopg directly for small
   services), migrations with Alembic run by `python -m config.main migrate`, never at startup.
7. **Errors:** register error handlers that return JSON problem details; never leak tracebacks.
   `debug=True` only on a developer machine.
8. **Security:** set `SESSION_COOKIE_SECURE`/`HTTPONLY` if you use sessions; validate the Host with
   `TRUSTED_HOSTS` in production; CSRF protection for any browser form (Flask-WTF).
