"""Production (and the base for dev): everything comes from the environment, and a missing required setting stops the
process at startup instead of surfacing as a broken request later. `manage.py check --deploy` runs
against these settings in the gate (scripts/check.sh deploycheck)."""

from django.core.exceptions import ImproperlyConfigured

from config.settings.base import *  # noqa: F403

if not SECRET_KEY:  # noqa: F405
    raise ImproperlyConfigured("DJANGO_SECRET_KEY is required in production")
if not ALLOWED_HOSTS:  # noqa: F405
    raise ImproperlyConfigured("DJANGO_ALLOWED_HOSTS is required in production (comma-separated)")
if not DATABASE_URL:  # noqa: F405
    raise ImproperlyConfigured("DATABASE_URL is required in production")

# TLS ends at the load balancer or ingress, which sets X-Forwarded-Proto. Only trust that header
# behind a proxy that overwrites it.
SECURE_PROXY_SSL_HEADER = ("HTTP_X_FORWARDED_PROTO", "https")
SECURE_SSL_REDIRECT = env_bool("DJANGO_SECURE_SSL_REDIRECT", True)  # noqa: F405
SECURE_HSTS_SECONDS = 31_536_000
SECURE_HSTS_INCLUDE_SUBDOMAINS = True
SESSION_COOKIE_SECURE = True
CSRF_COOKIE_SECURE = True
# HSTS preload is hard to undo (browsers ship the list); opt in deliberately, not by default.
SILENCED_SYSTEM_CHECKS = ["security.W021"]

# Static files: hashed names (cacheable forever) and pre-compressed copies, served by WhiteNoise.
STORAGES = {**STORAGES, "staticfiles": {"BACKEND": "whitenoise.storage.CompressedManifestStaticFilesStorage"}}  # noqa: F405
