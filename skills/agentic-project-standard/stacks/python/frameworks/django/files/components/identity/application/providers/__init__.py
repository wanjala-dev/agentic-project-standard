"""Composition root: the only place in application/ that may import infrastructure."""

from components.identity.application.ports.users import Users


def users() -> Users:
    from components.identity.infrastructure.repositories.users import DjangoUsers

    return DjangoUsers()
