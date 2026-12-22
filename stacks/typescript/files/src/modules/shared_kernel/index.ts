/**
 * Shared kernel: value types, branded IDs and event contracts used by several modules.
 * Innermost ring: imports nothing from any module (enforced by tests/architecture).
 */
declare const brand: unique symbol;

/** A nominal type: `Brand<string, 'InvoiceId'>` can't be passed where a `CustomerId` is expected. */
export type Brand<T, Name extends string> = T & { readonly [brand]: Name };
