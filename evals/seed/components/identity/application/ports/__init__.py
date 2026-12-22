"""What identity needs from the outside world."""

from typing import Protocol

from components.identity.domain.user import User


class UserReader(Protocol):
    def load(self, user_id: str) -> User | None: ...
