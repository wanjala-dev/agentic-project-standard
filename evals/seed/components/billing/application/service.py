"""Billing's front door: other modules and adapters call these functions."""

from components.billing.application import providers
from components.billing.application.queries import InvoiceView


def get_invoice(invoice_id: str) -> InvoiceView | None:
    invoice = providers.invoice_reader().load(invoice_id)
    if invoice is None:
        return None
    return InvoiceView(invoice.id, invoice.customer_id, invoice.amount_cents, invoice.currency)
