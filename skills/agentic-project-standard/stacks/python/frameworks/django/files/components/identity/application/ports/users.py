from typing import Protocol

from components.identity.domain.model.user import User


class Users(Protocol):
    """Where users are stored. The application depends on this, never on the ORM."""

    def by_username(self, username: str) -> User | None: ...
