"""Composition root: wires adapters to ports."""

from components.identity.application.ports import UserReader
from components.identity.infrastructure.user_store import InMemoryUserStore


def user_reader() -> UserReader:
    return InMemoryUserStore()
