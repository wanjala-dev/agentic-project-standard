"""The Celery app. Configuration comes from components/shared_platform/celery_config.py (the celery
add-on's single source of truth), not from Django settings.

Task modules: modules live in components/, outside Django's app tree, so autodiscovery won't find
them. List each module's task file in TASK_MODULES. The worker imports them after Django is set up,
so a task module may import ORM models at module level.
"""

import logging.config
import os
from typing import Any

from celery import Celery, bootsteps
from celery.signals import setup_logging

os.environ.setdefault("DJANGO_SETTINGS_MODULE", "config.settings.local")

TASK_MODULES: list[str] = [
    # "components.billing.workers.tasks",   # queue entry points live in workers/ (architecture.md §3)
]

LIVENESS_FILE = "/tmp/celery-worker-alive"  # noqa: S108 - /tmp is the pod's emptyDir


class LivenessFile(bootsteps.StartStopStep):  # type: ignore[misc]
    """Touches LIVENESS_FILE every 10 s from the worker's own timer. The Kubernetes liveness probe checks
    its age, so a hung worker is restarted while a broker outage (not the worker's fault) is not."""

    requires = ("celery.worker.components:Timer",)

    def start(self, worker: object) -> None:  # pragma: no cover - runs inside a worker process
        def touch() -> None:
            with open(LIVENESS_FILE, "a"):
                os.utime(LIVENESS_FILE)

        touch()
        worker.timer.call_repeatedly(10.0, touch)  # type: ignore[attr-defined]


@setup_logging.connect  # type: ignore[untyped-decorator]  # celery ships no type hints
def json_logs(**_kwargs: Any) -> None:  # pragma: no cover - runs inside a worker process
    """Workers log JSON lines like the web process (Django's LOGGING), instead of Celery's own format."""
    from django.conf import settings

    logging.config.dictConfig(settings.LOGGING)


app = Celery("config")
app.config_from_object("components.shared_platform.celery_config")
app.conf.imports = TASK_MODULES
app.steps["worker"].add(LivenessFile)
