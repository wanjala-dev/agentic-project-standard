"""WSGI entry point for gunicorn and runserver. RequestTelemetry logs every request (config/telemetry.py)."""

import os

from django.core.wsgi import get_wsgi_application

from config.telemetry import RequestTelemetry

os.environ.setdefault("DJANGO_SETTINGS_MODULE", "config.settings.local")
application = RequestTelemetry(get_wsgi_application())
