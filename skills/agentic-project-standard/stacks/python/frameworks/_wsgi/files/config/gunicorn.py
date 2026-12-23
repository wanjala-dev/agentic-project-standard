"""gunicorn settings, loaded with ``-c python:config.gunicorn`` (docs/runbooks/runtime.md).

HOST/PORT as everywhere else; WEB_CONCURRENCY workers x GUNICORN_THREADS threads. On SIGTERM gunicorn
stops accepting, lets in-flight requests finish for up to ``graceful_timeout`` seconds, then exits 0.
"""

import os

from config.logs import logging_config

bind = f"{os.environ.get('HOST', '127.0.0.1')}:{os.environ.get('PORT', '8080')}"
workers = int(os.environ.get("WEB_CONCURRENCY", "2"))
worker_class = "gthread"
threads = int(os.environ.get("GUNICORN_THREADS", "4"))
timeout = 30
graceful_timeout = 20  # keep below the pod's terminationGracePeriodSeconds (30)
keepalive = 5
# Worker heartbeats go to tmpfs, so a read-only root filesystem works and a slow disk can't stall them.
worker_tmp_dir = "/dev/shm" if os.path.isdir("/dev/shm") else None  # noqa: S108 - tmpfs, as gunicorn recommends
accesslog = "-"
access_log_format = '{"method": "%(m)s", "path": "%(U)s", "status": %(s)s, "duration_ms": %(M)s}'
logconfig_dict = logging_config(os.environ.get("LOG_LEVEL", "INFO"))
