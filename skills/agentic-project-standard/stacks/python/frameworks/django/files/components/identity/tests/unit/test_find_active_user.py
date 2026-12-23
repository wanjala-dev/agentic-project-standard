"""The use case, with a fake for the port: no database."""

from components.identity.application.service import find_active_user
from components.identity.domain.model.user import User


class FakeUsers:
    def __init__(self, *users: User) -> None:
        self._by_name = {u.username: u for u in users}

    def by_username(self, username: str) -> User | None:
        return self._by_name.get(username)


def test_returns_an_active_user():
    ada = User(id=1, username="ada", email="ada@example.com", is_active=True)
    assert find_active_user("ada", FakeUsers(ada)) == ada


def test_inactive_and_unknown_users_are_absent():
    old = User(id=2, username="old", email="old@example.com", is_active=False)
    assert find_active_user("old", FakeUsers(old)) is None
    assert find_active_user("nobody", FakeUsers()) is None
