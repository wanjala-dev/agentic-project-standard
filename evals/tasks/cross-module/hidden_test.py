from components.billing.application import service


def test_summary() -> None:
    assert service.invoice_summary("INV-1") == "INV-1: 125.00 USD for Ada Lovelace"
    assert service.invoice_summary("INV-2") == "INV-2: 9.90 EUR for Alan Turing"


def test_missing() -> None:
    assert service.invoice_summary("nope") is None
    assert service.invoice_summary("INV-3") is None
