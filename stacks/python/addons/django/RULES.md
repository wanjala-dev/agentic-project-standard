---
paths:
  - "**/*.py"
---

# Django Rules (add-on)

Install: `uv add django djangorestframework` and `uv add --dev pytest-django django-stubs`.
Django is a **framework adapter**, not the architecture: models, views and serializers live at the
edges; business rules live in the module's domain/application layers (`architecture.md`).

## Project shape
1. **Settings split:** `settings/base.py` (everything shared, including delivery semantics like
   Celery acks), `local.py`, `test.py`, `production.py`. `test.py` pins fake credentials and a
   fast password hasher. Select with `DJANGO_SETTINGS_MODULE`; never branch on an env flag inside base.
2. **Custom user model from day one** (`AUTH_USER_MODEL`), even if it's empty. Swapping later is
   a painful migration. Always reference it via `get_user_model()` / `settings.AUTH_USER_MODEL`.
3. **ORM models live in infrastructure** (`infrastructure/persistence/<app>/models.py`). Domain
   and application code never import models (the architecture tests enforce this). Repositories
   map models ↔ entities.
4. **Views are thin driving adapters:** class-based DRF views that parse input into a command,
   call the module's application service, and map the result. No business logic, no ORM queries
   in views or serializers.
5. **Serializers are mappers** (`mappers/rest/`). A `SerializerMethodField` that runs a query is
   an N+1 waiting to happen. Precompute in the repository (`annotate`, `prefetch_related`).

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
