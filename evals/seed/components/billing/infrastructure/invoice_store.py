"""In-memory invoice storage (stands in for a database table owned by billing)."""

from components.billing.domain.invoice import Invoice

_INVOICES = {
    "INV-1": Invoice("INV-1", "u-1", 12500, "USD"),
    "INV-2": Invoice("INV-2", "u-2", 990, "EUR"),
    "INV-3": Invoice("INV-3", "u-missing", 100, "USD"),
}


class InMemoryInvoiceStore:
    def load(self, invoice_id: str) -> Invoice | None:
        return _INVOICES.get(invoice_id)
