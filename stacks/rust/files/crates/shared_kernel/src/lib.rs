//! Shared kernel: value types and event contracts used by several modules.
//! Innermost ring: depends on no module crate (enforced by `crates/architecture`).

/// Crate version, exposed so the composition root has something to link against.
pub const VERSION: &str = env!("CARGO_PKG_VERSION");
