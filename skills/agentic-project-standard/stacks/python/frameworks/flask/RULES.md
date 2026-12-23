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
4. **Readiness checks** for hard dependencies go in `config/readiness.py`; `/healthz` never checks
   dependencies.
5. **Database:** SQLAlchemy 2.x with explicit sessions per request (or psycopg directly for small
   services), migrations with Alembic run by `python -m config.main migrate`, never at startup.
6. **Errors:** register error handlers that return JSON problem details; never leak tracebacks.
   `debug=True` only on a developer machine.
7. **Security:** set `SESSION_COOKIE_SECURE`/`HTTPONLY` if you use sessions; validate the Host with
   `TRUSTED_HOSTS` in production; CSRF protection for any browser form (Flask-WTF).
