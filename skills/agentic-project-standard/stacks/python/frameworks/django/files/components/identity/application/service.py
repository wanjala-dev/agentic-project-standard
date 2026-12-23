"""The identity module's front door."""

from components.identity.application import providers
from components.identity.application.ports.users import Users
from components.identity.domain.model.user import User


def find_active_user(username: str, users: Users | None = None) -> User | None:
    """The active user with this username, or None. Inactive users are treated as absent."""
    user = (users or providers.users()).by_username(username)
    return user if user is not None and user.is_active else None
