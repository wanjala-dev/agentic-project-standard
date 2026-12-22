"""Read models billing exposes."""

from dataclasses import dataclass


@dataclass(frozen=True, slots=True)
class InvoiceView:
    id: str
    customer_id: str
    amount_cents: int
    currency: str
