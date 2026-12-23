"""The Celery app. Configuration comes from components/shared_platform/celery_config.py (the celery
add-on's single source of truth), not from Django settings.

Task modules: modules live in components/, outside Django's app tree, so autodiscovery won't find
them. List each module's task file in TASK_MODULES. The worker imports them after Django is set up,
so a task module may import ORM models at module level.

A task queued while serving a request carries the request's ID, and its log lines carry it too, so a job
traces back to the request that queued it (docs/runbooks/runtime.md, "Requests").
"""

import logging.config
import os
from contextvars import Token
from typing import Any

from celery import Celery, bootsteps
from celery.signals import before_task_publish, setup_logging, task_postrun, task_prerun

from config import telemetry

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


@before_task_publish.connect  # type: ignore[untyped-decorator]
def carry_request_id(headers: dict[str, Any] | None = None, **_kwargs: Any) -> None:
    if headers is not None and (request_id := telemetry.current_request_id()):
        headers.setdefault("request_id", request_id)


_task_ids: dict[str, Token[str | None]] = {}


@task_prerun.connect  # type: ignore[untyped-decorator]
def adopt_request_id(task_id: str, task: Any, **_kwargs: Any) -> None:
    """The task runs under the ID it was queued with; a task queued outside a request gets its own."""
    incoming = getattr(task.request, "request_id", None)
    _task_ids[task_id] = telemetry.bind_request_id(telemetry.accept_request_id(incoming))


@task_postrun.connect  # type: ignore[untyped-decorator]
def release_request_id(task_id: str, **_kwargs: Any) -> None:
    if (token := _task_ids.pop(task_id, None)) is not None:
        telemetry.release_request_id(token)


app = Celery("config")
app.config_from_object("components.shared_platform.celery_config")
app.conf.imports = TASK_MODULES
app.steps["worker"].add(LivenessFile)
