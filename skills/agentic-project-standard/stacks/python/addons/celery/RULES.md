---
paths:
  - "**/*.py"
---

# Celery Rules (add-on)

Install: `uv add celery redis` (or your broker's client). The canonical config is
`components/shared_platform/celery_config.py`; import it into your Celery app with
`app.config_from_object(...)`. Architecture tests enforce the rules marked ✓.

Tasks are **driving adapters**: a task parses its arguments, calls a use case, and returns.
Business logic never lives in the task body, and a task module imports only its module's
`application` API, never the ORM or a network client (✓ `test_driving_adapters_are_thin.py`).

## The four that bite hardest
1. **Pass IDs, never objects.** Task arguments are primitives (str/int/UUID strings). Re-fetch state
   inside the task. A serialized model is stale by the time it runs, and pickle is an RCE hole.
   JSON serializer only (configured).
2. **Lossless delivery: `task_acks_late=True` + `worker_prefetch_multiplier=1`, in BASE config.**
   The default acks at pickup, so a deploy, OOM-kill or eviction silently drops in-flight tasks.
   Late ack means a crash **re-runs** the task, which makes rule 5 (idempotency) a prerequisite.
   Keep it in base so dev and CI run the same delivery semantics as production.
3. **Dispatch after commit.** Inside a transaction, `task.delay(id)` can run before the row is
   visible, and the worker finds nothing. Use `transaction.on_commit(lambda: task.delay(id))`, or
   the transactional outbox.
4. **✓ Names are explicit, namespaced and permanent:** `name="<module>.<verb>_<noun>"`, where
   `<module>` is the owning bounded context. The name is a wire contract with routes, beat,
   `send_task()` and dashboards. A message naming an unregistered task is **discarded**, and Redis
   has no dead-letter queue. Renaming a shipped task needs an alias kept across deploys.

## Correctness
5. **Idempotency.** Assume every task runs more than once. In order of preference: a DB unique
   constraint; an atomic claim (`UPDATE … SET status='processing' WHERE id=… AND status='pending'`,
   then act only if one row changed); `update_or_create` for projections. A read-then-act check is
   only safe when the race window is negligible.
6. **Retries: only what is both safe (idempotent) and retryable** (timeouts, connection errors,
   429/503). Never `autoretry_for=(Exception,)`: a `TypeError` must fail loudly, not burn five
   retries. Use exponential backoff **with jitter** and a `retry_backoff_max`. Watch for retry
   amplification across layers (SDK retries × task retries × caller retries).
7. **Retry policy lives on a base task class**, not copied onto every decorator. ✓ Never a blanket
   `"*"` in `task_annotations`: it applies last and silently overrides your decorators.
8. **✓ Time limits on every task:** `soft_time_limit` (raises inside the task so it can clean up)
   **and** `time_limit` (hard kill), set together. Every HTTP/SDK call inside a task has its own
   timeout. A hung call holds a worker slot forever.
9. **Circuit breakers** for dependencies that go down: stop calling, fail fast, probe to recover.

## Routing and operations
10. **✓ One routing SSOT:** `TASK_ROUTES` in `celery_config.py`. Every task name must match a route.
    Celery never validates queue names: a typo routes to a queue no worker consumes, forever.
11. **One queue per resource / trust profile** (e.g. `default`, `io_external`, `cpu_heavy`,
    `ai`). Not per priority (Redis emulates priority badly) and not per tenant (that turns a new
    tenant into an infrastructure change).
12. **Redis broker caveats:** `visibility_timeout` must exceed your longest task + ETA/countdown,
    or tasks get redelivered mid-run. Set it on both broker and result-backend transport options.
    There is no dead-letter queue, so log and alert on failures.
13. **Pool choice changes safety:** `prefork` gives process isolation and working
    `soft_time_limit`. `threads`/`gevent` silently disable soft time limits and share memory.
    Don't switch pools as a "performance tweak".
14. **Beat schedules live in one module**, keyed by task name, and reference only registered names.
15. **Context crosses the queue hop explicitly:** pass correlation/tenant IDs as task arguments
    (or headers via a base class) and bind them into logging at task start.
16. **Monitoring:** alert on queue depth/age, task failure rate and retry rate per task name.
    Log task start/finish with task ID and the entity IDs it acts on.
17. Anything slower than ~100ms in a request path goes to a task. The request returns 202 + an
    ID the client can poll, or a later event.
