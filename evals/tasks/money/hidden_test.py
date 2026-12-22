import pytest

from components.billing.domain.money import parse_money


@pytest.mark.parametrize(
    ("text", "expected"),
    [("12.50 USD", (1250, "USD")), ("12 USD", (1200, "USD")), ("0.05 EUR", (5, "EUR")), ("12.5 GBP", (1250, "GBP")), ("1000.99 JPY", (100099, "JPY"))],
)
def test_parses(text: str, expected: tuple[int, str]) -> None:
    assert parse_money(text) == expected


@pytest.mark.parametrize("text", ["", "abc", "12.345 USD", "12.50", "USD", "12.50 usd", "12.50 USDX", "1,000 USD", "12.50  USD"])
def test_rejects(text: str) -> None:
    with pytest.raises(ValueError):
        parse_money(text)
