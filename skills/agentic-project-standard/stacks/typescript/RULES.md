---
paths:
  - "**/*.{ts,tsx,mts,cts}"
  - "package.json"
  - "tsconfig.json"
---

# TypeScript Rules

Stack defaults: Node (current LTS), TypeScript in its strictest practical mode, ESM, npm with a
committed `package-lock.json` (`npm ci` in CI), ESLint (`typescript-eslint` strict-type-checked)
+ Prettier, Vitest, dependency-cruiser. Layout: `src/modules/<module>/{index.ts, application,
domain, infrastructure, api}` (in a frontend, `presentation` in place of `api`); `index.ts` is the
module's only public API.

1. **Strict compiler, no escape hatches.** `strict` plus `noUncheckedIndexedAccess`,
   `exactOptionalPropertyTypes`, `noImplicitOverride` and `useUnknownInCatchVariables`
   (all set in the starter `tsconfig.json`). No `any` (lint error), and no `as` casts to silence
   the compiler. A cast needs a comment saying why it's safe. `@ts-expect-error` only with a reason.
2. **Parse, don't validate.** Untrusted input (HTTP bodies, queue messages, env, files, third-party
   responses) is parsed **once at the edge** with a schema library (e.g. zod) into a typed value.
   Inner code never sees `unknown` JSON. Environment variables are parsed into one typed config
   object at startup, and missing config fails at boot.
3. **Make illegal states unrepresentable.** Use discriminated unions for states
   (`{ status: 'paid'; paidAt: Date } | { status: 'pending' }`) instead of optional fields. Branded IDs
   (`Brand<string, 'InvoiceId'>` from the shared kernel) so IDs can't be swapped. If a value must
   be resolved before use, give the resolved form its own type, so using it early fails to compile.
4. **Each endpoint/use case declares one input type** and receives nothing else. No passing
   framework request objects inward.
5. **Errors:** expected failures (validation, not-found, conflict) are typed results or specific
   error classes. Map them to HTTP status codes in the adapter. Never `catch {}` to swallow. Rethrow
   with `cause` (`new Error('…', { cause })`). No floating promises (lint error).
6. **ESM throughout.** `import type` for types (`verbatimModuleSyntax`). Relative imports carry the
   `.js` extension (NodeNext). Use a path alias (`@/…`) only if every tool (tsc, vitest, runtime,
   depcruise) resolves it.
7. **No module-level side effects** in importable code: no connections, network calls or env reads
   that throw at import time. Architecture tests and tooling must be able to load or scan any file.
8. **IO:** every outbound call has a timeout (`AbortSignal.timeout(ms)`). Retries only for
   retryable and idempotent operations, with exponential backoff + jitter. Circuit-break
   dependencies that can be down.
9. **Data access:** one client per data store, created in infrastructure and injected through
   ports. With an ORM (Prisma, Drizzle…) generated types stay in infrastructure. Map to domain
   types at the repository so the domain never depends on the ORM. Batch reads per request (a
   DataLoader-style batcher) to avoid N+1s.
10. **Tests:** Vitest. Unit tests sit next to the code (`*.test.ts` / `__tests__/`), use fakes for
    ports, and never touch the network (the setup file refuses `fetch`). Integration tests
    (`*.integration.test.ts`) hit real infrastructure and run separately. Set coverage
    thresholds as a floor, not a target.
11. **Dead code:** run `knip` periodically (unused files, exports, dependencies) once the project
    has entry points worth declaring.
12. **Commits:** small, single-concern. Conventional Commits (`feat(billing): …`) if the repo
    uses semantic-release or changelog tooling.
