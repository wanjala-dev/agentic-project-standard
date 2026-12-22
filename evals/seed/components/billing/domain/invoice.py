"""The Invoice entity."""

from dataclasses import dataclass


@dataclass(frozen=True, slots=True)
class Invoice:
    id: str
    customer_id: str
    amount_cents: int
    currency: str
