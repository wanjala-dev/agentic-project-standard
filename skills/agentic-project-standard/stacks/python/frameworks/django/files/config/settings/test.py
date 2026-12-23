"""Tests: fixed fake credentials, a fast password hasher, and real Postgres (DATABASE_URL, from
compose.yml locally and a service container in CI). Postgres features (search, pgvector, constraints)
behave differently or not at all on SQLite, so the suite doesn't pretend."""

from django.core.exceptions import ImproperlyConfigured

from config.settings.base import *  # noqa: F403

SECRET_KEY = "test-only-not-a-secret"  # noqa: S105 - a fixed value for tests, not a secret
ALLOWED_HOSTS = ["testserver"]
PASSWORD_HASHERS = ["django.contrib.auth.hashers.MD5PasswordHasher"]
CACHES = {"default": {"BACKEND": "django.core.cache.backends.locmem.LocMemCache"}}
STORAGES = {**STORAGES, "default": {"BACKEND": "django.core.files.storage.InMemoryStorage"}}  # noqa: F405
if not DATABASE_URL:  # noqa: F405
    raise ImproperlyConfigured(
        "Tests run on Postgres: start it with `docker compose up -d --wait` and set DATABASE_URL (see .env.example)"
    )
# Static files come from the apps' static/ folders in tests (collectstatic runs only in the image build).
STATIC_ROOT = None
WHITENOISE_USE_FINDERS = True
