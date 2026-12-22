---
paths:
  - "**/*.rs"
  - "**/Cargo.toml"
---

# Rust Rules

Stack defaults: toolchain pinned in `rust-toolchain.toml`, edition 2024, a Cargo workspace with a
committed `Cargo.lock` (`--locked` in CI), clippy pedantic with `-D warnings`, rustfmt,
cargo-deny. Layout: `crates/app` (binary, composition root), one crate per bounded context
(`crates/<module>`), `crates/shared_kernel`, `crates/architecture` (architecture tests).

1. **Crates are module boundaries.** A module's public API is exactly what its `lib.rs` exports
   (the application layer's service, commands, queries and events). `domain`, `infrastructure` and
   `api` are `pub(crate)` (enforced by test). The compiler rejects reaching into private items, and
   Cargo rejects cycles between crates.
2. **Parse, don't validate; make wrong states fail to compile.** Untrusted input becomes typed
   values once, at the edge (serde + validating constructors / `TryFrom`). Use newtypes for IDs and
   constrained values (`struct InvoiceId(Uuid)`, `struct Email(String)` with a fallible
   constructor). When data must be resolved before use, model the stages as distinct types
   (`UnresolvedRequest → ResolvedRequest`), so using it early is a compile error.
3. **Each handler/use case takes one input struct** and nothing else: no reaching into ambient
   state.
4. **No `unsafe`** (`forbid` at the workspace level). An exception needs an ADR, a minimal
   `unsafe` block in its own module, a `// SAFETY:` comment, and tests (Miri where possible).
5. **No panics in production paths:** `unwrap`, `expect`, `panic!`, `todo!` and `unimplemented!`
   are lint errors outside tests. Propagate errors with `?`. Libraries and modules define error
   enums with `thiserror`. The binary may use `anyhow` for top-level context. Never discard a
   `Result` (`#[must_use]`).
6. **Async:** one runtime (tokio) chosen in the composition root. Never block inside async code
   (`spawn_blocking` for CPU or blocking IO). Every task is owned and cancellable (`JoinSet`,
   cancellation tokens). Hold no `Mutex` guard across `.await`.
7. **IO:** timeouts on every outbound call (`tokio::time::timeout` / client timeouts). Reads go
   through one batching client per data store, so independent reads within a request are coalesced
   rather than issued one by one. Bounded connection pools. Retries with backoff + jitter only for
   idempotent, retryable errors.
8. **Memory you can account for:** prefer owned, explicit data structures. Avoid copying large
   values per request (use `Arc`/`Cow` or copy-on-write structures where profiling shows copies).
   Profile before optimizing.
9. **Dependencies are decisions:** keep the tree small, check new crates for maintenance,
   license and `unsafe` usage, and let `cargo-deny` gate advisories, licenses and sources.
   Consider vendoring a critical, small dependency you need to read and measure.
10. **Tests:** unit tests in-module (`#[cfg(test)]`), integration tests in `tests/`. Use
    property-based tests (`proptest`) for parsers and invariants. Use fakes behind traits for ports.
11. **Logging/telemetry:** `tracing` with structured fields and spans per request (IDs, tenant,
    correlation ID). No PII or secrets.
