"""Composition root: settings, the WSGI app, Celery, and the process entry point (``python -m config.main``)."""

from config.celery import app as celery_app

__all__ = ["celery_app"]
