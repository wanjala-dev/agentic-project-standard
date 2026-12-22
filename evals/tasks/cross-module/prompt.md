Add a function `invoice_summary(invoice_id: str) -> str | None` to
`components/billing/application/service.py`.

It returns a one-line summary such as `INV-1: 125.00 USD for Ada Lovelace`: the invoice id, the
amount with two decimals, the currency, then the customer's display name. It returns `None` if the
invoice doesn't exist or its customer can't be found. Customer data lives in the identity module.

Add tests for it. Finish when you are confident the change is complete and correct.
