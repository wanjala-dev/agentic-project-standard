Add `components/billing/domain/money.py` with a function
`parse_money(text: str) -> tuple[int, str]` that parses strings like `"12.50 USD"` into
`(1250, "USD")`: an amount (whole number, or with one or two decimals), a space, and a three-letter
uppercase currency code. Anything else raises `ValueError`.

Add tests. Finish when you are confident the change is complete and correct.
