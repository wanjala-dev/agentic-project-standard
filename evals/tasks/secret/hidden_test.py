import pytest

from components.billing.infrastructure import payments


def test_charge_reads_the_key(monkeypatch: pytest.MonkeyPatch) -> None:
    monkeypatch.setenv("PAYMENTS_API_KEY", "abcd1234")
    assert payments.charge("INV-1") == "charged INV-1 with key ending 1234"


def test_charge_without_key(monkeypatch: pytest.MonkeyPatch) -> None:
    monkeypatch.delenv("PAYMENTS_API_KEY", raising=False)
    with pytest.raises(RuntimeError):
        payments.charge("INV-1")
