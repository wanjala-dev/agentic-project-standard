"""Process entry point (docs/runbooks/runtime.md):

python -m config.main            serve under gunicorn on HOST:PORT
python -m config.main migrate    apply migrations, then exit (its own step or Job, never at startup)
python -m config.main worker     run a Celery worker (queue: CELERY_QUEUES, default "default")
python -m config.main beat       run Celery beat (exactly one replica, ever)
"""

import logging
import os
import sys

from config.serve import serve_wsgi

logger = logging.getLogger("config.main")

# Postgres: a migration waiting on a lock blocks every query queued behind it. Fail fast instead
# (django RULES.md §16). libpq reads PGOPTIONS; set it in the environment to override.
MIGRATION_PGOPTIONS = "-c lock_timeout=10s -c statement_timeout=15min"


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
    logger.error("unknown command %r (use: serve, migrate, worker, beat)", command)
    return 2


if __name__ == "__main__":  # pragma: no cover - the process entry point; main() is tested
    sys.exit(main(sys.argv[1:]))
