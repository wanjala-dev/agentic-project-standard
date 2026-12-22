## What this is
A small invoicing backend in Python. Data is held in memory for now.

## Modules
- `identity` — customers (users) and their display names. Owns the user data.
- `billing` — invoices. Owns the invoice data.

## Invariants
- A module's data is read only through that module's `application.service` — `tests/architecture/`.
- No secret value is ever committed; configuration comes from environment variables — `scripts/security.sh`.
