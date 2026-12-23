# syntax=docker/dockerfile:1
# Multi-stage build: install the locked dependencies with uv, then copy only the virtualenv and the
# source into a slim runtime that runs as non-root, with production settings. Base images are pinned by
# tag AND digest; the update bot bumps both. Build: scripts/container.sh build
FROM python:3.14-slim-bookworm@sha256:4d84f2ac464feeb211ba2fdc3e8766446938404b01ab71b16171404119d20b85 AS build
COPY --from=ghcr.io/astral-sh/uv:0.14.0@sha256:63f073253f2826c7776cfd6072c08003422c4ada0ed87c7edc734ad2358f2c7f /uv /usr/local/bin/uv
ENV UV_COMPILE_BYTECODE=1 UV_LINK_MODE=copy UV_PYTHON_DOWNLOADS=never
WORKDIR /app
COPY pyproject.toml uv.lock ./
RUN uv sync --locked --no-dev --no-install-project
COPY manage.py ./
COPY config ./config
COPY components ./components
COPY infrastructure ./infrastructure
RUN .venv/bin/python -m compileall -q config components infrastructure
# Static files (the API docs' assets) are collected at build time: the runtime filesystem is read-only.
# Production settings need these values to import; they are placeholders, not used for anything.
RUN DJANGO_SETTINGS_MODULE=config.settings.prod DJANGO_SECRET_KEY=collectstatic-only DJANGO_ALLOWED_HOSTS=build.invalid \
    DATABASE_URL=postgresql://build@build.invalid/build .venv/bin/python manage.py collectstatic --noinput --verbosity 0

FROM python:3.14-slim-bookworm@sha256:4d84f2ac464feeb211ba2fdc3e8766446938404b01ab71b16171404119d20b85
# No package manager at runtime: the app runs from /app/.venv. (pip also vendors an old setuptools
# that image scanners rightly flag.)
RUN python -m pip uninstall --yes --quiet pip \
    # A named non-root user: some tools (Celery among them) treat a uid with no passwd entry as suspect.
    && groupadd --system --gid 65532 app \
    && useradd --system --uid 65532 --gid 65532 --no-create-home --shell /usr/sbin/nologin app
WORKDIR /app
COPY --from=build /app /app
ENV PATH="/app/.venv/bin:$PATH" PYTHONUNBUFFERED=1 PYTHONDONTWRITEBYTECODE=1 \
    DJANGO_SETTINGS_MODULE=config.settings.prod HOST=0.0.0.0 PORT=8080
EXPOSE 8080
USER 65532:65532
ENTRYPOINT ["python", "-m", "config.main"]
