"""Readiness checks run by /readyz. Each raises on failure. Add checks for other hard dependencies
here. Never check them in /healthz: a database blip would restart every pod."""

from collections.abc import Callable

import psycopg

from config.settings import Settings


def checks(settings: Settings) -> list[Callable[[], None]]:
    def database() -> None:
        with psycopg.connect(settings.database_url, connect_timeout=3) as conn:
            conn.execute("SELECT 1")

    return [database] if settings.database_url else []
