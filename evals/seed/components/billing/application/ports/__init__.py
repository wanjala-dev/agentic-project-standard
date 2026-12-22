"""What billing needs from the outside world."""

from typing import Protocol

from components.billing.domain.invoice import Invoice


class InvoiceReader(Protocol):
    def load(self, invoice_id: str) -> Invoice | None: ...
