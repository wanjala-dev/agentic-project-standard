"""Readiness checks run by /readyz. Each raises on failure. With the postgres add-on, this file checks
the database; add checks for other hard dependencies here. Never check them in /healthz."""

from collections.abc import Callable

from config.settings import Settings


def checks(settings: Settings) -> list[Callable[[], None]]:
    del settings
    return []
