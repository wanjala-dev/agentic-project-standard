"""Canonical Celery configuration (celery add-on RULES.md). Load with app.config_from_object.

Plain values only, with no Celery import, so architecture tests can read TASK_ROUTES safely.
"""

import os

broker_url = os.environ.get("CELERY_BROKER_URL", "redis://localhost:6379/0")
result_backend = os.environ.get("CELERY_RESULT_BACKEND") or None  # opt in; most tasks don't need results

# Rule 1: JSON only. Never pickle.
task_serializer = "json"
result_serializer = "json"
accept_content = ["json"]

# Rule 2: lossless delivery. Requires idempotent tasks (rule 5).
task_acks_late = True
worker_prefetch_multiplier = 1
task_reject_on_worker_lost = False  # True re-queues on worker crash: judgement call per workload

# Rule 8: defaults. Tasks may tighten these, always setting both.
task_soft_time_limit = 300
task_time_limit = 360

# Rule 12: must exceed the longest task runtime + any ETA/countdown.
_visibility_timeout = int(os.environ.get("CELERY_VISIBILITY_TIMEOUT", "3600"))
broker_transport_options = {"visibility_timeout": _visibility_timeout}
result_backend_transport_options = {"visibility_timeout": _visibility_timeout}

broker_connection_retry_on_startup = True
task_track_started = True
worker_send_task_events = True
task_send_sent_event = True

task_default_queue = "default"

# Rule 10: the routing SSOT. Every task name must match one of these (exact or `prefix.*`).
# Queues must match the -Q flags of your deployed workers.
TASK_ROUTES: dict[str, dict[str, str]] = {
    # "billing.*": {"queue": "default"},
    # "notifications.send_*": {"queue": "io_external"},
}
task_routes = TASK_ROUTES

# Rule 7: never put a "*" key here. Retry policy belongs on a base task class.
task_annotations: dict[str, dict[str, object]] = {}
