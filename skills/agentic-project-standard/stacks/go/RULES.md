---
paths:
  - "**/*.go"
  - "go.mod"
---

# Go Rules

Stack defaults: Go (current stable, pinned in `go.mod`), modules with a committed `go.sum`,
golangci-lint v2 (pinned), `go test -race`. Layout: `cmd/<binary>/main.go` (composition root),
`internal/modules/<module>/` (bounded contexts), `internal/sharedkernel/`.
Everything lives under `internal/`, so nothing is importable from outside by accident.

1. **A module's root package is its public API** (`internal/modules/billing`: service, commands,
   queries, events). Its `domain`, `application`, `infrastructure` and `api` subpackages are
   private by rule (architecture tests). The compiler already forbids package import cycles. The
   tests also forbid cycles between *modules*.
2. **Interfaces are defined by the consumer** (the application layer's ports), kept small, and
   implemented by infrastructure. Don't export an interface next to its only implementation.
3. **Parse, don't validate.** Decode untrusted input into typed structs at the edge
   (handler/consumer), validate once, and pass the typed value inward. Each handler declares one
   input struct. Use distinct types for IDs (`type InvoiceID string`) so they can't be swapped.
4. **Errors are values with context:** wrap with `fmt.Errorf("charging invoice %s: %w", id, err)`.
   Compare with `errors.Is` / `errors.As`, never by string. Define sentinel or typed errors for
   conditions callers handle. Never ignore an error (`_ = f()` needs a comment). `panic` is only
   for programmer bugs at startup, never for control flow in request paths.
5. **`context.Context` is the first parameter** of anything that does IO or may block. Respect
   cancellation. Never store a context in a struct.
6. **Timeouts everywhere:** `http.Client{Timeout: …}` (never the default client in production
   code), `context.WithTimeout` around DB calls, and server read/write/idle timeouts.
7. **Concurrency:** every goroutine has an owner and a way to stop (context or errgroup). No
   fire-and-forget goroutines in request paths. Protect shared state with channels or mutexes, and
   run tests with `-race` in CI.
8. **No package-level mutable state** and no `init()` side effects (connections, env reads).
   Configuration is parsed into a struct in `main` and passed down.
9. **Logging:** `log/slog` with structured attributes (IDs, tenant). Log with the request's context
   (`logger.InfoContext(r.Context(), ...)`) so the line carries `request_id`, and pass `ctx` down to
   whatever logs. No PII or secrets.
10. **Tests:** table-driven, `t.Parallel()` where safe, fakes for ports. Integration tests behind a
    build tag (`//go:build integration`) or `testing.Short()` checks.
11. **Dependencies:** prefer the standard library. Every added module is a reviewed decision.
    `go mod tidy -diff` runs in CI.
