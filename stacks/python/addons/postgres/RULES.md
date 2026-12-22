---
paths:
  - "**/*.sql"
  - "**/migrations/**"
  - "**/infrastructure/**"
  - "**/repositories/**"
---

# PostgreSQL Rules (add-on)

Applies to any stack using Postgres. Driver for Python: `psycopg` 3.

## Connections
1. **Pool connections.** A new Postgres connection costs a process fork and tens of
   milliseconds. With many web processes × workers × threads the count explodes. Put **PgBouncer in
   transaction mode** (or the driver's pool for a single small service) in front, and size it so
   `pool_size × instances` stays well under `max_connections`.
2. Transaction-mode pooling means **no session state**: no session-level `SET`, advisory locks
   held across transactions, `LISTEN/NOTIFY` or server-side prepared statements unless your driver
   is configured for it.
3. Set **`statement_timeout`** (e.g. 30s for web, longer for workers) and **`lock_timeout`** per
   role or connection, and `idle_in_transaction_session_timeout` so a stuck transaction can't hold
   locks forever.

## Query patterns
4. **N+1 is the #1 performance bug.** Load what the caller will read in one or two queries (joins,
   `IN (...)` batches, prefetches). Inside one request, route reads through **one batching layer**
   (a DataLoader-style client) so independent lookups are coalesced instead of looping.
5. **Assert query counts in tests** for every list endpoint and hot path. A test that says "this
   page takes ≤ 4 queries" turns an N+1 regression into a red build.
6. **Paginate every list.** Use keyset pagination (`WHERE (created_at, id) < (…) ORDER BY … LIMIT n`)
   for large or infinite lists. `OFFSET` gets slower the deeper you go.
7. Don't `SELECT *` on wide tables in hot paths. Fetch the columns you render.
8. Don't do `exists()` then `filter()` then iterate (two round-trips). Fetch once and check emptiness.
9. Batch jobs **iterate in chunks** (server-side cursors / `iterator(chunk_size=…)`) and commit in
   batches. Never load a whole table into memory.

## Indexes
10. **An index must match the query:** equality columns first, then the range/sort column, in the
    order of `WHERE … ORDER BY`. Verify with `EXPLAIN (ANALYZE, BUFFERS)`, not by intuition.
11. Index every foreign key you filter or join on. Use partial indexes for hot subsets
    (`WHERE deleted_at IS NULL`).
12. On large tables, create and drop indexes **concurrently**, outside a transaction.
13. Unused indexes cost writes. Review `pg_stat_user_indexes` periodically.

## Integrity
14. **Constraints in the database:** `NOT NULL`, `UNIQUE`, `CHECK` and foreign keys. Application
    checks race; the database doesn't. Unique constraints are also your best idempotency key.
15. Money is `numeric` (or integer minor units) plus a currency column, never `float`.
16. Timestamps are `timestamptz`, stored in UTC.

## Telemetry (make the database legible)
17. Every query is **attributable**: it carries a name or tag (via ORM comment/tag tooling or a
    SQL comment) so slow-query logs and traces point at code. Track **rows scanned vs rows
    returned**: a big gap means a missing or wrong index.
18. Enable `pg_stat_statements` and log slow queries (`log_min_duration_statement`). Before
    concluding "the database is the bottleneck", check pool waits, N+1s and missing indexes.

## Migrations
19. Zero-downtime by default: **expand → migrate → contract** across deploys. Add columns as
    nullable or with a default, backfill in batches, then add constraints (`NOT VALID` +
    `VALIDATE CONSTRAINT` for big tables). Never rewrite a large table in a single deploy.
20. Every migration is reviewed for locks: what does it lock, for how long, on how many rows?
