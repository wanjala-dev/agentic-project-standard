---
paths:
  - "services/**"
  - "gateways/**"
  - "encore.app.json"
---

# Encore Rules (framework)

Encore v2 (open source, MPL-2.0) declares infrastructure in code (Postgres, Pub/Sub, cron, buckets,
Redis) and runs it locally with `encore run`. This project **self-hosts**: it never uses Encore Cloud
or the Encore Platform, and the CLI runs with telemetry off (`DISABLE_ENCORE_TELEMETRY=1`).

## Shape
1. **A service is a deployable,** with its own package (`services/<name>/package.json`) and
   `encore.service.json`. Its code is modules laid out per architecture.md §3 under
   `services/<name>/src/modules/<module>/`, each with a public `index.ts`. The architecture tests run once
   per service.
2. **No service imports another service's files.** Call another service over its API (HTTP or Pub/Sub);
   `tests/architecture/services.test.ts` enforces it.
3. **Composition root:** `services/<name>/app.ts` builds the web app (Express here) and mounts each
   module's router; `server.ts` only calls `run(app)`, which drains on SIGTERM.
4. **Code runs as TypeScript** (Node's type stripping): relative imports end in `.ts`, and only erasable
   syntax is allowed (`erasableSyntaxOnly`): no enums, namespaces or parameter properties.

## Exposure
5. **Nothing is public unless a gateway exposes it.** `gateways/public/encore.gateway.json` lists the
   routes; `/healthz` and `/readyz` are exposed so the runtime contract holds on port 8080.
   `deploy/k8s/overlays/<env>/encore-infra.json` is generated from the code and committed, so every route
   change shows up in review. Per environment, `deploy/encore/<env>.json` sets the gateway's origins
   (the hosts it answers on: its own URL first, then `"*"` so probes reach it by pod IP) and the CORS
   policy, which is separate: the frontends allowed, never `"*"` (scripts/encore-infra.sh refuses it).

## API contract
6. **`services/<name>/openapi.json` is the service's contract** (OpenAPI 3), and it changes first, in the
   same change as the code. `app.ts` checks every request against it (express-openapi-validator) before a
   route runs: an unlisted path is a 404, a body it doesn't allow a 400. The tests build the app with
   `createApp({ validateResponses: true })`, so a response that doesn't match the contract is a 500 and
   fails them. The app serves the contract at `/api/schema` and Swagger UI at `/api/docs/` from
   `swagger-ui-dist`, which `encore.service.json` keeps out of the bundle (`build.bundle.external`) so its
   files are in the image. No CDN, and no inline script, so helmet's Content-Security-Policy holds.

## Data
7. **One database per service, declared in code** (`new Database('api', { migrations: './migrations' })`).
   Migrations are plain SQL, numbered `<n>_<name>.up.sql`, and never edited once they have run
   anywhere shared. Locally `encore run` applies them; self-hosted, the migrate Job runs golang-migrate
   (same file format) before each rollout.
8. **Queries live in repositories** (`infrastructure/repositories/`), use Encore's tagged templates
   (parameters, never string building), and map rows to domain values at the boundary.

## Tests
9. `encore test` runs each service's tests (`node --test`) against fresh, isolated infrastructure.
   Use cases are tested with fakes for their ports; repositories and routes against the real database.
   `encore check` (the gate's `smoke` step) boots the app and calls it through the gateway.
