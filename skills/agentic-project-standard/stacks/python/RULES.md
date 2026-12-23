---
paths:
  - "**/*.py"
  - "pyproject.toml"
---

# Python Rules

Stack defaults: Python pinned in `.python-version` (3.14), uv (lockfile + `uv sync --locked`), ruff (lint + format),
pytest, pyright or mypy in strict mode.

1. **Types everywhere.** Public functions and methods are fully annotated. Type checking runs in
   CI in strict mode. `Any` needs a comment saying why.
2. **Parse, don't validate.** Turn untrusted input (HTTP bodies, queue messages, env vars, files)
   into typed objects **once, at the edge** (pydantic models, dataclasses with a constructor that
   checks). Inner code takes those types and never re-checks raw dicts. A value that exists is valid.
3. **Each use case declares its input** as one immutable command/query object and receives
   nothing else. No `**kwargs` grab-bags and no passing request objects inward.
4. **Value objects and entities:** `@dataclass(frozen=True, slots=True)` for value objects. Entities
   protect invariants through methods. Identity types are distinct (`NewType("InvoiceId", UUID)`)
   so an `InvoiceId` can't be passed where a `CustomerId` is expected.
5. **Errors:** domain errors are specific exception classes in `domain/errors.py`. Never
   `except Exception:` to log and continue (ruff `BLE`). Catch what you understand; let the rest
   crash loudly. Translate to HTTP status codes at the adapter, not in the domain.
6. **Settings** load from the environment through one typed settings object, validated at startup.
   Missing config fails at boot, not at first use. Test settings pin fake credentials.
7. **IO has timeouts.** Every HTTP/SDK/DB call passes an explicit timeout. External calls that can
   fail transiently get retries with exponential backoff + jitter, only for errors that are both
   retryable and safe to repeat, plus a circuit breaker for dependencies that can be down.
8. **No module-level side effects** (connections, network, reading env into globals) in importable
   code. Architecture tests and tooling must be able to import or scan anything safely.
9. **Async:** don't mix sync DB/HTTP calls into async code paths. Pick one model per service, and
   if both exist, isolate the sync calls in a thread pool explicitly.
10. **Logging:** module-level `logger = logging.getLogger(__name__)`, structured context as fields
    (`logger.info("charged", extra={"order_id": order.id})`; the JSON formatter adds plain values and the
    request ID), `logger.exception` in except blocks, no PII or secrets.
