# syntax=docker/dockerfile:1
# Multi-stage build: install the locked dependencies with uv, then copy only the virtualenv and the
# source into a slim runtime that runs as non-root. Base images are pinned by
# tag AND digest; the update bot bumps both. Build: scripts/container.sh build
FROM python:3.14-slim-bookworm@sha256:4d84f2ac464feeb211ba2fdc3e8766446938404b01ab71b16171404119d20b85 AS build
COPY --from=ghcr.io/astral-sh/uv:0.14.0@sha256:63f073253f2826c7776cfd6072c08003422c4ada0ed87c7edc734ad2358f2c7f /uv /usr/local/bin/uv
ENV UV_COMPILE_BYTECODE=1 UV_LINK_MODE=copy UV_PYTHON_DOWNLOADS=never
WORKDIR /app
COPY pyproject.toml uv.lock ./
RUN uv sync --locked --no-dev --no-install-project
COPY config ./config
COPY components ./components
RUN .venv/bin/python -m compileall -q config components

# Swagger UI's files (swagger-ui-dist), fetched and verified against the pin in scripts/swagger_ui.py.
# Fetched here so the runtime image carries the files and nothing that fetched them.
FROM python:3.14-slim-bookworm@sha256:4d84f2ac464feeb211ba2fdc3e8766446938404b01ab71b16171404119d20b85 AS swagger-ui
COPY scripts/swagger_ui.py /tmp/swagger_ui.py
RUN python /tmp/swagger_ui.py /out/swagger-ui

FROM python:3.14-slim-bookworm@sha256:4d84f2ac464feeb211ba2fdc3e8766446938404b01ab71b16171404119d20b85
# No package manager at runtime: the app runs from /app/.venv. (pip also vendors an old setuptools
# that image scanners rightly flag.)
RUN python -m pip uninstall --yes --quiet pip \
    # A named non-root user: some tools (Celery among them) treat a uid with no passwd entry as suspect.
    && groupadd --system --gid 65532 app \
    && useradd --system --uid 65532 --gid 65532 --no-create-home --shell /usr/sbin/nologin app
WORKDIR /app
COPY --from=build /app /app
COPY --from=swagger-ui /out/swagger-ui /app/vendor/swagger-ui
ENV PATH="/app/.venv/bin:$PATH" PYTHONUNBUFFERED=1 PYTHONDONTWRITEBYTECODE=1 HOST=0.0.0.0 PORT=8080
EXPOSE 8080
USER 65532:65532
ENTRYPOINT ["python", "-m", "config.main"]
