"""Where the answer workflow saves each thread's state: Postgres, the database the app already has.

One connection pool per process and database, opened on first use and closed at exit. The tables are
created by a migration (infrastructure/persistence/knowledge/migrations/0002_checkpoints.py), never at
runtime."""

import atexit

from django.db import connection
from langgraph.checkpoint.postgres import PostgresSaver
from psycopg import Connection
from psycopg.conninfo import make_conninfo
from psycopg.rows import DictRow, dict_row
from psycopg_pool import ConnectionPool

_POOLS: dict[str, ConnectionPool[Connection[DictRow]]] = {}


def conninfo() -> str:
    """The libpq connection string of Django's default database (the test database, in tests)."""
    s = connection.settings_dict
    parts = {
        "host": s.get("HOST"),
        "port": s.get("PORT"),
        "dbname": s.get("NAME"),
        "user": s.get("USER"),
        "password": s.get("PASSWORD"),
    }
    return make_conninfo(**{k: str(v) for k, v in parts.items() if v})  # quotes values safely


def _pool(info: str) -> ConnectionPool[Connection[DictRow]]:
    if info not in _POOLS:
        # What LangGraph's Postgres saver needs: autocommit, no server-side prepared statements, dict rows.
        _POOLS[info] = ConnectionPool(
            info,
            connection_class=Connection[DictRow],
            max_size=5,
            open=True,
            timeout=10,
            kwargs={"autocommit": True, "prepare_threshold": 0, "row_factory": dict_row},
        )
    return _POOLS[info]


def close_pools() -> None:
    """Close every pool this process opened: at exit, and in tests before the test database is dropped."""
    while _POOLS:
        _POOLS.popitem()[1].close()


atexit.register(close_pools)


def postgres_checkpointer() -> PostgresSaver:
    return PostgresSaver(_pool(conninfo()))
