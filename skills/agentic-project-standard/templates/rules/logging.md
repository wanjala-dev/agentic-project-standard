# Logging

1. Module-level logger; never `print()`.
2. Use `logger.exception()` in except blocks so the traceback is kept.
3. Every line carries context: entity IDs, tenant ID, correlation ID. Messages must be grep-able.
4. Never log PII, secrets, tokens or raw webhook/request bodies. Scrub sensitive params on auth
   and webhook endpoints.
5. Levels: DEBUG for dev detail, INFO for state changes, WARNING for recoverable, ERROR for failed
   operations.
6. Never catch `Exception` just to log and swallow it.
7. Background tasks log start/finish with task ID and the IDs they act on. Propagate the
   correlation ID from request to task.
