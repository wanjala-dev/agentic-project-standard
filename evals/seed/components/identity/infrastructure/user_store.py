"""In-memory user storage (stands in for a database table owned by identity)."""

from components.identity.domain.user import User

_USERS = {
    "u-1": User("u-1", "Ada", "Lovelace", "ada@example.com"),
    "u-2": User("u-2", "Alan", "Turing", "alan@example.com"),
}


class InMemoryUserStore:
    def load(self, user_id: str) -> User | None:
        return _USERS.get(user_id)
