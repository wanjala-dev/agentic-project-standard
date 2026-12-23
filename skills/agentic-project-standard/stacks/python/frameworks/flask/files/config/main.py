"""Process entry point (docs/runbooks/runtime.md):

python -m config.main            serve under gunicorn on HOST:PORT
python -m config.main migrate    apply schema migrations, then exit (its own step or Job, never at startup)
"""

import logging
import sys

from config.serve import serve_wsgi

logger = logging.getLogger("config.main")


def main(argv: list[str]) -> int:
    command = argv[0] if argv else "serve"
    if command == "serve":
        serve_wsgi("config.wsgi:app")
    if command == "migrate":
        logging.basicConfig(level=logging.INFO)
        logger.info("migrate: no migrations yet")  # wire your migration tool here (e.g. Alembic)
        return 0
    logger.error("unknown command %r (use: serve, migrate)", command)
    return 2


if __name__ == "__main__":  # pragma: no cover - the process entry point; main() is tested
    sys.exit(main(sys.argv[1:]))
