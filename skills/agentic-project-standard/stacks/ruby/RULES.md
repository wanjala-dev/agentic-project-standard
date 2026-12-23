---
paths:
  - "**/*.rb"
  - "Gemfile"
  - "Gemfile.lock"
  - "config/**"
  - "db/**"
---

# Ruby and Rails Rules

Stack defaults: Ruby (pinned in `.ruby-version` and the Dockerfile), Rails, Bundler with a committed
`Gemfile.lock`, RuboCop with the Rails, Minitest and Performance plugins, Minitest + SimpleCov, Postgres.
Layout: `app/modules/<module>/` (bounded contexts, laid out per architecture.md §3) with a public file
`app/modules/<module>.rb`; `app/modules/shared_kernel.rb`; module tests in `test/modules/<module>/`.

1. **A module's public API is `app/modules/<module>.rb`.** Everything under `app/modules/<module>/` is
   private to it. Ruby has no imports, so the architecture tests resolve every constant a file names
   (lexically, the way Ruby does) and fail on a reference into another module's internals, a domain
   that names Active Record or Rails, an application layer that names its own infrastructure, or a cycle.
2. **Zeitwerk naming is the layout:** `app/modules/notes/domain/model/note.rb` defines
   `Notes::Domain::Model::Note`, and nothing else. The gate runs `zeitwerk:check`, because production
   eager-loads and a misnamed file fails only there.
3. **Active Record stays in infrastructure.** A record class (`NoteRecord < ApplicationRecord`) lives in
   the module's `infrastructure/repositories/`, beside the repository that uses it. The repository maps
   records to domain values (`Data.define`), so callbacks, lazy loading and `save` never leak inward.
   No business rules in callbacks or validations; the domain holds them and the database enforces
   them again with constraints (`add_check_constraint`, `null: false`, foreign keys, unique indexes).
4. **Controllers are adapters:** parse params, call the module's use case, map the result with a mapper
   (`mappers/`). No queries, no business rules. Use `params.expect` / `require.permit` for input.
   **The API contract is `config/openapi.json`** (OpenAPI 3), and it changes first, in the same change as
   the code. committee checks every request against it before a controller runs (an unlisted path is a
   404, a body it doesn't allow a 400) and, in the test environment, every response, raising on a
   mismatch (`config/initializers/openapi.rb`). `test/integration/api_docs_test.rb` fails on a route the
   contract doesn't list or an operation with no route. The app serves it at `/api/schema` and Swagger UI
   at `/api/docs` (`ApiDocsController`), with Swagger UI's files fetched pinned and verified by
   `scripts/swagger_ui.rb` into `vendor/swagger-ui/` (gitignored; `scripts/check.sh install` and the image
   build fetch it). No CDN.
5. **Migrations are reviewed like code:** reversible (`change`, or `up` + `down`), never edited once
   they have run anywhere shared, and safe under load (add indexes `algorithm: :concurrently` with
   `disable_ddl_transaction!`; add a column, backfill, then constrain). `db/schema.rb` is committed and
   the gate checks it matches the migrations. Migrations run in the migrate Job, never at web boot.
6. **Configuration comes from the environment** (`ENV.fetch` in `config/`, failing at boot when a
   required value is missing). No secrets in `config/credentials.yml.enc` or in any file in the repo.
7. **IO has timeouts:** `connect_timeout` and `statement_timeout` on Postgres (config/database.yml),
   `open_timeout`/`read_timeout` on every HTTP client. Retries only for idempotent operations, with
   backoff and jitter.
8. **Background jobs** (Active Job) live in the module's `workers/`, take IDs not records, are
   idempotent, and call the module's use cases.
9. **Logging:** `Rails.logger` with request IDs (log tags); `filter_parameters` covers every secret and
   personal field. No `puts`/`p` in app code.
10. **Tests:** Minitest. `unit/` tests use cases with fakes for the ports (no database);
    `integration/` tests repositories and endpoints against Postgres. The coverage floor is in
    `test/test_helper.rb`.
11. **Dependencies:** every gem is a reviewed decision; `Gemfile` uses `~>` ranges, `Gemfile.lock` pins.
    osv-scanner checks the lockfile in the gate. **Brakeman is not used**: its license requires a paid
    license for commercial use (see TOOLS.md). RuboCop's `Security` cops are on, and reviews cover the
    rest (mass assignment, SQL built from strings, `html_safe`, `send` with user input).
