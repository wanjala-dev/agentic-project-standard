"""Composition root: wires adapters to ports."""

from components.billing.application.ports import InvoiceReader
from components.billing.infrastructure.invoice_store import InMemoryInvoiceStore


def invoice_reader() -> InvoiceReader:
    return InMemoryInvoiceStore()
