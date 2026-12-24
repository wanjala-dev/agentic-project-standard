"""Process entry point (docs/runbooks/runtime.md):

python -m config.main            serve under gunicorn on HOST:PORT
python -m config.main migrate    apply migrations, then exit (its own step or Job, never at startup)
python -m config.main worker     run a Celery worker (queue: CELERY_QUEUES, default "default")
python -m config.main beat       run Celery beat (exactly one replica, ever)
python -m config.main flower     run Flower, the Celery monitoring UI, on FLOWER_PORT (default 5555)
"""

import logging
import os
import sys
from collections.abc import Mapping

from config.serve import serve_wsgi

logger = logging.getLogger("config.main")

# Postgres: a migration waiting on a lock blocks every query queued behind it. Fail fast instead
# (django RULES.md §16). libpq reads PGOPTIONS; set it in the environment to override.
MIGRATION_PGOPTIONS = "-c lock_timeout=10s -c statement_timeout=15min"


LOCAL_SETTINGS = "config.settings.local"


def flower_argv(env: Mapping[str, str]) -> list[str] | None:
    """Flower's arguments, or None when it must not start.

    Flower shows task names, arguments and results, and unless it is read-only it can revoke tasks and
    shut workers down. So it never starts open to a network:
    - with credentials (FLOWER_BASIC_AUTH="user:password", or Flower's OAuth options) it listens on HOST;
    - without them it starts only under local settings, and then on 127.0.0.1 whatever HOST says;
    - it is read-only unless FLOWER_READ_ONLY=false.
    Flower reads its other options from FLOWER_* variables itself (FLOWER_PORT, FLOWER_URL_PREFIX, ...).
    """
    authenticated = bool(env.get("FLOWER_BASIC_AUTH") or env.get("FLOWER_AUTH"))
    if not authenticated and env.get("DJANGO_SETTINGS_MODULE", LOCAL_SETTINGS) != LOCAL_SETTINGS:
        return None
    address = env.get("HOST", "127.0.0.1") if authenticated else "127.0.0.1"
    argv = ["flower", f"--address={address}"]
    if "FLOWER_READ_ONLY" not in env:
        argv.append("--read_only=true")
    return argv


def main(argv: list[str]) -> int:
    os.environ.setdefault("DJANGO_SETTINGS_MODULE", "config.settings.local")
    command = argv[0] if argv else "serve"
    if command == "serve":
        serve_wsgi("config.wsgi:application")
    if command == "migrate":
        os.environ.setdefault("PGOPTIONS", MIGRATION_PGOPTIONS)
        import django
        from django.core.management import call_command

        django.setup()
        call_command("migrate", interactive=False)
        return 0
    if command in {"worker", "beat"}:  # pragma: no cover - long-running; exercised in the deploy self-test
        from config.celery import app

        if command == "worker":
            queues = os.environ.get("CELERY_QUEUES", "default")
            # Prefork processes default to the node's CPU count, not the container's limit: set it.
            concurrency = os.environ.get("CELERY_CONCURRENCY", "2")
            argv = ["worker", "--loglevel", "INFO", "--queues", queues, "--concurrency", concurrency]
            app.worker_main([*argv, "--without-mingle"])
        else:
            app.start(["beat", "--loglevel", "INFO", "--schedule", "/tmp/celerybeat-schedule"])  # noqa: S108
        return 0
    if command == "flower":
        flower = flower_argv(os.environ)
        if flower is None:
            logger.error("flower needs credentials outside local settings: set FLOWER_BASIC_AUTH=user:password")
            return 2
        from config.celery import app  # pragma: no cover - long-running; exercised in the self-test

        app.start(flower)  # pragma: no cover
        return 0  # pragma: no cover
    logger.error("unknown command %r (use: serve, migrate, worker, beat, flower)", command)
    return 2


if __name__ == "__main__":  # pragma: no cover - the process entry point; main() is tested
    sys.exit(main(sys.argv[1:]))
