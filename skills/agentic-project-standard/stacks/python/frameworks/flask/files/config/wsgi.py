"""WSGI entry point for gunicorn. create_app() wraps the app in RequestTelemetry (config/telemetry.py)."""

from config.app import create_app

app = create_app()
