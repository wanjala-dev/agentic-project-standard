"""Proof that the suite cannot reach live paid services (see tests/conftest.py)."""

import os
import socket

import pytest

from tests.conftest import LIVE_CREDENTIAL_PREFIXES


def test_no_live_credentials_in_environment():
    leaked = [k for k in os.environ if k.startswith(LIVE_CREDENTIAL_PREFIXES)]
    assert not leaked, f"live credentials visible to tests: {leaked}"


@pytest.mark.unit
def test_unit_tests_cannot_open_network_sockets():
    from pytest_socket import SocketBlockedError

    with pytest.raises(SocketBlockedError):
        socket.create_connection(("example.com", 443), timeout=1)
