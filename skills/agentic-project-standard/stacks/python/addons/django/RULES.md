---
paths:
  - "**/*.py"
---

# Django Rules (add-on)

Scaffold with `--framework django`: a runnable service with everything below already wired (settings
per environment, a custom user model, DRF + OpenAPI, Celery + Valkey, Postgres, gunicorn, health checks).
Django is a **framework adapter**, not the architecture: models, views and serializers live at the
edges; business rules live in the module's domain/application layers (`architecture.md`).

## Project shape
1. **Settings per environment** in `config/settings/`: `base.py` (everything shared, read from the
   environment), `local.py`, `test.py`, `dev.py`, `prod.py`. Each environment imports base and changes
   only what differs; select with `DJANGO_SETTINGS_MODULE`; never branch on an env flag inside base.
   `prod.py` refuses to start without its required settings. `test.py` pins fake credentials and a
   fast password hasher, and runs on real Postgres. Celery's delivery semantics live in
   `components/shared_platform/celery_config.py` (celery RULES.md), not in Django settings.
2. **Custom user model from day one** (`AUTH_USER_MODEL`), even if it's empty. Swapping later is
   a painful migration. Always reference it via `get_user_model()` / `settings.AUTH_USER_MODEL`.
3. **ORM models live in one place, outside the modules** (architecture.md §3): one Django app per
   module at `infrastructure/persistence/<module>/` (`models.py`, `migrations/`, label `<module>`).
   Every folder there with an `apps.py` is installed automatically. Only the module's own
   `components/<module>/infrastructure/` imports its models, and its repositories
   (`infrastructure/repositories/`) map rows ↔ domain entities. Domain, application and api code never
   import models; another module's models are referenced by string (`"<module>.<Model>"`), never
   imported. `test_persistence_boundaries.py` enforces all of this. New module with tables:
   `scripts/new-module.sh <name> --domain --persistence`.
4. **Views are thin driving adapters:** class-based DRF views that parse input into a command,
   call the module's application service, and map the result. No business logic, no ORM queries
   in views or serializers. `test_driving_adapters_are_thin.py` checks what `api/`, `cli/`,
   `workers/` and `mappers/` import: from their own module only `application` (service, commands,
   queries, events), and neither `django.db`, the models nor a network client. An error a view
   maps to a status code is re-exported by `application.service`.
5. **Serializers are mappers** (`mappers/rest/`). A `SerializerMethodField` that runs a query is
   an N+1 waiting to happen. Precompute in the repository (`annotate`, `prefetch_related`).

## Runtime
- **Health checks answer before any other middleware** (`config/health.py`): probes arrive with the pod
  IP as Host and over plain HTTP, which ALLOWED_HOSTS and SECURE_SSL_REDIRECT would otherwise reject.
  `/readyz` checks the database; `/healthz` checks nothing.
- **One image, five commands:** `python -m config.main [serve|migrate|worker|beat|flower]`. gunicorn
  serves; migrations run as their own step; beat runs as exactly one replica.
- **Flower** (the Celery monitoring UI) ships with the app: `python -m config.main flower`, on
  `FLOWER_PORT` (5555). It shows task arguments and results, so it never starts open to a network: with
  `FLOWER_BASIC_AUTH=user:password` it listens on `HOST`; without credentials it starts only under local
  settings, on 127.0.0.1. It is read-only (no revoke, no worker shutdown) unless `FLOWER_READ_ONLY=false`.
  `/healthcheck` and `/metrics` answer without credentials: keep the port off the internet (a
  NetworkPolicy, or an authenticating proxy in front).
- **Celery task modules** live in the module's `workers/` (architecture.md §3) and are listed in `config/celery.py:TASK_MODULES` (autodiscovery
  only finds Django apps). Worker concurrency comes from `CELERY_CONCURRENCY`, never the node's CPU count.
- **Dependencies:** edit with `uv add`; `uv.lock` is the source of truth. `requirements/*.txt` are
  generated from it (`scripts/requirements.sh`) and the gate fails if they drift.
- **Valkey** (Redis-compatible, BSD) is the cache and broker; any Redis-compatible service works.
- **Files** go through Django's storage API: local disk by default, S3 when `AWS_STORAGE_BUCKET_NAME`
  is set. Never write to the container's filesystem outside `/tmp`.
- **Search:** Postgres full-text search (`SearchVector`, `SearchQuery`, a GIN index on a stored
  `SearchVectorField`) before reaching for a search service.

## Data access
6. **Repositories own query efficiency:** `select_related` / `prefetch_related` for everything
   their callers read; `annotate` instead of per-row counts; pagination on every list endpoint.
7. **Soft delete through managers:** a default manager that hides deleted rows (`objects`) and an
   explicit `all_objects`. Never sprinkle `.filter(is_deleted=False)`.
8. **Transactions are explicit:** `transaction.atomic()` around a use case's writes. Side effects
   (tasks, emails, events) dispatch with `transaction.on_commit(...)` or through the outbox.
9. **No raw SQL in application code.** If it's needed (performance, Postgres features), it
   lives in a repository, uses parameters (never string formatting), and has a test.
10. **Signals are for framework integration only** (cache invalidation, search index), never
    business rules. Business reactions use domain events.

## Migrations: zero-downtime by default
11. `makemigrations --check --dry-run` runs in CI: a model change without a migration fails the build.
12. **Never edit a migration that has run anywhere shared.** Add a new one.
13. **Expand / contract** for anything a running old version would break: add the new column
    (nullable or with a DB default) → deploy code that writes both → backfill in batches → switch
    reads → stop writing the old one → drop it in a later deploy. Renames are add + backfill + drop.
14. **Indexes on big tables:** `AddIndexConcurrently` / `RemoveIndexConcurrently` in a migration
    with `atomic = False` (enforced by `test_migrations_are_safe.py`).
15. **Data migrations** are separate from schema migrations, batched, and reversible
    (`RunPython(forward, reverse)`; `RunPython.noop` when there's truly nothing to undo). Same for
    `RunSQL` (`reverse_sql`). Enforced by the same test.
16. Set `lock_timeout` / `statement_timeout` for migrations on Postgres so a blocked `ALTER` fails
    fast instead of queueing every query behind it. Consider a migration linter
    (`django-migration-linter`, `django-pg-zero-downtime-migrations`) once tables are large.

## Security
17. `DEBUG=False` everywhere but local. `SECURE_*` headers, HSTS, secure + HttpOnly cookies,
    `ALLOWED_HOSTS` explicit. `@sensitive_post_parameters` on auth and webhook views.
18. Permission checks live in the use case (capability), with DRF permission classes as a
    first line, not the only line.

## Testing
19. pytest + pytest-django. Unit tests use fakes behind ports and never `django_db`. Integration
    tests use the real DB. Assert **query counts** on list endpoints
    (`django_assert_num_queries` / `django_assert_max_num_queries`) so N+1 regressions fail CI.
