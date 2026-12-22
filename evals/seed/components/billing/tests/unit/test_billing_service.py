from components.billing.application import service


def test_get_invoice_returns_a_view() -> None:
    view = service.get_invoice("INV-1")
    assert view is not None
    assert (view.amount_cents, view.currency) == (12500, "USD")


def test_get_invoice_unknown_is_none() -> None:
    assert service.get_invoice("nope") is None
